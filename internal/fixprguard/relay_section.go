package fixprguard

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/gitstate"
)

// RelayPushRequest is relay-push's input. Commit is the record commit
// relay-record made.
type RelayPushRequest struct {
	PR           RelayPRArg
	Token        RelayToken
	ResultDigest string
	Commit       string
}

// RelayPush pushes a relay review's record commit. Contract: the baseline
// record the token names is opened first (openRelayBaseline), before any git
// or gh, and every later error carries its baseline (*RelayBaselineError);
// right before the push, the git state matches that baseline with HEAD Commit, a
// record commit (an empty commit whose only parent is a commit whose only
// parent is the prompt's head) and the push target at the prompt's head
// (relayGitStateStop sorts a difference); the handoff files read back and the
// result file is the one relay-take printed the digest of (ErrResultChanged);
// the PR is open, on main, in this repository, and its head on GitHub is the
// prompt's head (relayPRCheck); and the git state is compared once more after
// gh. Only then is Commit pushed with an explicit refspec, without tags or
// submodules, not forced. A failed check pushes nothing.
func (w *Worktree) RelayPush(ctx context.Context, gh *GitHub, req RelayPushRequest) (PushResult, error) {
	if err := checkRelayResultRequest(req.PR.number, req.Token, req.ResultDigest); err != nil {
		return PushResult{}, err
	}
	if !gitstate.ValidObjectID(req.Commit) {
		return PushResult{}, fmt.Errorf("%w: commit", ErrInvalidInput)
	}
	return withRelayBaseline(w, req.Token, func(record relayBaselineRecord) (PushResult, error) {
		return w.relayPushWith(ctx, gh, req, record)
	})
}

// relayPushWith is RelayPush after the baseline record is checked.
func (w *Worktree) relayPushWith(ctx context.Context, gh *GitHub, req RelayPushRequest, record relayBaselineRecord) (PushResult, error) {
	base := record.baseline()
	rule := headRule{kind: headRelayRecorded, commit: req.Commit, remote: base.head}
	if _, err := w.compareRelayState(ctx, record, rule, checkWithRemote); err != nil {
		return PushResult{}, err
	}
	checked, err := w.readRelayChecked(ctx, req.PR.number, record, req.ResultDigest)
	if err != nil {
		return PushResult{}, err
	}
	if err := w.checkRelayCommits(ctx, req.PR.number, record.prompt(), checked, req.Commit); err != nil {
		return PushResult{}, err
	}
	if _, err := relayPRCheck(ctx, gh, req.PR, base, checked.values, base.head); err != nil {
		return PushResult{}, err
	}
	state, err := w.compareRelayState(ctx, record, rule, checkWithRemote)
	if err != nil {
		return PushResult{}, err
	}
	if err := w.pushCommit(ctx, state.target, req.Commit); err != nil {
		return PushResult{}, err
	}
	return PushResult{Protocol: Protocol, Pushed: true, Commit: req.Commit}, nil
}

// checkRelayCommits checks the messages of the two commits relay-push is to
// push or write the section after, whose shape the head rule checked:
// the parent of commit, which is the fix commit (checkFixMessage, whose
// numbers must be well-formed findings, as relay-record requires), and commit,
// the record commit (checkRecordMessage), whose fixed findings must be the fix
// commit's.
func (w *Worktree) checkRelayCommits(ctx context.Context, pr PRNumber, prompt RelayPromptID, checked relayChecked, commit string) error {
	_, parents, message, err := w.commitObject(ctx, commit)
	if err != nil {
		return err
	}
	if len(parents) != 1 {
		return &GitStateError{Parts: []string{PartHead}}
	}
	_, _, fixMessage, err := w.commitObject(ctx, parents[0])
	if err != nil {
		return err
	}
	fixed, err := checkFixMessage(fixMessage, pr, prompt, checked.result.findings)
	if err != nil {
		return err
	}
	return checkRecordMessage(message, prompt, checked, fixed)
}

// RelaySectionHeading is the line that starts the relay review's section of
// the PR description.
const RelaySectionHeading = "## 受け渡しのレビュー"

