# Developer Tools

These are the rules an agent follows when it adds a developer tool or changes
one. This document is the source of the rules; their reasons are in
[ADR-0014](../adr/0014-deterministic-checks-in-go.md), and this document links
there instead of restating a reason. Other documents hold copies of a rule
(`CLAUDE.md`, "Tool Execution Safety", and the per-tool guides, for example);
change this document before a copy.

## Kinds of tools

A **developer tool** is a Go tool for the development procedure: a
`cmd/<name>` and `internal/<name>` pair, not part of the product binaries. An
external CLI, such as `coderabbit`, is not one.

An **installed tool** is a developer tool that the user installs from `main`
with `make install-<name>`. The list of installed tools and their install
commands is in `CLAUDE.md`, "Build Commands".

A **per-run tool** is a developer tool that a make target builds each time it
runs it, into a temporary directory or, for `testsplit`, into `build/`. The list is in `CLAUDE.md`:
`make coverage-compare` under "Test Commands", and `make ext-coverage-compare`
and `make icons` under "Extension Commands". `testsplit` is a per-run tool too: the four
product and development test targets (`make test-product`, `make test-dev`,
`make test-product-ci`, and `make test-dev-ci`, under "Test Commands") build
it into `build/` each time and run `testsplit run`, which lists the packages
of a side and replaces itself with `go test` on them.

A **CI-only tool** is a developer tool that a GitHub Actions workflow runs from
the checked-out tree with `go run`, not one a user installs. There are two
today: `ciskip` and `testsplit`'s `classify` subcommand, both for the
`check-changes` job of `.github/workflows/ci.yml`. (`testsplit` is also built
by the make targets `test-product`, `test-dev`, `test-product-ci`, and
`test-dev-ci`; that use is described
above.)

A **main-built tool** is a developer tool that a procedure builds and runs at
every call through a launcher script it extracts from the resolved
`origin/main` commit, which builds the tool from the same commit's tree. The
only one today is `decide`, the decision tool, with its launcher script
`.claude/commands/_lib/decide-launcher.sh`; how a procedure calls it is in
[decide-tool.md](../../../.claude/commands/_lib/decide-tool.md).

## Rule 1: Write a tool in Go, with tests

Write a tool that makes a decision and has a side effect in Go, with tests.
Make it a `cmd/<name>` and `internal/<name>` pair, and keep it out of the
product binaries.

## Rule 2: Do not read a decision's baseline back from a state file

A tool does not read the baseline of its decision back from a state file. It
returns the baseline and the sets it decided as the output of a subcommand,
and the session passes them as arguments of the next call. A tool may write a
record for the user as long as it does not read that record back to decide.

Reading a file against a digest passed as an argument is not the reading back
this rule forbids: the tool uses the file's content only when its digest is
the one the call's argument holds, and stops otherwise, so a rewrite is found
as surely as if the content itself were the argument
([ADR-0014](../adr/0014-deterministic-checks-in-go.md)). Two forms are not
this reading and stay forbidden, because each also matches rewritten content:

- the digest compared with is itself read from a file that was not checked
  against a digest passed as an argument;
- the caller computes the digest again from the file and passes that as the
  argument.

The digest is the whole SHA-256. Truncating it, to its first 128 bits or more,
is allowed only when whoever can rewrite the file cannot decide its content
before the digest is handed over; otherwise they could prepare two contents
with the same truncated digest and swap them.

There is an exception to this rule. This document states only that an
exception exists; its scope is in
[ADR-0014](../adr/0014-deterministic-checks-in-go.md) and
[ADR-0046](../adr/0046-chief-of-staff.md). Examples of this rule are in
[fixprguard_guide.md](../guides/fixprguard_guide.md): chapter 1 (a tool that
writes a record without reading it back) and chapter 7 (what the tool
guarantees).

## Rule 3: Enforce the order in the tool's code

Enforce the order of a procedure in the tool's code, not in the command
definition. The command definition keeps only the order in which it calls the
subcommands and the confirmations it asks the user. Examples are in
[fixprguard_guide.md](../guides/fixprguard_guide.md): the explanations of
`finish` and `push` in chapter 5, and chapter 7.

## Rule 4: Arguments, output, and exit codes are a contract

