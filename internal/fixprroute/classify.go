package fixprroute

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/planmarker"
	"github.com/isseis/yt2column/internal/tasknaming"
)

// Read caps. A read past its cap decides no class (UndecidedTooLarge); a
// truncated output is never read.
const (
	// planMaxOutput caps one plan, of H or of C. main's largest plan is about
	// 167 KB, and H's plan is untrusted.
	planMaxOutput = 1 << 20
	// contextMaxOutput caps C's _context.md (about 30 KB on main).
	contextMaxOutput = 1 << 20
	// listMaxOutput caps the list of changed paths and the list of plans that
	// hold the URL: tens of thousands of NUL-separated paths, never cut by a
	// count.
	listMaxOutput = 4 << 20
	// mergeBaseMaxOutput caps git merge-base --all: a few commit IDs.
	mergeBaseMaxOutput = 64 << 10
	// lsTreeMaxOutput caps git ls-tree of one path.
	lsTreeMaxOutput = 64 << 10
)

// Paths and names the decision reads. A task document is one of the three
// names directly inside docs/tasks/<task directory>/.
const (
	baseMain     = "main"
	tasksDir     = "docs/tasks/"
	planName     = "03_implementation_plan.md"
	contextPath  = ".claude/commands/_context.md"
	planPathspec = ":(top,glob)" + tasksDir + "*/" + planName
	objectBlob   = "blob"
	// modeRegular and modeExecutable are the tree modes of a regular file.
	modeRegular    = "100644"
	modeExecutable = "100755"
)

var taskDocumentNames = []string{"01_requirements.md", "02_architecture.md", planName}

// Classification is what the decision found. Only Classify and Undecided make
// one, so a class never comes with an undecided reason. The zero value
// decides no class and gives no reason.
type Classification struct {
	v verdict
}

// binding is a URL line bound to origin/main's next PR marker: the plan it is
// in and the requirement read from C for that marker.
type binding struct {
	task   tasknaming.Number
	target planmarker.Target
	path   string
	value  planmarker.Reading
}

// Class returns the decided class, or ClassUnknown when none is decided.
func (c Classification) Class() Class { return c.v.class }

// Other returns why the PR is ClassOther, or OtherNone.
func (c Classification) Other() OtherReason { return c.v.other }

// Undecided returns why no class is decided, or UndecidedNone.
func (c Classification) Undecided() UndecidedReason { return c.v.undecided }

// Plan returns, once the URL line is bound to origin/main's next marker (a
// plan PR, and ClassOther with OtherValueUnreadable or OtherValueAbsent), its
// task, the marker target (N or single), the plan's path, and the requirement
// as read from C, the text of an unreadable value included; ok is false
// otherwise.
func (c Classification) Plan() (task tasknaming.Number, target planmarker.Target, path string, value planmarker.Reading, ok bool) {
	b := c.v.bound
	if b == nil {
		return task, target, path, value, false
	}
	return b.task, b.target, b.path, b.value, true
}

// Undecided returns a classification the caller decided before Classify could
// run (UndecidedFetch, UndecidedPRView). A reason outside the nine named ones,
// UndecidedNone included, gives the zero Classification: no class and no
// reason, which no caller can send by.
func Undecided(r UndecidedReason) Classification {
	if r.String() == "" {
		return Classification{}
	}
	return Classification{v: undecided(r)}
}

// verdict is one outcome of the steps of Classify, before Classify turns it
// into the Classification it returns. Only undecided and decided build one,
// so a decided class never comes with an undecided reason.
type verdict struct {
	class     Class
	other     OtherReason
	undecided UndecidedReason
	bound     *binding
}

// undecided is the verdict of no class with reason r.
func undecided(r UndecidedReason) verdict { return verdict{undecided: r} }

// decided is the verdict of class c, with reason o when c is ClassOther and
// the bound line b, if any. A class that is not decided (ClassUnknown), and
// another reason given for a class other than ClassOther, decide no class.
func decided(c Class, o OtherReason, b *binding) verdict {
	if c == ClassUnknown || (c == ClassOther) != (o != OtherNone) {
		return verdict{undecided: UndecidedGit}
	}
	return verdict{class: c, other: o, bound: b}
}

func other(r OtherReason) verdict { return decided(ClassOther, r, nil) }

