// Subcommand review-records reads the review record lines of a branch's
// commit messages and decides, by fixed rules, what a review gate needs to
// know.
//
// Usage: decide review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN> [<SIDE>]]
//        decide review-records unreviewed <HEAD> [<PLAN>]
//        decide review-records cross-check <ENTRY> <HEAD> <PLAN> [<SIDE>]
//        decide review-records fable <ENTRY> <HEAD> <PLAN> [<SIDE>]   # migration alias
//        decide review-records review-range <HEAD> <PLAN> <SIDE>
//        decide review-records cli-attempts <HEAD>
//        decide review-records cross-check-fixes <HEAD>
//        decide review-records merge-reference <MERGE> <HEAD>
//        decide review-records merge-gate <LAST_REVIEWED> <HEAD> <PLAN> <SIDE>
//        decide review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>
//
// The first argument chooses the mode; any other mode is a failure, which
// prints nothing on standard output.
//
// Mode coverage: whether a review saw every commit after the last completed
// manual PR review: the local CLI review, or a cross-check partial review
// whose record counts (.claude/commands/runpr.md, step 3, and
// .claude/commands/_lib/local-cli-review.md, "Reading the record lines").
//
//   Before a task-document PR opens, task-pr-handoff.md Part B step 3
//   calls coverage with "none" to include the entire branch.
//
//   LAST_REVIEWED  the commit of the last completed manual PR review, 40
//                  hexadecimal characters, or "none" when there is none
//   HEAD           the PR's head, 40 hexadecimal characters
//   PLAN           optional: for an implementation PR, the task's
//                  docs/tasks/<task-dir>/03_implementation_plan.md; an empty
//                  value reads as no PLAN
//   SIDE           optional: heavy or light, byte for byte, the side of the
//                  PR (the PR kind of cross-check-review.md); it chooses only
//                  which cross-check records count (below). Leaving it out
//                  reads as heavy, the opposite of the cross-check mode's
//                  default, so a caller written before the side existed is
//                  judged by the side that counts fewer records; an empty
//                  value, any other value, or a fifth argument is a failure
//
// Output, on standard output:
//   ALL            every commit judged is known to be seen
//   PARTIAL <n>    <n> commits are not known to be seen; one line
//                  "<12-hex-id> <subject>" follows for each, oldest first
//
// Contract:
//   - The commits judged are those of LAST_REVIEWED..HEAD that origin/main
//     does not reach (origin/main..HEAD when LAST_REVIEWED is "none").
//     origin/main is Invocation.OriginMain, the commit the launcher resolved;
//     refs/remotes/origin/main is not read again. A LAST_REVIEWED that is not
//     an ancestor of HEAD (the history was rewritten, or HEAD went back
//     behind it) is a failure: the range cannot be judged. A merge commit
//     coverage does not ask about is not judged (below).
//   - A merge commit of the range is one of three kinds:
//       * unconfirmable: not a confirmable merge commit (the cross-check
//         mode's contract), or one whose merge computation (below) or
//         merge-reference (that mode's contract) fails;
//       * not asked: confirmable, its merge computation gives its own tree,
//         and merge-reference finds no place;
//       * asked: any other confirmable merge commit.
//     Only a merge commit not asked is left out of the commits judged; an
//     asked or unconfirmable one is judged as any other commit.
//   - The merge computation of a merge commit M: git merge-tree --write-tree
//     -z of M's two parents under internal/gitmerge's merge configuration,
//     with M's first parent as the tree whose attributes apply (attr.tree),
//     run only when the parents have exactly one merge-base and
//     internal/gitmerge's merge driver refusal rules pass for it, so no
//     merge driver or filter command runs; a conflicted result is not M's
//     tree. git writes its objects to a temporary object directory made
//     under TMPDIR, with the repository's common object directory as an
//     alternate, and the directory is removed before the mode ends; the
//     repository's object directory gains no object and no object's content
//     changes, though git may refresh the modification time of an object or
//     pack the repository already holds (freshening). When a merge
//     computation runs, an empty or relative TMPDIR, a directory that
//     cannot be made or removed, or a common git directory that git cannot
//     name as one absolute path or whose object directory holds ':', fails
//     the mode.
//   - A commit judged is known to be seen when it is any of:
//       * empty: one parent, and no difference from it;
//       * a plan checkbox commit: one parent, changing only PLAN, a regular
//         file before and after, by marking the PR progress checkboxes (the
//         "green gate confirmed", "PR created", "PR merged", and "switched to
//         the next branch" lines) of a PR marker's section, or of the
//         single-PR record of a plan without markers, or the "PR-<N>"
//         merged line of the plan's PR checklist chapter, the way /runplan
//         and /runpr mark them (see planMarked below), with the line end (LF or
//         CRLF) of every kept line unchanged; never with PLAN absent;
//       * inside the range of a seen-range line ("Local CLI reviewed:") that
//         passes every check below, under the widened START check (the
//         cross-check mode's contract below), so a line read before a merge
//         of origin/main moved the merge-base still counts;
//       * inside the range of a cross-check record coverage counts (below);
//       * a bookkeeping commit (below).
//     A commit inside a counted range is seen whatever its parents, a merge
//     commit included: a record written after a merge can hold it. Any other
//     commit, a merge commit included, is not known to be seen. The local
//     "not run" lines, the fix-range lines ("Cross-check fixes:" and "Merge
//     gate fixes:"), and the cross-check not-run records of a reason other
//     than "no-target" neither cancel a counted range nor add to one.
//   - A cross-check record counts when it has the form the cross-check mode
//     reads (below: the new or legacy prefix, run or not-run, and on
//     "no-target" lines the form with or without "; model <model-id>"), its
//     range passes the checks of a seen-range line under the widened START
//     check, and it is accepted at SIDE by origin/main's _context.md
//     patterns:
//       * at heavy: a run record whose model ID matches a Role ==
//         cross-check pattern, or a "no-target" not-run record whose model
//         ID matches one (a "no-target" line without a model does not
//         count);
//       * at light: a run record whose model ID matches a Role ==
//         cross-check or Role == cross-check-light pattern, or a "no-target"
//         not-run record with or without a model.
//     A record written before or after the PR opened counts alike.
//   - A bookkeeping commit is a commit of /runpr's PRE_MERGE that records a
//     review in the task documents and changes nothing else. A commit is of
//     a bookkeeping shape when it has one parent and changes only
//     docs/tasks/<task-dir>/01_requirements.md, 02_architecture.md, or
//     03_implementation_plan.md, each a regular file modified in place, each
//     only in its bookkeeping lines as planmarker.ReadTaskDoc classifies
//     them (a document it cannot read is not), every line end unchanged:
//       * the Status row from `draft` to `approved`;
//       * the Review date row to a YYYY-MM-DD date, the Reviewer row to the
//         form of a GitHub login, and the Comments row to "-", each only
//         when the same document's Status row changes so;
//       * nothing appended after the last line unless the Status row
//         changes so; when it changes so, exactly one of these appended: one
//         approval line with a PR number, when the document has a change
//         history; blank lines, the change history heading, blank lines,
//         and one approval line, when it has none and its Comments was "-"
//         (anything else, such as a moved Comments, a copied approval line,
//         or no appended approval line, is not of the shape); the line
//         before what is appended must end with a newline;
//       * a change history line whose one not-yet-filled PR number marker
//         becomes "#" and ASCII digits;
//       * in PLAN only, a line planMarked's rule marks in place.
//     The Process and Created rows and every other line stay byte for byte.
//     A commit of the shape is a bookkeeping commit when every document it
//     changes is changed by another single-parent branch commit that is
//     neither of the shape nor empty nor a plan checkbox commit (a review is
//     recorded only for a document the PR touched), and every commit after
//     it up to HEAD, walking the first parents, is a single-parent commit
//     that is empty, a plan checkbox commit, or of the shape: the bookkeeping
//     is the last thing /runpr writes. A later commit of the shape that does
//     not count stays unseen itself, so it needs no stricter walk. In PLAN,
//     only in-place markings count: a marking that inserts lines is not of
//     the shape. The PR number and the login are checked by form only.
//   - A seen-range line counts only when it is a whole line, from the first
//     column, of the message of a commit in origin/main..HEAD, matching the
//     form exactly, and when: START and END each resolve to exactly one
//     commit by its ID prefix and name no ref (refs/heads, refs/tags,
//     refs/remotes); START is an ancestor of END; END is a proper ancestor
//     of the commit holding the line; START is the merge-base of origin/main
//     and HEAD or a commit of origin/main..HEAD; and END is a commit of
//     origin/main..HEAD. A line that fails a check is ignored; a git step
//     that fails while checking it is a failure of the mode, never a failed
//     check.
//   - Inputs: git's object database and the arguments, and, for the merge
//     computation, the repository's info/attributes and git configuration:
//     internal/gitmerge's refusal rules read info/attributes and the merge
//     settings, and git merge-tree reads the repository's configuration as
//     any git merge does, except what gitmerge.MergeConfig sets (so a local
//     setting such as merge.renames can change git's merge); no work tree file and
//     nothing on standard input. Of the caller's environment only
//     Invocation's PATH, HOME, and TMPDIR reach git; the caller's GIT_
//     variables and the global and system git configuration and attributes
//     change nothing. Commits and blobs are read with plumbing commands
//     (cat-file, diff-tree --raw, rev-list), so no diff driver or text
//     conversion applies, and no attribute applies but in the merge
//     computation, which merges under the first parent's attributes
//     (attr.tree) only after the refusal rules pass. A submodule's change
//     always counts (--ignore-submodules=none, so neither .gitmodules nor
//     the configuration hides one), neither replace refs nor a grafts file are
//     followed (GIT_NO_REPLACE_OBJECTS, and GIT_GRAFT_FILE set to /dev/null),
//     and a partial clone's missing object fails instead of being fetched
//     (GIT_NO_LAZY_FETCH).
//   - Failure: any failed git step, an argument of another form, an
//     origin/main that names no commit, or a missing or malformed
//     origin/main:.claude/commands/_context.md prints "PARTIAL" alone (no
//     count), a diagnostic on standard error, and exits 1. A caller reads a
//     status other than 0, or a first line of another form, as PARTIAL.
//   - It uses no network and writes nothing in the repository but the
//     modification times git's freshening may refresh: the only file it
//     writes is the temporary object directory of the merge computation
//     under TMPDIR, which it removes.
//
// Mode unreviewed: the commits of a PR the local CLI review did not review,
// for the PR description (.claude/commands/_lib/task-pr-handoff.md, Part B
// step 3).
//
//   HEAD   the commit to be pushed, 40 hexadecimal characters
//   PLAN   optional, as for coverage
//
// unreviewed <HEAD> [<PLAN>] is coverage none <HEAD> [<PLAN>] without the
// cross-check records and the bookkeeping commits: only the local CLI
// review's seen-range lines count, with the empty and plan checkbox commits,
// and it does not read _context.md. Every other rule, output, and failure is as for coverage.
//
// Mode cross-check (alias: fable): whether the branch's last cross-check
// partial review record still covers the branch
// (.claude/commands/_lib/cross-check-review.md, "The validity decision").
//
//   ENTRY  launch (the launch entry) or checkpoint (the checkpoint and the
//          pre-push entries); it chooses only whether the rule of the
//          commits after the checkpoint mark applies
//   HEAD   the branch's head, 40 hexadecimal characters
//   PLAN   the task's docs/tasks/<task-dir>/03_implementation_plan.md, which
//          need not exist
//   SIDE   optional: heavy or light, byte for byte, the side of the PR (the
//          PR kind of cross-check-review.md); it chooses only which run
//          records count (below). Leaving it out reads as light, the way the
//          callers before the side existed are judged; an empty value, any
//          other value, or a fifth argument is a failure
//
// Output, on standard output, the same at either ENTRY:
//   VALID            the last cross-check record is valid and no merge commit
//                    after it waits for the merge check
//   MISSING <START>  it is not, or there is none; the cross-check partial
//                    review is to see <START>..HEAD (<START> is 40
//                    hexadecimal characters)
//   MERGE <n>        the record is valid but for <n> confirmable merge
//                    commits no merge check record names; one line of the
//                    merge commit's 40 hexadecimal characters follows for
//                    each, in the order of git rev-list --reverse
//                    --topo-order
//
// Contract:
//   - Model pattern validation: in cross-check (and alias fable),
//     review-range, coverage, merge-gate, and request-decision modes only,
//     read origin/main:.claude/commands/_context.md
//     and validate its entire "### Harness model mapping" table fail-closed
//     before judging records. Collect all non-"-" Verification patterns for
//     Role == cross-check (the heavy role) and Role == cross-check-light (the
//     light role), both for cross-check run records, and for Role == high
//     (for merge check run records, and for request-decision's MODEL); an
//     empty set of any of the three is a failure, and so is a heavy pattern
//     and a light pattern that some model ID matches both, so a run record's
//     model always names one role (this check runs whatever the SIDE, in each
//     of these modes). Match model IDs without
//     regex or glob evaluation ("." matches only a literal "."; a trailing-*
//     pattern matches its literal prefix plus a 1..48-char suffix in
//     [a-z0-9.-]). unreviewed, cli-attempts, and cross-check-fixes modes do
//     not read _context.md.
//   - The widened START check: a range line's START passes it when START is
//     the merge-base of origin/main and HEAD, a commit of origin/main..HEAD,
//     or a commit origin/main reaches such that origin/main reaches no
//     commit of END ^START. Every other check of a seen-range line above
//     stays. A line read before a merge of origin/main thus keeps counting,
//     while a range that holds a commit of origin/main is still ignored.
//   - A cross-check record is a whole line, from the first column, of the
//     message of a commit in origin/main..HEAD, matching the new
//     ("Cross-check review:") or legacy ("Fable review:") run or not-run form
//     exactly (accepting both "wrong-model" and legacy "not-fable", and on
//     "no-target" lines both the form with "; model <model-id>" before the
//     cost and the older form without it), whose START and END pass the
//     checks of a seen-range line above under the widened START check; a
//     record that fails them is ignored. A run record counts only when its
//     model ID matches a pattern the SIDE accepts from origin/main's
//     _context.md: at heavy, a Role == cross-check pattern; at light, or with
//     SIDE left out, a Role == cross-check or Role == cross-check-light
//     pattern. A run record of another model is ignored, and a not-run record
//     counts at every SIDE. The last record is the last such line of the last
//     commit holding one, in the order of git rev-list --reverse
//     --topo-order.
//   - A confirmable merge commit has exactly two parents, the first the
//     merge-base or a commit of origin/main..HEAD, the second a commit
//     origin/main reaches. Any other commit with other than one parent is an
//     unconfirmable merge commit.
//   - A merge check record is a whole line, from the first column, of the
//     message of a commit Q in origin/main..HEAD, matching the run (any model
//     ID matching a Role == high pattern from origin/main's _context.md) or
//     the not-run form (accepting both "wrong-model" and legacy "not-opus")
//     exactly. It names the merge commit M of its 40 hexadecimal characters
//     only when M is a commit of origin/main..HEAD, a confirmable merge
//     commit, and a proper ancestor of Q; a line naming anything else (no
//     object, an object that is not a commit, another commit) names nothing
//     and is not a failure. Every such line of the branch is read, not only
//     the last.
//   - The last record, with END and the commit H holding it, is judged on
//     every commit of HEAD ^END that origin/main does not reach. A commit
//     with one parent is covered when it is any of:
//       1. without content: it changes nothing, or only README.en.md (a
//          regular file before and after), or only PLAN by marking its
//          checkboxes as a plan checkbox commit does above, or those two
//          together;
//       2. a fix of the same run: an ancestor of H (H included) inside the
//          range of a seen-range line, a not-run line ("Local CLI review: not
//          run <START12>..<END12> (...)"), or a "Cross-check fixes:
//          <START12>..<END12>" line of H's message, the line passing the
//          checks of a seen-range line above, under the widened START check,
//          with H as the commit holding it; a "Merge gate fixes:" line does
//          not count;
//       3. at ENTRY checkpoint only: a commit after the last commit K of
//          origin/main..HEAD whose message holds the line "Cross-check
//          review: checkpoint" or legacy "Fable review: checkpoint", unless
//          a commit of HEAD ^K ^origin/main holds a line starting
//          "Implementation model: " (any such line counts, so reading more
//          lines only turns the rule off);
//       4. a fix of a merge check: for a commit Q whose merge check record
//          names M, a descendant of M (M excluded) and an ancestor of Q (Q
//          included) inside the range of a seen-range line or a "Cross-check
//          fixes: <START12>..<END12>" line of Q's message that passes the
//          checks under the widened START check; neither a not-run line's
//          range nor a "Merge gate fixes:" line's range counts.
//     A confirmable merge commit is confirmed when a merge check record
//     names it, and otherwise waits for the merge check. Every other commit,
//     a commit with one parent no rule covers or an unconfirmable merge
//     commit, invalidates the record.
//   - The result: MISSING <START> when a commit invalidates the record; else
//     MERGE <n> when a confirmable merge commit waits for the merge check;
//     else VALID.
//   - START of MISSING is the merge-base of origin/main and HEAD when there
//     is no record, or when HEAD ^END ^origin/main holds a commit with other
//     than one parent (a confirmed one included). Otherwise it is the first
//     parent of the first commit, in git rev-list --reverse --topo-order,
//     that invalidates the record; when that parent is neither the
//     merge-base nor a commit of origin/main..HEAD, START is the merge-base.
//   - Inputs, environment, and plumbing are as for coverage.
//   - Failure: any failed git step, an argument of another form, an
//     origin/main that names no commit, or a missing or malformed
//     origin/main:.claude/commands/_context.md prints "MISSING" alone, a
//     diagnostic on standard error, and exits 1. A caller reads a status
//     other than 0, or a first line of another form, as MISSING from the
//     merge-base.
//
// Mode review-range: whether the standalone cross-check command
// (.claude/commands/crosscheck.md) is to review the branch, and from where.
//
//   HEAD   as for cross-check
//   PLAN   as for cross-check
//   SIDE   heavy or light, byte for byte, as for cross-check, but required
//
// Output, on standard output:
//   SKIP             the last record counted is a run record, and the
//                    cross-check mode at ENTRY launch with the same HEAD,
//                    PLAN, and SIDE prints VALID or MERGE: no review is
//                    needed
//   REVIEW <START>   any other case; the review is to see <START>..HEAD
//                    (<START> is 40 hexadecimal characters)
//
// Contract:
//   - The records counted, the last record, and the judgment are those of
//     the cross-check mode at ENTRY launch with SIDE (one function judges
//     for both modes, so SKIP agrees with that judgment): a commit after a
//     checkpoint mark invalidates the record as any other commit does.
//   - START is the END of the last run record counted, except that it is
//     the merge-base of origin/main and HEAD when there is no run record
//     counted, when HEAD ^END ^origin/main holds a commit with other than
//     one parent, or when a not-run record counted after that run record has
//     a START that is neither END nor a descendant of END. So the range holds
//     every branch commit after the last run record, and every branch commit
//     of the range of each not-run record after it; after a merge of
//     origin/main the range starts at the merge-base, as the cross-check
//     mode's MISSING does, so the whole PR is seen without the changes main
//     brought in. The START of the cross-check mode's MISSING is not used
//     otherwise, because a range from it can leave out a not-run record's
//     range.
//   - Inputs, environment, and plumbing are as for cross-check.
//   - Failure: any failure of the cross-check mode, or an argument of
//     another form (other than three arguments, SIDE missing or of another
//     value), prints "FAIL" alone, a diagnostic on standard error, and exits
//     1. A caller reads a status other than 0, or a first line of another
//     form, as a failure of the judgment.
//
// Mode cli-attempts: whether the branch already carries a local CLI review
// attempt record (.claude/commands/runplan.md, step 7.7 and "Before the PR",
// B1).
//
//   HEAD   the branch's head, 40 hexadecimal characters
//
// Output, on standard output:
//   SOME   at least one commit of origin/main..HEAD holds an attempt record:
//          a "Local CLI reviewed: <START12>..<END12> (coderabbit)" line, a
//          "Local CLI review: not run <START12>..<END12> (coderabbit: ...)"
//          line (whose parenthesized reason starts with "coderabbit: "), or a
//          "Local CLI review: attempt started" line, each matched as a whole
//          line from the first column without checking the range
//   NONE   no commit of origin/main..HEAD holds one (fix-range lines such as
//          "(fixes after the attempt)", "Cross-check fixes:", and "Merge gate
//          fixes:" do not count)
//
// Contract:
//   - Inputs, environment, and plumbing are as for coverage; _context.md is
//     not read.
//   - Failure: any failed git step, an argument of another form, or an
//     origin/main that names no commit prints "FAIL" alone, a diagnostic on
//     standard error, and exits 1.
//
// Mode cross-check-fixes: the single-parent commits of the branch inside the
// range of any "Cross-check fixes: <START12>..<END12>" line, for a
// task-document PR's description (.claude/commands/_lib/task-pr-handoff.md,
// Part B step 3).
//
//   HEAD   the commit to be pushed, 40 hexadecimal characters
//
// Output, on standard output:
//   NONE      no single-parent commit of origin/main..HEAD lies inside a
//             "Cross-check fixes:" range
//   LIST <n>  <n> single-parent commits of origin/main..HEAD lie inside a
//             "Cross-check fixes:" range; one line "<12-hex-id> <subject>"
//             follows for each, in git rev-list --reverse --topo-order order
//
// Contract:
//   - Every "Cross-check fixes: <START12>..<END12>" line of a commit in
//     origin/main..HEAD is checked by the seen-range checks under the widened
//     START check; if any such line fails them, the mode fails so no fix
//     commit is silently omitted. "Merge gate fixes:" and "Local CLI review:
//     not run" lines are not read, and lines that do not match the exact form
//     are ignored.
//   - Inputs, environment, and plumbing are as for coverage; _context.md is
//     not read.
//   - Failure: any failed git step, a "Cross-check fixes:" line whose range
//     fails the widened range checks, an argument of another form, or an
//     origin/main that names no commit prints "FAIL" alone, a diagnostic on
//     standard error, and exits 1.
//
// Mode merge-reference: the places of a PR that name a document main's side
// of a merge commit changed, for the merge check
// (.claude/commands/_lib/cross-check-review.md, "The merge check").
//
//   MERGE  a confirmable merge commit of origin/main..HEAD (the cross-check
//          mode's contract), 40 hexadecimal characters
//   HEAD   the PR's head, 40 hexadecimal characters
//
// Output, on standard output:
//   CHANGED <n>  <n> lines follow, each a path main's side changed: a path
//                of the diff from the sole merge-base of MERGE's parents to
//                its second parent under docs/dev/adr/, docs/tasks/, or
//                .claude/commands/, in git's path order
//   PLACES <m>   <m> lines follow, each "<path>:<line>" (the line counted
//                from 1): a line of a PR-changed file, as HEAD holds it,
//                that holds a reference word of a changed path, in git's
//                path order and then line order; the line's text is never
//                printed
//
// Contract:
//   - The PR-changed files are the paths of the diff from the merge-base of
//     origin/main and HEAD to HEAD that HEAD holds as a regular file, an
//     executable, or a symbolic link. One whose first 8000 bytes hold a NUL
//     (git's test for a binary file) is not read, whatever its size; any
//     other one larger than 4 MiB fails the mode.
//   - The reference words of a changed path are: the path; for a task
//     document docs/tasks/<dir>/..., <dir> when it is four digits, "_", and
//     more, and the bare file name, which counts only in a PR-changed file
//     of the same <dir>; for an ADR docs/dev/adr/<file> whose name is four
//     digits, "-", and more, "ADR-<digits>" and <file>; for a command
//     definition, the path below .claude/commands/. A bare four-digit number
//     and any other bare file name are never words.
//   - A line holds a word when the word occurs in it with, on each side, the
//     edge of the line or a byte that is not an ASCII letter or digit, "_",
//     "-", or ".". Lines are split at LF; a CR before it is a delimiter.
//   - MERGE's parents must have exactly one merge-base, and the merge driver
//     refusal rules of internal/gitmerge (a merge attribute other than text
//     on a path both sides changed, info/attributes, merge.default) must
//     pass; no merge driver runs, and the mode writes nothing.
//   - Inputs, environment, and plumbing are as for coverage, but the content
//     of the PR-changed files is read and compared (CLAUDE.md, the decision
//     tool's exception); _context.md is not read.
//   - Failure: any failed git step, an argument of another form, a MERGE
//     that is not a confirmable merge commit of the branch, a refusal, a
//     file over the limit, a path with an ASCII control character, or an
//     origin/main that names no commit prints "FAIL" alone, a diagnostic on
//     standard error, and exits 1. The coverage and merge-gate modes read
//     the same failure as an unconfirmable merge commit.
//
// Mode merge-gate: what the cross-check before the merge
// (.claude/commands/_lib/cross-check-review.md, "Entry 5: merge gate") is
// to see.
//
//   LAST_REVIEWED  as for coverage
//   HEAD           as for coverage
//   PLAN           as for coverage, but always given; an empty value reads
//                  as no PLAN
//   SIDE           heavy or light, byte for byte, as for coverage, but
//                  always given
//
// Output, on standard output:
//   SKIP none                   every commit coverage would judge is known
//                               to be seen (coverage would print ALL)
//   SKIP own-fixes              every one that is not is a fix of an earlier
//                               merge gate (below)
//   REVIEW <START> <n> <form>   <n> lines follow, "commit <id>",
//                               "resolution <id>", or "reference <id>" (40
//                               hexadecimal characters each); START is the
//                               START of the record to write; form is range
//                               or commits
//   WHOLE <merge-base> <n>      the whole PR is to be seen; <n> lines
//                               follow, only resolution and reference ones
//
// Contract:
//   - The commits not known to be seen are those coverage, with the same
//     LAST_REVIEWED, HEAD, PLAN, and SIDE, would list after PARTIAL; one
//     function judges for both modes.
//   - A fix of an earlier merge gate is a commit inside the range of a
//     "Merge gate fixes: <START12>..<END12>" line of a branch commit H whose
//     message holds the whole line "Cross-check review: merge-gate" (the
//     merge-gate mark) and a cross-check run record coverage counts at SIDE
//     (its model accepted, its range passing the checks) whose END is that
//     <START12>, the range passing the checks of a seen-range line under the
//     widened START check. coverage never counts these ranges.
//   - START is the first parent of the oldest commit not known to be seen,
//     in git rev-list --reverse --topo-order, and form is range, when that
//     parent is the merge-base of origin/main and HEAD or a branch commit
//     and no commit after it holds other than one parent header (the tool's
//     reading of a commit, not git rev-list --merges). Otherwise START is
//     the merge-base and form is commits (a merge commit not asked about
//     counts too).
//   - The commit lines are the single-parent branch commits, in that order,
//     from the oldest commit not known to be seen (range) or from the oldest
//     branch commit outside the range of every seen-range line and counted
//     cross-check record, whatever LAST_REVIEWED is (commits), to HEAD,
//     seen ones included. In the commits form, each asked merge commit of
//     the branch (coverage's three kinds) adds "resolution <id>" when its
//     merge computation differs from its tree, then "reference <id>" when
//     merge-reference finds a place. A merge commit not asked about adds
//     nothing. No line names a commit origin/main reaches.
//   - WHOLE, with the resolution and reference lines of every asked merge
//     commit of the branch, and the resolution line of an unconfirmable one
//     whose merge computation differed before its merge-reference failed,
//     replaces REVIEW when the commits form meets an
//     unconfirmable merge commit (an unseen one always lies after START),
//     when the commit lines are more than 50, or when the places of the
//     reference lines are more than 200.
//   - Inputs, environment, plumbing, and the merge computation are as for
//     coverage; merge-reference's reading of the PR-changed files applies.
//   - Failure: any failure coverage has, or an argument of another form
//     (other than four arguments, SIDE of another value), prints "FAIL"
//     alone, a diagnostic on standard error, and exits 1.
//
// Mode request-decision: whether a command that opens a PR requests a manual
// PR review before the human review, from the reply of the escalation worker
// (.claude/commands/_lib/pr-review-escalation.md) and from the commits the
// reviews saw. No command document restates the table below.
//
//   WORKER  ran when the worker ran and replied, not-run otherwise; the
//           caller declares it from its launch result
//   REPLY   with ran, the path of the file holding the worker's reply as it
//           came, without the worker's model line; relative to the caller's
//           working directory when not absolute. With not-run, empty
//   MODEL   with ran, the model ID the caller verified: printable ASCII
//           (0x21 to 0x7e) without "(", ")", ",", or ";", and not "none".
//           With not-run, "none"
//   HEAD    the commit to be pushed, 40 hexadecimal characters
//   PLAN    as for coverage, but always given; an empty value reads as no
//           PLAN
//   SIDE    heavy or light, byte for byte, as for coverage, but always given
//
// Output, on standard output, two lines:
//   <result> <cause>
//   Manual PR review decision: <result> <START12>..<END12> (criteria: <list>; cause: <cause>; model: <model>)
//
//   The second line is the record line the caller writes into a commit
//   message as it is. result is A (request the review before the human
//   review), B (ask the human), or C (do not request it). START is the
//   merge-base of origin/main and HEAD, END is HEAD, each by its first 12
//   hexadecimal characters. list is the reply's criteria in ascending order
//   joined by ",", repeats kept, or "none" when there are none, the reply is
//   malformed, or the cause is not-run. model is MODEL, or "none" when the
//   cause is not-run. Nothing of the reply's reason is printed.
//
// Contract:
//   - The first row that holds decides:
//       B not-run       WORKER is not-run, or MODEL matches no Role == high
//                       pattern of origin/main's _context.md (then with a
//                       diagnostic on standard error)
//       B malformed     the reply is not of the accepted form
//       B inconsistent  request with no criteria, or skip with one
//       B ask           ask
//       A criterion-4   request with criterion 4
//       C seen          request, and coverage with LAST_REVIEWED none and
//                       the same HEAD, PLAN, and SIDE would print ALL
//       A unseen        request, and it would not, or the count failed
//       C skip          skip with no criteria
//     The commits are counted only for a request without criterion 4.
//   - The accepted form of a reply is one JSON object, as
//     internal/strictjson reads it, with exactly the members decision
//     (request, skip, or ask), criteria (an array of integers from 1 to 5,
//     written without a sign, a fraction, or an exponent; in any order,
//     repeats allowed), and reason (a string, which may be empty). A reply of
//     any other form, one larger than 64 KiB included, is malformed and is
//     never repaired.
//   - A failure of the count is a failure while the commits to judge are
//     listed (judgedSince) or judged (judgeSeen): it gives A unseen with exit
//     status 0 and a diagnostic on standard error. Everything before it runs
//     whatever the reply is and is a failure of the mode: reading the
//     branch, the merge-base, and _context.md's table.
//   - Inputs, environment, plumbing, and the merge computation are as for
//     coverage, but REPLY's file is read too.
//   - Failure: an argument or a combination of WORKER, REPLY, and MODEL of
//     another form, a REPLY that cannot be read or is not a regular file, any
//     failed step before the count, or, whichever row decided, a failure to
//     remove the temporary object directory or to close git cat-file --batch
//     prints nothing on standard output and a diagnostic on standard error,
//     and exits 1. After a failed count, a failure to remove or close adds
//     only a diagnostic: the result stays A unseen.
//
// Where the rules are defined. The command documents define the other record
// lines and what is done with the result, and those definitions win over
// this file: the seen-range, not-run, and attempt-started lines' forms in
// .claude/commands/_lib/local-cli-review.md, step 7, the cross-check
// records', fix-range lines', checkpoint mark's, and merge check records'
// forms and the validity rules in .claude/commands/_lib/cross-check-review.md
// ("Record lines" and "The validity decision"), the form of the "PR created"
// line in .claude/commands/runplan.md, step 5a (AFTER_CREATE), and the rules
// that turn the coverage result into a decision in .claude/commands/runpr.md,
// step 3. When they disagree, this subcommand is fixed. The coverage judging
// rules themselves (which commits are judged, which count as seen, and the
// checks on a seen-range line's START and END) are defined by this header,
// on the basis of the design of task 0098
// (docs/tasks/0098_fable_partial_review/02_architecture.md, 3.6.1), the two
// differences of unreviewed on the basis of the design of task 0114
// (docs/tasks/0114_fable_record_after_merge/02_architecture.md, 3.2), the
// review-range mode's SKIP and START on the basis of the design of task 0131
// (docs/tasks/0131_cross_check_light_role/02_architecture.md, 3.4), and the
// cli-attempts and cross-check-fixes modes and the cross-check records and
// SIDE and the bookkeeping commits of coverage on the basis of the design of
// task 0151 (docs/tasks/0151_local_cli_review_per_pr/02_architecture.md,
// 3.7.1, 3.7.2, 3.7.4, 3.7.5, and 3.7.8); no command document restates them.
// Nor does one restate request-decision's table, its reply form, or the form
// of its record line, which this header defines on the basis of the design of
// task 0168 (docs/tasks/0168_pre_human_web_review/02_architecture.md, 3.2 and
// 3.4). A change to them
// changes this header and the tests in internal/decide and
// internal/devscripts/review_records_test.go together.
//
// Plan text: the heading and checkbox texts the plan checkbox rule compares
// with come from internal/planmarker, which holds the plan's Japanese
// literals (CLAUDE.md, "Go Idioms").