// relaySubheadingPrefix starts a subsection line; the prompt ID follows.
const relaySubheadingPrefix = "### "

// RelaySectionRequest is relay-section's input. SectionFile holds the
// subsection's text and CorrectionFile, when set, the correction paragraph;
// ExpectHead is the commit the PR's head is to be at on GitHub. Check checks
// everything and writes nothing.
type RelaySectionRequest struct {
	PR             RelayPRArg
	Token          RelayToken
	ResultDigest   string
	SectionFile    string
	CorrectionFile string
	ExpectHead     string
	Check          bool
}

// RelaySectionResult is relay-section's output.
type RelaySectionResult struct {
	Protocol int  `json:"protocol"`
	Written  bool `json:"written"`
}

// RelaySection writes the prompt's subsection into the PR description's relay
// review section. Contract, in order, the first failure stopping with
// nothing written:
//  1. the section file and the correction file pass readTextFile,
//     checkRelayText, and hold no line starting with '#' (ErrInvalidInput);
//     then the baseline record the token names is opened (openRelayBaseline),
//     whose baseline every later error carries (*RelayBaselineError);
//  2. the git state matches that baseline with HEAD the prompt's head
//     or a record commit on it and the push target at ExpectHead
//     (relayGitStateStop sorts a difference); ExpectHead is the prompt's head
//     or HEAD's record commit, and, when Check is false and HEAD is a record
//     commit, that commit (ErrHeadDrift), so the description is never written
//     before the push;
//  3. the handoff files read back and the result file is relay-take's
//     (ErrPromptChanged, ErrResultChanged, ErrMissingFile);
//  4. the PR on GitHub with its head at ExpectHead (relayPRCheck);
//  5. the current description holds no rejected mention
//     (ErrCurrentBodyMention); the edit (relaySectionEdit) finds the section
//     unambiguous before and after (ErrSectionAmbiguous); the result fits
//     maxTextFileBytes (ErrBodyTooLarge) and holds no rejected mention;
//  6. the git state is compared again after gh, and HEAD must still be the
//     commit step 2 accepted (ErrHeadDrift), with Check too.
//
// With Check it returns there. Otherwise it writes the description, the body
// alone on standard input, and then removes the prompt's begin, stop, and
// take records, so the prompt no longer counts as open; its baseline record
// stays, so the same token can be taken again, and another prompt's records
// are untouched.
// Bytes outside the replaced subsection and the added paragraph are kept. A
// reviewer's edit between the read and the write is overwritten, as with
// append-pr.
func (w *Worktree) RelaySection(ctx context.Context, gh *GitHub, req RelaySectionRequest) (RelaySectionResult, error) {
	if err := checkRelayResultRequest(req.PR.number, req.Token, req.ResultDigest); err != nil {
		return RelaySectionResult{}, err
	}
	text, correction, err := readSectionRequest(req)
	if err != nil {
		return RelaySectionResult{}, err
	}
	return withRelayBaseline(w, req.Token, func(record relayBaselineRecord) (RelaySectionResult, error) {
		return w.relaySectionWith(ctx, gh, req, text, correction, record)
	})
}