// Classify decides the routing class of pr at head with originMain as C. It
// reads only through git, by commit ID, never a ref and never the network.
//
// Contract, in this order (architecture 3.1.3): a base branch other than main,
// or a head that is not the PR's head commit, decides no class. The plans of
// H matching docs/tasks/*/03_implementation_plan.md that hold the PR's URL are
// read whole and parsed by planmarker; a plan it rejects, or two or more
// created lines holding the URL, decides no class. With no line, a PR that
// adds or modifies a task document since the single merge base of C and H is
// a documents PR, and any other is ClassOther. With one line, it must be in
// the plan of the task the head branch names, that plan must exist on C, and
// the line must be in C's next uncreated PR marker (or, for a plan without
// markers on C, C's single PR must be uncreated); the requirement is then
// read from C, never from H. A failed or over-cap git read decides no class.
func Classify(ctx context.Context, git GitRunner, pr PRFacts, head, originMain CommitID) Classification {
	return Classification{v: classify(ctx, git, pr, head, originMain)}
}

func classify(ctx context.Context, git GitRunner, pr PRFacts, head, originMain CommitID) verdict {
	switch {
	case pr.number == 0:
		return undecided(UndecidedPRView)
	case head.IsZero() || originMain.IsZero():
		return undecided(UndecidedGit)
	case pr.baseRef != baseMain:
		return undecided(UndecidedBaseNotMain)
	case pr.head != head:
		return undecided(UndecidedHeadMismatch)
	}
	r := reader{ctx: ctx, git: git}
	paths, reason := r.plansHolding(head, pr.url)
	if reason != UndecidedNone {
		return undecided(reason)
	}
	type found struct {
		path  string
		match planmarker.CreatedURLMatch
	}
	var lines []found
	for _, path := range paths {
		plan, reason := r.blob(head, path, planMaxOutput)
		if reason != UndecidedNone {
			return undecided(reason)
		}
		matches, err := planmarker.FindCreatedURLMatches(plan, pr.url)
		if err != nil {
			return undecided(UndecidedPlanUnreadable)
		}
		for _, m := range matches {
			lines = append(lines, found{path: path, match: m})
		}
	}
	switch len(lines) {
	case 0:
		return r.withoutLine(head, originMain)
	case 1:
		return r.withLine(pr, originMain, lines[0].path, lines[0].match)
	default:
		return undecided(UndecidedSeveralLines)
	}
}

// withoutLine decides a PR whose plans hold no line with its URL: a documents
// PR when it adds or modifies a task document, and ClassOther otherwise.
func (r reader) withoutLine(head, originMain CommitID) verdict {
	base, reason := r.mergeBase(originMain, head)
	if reason != UndecidedNone {
		return undecided(reason)
	}
	changes, reason := r.changes(base, head)
	if reason != UndecidedNone {
		return undecided(reason)
	}
	for _, c := range changes {
		if c.status != 'D' && isTaskDocument(c.path) {
			return decided(ClassDocuments, OtherNone, nil)
		}
	}
	return other(OtherNoPlanLine)
}

// withLine decides a PR whose plans hold exactly one line with its URL, in
// the plan at path of H.
func (r reader) withLine(pr PRFacts, originMain CommitID, path string, match planmarker.CreatedURLMatch) verdict {
	dir, ok := taskDirOf(path)
	if !ok {
		return undecided(UndecidedGit)
	}
	task, ok := tasknaming.BranchMatchesTaskDir(pr.headRef, dir)
	if !ok {
		return other(OtherAnotherTask)
	}
	plan, exists, reason := r.blobIfExists(originMain, path, planMaxOutput)
	if reason != UndecidedNone {
		return undecided(reason)
	}
	if !exists {
		return other(OtherNoPlanOnMain)
	}
	progress, err := planmarker.ParseProgress(plan)
	if err != nil {
		return undecided(UndecidedPlanUnreadable)
	}
	next, ok := progress.NextUncreated()
	if !ok {
		return other(OtherNotNextMarker)
	}
	if progress.HasMarkers() {
		if marker, inMarker := match.Marker(); !inMarker || marker != next {
			return other(OtherNotNextMarker)
		}
	}
	contextDoc, exists, reason := r.blobIfExists(originMain, contextPath, contextMaxOutput)
	if reason != UndecidedNone {
		return undecided(reason)
	}
	if !exists {
		return undecided(UndecidedPlanUnreadable)
	}
	// ParseOldValues reads a _context.md with an unclosed fence as no table;
	// such a file is not read in its fixed form, so no class is decided.
	if _, unclosed := planmarker.Lines(contextDoc); unclosed {
		return undecided(UndecidedPlanUnreadable)
	}
	reading := planmarker.ReadRequirement(plan, next, planmarker.ParseOldValues(contextDoc))
	b := &binding{task: task, target: next, path: path, value: reading}
	switch planmarker.ClassifyRequirement(reading) {
	case planmarker.RequirementCanonical, planmarker.RequirementOld:
		value, _ := reading.Value()
		switch value {
		case planmarker.ValueHigh:
			return decided(ClassHigh, OtherNone, b)
		case planmarker.ValueStandardHighReview:
			return decided(ClassStandardHighReview, OtherNone, b)
		case planmarker.ValueLow:
			return decided(ClassLow, OtherNone, b)
		default:
			return decided(ClassOther, OtherValueUnreadable, b)
		}
	case planmarker.RequirementAbsent:
		return decided(ClassOther, OtherValueAbsent, b)
	default:
		return decided(ClassOther, OtherValueUnreadable, b)
	}
}

