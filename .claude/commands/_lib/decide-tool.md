---
description: "Internal: how a procedure calls the decision tool decide through origin/main's launcher script (not a command)"
---

# Calling the decision tool

The decision tool `decide` (`cmd/decide`, `internal/decide`) makes the
decisions a procedure must not take from the branch under review: whether the
local CLI review saw the commits (`review-records`), whether the high-model
review runs (`high-review`), which ADR files an editorial correction may
name (`adr-candidates`), and the routing class of a PR that `/fixpr` shows
as guidance when it is run directly (`fixpr-route`). It is a main-built tool
(`docs/dev/conventions/dev_tools.md`, "Kinds of tools"): nobody installs it,
and it has no protocol number. A procedure builds and runs it, at every call,
from the commit `refs/remotes/origin/main` resolves to, through that commit's
launcher script `.claude/commands/_lib/decide-launcher.sh`.

This file is the one place that gives the form of the call, the run
identifier, and the reading of a build failure. A caller gives the subcommand
and its arguments, and how it reads the output and the other failures.

## The call

Run these three lines as separate commands, so each one's exit status is
seen:

```bash
git rev-parse --verify 'refs/remotes/origin/main^{commit}'
git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
bash <launcher> --run <command-run> <origin-main-commit> <subcommand> <argument>...
```

- `<origin-main-commit>` is the full commit ID the first line printed; the
  second and third lines take the same value. `--no-replace-objects` keeps a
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
| `2` | The launch or the run failed (bad arguments, a git failure, a rejected tree entry, an abnormal exit of `decide` such as a panic, or a signal) | As the caller reads any other failure: its safe-side outcome |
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
above.

## The contract

Each subcommand's arguments, output, exit status, inputs, and failures are
defined in the comment at the top of its source on `origin/main`:
`internal/decide/review_records.go`, `internal/decide/high_review.go`,
`internal/decide/adr_candidates.go`, and `internal/decide/fixpr_route.go`.
The launcher's are in the comment at the
top of `.claude/commands/_lib/decide-launcher.sh`.

When `origin/main`'s `decide` itself cannot be built or is broken, every call
fails the same way. The user fixes it by hand in a PR and merges it with
`/mergepr` (`docs/dev/conventions/dev_tools.md`, Rule 5, "Main-built tools").