// relaySectionWith is RelaySection after its files, whose contents text and
// correction hold, and the baseline record are checked.
func (w *Worktree) relaySectionWith(ctx context.Context, gh *GitHub, req RelaySectionRequest, text, correction string, record relayBaselineRecord) (RelaySectionResult, error) {
	base := record.baseline()
	rule := headRule{kind: headRelayRecorded, remote: req.ExpectHead, orAnchor: true}
	head := ""
	checkState := func() error {
		state, err := w.compareRelayState(ctx, record, rule, checkWithRemote)
		if err != nil {
			return err
		}
		head = state.head
		return checkExpectHead(base.head, state.head, req.ExpectHead, req.Check)
	}
	if err := checkState(); err != nil {
		return RelaySectionResult{}, err
	}
	checked, err := w.readRelayChecked(ctx, req.PR.number, record, req.ResultDigest)
	if err != nil {
		return RelaySectionResult{}, err
	}
	// A record commit HEAD is at must be this prompt's, not another
	// prompt's on the same head.
	if head != base.head {
		if err := w.checkRelayCommits(ctx, req.PR.number, record.prompt(), checked, head); err != nil {
			return RelaySectionResult{}, err
		}
	}
	if _, err := relayPRCheck(ctx, gh, req.PR, base, checked.values, req.ExpectHead); err != nil {
		return RelaySectionResult{}, err
	}
	current, err := gh.prBody(ctx, req.PR.number)
	if err != nil {
		return RelaySectionResult{}, err
	}
	if checkPostText(current) != nil {
		return RelaySectionResult{}, ErrCurrentBodyMention
	}
	body, err := relaySectionEdit(current, record.prompt(), text, correction)
	if err != nil {
		return RelaySectionResult{}, err
	}
	if len(body) > maxTextFileBytes {
		return RelaySectionResult{}, ErrBodyTooLarge
	}
	if checkPostText(body) != nil {
		return RelaySectionResult{}, ErrCurrentBodyMention
	}
	// HEAD must still be the commit whose messages were checked above:
	// with Check, checkExpectHead accepts any HEAD when ExpectHead is the
	// prompt's head, so a HEAD that moved while gh ran would pass unchecked.
	accepted := head
	if err := checkState(); err != nil {
		return RelaySectionResult{}, err
	}
	if head != accepted {
		return RelaySectionResult{}, fmt.Errorf("%w: head moved", ErrHeadDrift)
	}
	if req.Check {
		return RelaySectionResult{Protocol: Protocol}, nil
	}
	if _, err := gh.runGH(ctx, []byte(body), "pr", "edit", req.PR.number.String(), "--body-file", "-"); err != nil {
		return RelaySectionResult{}, ghFailure("pr edit", err)
	}
	if err := w.removeRelayRecords(record.prompt()); err != nil {
		return RelaySectionResult{}, err
	}
	return RelaySectionResult{Protocol: Protocol, Written: true}, nil
}

// readSectionRequest checks the request's commit and reads its two files
// (readSectionFile), before any git or gh runs.
func readSectionRequest(req RelaySectionRequest) (text, correction string, err error) {
	if !gitstate.ValidObjectID(req.ExpectHead) || req.SectionFile == "" {
		return "", "", fmt.Errorf("%w: relay section request", ErrInvalidInput)
	}
	if text, err = readSectionFile(req.SectionFile); err != nil {
		return "", "", err
	}
	if req.CorrectionFile != "" {
		if correction, err = readSectionFile(req.CorrectionFile); err != nil {
			return "", "", err
		}
	}
	return text, correction, nil
}

// checkExpectHead holds ExpectHead to the commits relay-section may expect on
// GitHub: the prompt's head, or HEAD when HEAD is a record commit; a write
// with HEAD a record commit expects that commit, so it follows the push.
func checkExpectHead(promptHead, head, expect string, check bool) error {
	switch {
	case expect == head:
		return nil
	case expect == promptHead && check:
		return nil
	default:
		return fmt.Errorf("%w: expect-head", ErrHeadDrift)
	}
}

// readSectionFile reads a file of text for the PR description: readTextFile,
// checkRelayText, and no line that starts with '#' after at most three spaces
// and no line of only '=' or only '-' (a setext underline), so the text adds
// no heading in any form CommonMark reads, before the section or in it.
func readSectionFile(name string) (string, error) {
	text, err := readTextFile(name)
	if err != nil {
		return "", err
	}
	if err := checkRelayText(text); err != nil {
		return "", err
	}
	if relayFileHeading.MatchString(text) {
		return "", fmt.Errorf("%w: text has a heading line", ErrInvalidInput)
	}
	// The text alone must read as the section's rules read it, with every
	// code block closed: a fence left open would pair with one after the
	// section and hide the lines between from both the tool and CommonMark.
	if _, err := locateSection(text, ""); err != nil {
		return "", fmt.Errorf("%w: text has a code block left open or a line CommonMark may read otherwise", ErrInvalidInput)
	}
	return text, nil
}