package decide

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/harnessmapping"
	"github.com/isseis/yt2column/internal/modelpattern"
	"github.com/isseis/yt2column/internal/planmarker"
)

const (
	reviewRecordsStderrPrefix = "review-records: "
	modeCrossCheck            = "cross-check"
	modeCliAttempts           = "cli-attempts"
	modeCrossCheckFixes       = "cross-check-fixes"
	modeMergeReference        = "merge-reference"
	lastReviewedNone          = "none"
	// coverageAll is judgeSeen's output when every commit judged is seen.
	coverageAll              = "ALL\n"
	coverageMinArgs          = 2
	coverageMaxArgs          = 4
	coveragePlanArg          = 2
	coverageSideArg          = 3
	unreviewedMinArgs        = 1
	unreviewedMaxArgs        = 2
	crossCheckMinArgs        = 3
	crossCheckMaxArgs        = 4
	reviewRangeArgs          = 3
	headOnlyArgs             = 1
	crossCheckNotRunNoTarget = "no-target"
	// maxOverlapLenDiff is the largest difference between the lengths of two
	// trailing-* prefixes for which a suffix of 1 to 48 characters after the
	// shorter one can still reach past the longer one.
	maxOverlapLenDiff = modelpattern.MaxSuffixLen - 1
	mergeParentCount  = 2
)