// taskDirOf returns the task directory name of a plan path
// docs/tasks/<dir>/03_implementation_plan.md, and false for any other path.
func taskDirOf(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, tasksDir)
	if !ok {
		return "", false
	}
	dir, ok := strings.CutSuffix(rest, "/"+planName)
	if !ok || dir == "" || strings.Contains(dir, "/") {
		return "", false
	}
	return dir, true
}

// isTaskDocument reports whether path is one of the three task documents
// directly inside a directory of the task directory form.
func isTaskDocument(path string) bool {
	rest, ok := strings.CutPrefix(path, tasksDir)
	if !ok {
		return false
	}
	dir, name, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	if _, ok := tasknaming.ParseTaskDir(dir); !ok {
		return false
	}
	return slices.Contains(taskDocumentNames, name)
}

// reader runs the git reads of one decision. Every read pins its behavior by
// its arguments, so the user's git configuration does not change a result.
type reader struct {
	ctx context.Context
	git GitRunner
}

// run runs git and maps a failure to its reason: a read past the cap is
// UndecidedTooLarge, and git that did not run to an exit status is
// UndecidedGit.
func (r reader) run(args []string, maxOutput int) ([]byte, int, UndecidedReason) {
	out, exit, err := r.git.Git(r.ctx, append([]string{noReplaceObjects}, args...), maxOutput)
	switch {
	case errors.Is(err, ErrOutputTooLarge):
		return nil, 0, UndecidedTooLarge
	case err != nil:
		return nil, 0, UndecidedGit
	}
	return out, exit, UndecidedNone
}

// plansHolding returns the paths of the plans of head that hold url as a fixed
// string. Contract: git grep exits 0 with matches or 1 with none; each record
// is "<head>:<path>" ending in NUL, with path a plan path of the task form.
func (r reader) plansHolding(head CommitID, url string) ([]string, UndecidedReason) {
	out, exit, reason := r.run([]string{
		"grep", "-F", "-l", "-z", "--full-name", "--no-color", "--no-textconv", "--no-recurse-submodules",
		"-e", url, head.String(), "--", planPathspec,
	}, listMaxOutput)
	switch {
	case reason != UndecidedNone:
		return nil, reason
	case exit == 1 && len(out) == 0:
		return nil, UndecidedNone
	case exit != 0:
		return nil, UndecidedGit
	}
	records, ok := splitNUL(out)
	if !ok {
		return nil, UndecidedGit
	}
	prefix := head.String() + ":"
	paths := make([]string, 0, len(records))
	for _, rec := range records {
		path, ok := strings.CutPrefix(rec, prefix)
		if !ok {
			return nil, UndecidedGit
		}
		if _, ok := taskDirOf(path); !ok {
			return nil, UndecidedGit
		}
		paths = append(paths, path)
	}
	return paths, UndecidedNone
}

// blob reads the file at path of commit, which must exist.
func (r reader) blob(commit CommitID, path string, maxOutput int) ([]byte, UndecidedReason) {
	out, exit, reason := r.run([]string{"cat-file", objectBlob, commit.String() + ":" + path}, maxOutput)
	switch {
	case reason != UndecidedNone:
		return nil, reason
	case exit != 0:
		return nil, UndecidedGit
	}
	return out, UndecidedNone
}