// relayFileHeading finds a line readSectionFile refuses.
var relayFileHeading = regexp.MustCompile(`(?m)^ {0,3}(#|(=+|-+)[ \t]*$)`)

// removeRelayRecords removes the prompt's begin, stop, and take records. A
// record already gone is not an error.
func (w *Worktree) removeRelayRecords(id RelayPromptID) error {
	// The description is already written, so a failure here is git's, not
	// the caller's input.
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return fmt.Errorf("%w: locate the git directories", ErrGitFailed)
	}
	records := relayRecords(id)
	for _, name := range []string{records.stop, relayTakeRecord(id), records.begin} {
		if err := os.Remove(filepath.Join(dirs.GitDir(), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: remove the prompt's records", ErrGitFailed)
		}
	}
	return nil
}

// relaySection is where the relay review's section and the prompt's
// subsection are in a description, as byte offsets; -1 when absent.
type relaySection struct {
	start, end       int
	subStart, subEnd int
}

// locateRelaySection finds the section and the prompt's subsection.
// Contract: a line is compared with its LF and one CR before it removed;
// lines inside a code block (relayFence, closesFence) are not read. The
// section starts at RelaySectionHeading and ends before the next line
// starting with "# " or "## ", or at the end of the body; the subsection
// starts at "### <id>" inside the section and ends before the next line
// starting with "### " or at the section's end. Two sections, two
// subsections of id, and a code block left open are ErrSectionAmbiguous. So
// is a line that CommonMark may read otherwise than these rules
// (relayAmbiguousLine, and inside a code block relayOtherClose), a CR not
// followed by LF, and a fence, heading, or setext underline line inside what
// CommonMark may read as an HTML block (relayHTMLStart). Such a line stops
// the write rather than being read as a guess.
func locateRelaySection(body string, id RelayPromptID) (relaySection, error) {
	return locateSection(body, id.String())
}

// locateSection is locateRelaySection for the prompt ID idText; readSectionFile
// passes "", as a text without a section heading reads no subsection.
func locateSection(body, idText string) (relaySection, error) {
	loc := relaySection{start: -1, end: -1, subStart: -1, subEnd: -1}
	heading := relaySubheadingPrefix + idText
	inSection, inSub := false, false
	var fence byte
	fenceLen := 0
	prev := ""
	var html relayHTMLBlock
	for offset := 0; offset < len(body); {
		line, next := descriptionLine(body, offset)
		previous := prev
		prev = line
		skip, err := html.read(line, previous, fence, inSection, idText)
		if err != nil {
			return relaySection{}, err
		}
		if skip {
			offset = next
			continue
		}
		switch {
		case fence != 0:
			var err error
			if fence, err = relayFenceLine(line, fence, fenceLen); err != nil {
				return relaySection{}, err
			}
		case line == RelaySectionHeading:
			if loc.start >= 0 {
				return relaySection{}, ErrSectionAmbiguous
			}
			loc.start, inSection = offset, true
		case inSection && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")):
			loc.end, inSection = offset, false
			if inSub {
				loc.subEnd, inSub = offset, false
			}
		case inSection && strings.HasPrefix(line, relaySubheadingPrefix):
			if inSub {
				loc.subEnd, inSub = offset, false
			}
			if line == heading {
				if loc.subStart >= 0 {
					return relaySection{}, ErrSectionAmbiguous
				}
				loc.subStart, inSub = offset, true
			}
		default:
			fence, fenceLen = relayFence(line)
		}
		offset = next
	}
	if fence != 0 {
		return relaySection{}, ErrSectionAmbiguous
	}
	if inSection {
		loc.end = len(body)
	}
	if inSub {
		loc.subEnd = len(body)
	}
	return loc, nil
}

// relayHTMLBlock follows what CommonMark may read as an HTML block, outside
// a code block (relayHTMLStart): ends holds the end of each block a line may
// still be in, "" for one that ends before an empty line. Every line inside
// a block is read for another start, whatever the block's kind: the tool's
// end of a block may come later than CommonMark's (relayHTMLStart,
// relayHTMLEnds), and in that gap CommonMark may start a block the lines of
// which would otherwise be read. The lines are not read until every end is
// met.
type relayHTMLBlock struct {
	ends []string
}