var reviewRecordsGitOverrides = []string{
	"-c", cfgNoAttributesFile,
	"-c", "core.quotePath=true",
	"-c", cfgNoRelativeDiff,
	"-c", "diff.noprefix=false",
	"-c", "color.ui=false",
	"-c", "log.showSignature=false",
	"-c", cfgNoGraftAdvice,
	"-c", "i18n.logOutputEncoding=UTF-8",
}

// The record-line forms the subcommand reads (the command documents named in
// the header define them).
var (
	seenPrefix               = []byte("Local CLI reviewed: ")
	seenSuffix               = []byte(" (coderabbit)")
	localNotRunPrefix        = []byte("Local CLI review: not run ")
	localNotRunAttemptPrefix = []byte("coderabbit: ")
	localAttemptStartedLine  = []byte("Local CLI review: attempt started")
	crossCheckRunPrefixes    = [][]byte{[]byte("Cross-check review: run "), []byte("Fable review: run ")}
	crossCheckNotRunPrefix   = [][]byte{[]byte("Cross-check review: not run "), []byte("Fable review: not run ")}
	crossCheckNotRunReasons  = []string{crossCheckNotRunNoTarget, "unavailable", "timeout", "wrong-model", "not-fable", "unreadable", "agent-cannot-call"}
	crossCheckFixesPrefix    = []byte("Cross-check fixes: ")
	mergeGateFixesPrefix     = []byte("Merge gate fixes: ")
	mergeRunPrefix           = []byte("Merge check: run ")
	mergeNotRunPrefix        = []byte("Merge check: not run ")
	mergeNotRunReasons       = []string{"unavailable", "timeout", "wrong-model", "not-opus", "unreadable", "agent-cannot-call"}
	checkpointLine           = []byte("Cross-check review: checkpoint")
	legacyCheckpointLine     = []byte("Fable review: checkpoint")
	implementationPrefix     = []byte("Implementation model: ")
	modifiedRegularMeta      = []byte(":100644 100644 ")
	readmeEnPathBytes        = []byte(readmeEnPath)
	chapterSixPrefix         = []byte("## 6")
	prURLPrefix              = []byte("https://github.com/")
	prURLPull                = []byte("/pull/")
)

// rrFailOut is the fail-closed output of each mode; request-decision, which
// has no safe-side result, and a mode of another form print nothing.
func rrFailOut(mode string) string {
	switch mode {
	case "coverage", "unreviewed":
		return "PARTIAL\n"
	case modeCrossCheck, "fable":
		return "MISSING\n"
	case "review-range", modeCliAttempts, modeCrossCheckFixes, modeMergeReference, modeMergeGate:
		return "FAIL\n"
	default:
		return ""
	}
}

func runReviewRecords(ctx context.Context, inv Invocation, args []string) (int, error) {
	mode := ""
	if len(args) > 0 {
		mode = args[0]
	}
	out, err := evalReviewRecords(ctx, inv, mode, args)
	if err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%s\n", reviewRecordsStderrPrefix, errMsg(err))
		_, _ = fmt.Fprint(inv.Stdout, rrFailOut(mode))
		return exitFail, err
	}
	_, _ = fmt.Fprint(inv.Stdout, out)
	return exitOK, nil
}

