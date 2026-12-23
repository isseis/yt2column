---
description: "Internal: how a procedure calls the decision tool decide through origin/main's launcher script (not a command)"
---

# Calling the decision tool

The decision tool `decide` (`cmd/decide`, `internal/decide`) makes the
decisions a procedure must not take from the branch under review: from the
records of the local CLI review and of the cross-check partial review,
whether a review saw the commits, and also what the merge gate of `/runpr`
reviews and the fix commits of a task-document PR (`review-records`),
from the escalation worker's reply and those records, whether a command that
opens a PR requests a manual PR review before the human review
(`review-records request-decision`), whether the high-model
review runs (`high-review`), which ADR files an editorial correction may
name (`adr-candidates`), the routing class of a PR, which `/fixpr` shows
as guidance when it is run directly and follows as a rule when it has the
creating-command declaration (`fixpr-route`), the inputs of
`/relayreview`'s prompt phase (`relay-inputs`), and the hashes of this
worktree's state that a review run compares before and after a worker
(`worktree-state`). It is a main-built tool
(`docs/dev/conventions/dev_tools.md`, "Kinds of tools"): nobody installs it,
and it has no protocol number. A procedure builds and runs it, at every call,
from the commit `refs/remotes/origin/main` resolves to, through that commit's
launcher script `.claude/commands/_lib/decide-launcher.sh`. There are two
exceptions, because a worker that ran could have moved that ref. The state
check's calls after the first of a review run use the commit the first call
resolved ("The state check call"). `review-records request-decision` uses the
commit resolved before its worker ran (`_lib/pr-review-request.md`, "The
decision"). Both write the launcher out and run it from that commit, as
`<pinned-commit>`, and leave out the line that resolves the ref.

This file is the one place that gives the form of the call, the run
identifier, and the reading of a build failure, and, for `worktree-state`,
the whole call and the reading of its result ("The state check call"). Any
other caller gives the subcommand and its arguments, and how it reads the
output and the other failures.

## The call

Run these three lines as separate commands, so each one's exit status is
seen:

```bash
git rev-parse --verify 'refs/remotes/origin/main^{commit}'
git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
bash <launcher> --run <command-run> <origin-main-commit> <subcommand> <argument>...
```

- `<origin-main-commit>` is the full commit ID the first line printed; the
  second and third lines take the same value (the two exceptions above run
  only those two lines, with `<pinned-commit>`). `--no-replace-objects` keeps a
  replace ref from substituting another launcher.
- `<launcher>` is a new file in the scratchpad (the `scratchpad` operation of
  `_lib/harness.md`), outside the work tree.
- The launcher extracts the tool's source from `<origin-main-commit>` alone,
  builds it in a temporary directory with the Go on `PATH`, runs it, and
  removes the temporary directory. It reads no source file of the work tree,
  writes nothing in the work tree or on `PATH`, and connects to no network.
- Never run the work tree's `decide`, a build of the branch, or any other
  script in place of this call, whatever its result: a change on the branch
  under review must not change the decision.

## The run identifier

`<command-run>` names one run of a command (one `/runplan`, one `/runpr`, and so
on). Before the first call of the run, choose it once: run

```bash
openssl rand -hex 4
```

and join the command's name, the current UTC time, and the eight
hexadecimal digits it printed as `<command>-<YYYYMMDD>T<HHMMSS>Z-<random>`.
Never write the digits yourself or take them from an example; when the
command fails, stop and report rather than choose a name without them.
Keep the name in the session's context, and pass the same value to every
call of that run. The next run of a
command chooses a new one. The random part keeps the name of a later run from
being known in advance, so nothing written during one run can wait for a
later run under its name. It is at most 64 characters of `A`-`Z`, `a`-`z`,
`0`-`9`, `.`, `_`, and `-`, not starting with `.`. It is not the `<run-id>`
prefix of the Antigravity adapter's exported files.

The launcher keeps the run's Go build cache under
`${TMPDIR:-/tmp}/decide-launcher-cache-<uid>/<command-run>` (`<uid>` is the value
of `id -u`), so the calls after the first in one run reuse the build. It
creates that directory and, at every call, removes the other runs'
directories unused for 24 hours. A procedure creates and removes nothing
there.

## Exit status

| Exit | Meaning | Reading |
|---|---|---|
| `0`, `1` | `decide` ran and exited with that status; standard output is its output | As the caller says, by the subcommand's contract |
| `2` | The launch or the run failed (bad arguments, a git failure, a rejected tree entry, an abnormal exit of `decide` such as a panic, or a signal) | As the caller reads any other failure: its safe-side outcome (for `relay-inputs` and `review-records request-decision`, which have no safe-side outcome, stop and report) |
| `3` | The tool could not be built; standard output is empty, and the first line of standard error is `decide-launcher: build failed: <reason>` | A build failure: stop, as below |

## A build failure

A build failure comes from the environment, so calling again does not help,
and going on with the safe-side outcome would run reviews only to stop
later. When the third line exits `3`, stop at that call, as the caller says
(it does no later decision, review, push, or reply). Report the first line of
the launcher's standard error and the remedy for its `<reason>`:

- `no-go`: install a Go of the version in `origin/main`'s `go.mod` or later.
- `temp-dir`: use a writable temporary directory (`TMPDIR`) and check the
  free disk space. Check also that the cache root
  (`${TMPDIR:-/tmp}/decide-launcher-cache-<uid>`, `<uid>` the value of
  `id -u`) is a directory you own that only you can write; otherwise remove
  that root or use another `TMPDIR`. The build may have met the cleanup of
  another call, so run the command once more.
- `exec`: check that the temporary directory (`TMPDIR`) allows running a
  program there and that a sandbox does not refuse to run it.
- `go-build`: when `go`'s standard error says the version is too old, update
  Go to the version in `go.mod`; when a version manager's shim (`asdf`,
  `mise`, and the like) is on `PATH`, put the Go installation itself first on
  `PATH`. Otherwise follow that standard error.