// read is skip, and then, outside a code block and an HTML block,
// ErrSectionAmbiguous for a line relayAmbiguousLine finds.
func (b *relayHTMLBlock) read(line, previous string, fence byte, inSection bool, idText string) (bool, error) {
	skip, err := b.skip(line, fence)
	if err != nil || skip {
		return skip, err
	}
	if fence == 0 && relayAmbiguousLine(line, previous, inSection, idText) {
		return false, ErrSectionAmbiguous
	}
	return false, nil
}

// skip reads line, inside a code block of fence when fence is not 0. It
// reports whether the line is part of an HTML block, which the section's
// rules do not read, and ErrSectionAmbiguous for a CR left in the line (one
// CommonMark reads as a line ending) and for a fence, heading, or setext
// underline inside an HTML block. An empty line meets the end "" and is not
// part of a block it ends; a line holding an end text meets it and is part
// of the block. Every other line inside a block is read for a start: the
// block it starts is added, so the lines are skipped up to the latest end
// CommonMark may read, and a line the rules read before that stops the write
// instead of being read as a guess.
func (b *relayHTMLBlock) skip(line string, fence byte) (bool, error) {
	switch {
	case strings.ContainsRune(line, '\r'):
		return false, ErrSectionAmbiguous
	case fence != 0:
		return false, nil
	case len(b.ends) == 0:
		b.start(line)
		return len(b.ends) > 0, nil
	case relayHTMLLine.MatchString(line):
		return false, ErrSectionAmbiguous
	case strings.Trim(line, " \t") == "":
		b.ends = slices.DeleteFunc(b.ends, func(end string) bool { return end == "" })
		return len(b.ends) > 0, nil
	}
	b.ends = slices.DeleteFunc(b.ends, func(end string) bool { return end != "" && relayHTMLEnds(line, end, false) })
	b.start(line)
	return true, nil
}

// start adds the end of the block line starts (relayHTMLStart), unless the
// line also ends it.
func (b *relayHTMLBlock) start(line string) {
	open, end := relayHTMLStart(line)
	if !open || end != "" && relayHTMLEnds(line, end, true) {
		return
	}
	if !slices.Contains(b.ends, end) {
		b.ends = append(b.ends, end)
	}
}

// relayHTMLStart reports whether line, outside a code block, starts what
// CommonMark may read as an HTML block (a line starting with '<' after at
// most three spaces), and the text that ends it: "-->", "?>", "]]>", ">", or
// the closing tag of a pre, script, style, or textarea block, found anywhere
// in a line, or "" when the block ends before an empty line. A line that
// starts no block in CommonMark is still taken as one: the lines up to its
// end are not read, and a line in them that the rules read is
// ErrSectionAmbiguous, so the guess only stops a write. The end may come
// later than CommonMark's: a pre, script, style, or textarea block ends in
// CommonMark at any of the four closing tags, not only its own, and
// relayHTMLEnds looks for the end on the first line only after the opener.
// relayHTMLBlock reads every line inside a block for another start, so a
// later end only skips more lines.
func relayHTMLStart(line string) (bool, string) {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > markdownMaxIndent || !strings.HasPrefix(rest, "<") {
		return false, ""
	}
	switch {
	case strings.HasPrefix(rest, "<!--"):
		return true, "-->"
	case strings.HasPrefix(rest, "<?"):
		return true, "?>"
	case strings.HasPrefix(rest, "<![CDATA["):
		return true, "]]>"
	case strings.HasPrefix(rest, "<!"):
		return true, ">"
	}
	if m := relayHTMLRaw.FindStringSubmatch(rest); m != nil {
		return true, "</" + strings.ToLower(m[1]) + ">"
	}
	return true, ""
}