func evalReviewRecords(ctx context.Context, inv Invocation, mode string, args []string) (string, error) {
	switch mode {
	case "coverage":
		return rrCoverage(ctx, inv, args[1:])
	case "unreviewed":
		return rrUnreviewed(ctx, inv, args[1:])
	case modeCrossCheck, "fable":
		return rrCrossCheck(ctx, inv, mode, args[1:])
	case "review-range":
		return rrReviewRange(ctx, inv, args[1:])
	case modeCliAttempts:
		return rrCliAttempts(ctx, inv, args[1:])
	case modeCrossCheckFixes:
		return rrCrossCheckFixes(ctx, inv, args[1:])
	case modeMergeReference:
		return rrMergeReference(ctx, inv, args[1:])
	case modeMergeGate:
		return rrMergeGate(ctx, inv, args[1:])
	case modeRequestDecision:
		return rrRequestDecision(ctx, inv, args[1:])
	default:
		name := mode
		if name == "" {
			name = "(none)"
		}
		return "", fmt.Errorf("%w: unknown mode: %s", errUsage, name)
	}
}

// validateOptionalPlan checks PLAN when it is not empty.
func validateOptionalPlan(plan string) error {
	if plan != "" && !isPlanPath(plan) {
		return fmt.Errorf("%w: PLAN is not docs/tasks/<task-dir>/03_implementation_plan.md", errUsage)
	}
	return nil
}

func rrCoverage(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) < coverageMinArgs || len(args) > coverageMaxArgs {
		return "", fmt.Errorf("%w: coverage expects 2 to 4 arguments, got %d", errUsage, len(args))
	}
	last, head := args[0], args[1]
	plan := ""
	if len(args) > coveragePlanArg {
		plan = args[coveragePlanArg]
	}
	// Leaving SIDE out reads as heavy, the side that counts fewer records, so
	// a caller written before the side existed is not judged more loosely.
	sd := sideHeavy
	if len(args) > coverageSideArg {
		var ok bool
		if sd, ok = parseSide(args[coverageSideArg]); !ok {
			return "", fmt.Errorf("%w: SIDE is neither heavy nor light", errUsage)
		}
	}
	if last != lastReviewedNone && !isHex40(last) {
		return "", fmt.Errorf("%w: LAST_REVIEWED is neither none nor 40 hexadecimal characters", errUsage)
	}
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if err := validateOptionalPlan(plan); err != nil {
		return "", err
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, plan)
	if err != nil {
		return "", err
	}
	defer s.closeInto(&err)
	pats, err := s.loadHarnessPatterns(ctx)
	if err != nil {
		return "", err
	}
	judged, err := s.judgedSince(ctx, last)
	if err != nil {
		return "", err
	}
	return s.judgeSeen(ctx, judged, seenRule{coverage: true, pats: pats, side: sd})
}

// judgedSince returns the commits coverage and merge-gate judge, oldest
// first: those of LAST_REVIEWED..HEAD that origin/main does not reach
// (origin/main..HEAD when last is "none"). A last that names no commit or
// is not an ancestor of HEAD is a failure.
func (s *rrState) judgedSince(ctx context.Context, last string) ([]string, error) {
	excluded := []string{"^" + s.originMain}
	if last != lastReviewedNone {
		t, err := s.objectType(last)
		if err != nil || t != objectCommit {
			return nil, fmt.Errorf("%w: LAST_REVIEWED names no commit", errUsage)
		}
		anc, err := s.isAncestor(ctx, last, s.head)
		if err != nil {
			return nil, err
		}
		if !anc {
			return nil, fmt.Errorf("%w: LAST_REVIEWED is not an ancestor of HEAD", errUsage)
		}
		excluded = append(excluded, "^"+last)
	}
	return s.g.revList(ctx, append([]string{"--reverse", s.head}, excluded...)...)
}

func rrUnreviewed(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) != unreviewedMinArgs && len(args) != unreviewedMaxArgs {
		return "", fmt.Errorf("%w: unreviewed expects 1 or 2 arguments, got %d", errUsage, len(args))
	}
	head := args[0]
	plan := ""
	if len(args) == unreviewedMaxArgs {
		plan = args[1]
	}
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if err := validateOptionalPlan(plan); err != nil {
		return "", err
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, plan)
	if err != nil {
		return "", err
	}
	judged, err := s.g.revList(ctx, "--reverse", head, "^"+s.originMain)
	if err != nil {
		return "", err
	}
	return s.judgeSeen(ctx, judged, seenRule{})
}

// side is the PR's side for the cross-check run records: which roles' model
// IDs a run record may name. sideOmitted reads as sideLight.
type side int

const (
	sideOmitted side = iota
	sideHeavy
	sideLight
)

func parseSide(s string) (side, bool) {
	switch s {
	case "heavy":
		return sideHeavy, true
	case "light":
		return sideLight, true
	default:
		return sideOmitted, false
	}
}

func rrCrossCheck(ctx context.Context, inv Invocation, mode string, args []string) (out string, err error) {
	if len(args) != crossCheckMinArgs && len(args) != crossCheckMaxArgs {
		return "", fmt.Errorf("%w: %s expects 3 or 4 arguments, got %d", errUsage, mode, len(args))
	}
	entry, head, plan := args[0], args[1], args[2]
	if entry != "launch" && entry != "checkpoint" {
		return "", fmt.Errorf("%w: ENTRY is neither launch nor checkpoint", errUsage)
	}
	sd := sideOmitted
	if len(args) == crossCheckMaxArgs {
		var ok bool
		if sd, ok = parseSide(args[3]); !ok {
			return "", fmt.Errorf("%w: SIDE is neither heavy nor light", errUsage)
		}
	}
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if !isPlanPath(plan) {
		return "", fmt.Errorf("%w: PLAN is not docs/tasks/<task-dir>/03_implementation_plan.md", errUsage)
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	j, err := judgeCrossCheck(ctx, inv, slot, entry == "checkpoint", head, plan, sd)
	if err != nil {
		return "", err
	}
	switch j.result {
	case judgedMissing:
		return "MISSING " + j.start + "\n", nil
	case judgedMerge:
		var b strings.Builder
		b.WriteString("MERGE " + strconv.Itoa(len(j.unconfirmed)) + "\n")
		for _, c := range j.unconfirmed {
			b.WriteString(c + "\n")
		}
		return b.String(), nil
	case judgedValid:
		return "VALID\n", nil
	default:
		return "", fmt.Errorf("%w: unexpected judgment", errUsage)
	}
}

func rrReviewRange(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) != reviewRangeArgs {
		return "", fmt.Errorf("%w: review-range expects 3 arguments, got %d", errUsage, len(args))
	}
	head, plan := args[0], args[1]
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if !isPlanPath(plan) {
		return "", fmt.Errorf("%w: PLAN is not docs/tasks/<task-dir>/03_implementation_plan.md", errUsage)
	}
	sd, ok := parseSide(args[2])
	if !ok {
		return "", fmt.Errorf("%w: SIDE is neither heavy nor light", errUsage)
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	j, err := judgeCrossCheck(ctx, inv, slot, false, head, plan, sd)
	if err != nil {
		return "", err
	}
	if j.lastKind == recordRun && (j.result == judgedValid || j.result == judgedMerge) {
		return "SKIP\n", nil
	}
	start, err := j.reviewStart(ctx)
	if err != nil {
		return "", err
	}
	return "REVIEW " + start + "\n", nil
}

// rrCliAttempts reports SOME when any commit of origin/main..HEAD carries a
// local CLI review attempt record (without checking ranges), and NONE
// otherwise.
func rrCliAttempts(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) != headOnlyArgs {
		return "", fmt.Errorf("%w: cli-attempts expects 1 argument, got %d", errUsage, len(args))
	}
	head := args[0]
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, "")
	if err != nil {
		return "", err
	}
	for _, holder := range s.branchList {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return "", err
		}
		if slices.ContainsFunc(c.lines, isAttemptRecord) {
			return "SOME\n", nil
		}
	}
	return "NONE\n", nil
}

// rrCrossCheckFixes lists every single-parent commit of origin/main..HEAD
// inside a Cross-check fixes range in reverse topo-order, failing closed if
// any Cross-check fixes range fails the widened range checks.
func rrCrossCheckFixes(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) != headOnlyArgs {
		return "", fmt.Errorf("%w: cross-check-fixes expects 1 argument, got %d", errUsage, len(args))
	}
	head := args[0]
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, "")
	if err != nil {
		return "", err
	}
	ordered, err := s.g.revList(ctx, "--reverse", "--topo-order", head, "^"+s.originMain)
	if err != nil {
		return "", err
	}
	fixSet, err := s.collectCrossCheckFixes(ctx, ordered)
	if err != nil {
		return "", err
	}
	listed, err := s.filterSingleParent(ctx, ordered, fixSet)
	if err != nil {
		return "", err
	}
	if len(listed) == 0 {
		return "NONE\n", nil
	}
	return s.formatCommitList(ctx, "LIST", listed)
}

func (s *rrState) collectCrossCheckFixes(ctx context.Context, ordered []string) (map[string]struct{}, error) {
	fixSet := map[string]struct{}{}
	for _, holder := range ordered {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return nil, err
		}
		for _, line := range c.lines {
			kind, start12, end12, ok := parseFixRangeLine(line)
			if !ok || kind != fixRangeCrossCheck {
				continue
			}
			start, end, ok, err := s.checkedRange(ctx, holder, start12, end12)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%w: Cross-check fixes range %s..%s in %s fails range checks", errUsage, start12, end12, holder[:shortCommitLen])
			}
			ids, err := s.rangeCommits(ctx, start, end)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				fixSet[id] = struct{}{}
			}
		}
	}
	return fixSet, nil
}

func (s *rrState) filterSingleParent(ctx context.Context, ordered []string, keep map[string]struct{}) ([]string, error) {
	var listed []string
	for _, id := range ordered {
		if _, ok := keep[id]; !ok {
			continue
		}
		c, err := s.commit(ctx, id)
		if err != nil {
			return nil, err
		}
		_, single, err := c.single()
		if err != nil {
			return nil, err
		}
		if single {
			listed = append(listed, id)
		}
	}
	return listed, nil
}