// blobIfExists reads the file at path of commit, telling a missing path from a
// failure: git ls-tree lists nothing for a missing path. An entry that is not
// a regular file (a symbolic link, a submodule, a directory) is a plan of
// another form (UndecidedPlanUnreadable).
func (r reader) blobIfExists(commit CommitID, path string, maxOutput int) ([]byte, bool, UndecidedReason) {
	out, exit, reason := r.run([]string{"ls-tree", "--full-tree", "-z", commit.String(), "--", path}, lsTreeMaxOutput)
	switch {
	case reason != UndecidedNone:
		return nil, false, reason
	case exit != 0:
		return nil, false, UndecidedGit
	case len(out) == 0:
		return nil, false, UndecidedNone
	}
	records, ok := splitNUL(out)
	if !ok || len(records) != 1 {
		return nil, false, UndecidedGit
	}
	// "<mode> <type> <object>\t<path>"
	header, entryPath, ok := strings.Cut(records[0], "\t")
	fields := strings.Split(header, " ")
	if !ok || entryPath != path || len(fields) != 3 {
		return nil, false, UndecidedGit
	}
	if (fields[0] != modeRegular && fields[0] != modeExecutable) || fields[1] != objectBlob {
		return nil, false, UndecidedPlanUnreadable
	}
	if !isObjectID(fields[2]) {
		return nil, false, UndecidedGit
	}
	out, exit, reason = r.run([]string{"cat-file", objectBlob, fields[2]}, maxOutput)
	switch {
	case reason != UndecidedNone:
		return nil, false, reason
	case exit != 0:
		return nil, false, UndecidedGit
	}
	return out, true, UndecidedNone
}

// mergeBase returns the single merge base of a and b. No merge base, or more
// than one, is UndecidedMergeBases.
func (r reader) mergeBase(a, b CommitID) (CommitID, UndecidedReason) {
	var base CommitID
	out, exit, reason := r.run([]string{"merge-base", "--all", a.String(), b.String()}, mergeBaseMaxOutput)
	switch {
	case reason != UndecidedNone:
		return base, reason
	case exit == 1 && len(out) == 0:
		return base, UndecidedMergeBases
	case exit != 0:
		return base, UndecidedGit
	}
	text, ok := strings.CutSuffix(string(out), "\n")
	if !ok {
		return base, UndecidedGit
	}
	ids := strings.Split(text, "\n")
	for _, id := range ids {
		if !isObjectID(id) {
			return base, UndecidedGit
		}
	}
	if len(ids) != 1 {
		return base, UndecidedMergeBases
	}
	base, _ = ParseCommitID(ids[0]) // isObjectID held, so it cannot fail
	return base, UndecidedNone
}

// recordsPerChange is the number of NUL-terminated records of one change:
// its status and its path.
const recordsPerChange = 2

// change is one entry of git diff --name-status.
type change struct {
	status byte
	path   string
}

// changes returns every changed path from base to head, without rename
// detection, external diff, or text conversion, with every submodule change
// and in git's own order (no order file), as paths from the top of the tree. Contract: each record is a one-letter status of A, D, M, or T and a
// path, both NUL-terminated; any other record is UndecidedGit.
func (r reader) changes(base, head CommitID) ([]change, UndecidedReason) {
	out, exit, reason := r.run([]string{
		"diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-relative",
		"--ignore-submodules=none", "-O/dev/null",
		base.String(), head.String(), "--",
	}, listMaxOutput)
	switch {
	case reason != UndecidedNone:
		return nil, reason
	case exit != 0:
		return nil, UndecidedGit
	}
	records, ok := splitNUL(out)
	if !ok || len(records)%recordsPerChange != 0 {
		return nil, UndecidedGit
	}
	changes := make([]change, 0, len(records)/recordsPerChange)
	for i := 0; i < len(records); i += recordsPerChange {
		status, path := records[i], records[i+1]
		if len(status) != 1 {
			return nil, UndecidedGit
		}
		switch status[0] {
		case 'A', 'D', 'M', 'T':
			changes = append(changes, change{status: status[0], path: path})
		default:
			return nil, UndecidedGit
		}
	}
	return changes, UndecidedNone
}

// splitNUL splits NUL-terminated records. Empty output is no record; output
// whose last record is not NUL-terminated, or that holds an empty record, is
// of another form.
func splitNUL(out []byte) ([]string, bool) {
	if len(out) == 0 {
		return nil, true
	}
	body, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, false
	}
	parts := bytes.Split(body, []byte{0})
	records := make([]string, len(parts))
	for i, p := range parts {
		if len(p) == 0 {
			return nil, false
		}
		records[i] = string(p)
	}
	return records, true
}