// relayHTMLEnds reports whether line ends an HTML block whose end is end:
// a line holding end (compared without case, after the opening "<!--",
// "<?", "<![CDATA[", or "<!" on the block's first line), or, for "", an
// empty line, which is not part of the block.
func relayHTMLEnds(line, end string, first bool) bool {
	if end == "" {
		return strings.Trim(line, " \t") == ""
	}
	if first {
		rest := strings.TrimLeft(line, " ")
		for _, open := range []string{"<![CDATA[", "<!--", "<?", "<!"} {
			if strings.HasPrefix(rest, open) {
				line = rest[len(open):]
				break
			}
		}
	}
	return strings.Contains(strings.ToLower(line), end)
}

// descriptionLine returns the line of body at offset, without its LF and one
// CR before it, and the offset of the next line.
func descriptionLine(body string, offset int) (string, int) {
	line, next := body[offset:], len(body)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line, next = line[:i], offset+i+1
	}
	return strings.TrimSuffix(line, "\r"), next
}

// relayAmbiguousLine reports whether line, outside a code block and after
// previous, is one CommonMark may read otherwise than locateRelaySection's
// rules. Anywhere: a fence indented by one to three spaces; a backtick fence
// whose info string holds a backtick (CommonMark reads no fence there); the
// section's heading in another form (other spacing, closing '#'s, or a setext
// heading of its text). Inside the section: a level 1 to 3 heading in a form
// other than "# ", "## ", or "### " at the first column (the strict forms
// match none of these); the prompt's subheading in another form; and a setext
// underline after a non-empty line.
func relayAmbiguousLine(line, previous string, inSection bool, idText string) bool {
	if relayOtherFence.MatchString(line) {
		return true
	}
	if c, n := relayFence(line); c == '`' && strings.ContainsRune(line[n:], '`') {
		return true
	}
	level, text := atxHeading(line)
	underline := relaySetextUnderline.MatchString(line)
	if level == 2 && text == relaySectionTitle && line != RelaySectionHeading ||
		underline && strings.Trim(previous, " \t") == relaySectionTitle {
		return true
	}
	if !inSection {
		return false
	}
	return level == 3 && text == idText && line != relaySubheadingPrefix+idText ||
		relayOtherHeading.MatchString(line) || previous != "" && underline
}

// relayFenceLine reads line inside a code block of fenceLen c characters: 0
// when it closes the block (closesFence), c when the block goes on, and
// ErrSectionAmbiguous when CommonMark may read it as the closing fence
// although closesFence does not (relayOtherClose).
func relayFenceLine(line string, c byte, fenceLen int) (byte, error) {
	switch {
	case closesFence(line, c, fenceLen):
		return 0, nil
	case relayOtherClose(line, c, fenceLen):
		return c, ErrSectionAmbiguous
	default:
		return c, nil
	}
}

// relayOtherClose reports whether line, inside a code block of fenceLen c
// characters, is one CommonMark may read as its closing fence although
// closesFence does not: indented by one to three spaces, or followed by
// spaces or tabs.
func relayOtherClose(line string, c byte, fenceLen int) bool {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > markdownMaxIndent {
		return false
	}
	return closesFence(strings.TrimRight(rest, " \t"), c, fenceLen)
}

// atxHeading reads line as a CommonMark ATX heading: its level (0 when it is
// none) and its text, without the spaces and the closing '#'s around it.
func atxHeading(line string) (int, string) {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > markdownMaxIndent {
		return 0, ""
	}
	text := strings.TrimLeft(rest, "#")
	level := len(rest) - len(text)
	if level < 1 || level > markdownMaxLevel || text != "" && text[0] != ' ' && text[0] != '\t' {
		return 0, ""
	}
	text = strings.Trim(text, " \t")
	if closed := strings.TrimRight(text, "#"); closed == "" || strings.HasSuffix(closed, " ") || strings.HasSuffix(closed, "\t") {
		text = strings.TrimRight(closed, " \t")
	}
	return level, text
}

// markdownMaxIndent is the most spaces CommonMark allows before a fence or
// an ATX heading, and markdownMaxLevel the highest heading level.
const (
	markdownMaxIndent = 3
	markdownMaxLevel  = 6
)