func (s *rrState) formatCommitList(ctx context.Context, header string, ids []string) (string, error) {
	var out strings.Builder
	out.WriteString(header + " " + strconv.Itoa(len(ids)) + "\n")
	for _, id := range ids {
		line, err := s.commitSummaryLine(ctx, id)
		if err != nil {
			return "", err
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// rrCommit is one commit object as the subcommand reads it: parents are the
// parents git reads (<id>^1, <id>^2), and parentLines counts every "parent"
// header line, the count the commit's kind (one parent or a merge) is judged
// by; see readCommitObject.
type rrCommit struct {
	parents     []string
	parentLines int
	lines       [][]byte
}

// single reports whether the commit has one parent, and returns it; a
// commit with one parent line that git reads no parent of fails.
func (c rrCommit) single() (string, bool, error) {
	if c.parentLines != 1 {
		return "", false, nil
	}
	if len(c.parents) != 1 {
		return "", false, fmt.Errorf("%w: cannot read a parent", errGit)
	}
	return c.parents[0], true, nil
}

// rrState is the branch a mode judges: origin/main, HEAD, their merge-base,
// the commits of origin/main..HEAD, and every ref name (so a record line's
// ID prefix that names a ref is rejected).
type rrState struct {
	g          gitClient
	originMain string
	head       string
	mergeBase  string
	plan       string
	refs       map[string]struct{}
	branch     map[string]struct{}
	branchList []string
	commits    map[string]rrCommit

	// What the merge computation (merge_compute.go) needs: the top of the
	// work tree, git's environment, and the caller's TMPDIR; and the
	// temporary object directory once made.
	top     string
	env     []string
	tmpDir  string
	scratch *scratchObjects
	// prFiles are the PR-changed text files merge-reference reads, once.
	prFiles *[]prFile
	// verdicts are the merge commits classifyMerge has judged.
	verdicts map[string]mergeVerdict
	// ancestry and resolved keep the answers of isAncestor and resolve12
	// the run has read, keyed by the whole query; a failure is not kept.
	ancestry map[ancestryQuery]bool
	resolved map[string]resolvedPrefix
}

// ancestryQuery is one isAncestor question.
type ancestryQuery struct{ ancestor, descendant string }

// resolvedPrefix is one answer of resolve12.
type resolvedPrefix struct {
	id string
	ok bool
}

// isAncestor answers git merge-base --is-ancestor ancestor descendant once
// per run. The answer depends on the two commit IDs alone (replace refs and
// grafts are ignored), so a kept answer stays right for the run.
func (s *rrState) isAncestor(ctx context.Context, ancestor, descendant string) (bool, error) {
	q := ancestryQuery{ancestor, descendant}
	if anc, ok := s.ancestry[q]; ok {
		return anc, nil
	}
	anc, err := s.g.isAncestor(ctx, ancestor, descendant)
	if err != nil {
		return false, err
	}
	if s.ancestry == nil {
		s.ancestry = map[ancestryQuery]bool{}
	}
	s.ancestry[q] = anc
	return anc, nil
}

// loadBranch enters the top of the work tree from inv.Dir and reads, for
// head, the branch the modes judge.
func loadBranch(ctx context.Context, inv Invocation, slot *batchSlot, head, plan string) (*rrState, error) {
	env := gitEnv(inv)
	probe := newGitClient(inv.Dir, env, reviewRecordsGitOverrides)
	top, err := probe.topLevel(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: not inside a git work tree", errGit)
	}
	s := &rrState{
		g:       newBatchedGitClient(slot, top, env, reviewRecordsGitOverrides),
		head:    head,
		plan:    plan,
		commits: map[string]rrCommit{},
		top:     top,
		env:     env,
		tmpDir:  inv.TmpDir,
	}
	if !isHex40(inv.OriginMain) {
		return nil, fmt.Errorf("%w: origin/main does not name a commit", errGit)
	}
	if s.originMain, err = s.g.verifyCommit(ctx, inv.OriginMain); err != nil {
		return nil, fmt.Errorf("%w: origin/main does not name a commit", errGit)
	}
	if t, err := s.objectType(head); err != nil || t != objectCommit {
		return nil, fmt.Errorf("%w: HEAD names no commit", errGit)
	}
	refsOut, err := s.g.run(ctx, "for-each-ref", "--format=%(refname)")
	if err != nil {
		return nil, fmt.Errorf("%w: git for-each-ref failed", errGit)
	}
	s.refs = map[string]struct{}{}
	for ref := range bytes.SplitSeq(bytes.TrimSuffix(refsOut, []byte("\n")), []byte("\n")) {
		s.refs[string(ref)] = struct{}{}
	}
	if s.mergeBase, err = s.g.mergeBase(ctx, s.originMain, head); err != nil {
		return nil, fmt.Errorf("%w: origin/main and HEAD have no merge-base", errGit)
	}
	if s.branchList, err = s.g.revList(ctx, head, "^"+s.originMain); err != nil {
		return nil, fmt.Errorf("%w: git rev-list of the branch failed", errGit)
	}
	s.branch = toSet(s.branchList)
	return s, nil
}

func toSet(ids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func (s *rrState) inBranch(id string) bool {
	_, ok := s.branch[id]
	return ok
}

// objectType returns the type of the object name names; a name that names
// no object, or more than one, fails. Every caller passes a 40-hex ID (an
// argument checked as one, or rev-parse's output), a query the batch
// always takes.
func (s *rrState) objectType(name string) (string, error) {
	r, err := s.g.batchRead(name)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errGit, name, err)
	}
	if r.kind != batchFound {
		return "", fmt.Errorf("%w: %s names no object", errGit, name)
	}
	return r.objType, nil
}

// commit reads (once) the commit object id.
func (s *rrState) commit(ctx context.Context, id string) (rrCommit, error) {
	if c, ok := s.commits[id]; ok {
		return c, nil
	}
	parents, parentLines, lines, err := s.g.readCommitObject(ctx, id)
	if err != nil {
		return rrCommit{}, fmt.Errorf("%w: cannot read a commit message", errGit)
	}
	c := rrCommit{parents: parents, parentLines: parentLines, lines: lines}
	s.commits[id] = c
	return c, nil
}

// resolve12 returns the one commit whose ID starts with prefix, which must
// name no ref; ok is false otherwise. The prefix is never resolved as a name,
// so a ref whose name looks like an ID cannot stand in for the commit.
//
// It answers each prefix once per run, so two record lines naming the same
// prefix name the same commit even if objects are added between them.
func (s *rrState) resolve12(ctx context.Context, prefix string) (string, bool, error) {
	if r, ok := s.resolved[prefix]; ok {
		return r.id, r.ok, nil
	}
	id, ok, err := s.resolve12Uncached(ctx, prefix)
	if err != nil {
		return "", false, err
	}
	if s.resolved == nil {
		s.resolved = map[string]resolvedPrefix{}
	}
	s.resolved[prefix] = resolvedPrefix{id, ok}
	return id, ok, nil
}

func (s *rrState) resolve12Uncached(ctx context.Context, prefix string) (string, bool, error) {
	for _, ref := range []string{"refs/heads/" + prefix, "refs/tags/" + prefix, "refs/remotes/" + prefix, "refs/" + prefix} {
		if _, named := s.refs[ref]; named {
			return "", false, nil
		}
	}
	out, err := s.g.run(ctx, "rev-parse", "--disambiguate="+prefix)
	if err != nil {
		return "", false, fmt.Errorf("%w: rev-parse --disambiguate: %w", errGit, err)
	}
	found := ""
	for object := range strings.FieldsSeq(string(out)) {
		t, err := s.objectType(object)
		if err != nil {
			return "", false, err
		}
		if t != objectCommit {
			continue
		}
		if found != "" {
			return "", false, nil
		}
		found = object
	}
	return found, found != "", nil
}

// checkedRange returns the commits the 12-hex prefixes start12 and end12 of a
// line in the message of commit holder name, and whether the line passes the
// checks of a seen-range line, START under the widened START check (the
// cross-check mode's contract).
func (s *rrState) checkedRange(ctx context.Context, holder, start12, end12 string) (start, end string, ok bool, err error) {
	if start, ok, err = s.resolve12(ctx, start12); err != nil || !ok {
		return "", "", false, err
	}
	if end, ok, err = s.resolve12(ctx, end12); err != nil || !ok {
		return "", "", false, err
	}
	if ok, err = s.isAncestor(ctx, start, end); err != nil || !ok {
		return "", "", false, err
	}
	if end == holder {
		return "", "", false, nil
	}
	if ok, err = s.isAncestor(ctx, end, holder); err != nil || !ok {
		return "", "", false, err
	}
	if !s.inBranch(end) {
		return "", "", false, nil
	}
	if start == s.mergeBase || s.inBranch(start) {
		return start, end, true, nil
	}
	// Widened: a START behind a merge of origin/main passes only when the
	// range holds no commit origin/main reaches, so a range made after the
	// merge, which holds main's commits, is still ignored.
	if ok, err = s.isAncestor(ctx, start, s.originMain); err != nil || !ok {
		return "", "", false, err
	}
	all, err := s.revCount(ctx, end, "^"+start)
	if err != nil {
		return "", "", false, err
	}
	inside, err := s.revCount(ctx, end, "^"+start, "^"+s.originMain)
	if err != nil {
		return "", "", false, err
	}
	if all != inside {
		return "", "", false, nil
	}
	return start, end, true, nil
}

func (s *rrState) revCount(ctx context.Context, args ...string) (string, error) {
	out, err := s.g.run(ctx, append([]string{"rev-list", "--count"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("%w: git rev-list --count: %w", errGit, err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// rangeCommits returns the commits of end ^start.
func (s *rrState) rangeCommits(ctx context.Context, start, end string) ([]string, error) {
	ids, err := s.g.revList(ctx, end, "^"+start)
	if err != nil {
		return nil, fmt.Errorf("%w: git rev-list of a range failed", errGit)
	}
	return ids, nil
}

// seenRule is what judgeSeen counts beyond the seen-range lines, the empty
// commits, and the plan checkbox commits, which both modes count: the zero
// value is the unreviewed mode's rule.
type seenRule struct {
	// coverage counts the ranges of the cross-check records pats and side
	// accept, and the bookkeeping commits (bookkeeping.go).
	coverage bool
	pats     rrPatterns
	side     side
}

// judgeSeen prints the result of coverage or unreviewed for the commits
// judged, oldest first. A range line's START passes the widened START check,
// and a commit inside a counted range is seen, a merge commit included.
func (s *rrState) judgeSeen(ctx context.Context, judged []string, rule seenRule) (string, error) {
	unseen, err := s.unseenCommits(ctx, judged, rule)
	if err != nil {
		return "", err
	}
	if len(unseen) == 0 {
		return coverageAll, nil
	}
	return s.formatCommitList(ctx, "PARTIAL", unseen)
}

// unseenCommits returns the commits judged, in their order, that are not
// known to be seen by rule; with rule.coverage, a merge commit not asked
// about is left out (classifyMerge). coverage and merge-gate share it.
func (s *rrState) unseenCommits(ctx context.Context, judged []string, rule seenRule) ([]string, error) {
	seen, err := s.seenCommits(ctx)
	if err != nil {
		return nil, err
	}
	if rule.coverage {
		if err := s.addCountedCrossCheck(ctx, rule.pats, rule.side, seen); err != nil {
			return nil, err
		}
		kept, err := s.bookkeepingCommits(ctx)
		if err != nil {
			return nil, err
		}
		for id := range kept {
			seen[id] = struct{}{}
		}
	}

	var unseen []string
	for _, id := range judged {
		c, err := s.commit(ctx, id)
		if err != nil {
			return nil, err
		}
		parent, single, err := c.single()
		if err != nil {
			return nil, err
		}
		if _, isSeen := seen[id]; isSeen {
			continue
		}
		if single {
			known, err := s.knownSeenSingle(ctx, id, parent)
			if err != nil {
				return nil, err
			}
			if known {
				continue
			}
		} else if rule.coverage {
			// coverage does not judge a merge commit it does not ask about.
			v, err := s.classifyMerge(ctx, id)
			if err != nil {
				return nil, err
			}
			if v.kind == mergeNotAsked {
				continue
			}
		}
		unseen = append(unseen, id)
	}
	return unseen, nil
}

// commitSummaryLine returns "<12-hex-id> <subject>" for commit id without a
// trailing newline.
func (s *rrState) commitSummaryLine(ctx context.Context, id string) ([]byte, error) {
	line, err := s.g.run(ctx, "log", "-1", "--no-show-signature", "--format=%h %s", "--abbrev=12", id)
	if err != nil {
		return nil, fmt.Errorf("%w: git log failed", errGit)
	}
	return bytes.TrimRight(line, "\n"), nil
}

// seenCommits returns every commit inside the range of a seen-range line of
// a branch commit that passes the checks under the widened START check.
func (s *rrState) seenCommits(ctx context.Context) (map[string]struct{}, error) {
	seen := map[string]struct{}{}
	for _, holder := range s.branchList {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return nil, err
		}
		for _, line := range c.lines {
			start12, end12, ok := parseSeenLine(line)
			if !ok {
				continue
			}
			if err := s.addRange(ctx, holder, start12, end12, seen); err != nil {
				return nil, err
			}
		}
	}
	return seen, nil
}

// addRange adds to set every commit of the range start12..end12 of a line of
// holder's message when the line passes the checks of a seen-range line under
// the widened START check.
func (s *rrState) addRange(ctx context.Context, holder, start12, end12 string, set map[string]struct{}) error {
	start, end, ok, err := s.checkedRange(ctx, holder, start12, end12)
	if err != nil || !ok {
		return err
	}
	ids, err := s.rangeCommits(ctx, start, end)
	if err != nil {
		return err
	}
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return nil
}

// addCountedCrossCheck adds to seen every commit inside the range of a
// cross-check record of a branch commit that coverage counts at sd (see
// countedAt) and that passes the checks under the widened START check.
func (s *rrState) addCountedCrossCheck(ctx context.Context, pats rrPatterns, sd side, seen map[string]struct{}) error {
	for _, holder := range s.branchList {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return err
		}
		for _, line := range c.lines {
			rec, ok := parseCrossCheckRecord(line)
			if !ok || !pats.countedAt(rec, sd) {
				continue
			}
			if err := s.addRange(ctx, holder, rec.start12, rec.end12, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// countedAt reports whether coverage counts the cross-check record rec at sd:
// a run record whose model a pattern of sd accepts (runRecordAccepted), and a
// "no-target" not-run record, at heavy only with a model a heavy pattern
// matches, at light with or without a model. A not-run record of any other
// reason saw nothing and never counts, and a side other than heavy or light
// (the zero value) counts nothing.
func (p rrPatterns) countedAt(rec crossCheckRecord, sd side) bool {
	if sd != sideHeavy && sd != sideLight {
		return false
	}
	switch rec.kind {
	case recordRun:
		return p.runRecordAccepted(rec.model, sd)
	case recordNotRun:
		if rec.reason != crossCheckNotRunNoTarget {
			return false
		}
		if sd == sideHeavy {
			return modelpattern.MatchesAny(rec.model, p.heavy)
		}
		return true
	default:
		return false
	}
}

// knownSeenSingle reports whether a commit with the one parent is empty or a
// plan checkbox commit.
func (s *rrState) knownSeenSingle(ctx context.Context, id, parent string) (bool, error) {
	empty, err := s.emptyCommit(ctx, id, parent)
	if err != nil || empty {
		return empty, err
	}
	return s.checkboxOnly(ctx, id, parent)
}

// diffTreeArgs are the options every diff-tree the subcommand runs shares.
var diffTreeArgs = []string{"diff-tree", "-r", "--raw", "--no-renames", "--ignore-submodules=none", "--no-commit-id"}

// emptyCommit reports whether commit id has no difference from its parent.
func (s *rrState) emptyCommit(ctx context.Context, id, parent string) (bool, error) {
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", parent, id)...)
	if err != nil {
		return false, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	return len(out) == 0, nil
}

// checkboxOnly reports whether commit id, with parent, changes PLAN only by
// the markings planMarked describes: its only difference is PLAN, a regular
// file (mode 100644) before and after, modified in place.
func (s *rrState) checkboxOnly(ctx context.Context, id, parent string) (bool, error) {
	if s.plan == "" {
		return false, nil
	}
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", "--no-abbrev", parent, id)...)
	if err != nil {
		return false, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	entries := splitNullTerminated(out)
	if len(entries) != 2 || !isModifiedRegularMeta(entries[0]) || string(entries[1]) != s.plan {
		return false, nil
	}
	return s.planMarked(ctx, id, parent)
}

// contentless reports whether commit id, with parent, has no content for
// the cross-check record: it changes nothing, or only README.en.md, or only
// PLAN by the markings planMarked describes, or those two, each a regular
// file modified in place. The raw diff is read without -z, so git quotes a
// path holding a tab, a newline, or a byte core.quotePath quotes, and such a
// path matches neither name.
func (s *rrState) contentless(ctx context.Context, id, parent string) (bool, error) {
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "--no-abbrev", parent, id)...)
	if err != nil {
		return false, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	planChanged := false
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		meta, path, _ := bytes.Cut(line, []byte("\t"))
		if !isModifiedRegularMeta(meta) {
			return false, nil
		}
		switch {
		case bytes.Equal(path, readmeEnPathBytes):
		case s.plan != "" && string(path) == s.plan:
			planChanged = true
		default:
			return false, nil
		}
	}
	if !planChanged {
		return true, nil
	}
	return s.planMarked(ctx, id, parent)
}

// isModifiedRegularMeta reports whether meta is the raw diff header of a
// regular file (mode 100644) modified in place:
// ":100644 100644 <40-hex> <40-hex> M".
func isModifiedRegularMeta(meta []byte) bool {
	rest, ok := bytes.CutPrefix(meta, modifiedRegularMeta)
	if !ok || len(rest) != hex40Len+1+hex40Len+2 {
		return false
	}
	return isHex40(string(rest[:hex40Len])) && rest[hex40Len] == ' ' &&
		isHex40(string(rest[hex40Len+1:2*hex40Len+1])) && string(rest[2*hex40Len+1:]) == " M"
}

// planRegion is where a plan line lies for the PR progress checkboxes.
type planRegion int

const (
	// regionOther is any line outside a PR marker's section and the
	// checklist chapter, a line inside a fenced code block, and every
	// heading and fence line.
	regionOther planRegion = iota
	// regionMarker is a line of a PR marker's section.
	regionMarker
	// regionChecklist is a line of the checklist chapter (## 6) of a plan
	// without PR markers.
	regionChecklist
	// regionMarkerChecklist is a line of the checklist chapter of a plan with
	// PR markers, where only a PR's merged line may be marked.
	regionMarkerChecklist
)

// planLine is one line of a plan as planMarked compares it.
type planLine struct {
	region planRegion
	cr     bool
	text   []byte
}

func (a planLine) equal(b planLine) bool {
	return a.region == b.region && a.cr == b.cr && bytes.Equal(a.text, b.text)
}

// readPlanLines reads the plan blob at rev:PLAN line by line. A section runs
// from its heading to the next heading of any level
// (.claude/commands/_context.md, "PR marker conventions", part 2). An
// unclosed fence returns ok false.
func (s *rrState) readPlanLines(ctx context.Context, rev string) (lines []planLine, ok bool, err error) {
	blob, err := s.g.catFileBlob(ctx, rev, s.plan)
	if err != nil {
		return nil, false, err
	}
	doc, unclosed := planmarker.Lines(blob)
	if unclosed {
		return nil, false, nil
	}
	region := regionOther
	markers := 0
	lines = make([]planLine, len(doc))
	for i, l := range doc {
		text := l.Text()
		lines[i] = planLine{region: regionOther, cr: l.HasCR(), text: text}
		if l.Fenced() {
			continue
		}
		if isHeadingLine(text) {
			region = regionOther
			switch {
			case planmarker.IsMarkerHeading(text):
				region = regionMarker
				markers++
			case isChapterSix(text):
				region = regionChecklist
			}
			continue
		}
		lines[i].region = region
	}
	if markers > 0 {
		for i := range lines {
			if lines[i].region == regionChecklist {
				lines[i].region = regionMarkerChecklist
			}
		}
	}
	return lines, true, nil
}

// isChapterSix reports whether a heading line is "## 6" followed by '.', a
// space, or a tab.
func isChapterSix(line []byte) bool {
	rest, ok := bytes.CutPrefix(line, chapterSixPrefix)
	return ok && len(rest) > 0 && (rest[0] == '.' || rest[0] == ' ' || rest[0] == '\t')
}

// planMarked reports whether PLAN, a regular file in commit id and in its
// parent, changes only by marking its PR progress checkboxes:
//   - in place, in a PR marker's section or the single-PR record, with the
//     same list prefix before and after (see markedLine);
//   - in place, in the checklist chapter of a plan with PR markers, a PR's
//     merged line (see markedChecklistLine);
//   - or by adding, in the checklist chapter of a plan without PR markers,
//     a checked "PR created" line with its URL followed by an unchecked "PR
//     merged" line (runplan.md step 8).
//
// Every line kept, the marked ones included, keeps its line end, so a commit
// that also rewrites line ends is not one.
func (s *rrState) planMarked(ctx context.Context, id, parent string) (bool, error) {
	before, ok, err := s.readPlanLines(ctx, parent)
	if err != nil || !ok {
		return false, err
	}
	after, ok, err := s.readPlanLines(ctx, id)
	if err != nil || !ok {
		return false, err
	}
	return linesMarked(before, after), nil
}

// linesMarked compares the lines of the plan before and after a commit by
// planMarked's rule.
func linesMarked(before, after []planLine) bool {
	if len(after) == len(before) {
		changed := 0
		for i := range before {
			a, b := before[i], after[i]
			if a.region != b.region || a.cr != b.cr {
				return false
			}
			if bytes.Equal(a.text, b.text) {
				continue
			}
			if !planLineMarked(a, b) {
				return false
			}
			changed++
		}
		return changed > 0
	}
	if len(after) != len(before)+2 {
		return false
	}
	k := 0
	for k < len(before) && before[k].equal(after[k]) {
		k++
	}
	if after[k].region != regionChecklist || after[k+1].region != regionChecklist {
		return false
	}
	if !isCreatedRecordLine(after[k].text) || !isMergedUncheckedLine(after[k+1].text) {
		return false
	}
	for i := k; i < len(before); i++ {
		if !before[i].equal(after[i+2]) {
			return false
		}
	}
	return true
}

// planLineMarked reports whether the plan line a becomes b in place by a
// marking its region allows: markedLine in a PR marker's section and the
// checklist chapter of a plan without PR markers, markedChecklistLine in the
// checklist chapter of a plan with PR markers, and none elsewhere. The
// caller has checked that a and b lie in the same region. planMarked and
// docBookkept share it, so a bookkeeping commit marks no box a plan checkbox
// commit could not.
func planLineMarked(a, b planLine) bool {
	switch a.region {
	case regionMarker, regionChecklist:
		return markedLine(a.text, b.text)
	case regionMarkerChecklist:
		return markedChecklistLine(a.text, b.text)
	default:
		return false
	}
}

// markedLine reports whether the old line a becomes the new line b by a
// marking, keeping the list prefix ("-" and one or more spaces) and exactly
// one space after the checkbox:
//   - the "green gate confirmed" box from "[ ]" to "[x]", the rest of the
//     line unchanged (runplan.md step 5a);
//   - the "PR created" box from "[ ]" to "[x]" with ": <PR URL>" appended
//     (runplan.md step 5a);
//   - the "PR merged" box from "[ ]" to "[x]" (runpr.md);
//   - the "switched to the next branch" box from "[ ]" to "[x]" or "[-]",
//     the rest of the line unchanged (runpr.md).
func markedLine(a, b []byte) bool {
	if len(a) == 0 || a[0] != '-' {
		return false
	}
	i := 1
	for i < len(a) && a[i] == ' ' {
		i++
	}
	if i == 1 || !bytes.HasPrefix(a[i:], []byte("[ ] ")) || !bytes.HasPrefix(b, a[:i]) {
		return false
	}
	ta, tb := a[i:], b[i:]
	label := ta[len("[ ] "):]
	rest := ta[len("[ ]"):]
	switch {
	case bytes.HasPrefix(label, planmarker.CheckboxLabel(planmarker.CheckboxGreenGate)):
		return bytes.Equal(tb, concat([]byte("[x]"), rest))
	case bytes.Equal(label, planmarker.CheckboxLabel(planmarker.CheckboxPRCreated)):
		url, ok := bytes.CutPrefix(tb, concat([]byte("[x] "), label, []byte(": ")))
		return ok && isPRURL(url)
	case bytes.Equal(label, planmarker.CheckboxLabel(planmarker.CheckboxPRMerged)):
		return bytes.Equal(tb, concat([]byte("[x] "), label))
	case bytes.HasPrefix(label, planmarker.CheckboxLabel(planmarker.CheckboxNextBranch)):
		return bytes.Equal(tb, concat([]byte("[x]"), rest)) || bytes.Equal(tb, concat([]byte("[-]"), rest))
	default:
		return false
	}
}

// markedChecklistLine reports whether the old line a becomes the new line b
// by marking a PR's merged line in the checklist chapter of a plan with PR
// markers ("PR-<N> merged", planmarker.IsChecklistMergedLabel) from "[ ]" to
// "[x]", keeping the list prefix and the rest of the line (runpr.md,
// PRE_MERGE).
func markedChecklistLine(a, b []byte) bool {
	if len(a) == 0 || a[0] != '-' {
		return false
	}
	i := 1
	for i < len(a) && a[i] == ' ' {
		i++
	}
	if i == 1 || !bytes.HasPrefix(a[i:], []byte("[ ] ")) || !bytes.HasPrefix(b, a[:i]) {
		return false
	}
	rest := a[i+len("[ ]"):]
	return planmarker.IsChecklistMergedLabel(rest[1:]) && bytes.Equal(b[i:], concat([]byte("[x]"), rest))
}

// isCreatedRecordLine reports whether line is the checked "PR created" line
// of a single-PR record: "- [x] ", the label, ": ", and the PR URL.
func isCreatedRecordLine(line []byte) bool {
	url, ok := bytes.CutPrefix(line, concat([]byte("- [x] "), planmarker.CheckboxLabel(planmarker.CheckboxPRCreated), []byte(": ")))
	return ok && isPRURL(url)
}

// isMergedUncheckedLine reports whether line is the unchecked "PR merged"
// line of a single-PR record.
func isMergedUncheckedLine(line []byte) bool {
	return bytes.Equal(line, concat([]byte("- [ ] "), planmarker.CheckboxLabel(planmarker.CheckboxPRMerged)))
}

// isPRURL reports whether url is
// https://github.com/<owner>/<repo>/pull/<number>, the owner and the repository
// each one or more of [A-Za-z0-9_.-] and the number one or more ASCII digits.
func isPRURL(url []byte) bool {
	rest, ok := bytes.CutPrefix(url, prURLPrefix)
	if !ok {
		return false
	}
	for range 2 {
		n := 0
		for n < len(rest) && isRepoNameChar(rest[n]) {
			n++
		}
		if n == 0 || n == len(rest) || rest[n] != '/' {
			return false
		}
		rest = rest[n+1:]
	}
	digits, ok := bytes.CutPrefix(rest, prURLPull[1:])
	if !ok {
		return false
	}
	tail, ok := consumeDigits(digits)
	return ok && len(tail) == 0
}

func isRepoNameChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-'
}

// concat joins parts into a new slice.
func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

// recordKind is the kind of the last cross-check record counted.
type recordKind int

const (
	recordNone recordKind = iota
	recordRun
	recordNotRun
)

// judgment is the cross-check mode's result.
type judgment int

const (
	judgedMissing judgment = iota
	judgedMerge
	judgedValid
)

// crossCheckJudgment is what judgeCrossCheck decides for a branch; the
// cross-check and review-range modes both read it, so the review-range
// mode's SKIP agrees with the launch judgment.
type crossCheckJudgment struct {
	s           *rrState
	result      judgment
	start       string   // the START of MISSING
	unconfirmed []string // the merge commits of MERGE
	lastKind    recordKind
	lastRunEnd  string   // the END of the last run record counted, or ""
	notRunAfter []string // the START of each not-run record counted after that run record
}

// rrPatterns are the Verification patterns of origin/main's Harness model
// mapping table the cross-check records are judged with.
type rrPatterns struct {
	heavy, light, high []modelpattern.Pattern
}

// loadHarnessPatterns reads origin/main:.claude/commands/_context.md (a
// regular file), validates its entire Harness model mapping table
// fail-closed, and collects the heavy (cross-check), light
// (cross-check-light), and high patterns.
func (s *rrState) loadHarnessPatterns(ctx context.Context) (rrPatterns, error) {
	exists, mode, err := s.g.checkRegularFile(ctx, s.originMain, contextDocRepoPath)
	switch {
	case err != nil && exists:
		return rrPatterns{}, fmt.Errorf("%w: origin/main:%s is not a regular file (mode %s)", errContextDoc, contextDocRepoPath, mode)
	case err != nil:
		return rrPatterns{}, fmt.Errorf("%w: cannot inspect origin/main tree for _context.md", errContextDoc)
	case !exists:
		return rrPatterns{}, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	contextDoc, err := s.g.catFileBlob(ctx, s.originMain, contextDocRepoPath)
	if err != nil {
		return rrPatterns{}, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	mapping, err := parseHarnessMapping(contextDoc)
	if err != nil {
		return rrPatterns{}, err
	}
	var p rrPatterns
	var heavyRaw, lightRaw []string
	for _, r := range mapping.Rows() {
		if r.Pattern == "-" {
			continue
		}
		switch r.Role {
		case harnessmapping.RoleCrossCheck:
			p.heavy = append(p.heavy, modelpattern.New(r.Pattern))
			heavyRaw = append(heavyRaw, r.Pattern)
		case harnessmapping.RoleCrossCheckLight:
			p.light = append(p.light, modelpattern.New(r.Pattern))
			lightRaw = append(lightRaw, r.Pattern)
		case harnessmapping.RoleHigh:
			p.high = append(p.high, modelpattern.New(r.Pattern))
		}
	}
	switch {
	case len(p.heavy) == 0:
		return rrPatterns{}, fmt.Errorf("%w: no cross-check verification pattern in Harness model mapping", errContextDoc)
	case len(p.high) == 0:
		return rrPatterns{}, fmt.Errorf("%w: no high-role verification pattern in Harness model mapping", errContextDoc)
	case len(p.light) == 0:
		return rrPatterns{}, fmt.Errorf("%w: no cross-check-light verification pattern in Harness model mapping", errContextDoc)
	}
	for _, h := range heavyRaw {
		for _, l := range lightRaw {
			if patternsOverlap(h, l) {
				return rrPatterns{}, fmt.Errorf("%w: cross-check and cross-check-light verification patterns can match one model ID: %s, %s", errContextDoc, h, l)
			}
		}
	}
	return p, nil
}

// patternsOverlap reports whether some model ID matches both validated
// patterns a and b under modelpattern.Pattern.Matches' rules, without regex or
// glob evaluation. Two literals overlap when they are equal; a literal and a
// trailing-* pattern when the pattern matches the literal; two trailing-*
// patterns when one prefix starts with the other and the longer one is at
// most 47 characters longer, so a suffix of 1 to 48 characters can follow
// the shorter prefix. Validated patterns hold only [a-z0-9.-] besides the
// trailing *, so every extra character is a valid suffix character.
func patternsOverlap(a, b string) bool {
	pa, pb := modelpattern.New(a), modelpattern.New(b)
	switch {
	case pa.IsPrefix() && pb.IsPrefix():
		short, long := pa.Prefix(), pb.Prefix()
		if len(short) > len(long) {
			short, long = long, short
		}
		return strings.HasPrefix(long, short) && len(long)-len(short) <= maxOverlapLenDiff
	case pa.IsPrefix():
		return pa.Matches(b)
	case pb.IsPrefix():
		return pb.Matches(a)
	default:
		return a == b
	}
}

// runRecordAccepted reports whether a cross-check run record's model ID
// counts at sd: at heavy, a heavy pattern; at light or omitted, a heavy or a
// light pattern.
func (p rrPatterns) runRecordAccepted(model string, sd side) bool {
	if modelpattern.MatchesAny(model, p.heavy) {
		return true
	}
	return sd != sideHeavy && modelpattern.MatchesAny(model, p.light)
}

// judgeCrossCheck judges the branch at head by the rules of the cross-check
// mode's contract; checkpoint chooses the rule of the commits after the
// checkpoint mark.
//
// It does not close slot: rrReviewRange reads on after it returns.
func judgeCrossCheck(ctx context.Context, inv Invocation, slot *batchSlot, checkpoint bool, head, plan string, sd side) (*crossCheckJudgment, error) {
	s, err := loadBranch(ctx, inv, slot, head, plan)
	if err != nil {
		return nil, err
	}
	pats, err := s.loadHarnessPatterns(ctx)
	if err != nil {
		return nil, err
	}
	ordered, err := s.g.revList(ctx, "--reverse", "--topo-order", head, "^"+s.originMain)
	if err != nil {
		return nil, err
	}
	j := &crossCheckJudgment{s: s}
	recEnd, recHolder, err := j.lastRecord(ctx, ordered, pats, sd)
	if err != nil {
		return nil, err
	}
	if recHolder == "" {
		j.result, j.start = judgedMissing, s.mergeBase
		return j, nil
	}
	covered, err := s.fixesOfRecord(ctx, recHolder)
	if err != nil {
		return nil, err
	}
	if checkpoint {
		afterMark, err := s.afterCheckpointMark(ctx, ordered)
		if err != nil {
			return nil, err
		}
		for _, c := range afterMark {
			covered[c] = struct{}{}
		}
	}
	confirmed, err := s.mergeChecks(ctx, ordered, pats, covered)
	if err != nil {
		return nil, err
	}
	return j, j.judgeAfterRecord(ctx, recEnd, covered, confirmed)
}

// lastRecord finds the last cross-check (or legacy Fable) record whose range
// and model pass the checks, and returns its END and the commit holding it
// ("" when there is none). It also sets the last kind, the END of the last
// run record, and the START of each not-run record after it.
func (j *crossCheckJudgment) lastRecord(ctx context.Context, ordered []string, pats rrPatterns, sd side) (recEnd, recHolder string, err error) {
	s := j.s
	for _, holder := range ordered {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return "", "", err
		}
		for _, line := range c.lines {
			rec, ok := parseCrossCheckRecord(line)
			if !ok {
				continue
			}
			if rec.kind == recordRun && !pats.runRecordAccepted(rec.model, sd) {
				continue
			}
			start, end, ok, err := s.checkedRange(ctx, holder, rec.start12, rec.end12)
			if err != nil {
				return "", "", err
			}
			if !ok {
				continue
			}
			recEnd, recHolder, j.lastKind = end, holder, rec.kind
			if rec.kind == recordRun {
				j.lastRunEnd, j.notRunAfter = end, nil
			} else {
				j.notRunAfter = append(j.notRunAfter, start)
			}
		}
	}
	return recEnd, recHolder, nil
}

// fixesOfRecord returns every commit inside a seen-range, local not-run, or
// Cross-check fixes line of the record's own commit holder (rule 2). Merge
// gate fixes lines do not count.
func (s *rrState) fixesOfRecord(ctx context.Context, holder string) (map[string]struct{}, error) {
	fixes := map[string]struct{}{}
	c, err := s.commit(ctx, holder)
	if err != nil {
		return nil, err
	}
	for _, line := range c.lines {
		start12, end12, ok := parseSeenLine(line)
		if !ok {
			start12, end12, _, ok = parseLocalNotRunLine(line)
		}
		if !ok {
			var kind fixRangeKind
			kind, start12, end12, ok = parseFixRangeLine(line)
			if ok && kind != fixRangeCrossCheck {
				ok = false
			}
		}
		if !ok {
			continue
		}
		start, end, ok, err := s.checkedRange(ctx, holder, start12, end12)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		ids, err := s.rangeCommits(ctx, start, end)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			fixes[id] = struct{}{}
		}
	}
	return fixes, nil
}

// afterCheckpointMark returns the commits after the last checkpoint mark
// (rule 3), or none when there is no mark or one of them holds an
// implementation record.
func (s *rrState) afterCheckpointMark(ctx context.Context, ordered []string) ([]string, error) {
	mark := ""
	for _, holder := range ordered {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(c.lines, func(l []byte) bool {
			return bytes.Equal(l, checkpointLine) || bytes.Equal(l, legacyCheckpointLine)
		}) {
			mark = holder
		}
	}
	if mark == "" {
		return nil, nil
	}
	after, err := s.g.revList(ctx, s.head, "^"+mark, "^"+s.originMain)
	if err != nil {
		return nil, fmt.Errorf("%w: git rev-list after the mark failed", errGit)
	}
	for _, id := range after {
		c, err := s.commit(ctx, id)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(c.lines, func(l []byte) bool { return bytes.HasPrefix(l, implementationPrefix) }) {
			return nil, nil
		}
	}
	return after, nil
}

// mergeChecks returns every merge commit a merge check record names, and adds
// to covered every commit rule 4 covers.
func (s *rrState) mergeChecks(ctx context.Context, ordered []string, pats rrPatterns, covered map[string]struct{}) (map[string]struct{}, error) {
	confirmed := map[string]struct{}{}
	for _, holder := range ordered {
		named, err := s.namedMerges(ctx, holder, pats)
		if err != nil {
			return nil, err
		}
		if len(named) == 0 {
			continue
		}
		for _, m := range named {
			confirmed[m] = struct{}{}
		}
		if err := s.mergeFixes(ctx, holder, named, covered); err != nil {
			return nil, err
		}
	}
	return confirmed, nil
}

// namedMerges returns the merge commits the merge check records of holder's
// message name, in the order of the lines.
func (s *rrState) namedMerges(ctx context.Context, holder string, pats rrPatterns) ([]string, error) {
	c, err := s.commit(ctx, holder)
	if err != nil {
		return nil, err
	}
	var named []string
	for _, line := range c.lines {
		m, ok := parseMergeCheckRecord(line, pats)
		// Only a branch commit can be named. The branch lists commits only,
		// so a name of no object, or of another object, names nothing;
		// testing it before any lookup keeps a name the repository lacks
		// from making git fetch it (a partial clone's lazy fetch).
		if !ok || !s.inBranch(m) || m == holder {
			continue
		}
		anc, err := s.isAncestor(ctx, m, holder)
		if err != nil {
			return nil, err
		}
		if !anc {
			continue
		}
		conf, err := s.confirmable(ctx, m)
		if err != nil {
			return nil, err
		}
		if conf {
			named = append(named, m)
		}
	}
	return named, nil
}

// mergeFixes adds to covered every commit inside a seen-range or Cross-check
// fixes line of holder's message that descends from a merge commit of named
// and is an ancestor of holder (rule 4). Neither local not-run nor Merge gate
// fixes lines count. The merge commit itself is inside its own descendants'
// test, but it has two parents, which no rule of one-parent commits covers.
func (s *rrState) mergeFixes(ctx context.Context, holder string, named []string, covered map[string]struct{}) error {
	c, err := s.commit(ctx, holder)
	if err != nil {
		return err
	}
	for _, line := range c.lines {
		start12, end12, ok := parseSeenLine(line)
		if !ok {
			var kind fixRangeKind
			kind, start12, end12, ok = parseFixRangeLine(line)
			if ok && kind != fixRangeCrossCheck {
				ok = false
			}
		}
		if !ok {
			continue
		}
		start, end, ok, err := s.checkedRange(ctx, holder, start12, end12)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		ids, err := s.rangeCommits(ctx, start, end)
		if err != nil {
			return err
		}
		for _, id := range ids {
			fix, err := s.descendsFromNamed(ctx, id, holder, named)
			if err != nil {
				return err
			}
			if fix {
				covered[id] = struct{}{}
			}
		}
	}
	return nil
}

func (s *rrState) descendsFromNamed(ctx context.Context, id, holder string, named []string) (bool, error) {
	for _, m := range named {
		fromM, err := s.isAncestor(ctx, m, id)
		if err != nil {
			return false, err
		}
		if !fromM {
			continue
		}
		toHolder, err := s.isAncestor(ctx, id, holder)
		if err != nil {
			return false, err
		}
		if toHolder {
			return true, nil
		}
	}
	return false, nil
}

// confirmable reports whether commit id is a confirmable merge commit:
// exactly two parents, the first the merge-base or a branch commit, the
// second a commit origin/main reaches. Only for such a merge commit can the
// merge check take the changes made by hand and the changes main brought in;
// any other is judged like a commit with content.
func (s *rrState) confirmable(ctx context.Context, id string) (bool, error) {
	c, err := s.commit(ctx, id)
	if err != nil {
		return false, err
	}
	if c.parentLines != mergeParentCount || len(c.parents) != mergeParentCount {
		return false, nil
	}
	first, second := c.parents[0], c.parents[1]
	if first != s.mergeBase && !s.inBranch(first) {
		return false, nil
	}
	return s.isAncestor(ctx, second, s.originMain)
}

// judgeAfterRecord judges every commit of HEAD ^END that origin/main does
// not reach and sets the result.
func (j *crossCheckJudgment) judgeAfterRecord(ctx context.Context, recEnd string, covered, confirmed map[string]struct{}) error {
	s := j.s
	judged, err := s.g.revList(ctx, "--reverse", "--topo-order", s.head, "^"+recEnd, "^"+s.originMain)
	if err != nil {
		return err
	}
	invalid := ""
	invalidParents := []string(nil)
	merged := false
	for _, id := range judged {
		c, err := s.commit(ctx, id)
		if err != nil {
			return err
		}
		parent, single, err := c.single()
		if err != nil {
			return err
		}
		if single {
			ok, err := s.coveredSingle(ctx, id, parent, covered)
			if err != nil {
				return err
			}
			if ok {
				continue
			}
		} else {
			merged = true
			conf, err := s.confirmable(ctx, id)
			if err != nil {
				return err
			}
			if conf {
				if _, ok := confirmed[id]; !ok {
					j.unconfirmed = append(j.unconfirmed, id)
				}
				continue
			}
		}
		if invalid == "" {
			invalid, invalidParents = id, c.parents
		}
	}

	switch {
	case invalid != "":
		j.result = judgedMissing
		// After a merge, a range from the record would hold the changes main
		// brought in, so the cross-check partial review sees the whole PR.
		j.start = s.mergeBase
		if !merged && len(invalidParents) > 0 {
			// With no merge commit after END, the commits after it form one
			// line of single parents down to END, so this parent is END or a
			// commit after it, both branch commits; the check is defensive.
			if p := invalidParents[0]; p == s.mergeBase || s.inBranch(p) {
				j.start = p
			}
		}
	case len(j.unconfirmed) > 0:
		j.result = judgedMerge
	default:
		j.result = judgedValid
	}
	return nil
}

// coveredSingle reports whether a commit with the one parent is covered by
// rule 1 (without content) or by a commit set of rules 2 to 4.
func (s *rrState) coveredSingle(ctx context.Context, id, parent string, covered map[string]struct{}) (bool, error) {
	if _, ok := covered[id]; ok {
		return true, nil
	}
	return s.contentless(ctx, id, parent)
}

// reviewStart returns the START of the review-range mode's REVIEW: the END
// of the last run record counted, unless a commit after it has other than
// one parent, or a not-run record after it starts outside END and its
// descendants; the merge-base otherwise.
func (j *crossCheckJudgment) reviewStart(ctx context.Context) (string, error) {
	s := j.s
	start := j.lastRunEnd
	if start == "" {
		return s.mergeBase, nil
	}
	after, err := s.g.revList(ctx, s.head, "^"+start, "^"+s.originMain)
	if err != nil {
		return "", fmt.Errorf("%w: git rev-list after the run record failed", errGit)
	}
	for _, id := range after {
		c, err := s.commit(ctx, id)
		if err != nil {
			return "", err
		}
		if c.parentLines != 1 {
			return s.mergeBase, nil
		}
	}
	for _, notRunStart := range j.notRunAfter {
		anc, err := s.isAncestor(ctx, start, notRunStart)
		if err != nil {
			return "", fmt.Errorf("%w: git merge-base --is-ancestor failed", errGit)
		}
		if !anc {
			return s.mergeBase, nil
		}
	}
	return start, nil
}

// lineReader consumes a record line from its start, byte for byte.
type lineReader struct{ rest []byte }

func (r *lineReader) lit(s []byte) bool {
	rest, ok := bytes.CutPrefix(r.rest, s)
	if ok {
		r.rest = rest
	}
	return ok
}

func (r *lineReader) str(s string) bool { return r.lit([]byte(s)) }

// hex reads n lowercase hexadecimal characters.
func (r *lineReader) hex(n int) (string, bool) {
	if len(r.rest) < n {
		return "", false
	}
	for _, c := range r.rest[:n] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", false
		}
	}
	h := string(r.rest[:n])
	r.rest = r.rest[n:]
	return h, true
}

// rangeIDs reads "<12-hex>..<12-hex>".
func (r *lineReader) rangeIDs() (start12, end12 string, ok bool) {
	if start12, ok = r.hex(shortCommitLen); !ok || !r.str("..") {
		return "", "", false
	}
	end12, ok = r.hex(shortCommitLen)
	return start12, end12, ok
}

func (r *lineReader) digits() bool {
	rest, ok := consumeDigits(r.rest)
	r.rest = rest
	return ok
}

// oneOfWord reads one of words and returns the word matched.
func (r *lineReader) oneOfWord(words []string) (string, bool) {
	for _, w := range words {
		if r.str(w) {
			return w, true
		}
	}
	return "", false
}

// untilSemicolon reads one or more bytes other than ';'.
func (r *lineReader) untilSemicolon() ([]byte, bool) {
	n := bytes.IndexByte(r.rest, ';')
	if n < 0 {
		n = len(r.rest)
	}
	if n == 0 {
		return nil, false
	}
	v := r.rest[:n]
	r.rest = r.rest[n:]
	return v, true
}

func (r *lineReader) end() bool { return len(r.rest) == 0 }

// runTail reads the tail of a run record after its model ID:
// "; fixed N, rejected N, deferred N, unclear N, invalid N; Ns, tokens (N|unknown))".
func (r *lineReader) runTail() bool {
	for _, field := range []string{"; fixed ", ", rejected ", ", deferred ", ", unclear ", ", invalid "} {
		if !r.str(field) || !r.digits() {
			return false
		}
	}
	return r.str("; ") && r.cost() && r.str(")") && r.end()
}

// cost reads "Ns, tokens (N|unknown)".
func (r *lineReader) cost() bool {
	if !r.digits() || !r.str("s, tokens ") {
		return false
	}
	return r.str("unknown") || r.digits()
}

// notRunTail reads the tail of a not-run record after its reason:
// an optional "; Ns, tokens (N|unknown)", then ")".
func (r *lineReader) notRunTail() bool {
	if r.str("; ") && !r.cost() {
		return false
	}
	return r.str(")") && r.end()
}

// parseSeenLine parses "Local CLI reviewed: <START12>..<END12> (coderabbit)".
func parseSeenLine(line []byte) (start12, end12 string, ok bool) {
	r := lineReader{line}
	if !r.lit(seenPrefix) {
		return "", "", false
	}
	if start12, end12, ok = r.rangeIDs(); !ok || !r.lit(seenSuffix) || !r.end() {
		return "", "", false
	}
	return start12, end12, true
}

// parseLocalNotRunLine parses
// "Local CLI review: not run <START12>..<END12> (<anything>)", returning the
// range prefixes and the bytes inside the parentheses.
func parseLocalNotRunLine(line []byte) (start12, end12 string, reason []byte, ok bool) {
	r := lineReader{line}
	if !r.lit(localNotRunPrefix) {
		return "", "", nil, false
	}
	if start12, end12, ok = r.rangeIDs(); !ok || !r.str(" (") || len(r.rest) == 0 || r.rest[len(r.rest)-1] != ')' {
		return "", "", nil, false
	}
	return start12, end12, r.rest[:len(r.rest)-1], true
}

// isAttemptRecord reports whether line is one of the three local CLI review
// attempt record forms (without checking ranges).
func isAttemptRecord(line []byte) bool {
	if _, _, ok := parseSeenLine(line); ok {
		return true
	}
	if _, _, reason, ok := parseLocalNotRunLine(line); ok {
		return bytes.HasPrefix(reason, localNotRunAttemptPrefix)
	}
	return bytes.Equal(line, localAttemptStartedLine)
}

// fixRangeKind distinguishes the two fix-range record line prefixes so
// callers declare which kind they accept instead of inferring from text.
type fixRangeKind int

const (
	fixRangeNone fixRangeKind = iota
	fixRangeCrossCheck
	fixRangeMergeGate
)

// parseFixRangeLine parses "Cross-check fixes: <START12>..<END12>" or
// "Merge gate fixes: <START12>..<END12>" as a whole line, byte for byte.
func parseFixRangeLine(line []byte) (kind fixRangeKind, start12, end12 string, ok bool) {
	r := lineReader{line}
	switch {
	case r.lit(crossCheckFixesPrefix):
		kind = fixRangeCrossCheck
	case r.lit(mergeGateFixesPrefix):
		kind = fixRangeMergeGate
	default:
		return fixRangeNone, "", "", false
	}
	if start12, end12, ok = r.rangeIDs(); !ok || !r.end() {
		return fixRangeNone, "", "", false
	}
	return kind, start12, end12, true
}

// crossCheckRecord is one syntactically valid cross-check (or legacy Fable)
// run or not-run record line; each mode applies its own model/side rule.
type crossCheckRecord struct {
	start12 string
	end12   string
	kind    recordKind
	reason  string // empty for recordRun; one of crossCheckNotRunReasons for recordNotRun
	model   string // non-empty for recordRun; optional on no-target recordNotRun
}

// isRecordModelID reports whether b is a non-empty printable ASCII model ID
// containing no whitespace, comma, semicolon, or parentheses.
func isRecordModelID(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c <= asciiPrintableMin || c > asciiPrintableMax || c == ',' || c == ';' || c == '(' || c == ')' {
			return false
		}
	}
	return true
}

// parseCrossCheckRecord parses a cross-check (or legacy Fable) run or
// not-run record line byte for byte. The "; model <model-id>" field on a
// not-run line is accepted only when its reason is "no-target" and followed
// by the cost field.
func parseCrossCheckRecord(line []byte) (crossCheckRecord, bool) {
	if rec, ok := parseCrossCheckRun(line); ok {
		return rec, true
	}
	return parseCrossCheckNotRun(line)
}

func parseCrossCheckRun(line []byte) (crossCheckRecord, bool) {
	for _, prefix := range crossCheckRunPrefixes {
		r := lineReader{line}
		if !r.lit(prefix) {
			continue
		}
		start12, end12, ok := r.rangeIDs()
		if !ok || !r.str(" (model ") {
			return crossCheckRecord{}, false
		}
		model, ok := r.untilSemicolon()
		if !ok || !isRecordModelID(model) || !r.runTail() {
			return crossCheckRecord{}, false
		}
		return crossCheckRecord{start12: start12, end12: end12, kind: recordRun, model: string(model)}, true
	}
	return crossCheckRecord{}, false
}

func parseCrossCheckNotRun(line []byte) (crossCheckRecord, bool) {
	for _, prefix := range crossCheckNotRunPrefix {
		r := lineReader{line}
		if !r.lit(prefix) {
			continue
		}
		start12, end12, ok := r.rangeIDs()
		if !ok || !r.str(" (") {
			return crossCheckRecord{}, false
		}
		reason, ok := r.oneOfWord(crossCheckNotRunReasons)
		if !ok {
			return crossCheckRecord{}, false
		}
		if reason == crossCheckNotRunNoTarget && r.str("; model ") {
			model, ok := r.untilSemicolon()
			if !ok || !isRecordModelID(model) || !r.str("; ") || !r.cost() || !r.str(")") || !r.end() {
				return crossCheckRecord{}, false
			}
			return crossCheckRecord{start12: start12, end12: end12, kind: recordNotRun, reason: reason, model: string(model)}, true
		}
		if !r.notRunTail() {
			return crossCheckRecord{}, false
		}
		return crossCheckRecord{start12: start12, end12: end12, kind: recordNotRun, reason: reason}, true
	}
	return crossCheckRecord{}, false
}

// parseMergeCheckRecord parses a merge check run record whose model matches a
// high pattern, or a not-run record, and returns the merge commit it names.
func parseMergeCheckRecord(line []byte, pats rrPatterns) (string, bool) {
	r := lineReader{line}
	switch {
	case r.lit(mergeRunPrefix):
		m, ok := r.hex(hex40Len)
		if !ok || !r.str(" (model ") {
			return "", false
		}
		model, ok := r.untilSemicolon()
		if !ok || !r.runTail() || !modelpattern.MatchesAny(string(model), pats.high) {
			return "", false
		}
		return m, true
	case r.lit(mergeNotRunPrefix):
		m, ok := r.hex(hex40Len)
		if !ok || !r.str(" (") {
			return "", false
		}
		if _, ok := r.oneOfWord(mergeNotRunReasons); !ok || !r.notRunTail() {
			return "", false
		}
		return m, true
	default:
		return "", false
	}
}