After the cause is removed, the user runs the same command again.

A caller may define a call whose result it only shows and that never
stops it: that caller reads exit status `3` as "no decision", shows it
with the first line of standard error and the remedy above, and goes on;
when the run identifier cannot be chosen ("The run identifier"), it skips
that call, says so, and goes on instead of stopping.
The call and its reading are defined in the caller. The one such call is
the `fixpr-route` call of `fixpr.md`'s routing guidance (added by task
0143); every other call, the other calls of `fixpr.md` included, stops as
above. When `/fixpr` has the creating-command declaration, a failure of the
same call ends the run before any thread is read, as `fixpr.md`, "The launch
form", says.

## The state check call

The state check of `_lib/cross-check-review.md`, "The state check", which
the high-model review and the escalation of `_lib/pr-review-escalation.md`
share, takes the state with `worktree-state`. One review run calls it before
each worker starts (the baseline), at each exit, and right before each
commit after an exit; a run with several launches, such as the high-model
review's discovery and verification reviews, calls it before each of them.
Every call of one run uses the same `origin/main` commit and the run
identifier of the command that runs the review ("The run identifier"; a
command that has not chosen one yet, such as `/weakreview`, chooses it
before the first call).

At the first call of the review run, before its first launch, run the three
lines of "The call" with the subcommand `worktree-state`, and keep the
commit the first line printed, as the pinned commit, in this session's
context, with the hashes:

```bash
git rev-parse --verify 'refs/remotes/origin/main^{commit}'
git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
bash <launcher> --run <command-run> <origin-main-commit> worktree-state
```

At every later call of the run (an exit, a commit after it, and a new
baseline before a later launch), never resolve `refs/remotes/origin/main`
again: a worker could have moved it. Write the launcher out again from the
pinned commit, to a new file in the scratchpad, and run it:

```bash
git --no-replace-objects show <pinned-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
bash <launcher> --run <command-run> <pinned-commit> worktree-state
```

- **A new launcher file each time.** `<launcher>` is a new file at every
  call. Never run a file an earlier call wrote: the worker could have
  changed it.
- **A time limit of 10 minutes.** Run each line with a time limit of 10
  minutes, as the adapter's `shell-run` says (`_lib/harness.md`): a FIFO in
  the git configuration makes even the `git show` wait. A line the limit
  stops is a failure. When the harness moves the line to the background
  instead of stopping it, stop it with the harness's own stop and then treat
  it as a failure.
- **The mode on Antigravity.** Only the first call of the run decides the
  mode: each of its lines is tried in the standard sandbox first and run
  elevated only when the sandbox refuses it, as the adapter's `shell-run`
  says, and the modes they succeed in are kept. Every later call of the
  same run uses those modes, and a call that fails is never run again in
  the other mode
  ([ADR-0055](../../../docs/dev/adr/0055-harness-independent-commands.md)).
- **Lost context.** When the pinned commit, a kept hash, or on Antigravity
  a kept mode is no longer in this session's context word for word (for
  example after a context compaction), stop as on a difference: a commit
  resolved again or a hash taken again compares nothing.

Read the result as follows:

- **Success:** the exit status is `0` and standard output is exactly the
  eleven lines `<part> <sha256>` the contract of `worktree-state` gives
  ("The contract"), in its order. Only then are the lines hashes to keep or
  to compare.
- **Failure:** any other exit status, a build failure (`3`) included, a line
  stopped by its time limit, or an exit status of `0` with standard output
  of another form. Stop as on a difference: before the launch, start no
  worker; use no result and make no commit; and end as the calling
  procedure ends on a difference. Report that the state check tool failed
  and which line failed, with the first line of that line's standard error
  (for the run, the launcher's), or that the line reached its time limit,
  and, for `3`, the remedy of "A build failure".

Which parts a call compares, and how each procedure ends on a difference,
are in `_lib/cross-check-review.md`, "The state check".

## The contract

Each subcommand's arguments, output, exit status, inputs, and failures are
defined in the comment at the top of its source on `origin/main`:
`internal/decide/review_records.go`, `internal/decide/high_review.go`,
`internal/decide/adr_candidates.go`, `internal/decide/fixpr_route.go`,
`internal/decide/relay_inputs.go`, and `internal/decide/worktree_state.go`.
The launcher's are in the comment at the
top of `.claude/commands/_lib/decide-launcher.sh`.

When `origin/main`'s `decide` itself cannot be built or is broken, every call
fails the same way. The user fixes it by hand in a PR and merges it with
`/mergepr` (`docs/dev/conventions/dev_tools.md`, Rule 5, "Main-built tools").