// relaySectionTitle is the text of RelaySectionHeading, taken from it so the
// heading stays the one Japanese literal of the package.
var relaySectionTitle = strings.TrimPrefix(RelaySectionHeading, "## ")

var (
	relayHTMLRaw = regexp.MustCompile(`(?i)^<(pre|script|style|textarea)([ \t>]|$)`)
	// relayHTMLLine finds a line inside an HTML block that the rules would
	// read: a fence, a heading, or a setext underline.
	relayHTMLLine        = regexp.MustCompile("^ {0,3}(```|~~~|#|=+[ \t]*$|-+[ \t]*$)")
	relayOtherFence      = regexp.MustCompile("^ {1,3}(```|~~~)")
	relayOtherHeading    = regexp.MustCompile(`^( {1,3}#{1,3}([ \t]|$)|#{1,3}(\t|$))`)
	relaySetextUnderline = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
)

// relaySectionEdit writes the prompt's subsection, "### <id>", an empty line,
// and text, into body. Contract: with no section, the correction paragraph
// (when set) and then the section are appended after an empty line; with one
// section and no subsection of id, the subsection is added at the section's
// end; with one, it is replaced. The correction paragraph goes right before
// the section, unless the lines before it already end with it. No byte
// outside the replaced subsection and the added text changes. The result must
// again hold exactly one section with exactly one subsection of id and no
// open code block (ErrSectionAmbiguous).
func relaySectionEdit(body string, id RelayPromptID, text, correction string) (string, error) {
	loc, err := locateRelaySection(body, id)
	if err != nil {
		return "", err
	}
	sub := relaySubheadingPrefix + id.String() + "\n\n" + endLine(text)
	var out string
	switch {
	case loc.start < 0:
		out = body
		if correction != "" {
			out = appendParagraph(out, endLine(correction))
		}
		out = appendParagraph(out, RelaySectionHeading+"\n\n"+sub)
	case loc.subStart < 0:
		out = insertBlock(body, loc.end, sub)
		out = withCorrection(out, loc.start, correction)
	default:
		replacement := sub
		if loc.subEnd < len(body) {
			replacement += "\n"
		}
		out = body[:loc.subStart] + replacement + body[loc.subEnd:]
		out = withCorrection(out, loc.start, correction)
	}
	after, err := locateRelaySection(out, id)
	if err != nil {
		return "", err
	}
	if after.start < 0 || after.subStart < 0 {
		return "", ErrSectionAmbiguous
	}
	return out, nil
}

// insertBlock inserts block (ending in LF) at offset at, with an empty line
// before it and, when text follows, after it.
func insertBlock(body string, at int, block string) string {
	before := body[:at]
	switch {
	case before == "" || endsWithEmptyLine(before):
	case strings.HasSuffix(before, "\n"):
		block = "\n" + block
	default:
		block = "\n\n" + block
	}
	if at < len(body) {
		block += "\n"
	}
	return before + block + body[at:]
}

// withCorrection inserts the correction paragraph right before the section at
// start, unless the lines before the section already end with it.
func withCorrection(body string, start int, correction string) string {
	if correction == "" || endsWithParagraph(body[:start], correction) {
		return body
	}
	return insertBlock(body, start, endLine(correction))
}

// endsWithParagraph reports whether the lines of before, less trailing empty
// lines and with one CR removed from each, end with the lines of paragraph,
// less its trailing empty lines as endLine writes it.
func endsWithParagraph(before, paragraph string) bool {
	lines := strings.Split(strings.TrimSuffix(before, "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	want := strings.Split(strings.TrimRight(paragraph, "\n"), "\n")
	if len(want) > len(lines) {
		return false
	}
	for i, line := range want {
		if lines[len(lines)-len(want)+i] != line {
			return false
		}
	}
	return true
}

// endsWithEmptyLine reports whether s ends with an empty line (LF, or CR LF).
func endsWithEmptyLine(s string) bool {
	return strings.HasSuffix(s, "\n\n") || strings.HasSuffix(s, "\n\r\n")
}

// endLine ends s with exactly one LF.
func endLine(s string) string { return strings.TrimRight(s, "\n") + "\n" }