A tool's arguments, output, and exit codes are a contract that the command
definitions and the document guards read. When a change alters one, change the
tool, the documents that call it, and the guards in the same PR. Change the
documents and the tool in an order that keeps both working while the PR is
open ([fixprguard_guide.md](../guides/fixprguard_guide.md), chapter 9).

The number and kind of child processes a tool starts are not part of the
contract, so a change that only starts fewer of them keeps the contract and
raises no protocol number. The following still are:

- **Results:** the change leaves the same results in the repository, its
  refs, and its files.
- **Network:** a change to the kind, form, count, or order of the commands
  that touch the network (`gh`, `git fetch`, `git push`, `git ls-remote`, and
  the like) changes the contract, because "Tool Execution Safety" in
  `CLAUDE.md` approves network operations by the kind of command. A read the
  change adds must not touch the network, a lazy fetch in a partial clone
  included. One exception: a change that only runs concurrently the read-only
  `gh` calls a subcommand already makes keeps the contract, as long as it
  keeps their targets, their form, and their count when every read succeeds;
  after one read fails, the reads running beside it may go on, so a failure
  may make more calls than before. The kind of command and what it reads stay
  the same, so the approval it falls under does not change.
- **Guards:** the change removes or reorders none of the tool's stop
  conditions, refusals, and re-reads, and starts nothing that can run code
  the repository controls (hooks, filters, fsmonitor) at a point where none
  ran before, or earlier than before.
  A change that does is a change to the guards, not to the kind of child
  process.

The reason is in [ADR-0014](../adr/0014-deterministic-checks-in-go.md).

A main-built tool is the exception to changing the tool and the documents in
the same PR. The procedures read the branch's documents, but the tool is
built from `origin/main`, so a PR that changes both cannot get a decision in
its own procedure. Merge the tool's change into `main` first, in a PR whose
tool keeps accepting the old form of the call that open branches still
write, or fails it on the safe side; change the documents in a later PR. The
reason is in [ADR-0014](../adr/0014-deterministic-checks-in-go.md).

The contract is written in `CLAUDE.md` ("Build Commands", "Test Commands",
"Development Notes"), in the "Guard tool" row of
[_context.md](../../../.claude/commands/_context.md), and in the guides of the
installed tools: [fixprguard_guide.md](../guides/fixprguard_guide.md),
[mergepr_guide.md](../guides/mergepr_guide.md),
[chief_architecture.md](../chief_architecture.md), and
[numreserve_guide.md](../guides/numreserve_guide.md). A main-built tool's
contract is in the comment at the top of the source of each subcommand
(`internal/decide/review_records.go`, `internal/decide/high_review.go`,
`internal/decide/adr_candidates.go`, `internal/decide/fixpr_route.go`,
`internal/decide/relay_inputs.go`, and `internal/decide/worktree_state.go`)
and at the top of its launcher script
(`.claude/commands/_lib/decide-launcher.sh`).

## Rule 5: Install tools from main; agents never install or build them

### Who installs

The user installs an installed tool from an up-to-date `main` checkout with
`make install-<name>`, and reinstalls it after a merge that changed the tool.
A PR that raises the protocol number of a tool is the exception to the
checkout: the user reinstalls that tool from the PR's branch before that PR's
`/runpr`
([fixprguard_guide.md](../guides/fixprguard_guide.md), chapter 3). The
documents and the tool compare versions with the `--protocol` number; the rule
for protocol numbers is in `CLAUDE.md`, "Protocol numbers".

### What agents do not do

An agent never installs or builds an installed tool. To build means to make a
binary that runs the tool, or to run the tool from source: `make
install-<name>`, `go install`, `go build ./cmd/<name>`, and `go run
./cmd/<name>` are builds. Compiling a tool's package for tests or lint
(`make test`, `make lint`, `go test`, `go vet`) is not.

### Development exception

To develop a tool, or to investigate one, an agent may build it from source and
run it, under three conditions:

1. It puts no built binary where `PATH` finds it, `$(go env GOPATH)/bin`
   included.
2. It does not use the run in place of the installed tool inside a procedure,
   such as `/fixpr`, `/runpr`, `/mergepr`, `/chief`, or `/mkreq`.
3. The run has no external side effect. A test, `--help`, and a run on local
   input or on a copy qualify. These do not: writing to the network or to
   GitHub, creating a record tag, typing into another agent's pane, and
   sending to an outside service (an LLM API included). A run
   that acts on shared state (chief's state directory, a Herdr workspace or
   pane, a worktree, `$(go env GOPATH)/bin`) is not a run on local input or on
   a copy.

The other rules of `CLAUDE.md`, "Tool Execution Safety", still apply inside
this exception.

### When a step needs a tool

Stop and ask the user in two situations: a step comes to a point where it
would install or build an installed tool, or a command fails because a tool is
missing or its number does not match.

A procedure that decides otherwise wins. Today this does:

- When a number does not match, `/fixpr`, `/runpr`, and `/mergepr` show two
  fixes and stop: reinstall the tool from `main` when the tool is old, or
  merge `origin/main` into the branch when the branch is old (`/runpr`'s
  "not a branch of this repository" step, `/fixpr`'s "A tool of another
  protocol" bullet, and the paragraph of `/mergepr` that follows the
  install step).

To ask, name the tool and the command the user runs, and say in which
checkout to run it. The command is normally `make install-<name>` in an
up-to-date `main` checkout; add that the user does not run it in the task's
worktree, which has the PR's branch checked out. Ask for the PR's branch only
when the work in progress is a PR that is not yet merged and that changes the
tool's `const Protocol` line; then the command is `make install-<name>` in
that PR's branch's checkout. A tool whose number is not being raised is
installed from `main` even when another tool's number is.

Where to continue after the user has installed the tool is decided by the
procedure, not by this document.

### Per-run tools

A per-run tool is not subject to this section.

### Main-built tools

A main-built tool is not subject to the rules above for installed tools. No
user installs it, and it carries no `--protocol` number: the procedure builds
it, at every call, from the resolved `origin/main` commit, so there is no
installed copy whose version could differ. The state check's later calls
of one review run use the commit its first call resolved
([decide-tool.md](../../../.claude/commands/_lib/decide-tool.md), "The
state check call").

An agent builds and runs a main-built tool inside a procedure only through
its launcher script, as
[decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) says: the
launcher is extracted from the resolved `origin/main` commit and run outside
the work tree. For a procedure, the agent never builds the tool from the work
tree, the branch, or another commit, and never runs another tool or script in
place of a failed call.

A launcher script meets five conditions:

1. It makes no decision.
2. It is extracted from the `origin/main` commit and runs outside the work
   tree.
3. It tells a build failure apart from the other failures.
4. Its other failures are the safe verdict.
5. A permanent Go test verifies these conditions, and the test is confirmed
   to fail when the launcher is broken.

To develop a main-built tool, or to investigate one, an agent may build the
work tree's copy and run it on tests or on local input, under the conditions
of the development exception above.

When `origin/main`'s tool cannot be built or is broken, every call fails the
same way, and no procedure can get a decision. The user fixes it by hand in a
PR and merges it with `/mergepr`.

### CI-only tools

A CI-only tool is not subject to this section. A GitHub Actions workflow runs
it from the checked-out tree, so no user installs it and no agent builds it for
a run. It carries no `--protocol` number either: there is no installed copy for
a document to disagree with.

### The permission layer

In Claude Code, `.claude/settings.json` denies `make install-*` and
`go install`. The denial is one layer of the guard; it does not allow a form
it does not match (`go build`, `go run`, or a spelling the rule does not
match). It also covers `go install` of an outside Go tool.

### Cloud sessions

In a cloud session an agent also installs or builds no installed tool. It
stops and asks the user, and the user runs the command in a local clone. A
main-built tool is built through its launcher there too; in a session with no
Go, the first call stops with a build failure.

### Links

- [CLAUDE.md](../../../CLAUDE.md), "Tool Execution Safety"
- [CLAUDE.md](../../../CLAUDE.md), "Protocol numbers"

## Not covered here

These rules live elsewhere:

- Protocol numbers: `CLAUDE.md`, "Protocol numbers".
- The scope of the chief exception: [ADR-0014](../adr/0014-deterministic-checks-in-go.md)
  and [ADR-0046](../adr/0046-chief-of-staff.md).
- Finding the range of an extension function in TypeScript:
  [ADR-0014](../adr/0014-deterministic-checks-in-go.md).
- Where to read an environment variable: [ADR-0024](../adr/0024-env-access-in-config.md).
- `context.Context` as the first argument and the like:
  [ADR-0019](../adr/0019-pipeline-component-interfaces.md).
