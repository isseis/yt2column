// Package main is the entry point of chief, the developer tool a Claude Code
// session drives to watch the Herdr workspaces of this repository, and to
// create a task's worktree and workspace from an issue and remove them once
// the task is done.
//
// The command line is `chief <subcommand> [flags] --protocol N`, the
// subcommands start, snapshot, tick, wait, send, relay, reset, detail,
// release, targets, create, and remove. Standard output is
// one JSON value. The exit code is 0 for a finished run (a decision not to
// send is a finished run), 1 for a failure of the tool, 2 for a wrong
// command line, and 3 for a refusal that did nothing: outside Herdr, another
// chief holds the lock, start has not run, --protocol does not match, or the
// state directory's base is missing.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/isseis/yt2column/internal/chief"
	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/signalrun"
)

// Exit codes. 2 is a usage error; Go's own exit 2 after a runtime panic
// writes no result, so a caller reading JSON tells them apart.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
	exitRefused = 3
)

// The subcommands this build knows.
const (
	cmdStart    = "start"
	cmdSnapshot = "snapshot"
	cmdTick     = "tick"
	cmdWait     = "wait"
	cmdSend     = "send"
	cmdRelay    = "relay"
	cmdReset    = "reset"
	cmdDetail   = "detail"
	cmdRelease  = "release"
	cmdTargets  = "targets"
	cmdCreate   = "create"
	cmdRemove   = "remove"
	// The staff subcommands, which a staff session calls in its own pane;
	// they need no chief session.
	cmdStaffStart   = "staff-start"
	cmdStaffNext    = "staff-next"
	cmdStaffRelease = "staff-release"
)

// The flags.
const (
	flagProtocol  = "--protocol"
	flagWorkspace = "--workspace"
	flagCommand   = "--command"
	flagIssue     = "--issue"
	flagPR        = "--pr"
	flagItem      = "--item"
	flagCheck     = "--check"
	flagAnswer    = "--answer"
	flagSince     = "--since"
	flagTimeout   = "--timeout"
)

// subcommandFlags lists each subcommand's required and optional flags.
var subcommandFlags = map[string]struct{ required, optional []string }{
	cmdStart:    {required: []string{flagProtocol}},
	cmdSnapshot: {required: []string{flagProtocol}},
	cmdTick:     {required: []string{flagProtocol}},
	cmdWait:     {required: []string{flagProtocol, flagSince}, optional: []string{flagTimeout}},
	cmdSend:     {required: []string{flagProtocol, flagWorkspace, flagCommand}, optional: []string{flagIssue, flagPR, flagItem}},
	cmdRelay:    {required: []string{flagProtocol, flagWorkspace, flagCheck, flagAnswer}},
	cmdReset:    {required: []string{flagProtocol, flagWorkspace, flagCheck}},
	cmdDetail:   {required: []string{flagProtocol, flagWorkspace}},
	cmdRelease:  {required: []string{flagProtocol, flagWorkspace}},
	// targets and create take --issue as text: the tool checks its form and
	// answers a number of another form with issue_form, not a usage error.
	cmdTargets: {required: []string{flagProtocol, flagIssue}},
	cmdCreate:  {required: []string{flagProtocol, flagIssue}},
	cmdRemove:  {required: []string{flagProtocol, flagWorkspace}},
	// staff-start takes --pr as a PR number, checked before anything is
	// read: a number of another form is a usage error.
	cmdStaffStart:   {required: []string{flagProtocol, flagPR}},
	cmdStaffNext:    {required: []string{flagProtocol}},
	cmdStaffRelease: {required: []string{flagProtocol}},
}

var errUsage = errors.New("usage: chief start|snapshot|tick --protocol N | " +
	"wait --since B [--timeout S] --protocol N | " +
	"send --workspace W --command K [--issue N|--pr N|--item I] --protocol N | " +
	"relay --workspace W --check C --answer 1=N --protocol N | " +
	"reset --workspace W --check C --protocol N | " +
	"detail --workspace W --protocol N | release --workspace W --protocol N | " +
	"targets --issue N --protocol N | create --issue N --protocol N | " +
	"remove --workspace W --protocol N | " +
	"staff-start --pr N --protocol N | staff-next --protocol N | staff-release --protocol N")

func main() {
	os.Exit(signalrun.Run(func(ctx context.Context) int {
		env := chief.ReadEnv(os.LookupEnv)
		// A working directory that cannot be read stays empty, which
		// ResolveOwner reports as a failure of the tool.
		env.WorkDir, _ = os.Getwd()
		env.PPID = int64(os.Getppid())
		return run(ctx, os.Args[1:], env, os.Environ(), func(o cmdrunner.Options) cmdrunner.Runner { return cmdrunner.NewOS(o) }, time.Now, chief.SleepContext, os.Stdout, os.Stderr)
	}))
}

// result is the JSON of a run that is not a snapshot.
type result struct {
	Protocol int    `json:"protocol"`
	Outcome  string `json:"outcome"`
	Reason   string `json:"reason,omitempty"`
	// Detail names the kind of a not_staff_pane refusal.
	Detail   string `json:"detail,omitempty"`
	Message  string `json:"message,omitempty"`
	StateDir string `json:"state_dir,omitempty"`
	TookOver bool   `json:"took_over,omitempty"`
	// Removed counts the notice, round, and observation records of finished
	// sessions that start removed.
	Removed int `json:"removed_session_records,omitempty"`
	// Stopped counts the workspaces' sends found without an end, each of
	// which stopped its workspace; RemovedSends the send and detail records
	// removed.
	Stopped      int `json:"stopped_sends,omitempty"`
	RemovedSends int `json:"removed_sends,omitempty"`
}

// parse returns the subcommand and its flags. Contract: every flag is one of
// the subcommand's, given once with a value, and every required flag is
// given; anything else is a usage error. The protocol is returned as text: a
// mismatch is a refusal, not a usage error.
func parse(args []string) (subcommand string, flags map[string]string, err error) {
	if len(args) == 0 {
		return "", nil, errUsage
	}
	spec, ok := subcommandFlags[args[0]]
	if !ok {
		return "", nil, fmt.Errorf("%w: unknown subcommand %q", errUsage, args[0])
	}
	rest := args[1:]
	if len(rest)%2 != 0 {
		return "", nil, errUsage
	}
	flags = map[string]string{}
	for i := 0; i+1 < len(rest); i += 2 {
		name, value := rest[i], rest[i+1]
		if !slices.Contains(spec.required, name) && !slices.Contains(spec.optional, name) {
			return "", nil, fmt.Errorf("%w: %s does not take %q", errUsage, args[0], name)
		}
		if _, dup := flags[name]; dup {
			return "", nil, fmt.Errorf("%w: %s given twice", errUsage, name)
		}
		flags[name] = value
	}
	for _, name := range spec.required {
		if _, ok := flags[name]; !ok {
			return "", nil, fmt.Errorf("%w: %s needs %s", errUsage, args[0], name)
		}
	}
	return args[0], flags, nil
}

// run is the whole tool. env, environ, the runner factory, and the clock are
// passed in, so a test runs it without a real Herdr, git, gh, or home.
func run(ctx context.Context, args []string, env chief.Env, environ []string, factory chief.RunnerFactory, now func() time.Time, sleep func(context.Context, time.Duration) error, stdout, stderr io.Writer) int {
	subcommand, flags, err := parse(args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "chief:", err)
		return exitUsage
	}
	protocol := flags[flagProtocol]
	refuse := func(reason, message string) int {
		return write(stdout, stderr, result{Protocol: chief.Protocol, Outcome: "refused", Reason: reason, Message: message}, exitRefused)
	}
	fail := func(err error) int {
		return write(stdout, stderr, result{Protocol: chief.Protocol, Outcome: "failed", Message: chief.Sanitize(err.Error())}, exitFailure)
	}
	if protocol != strconv.Itoa(chief.Protocol) {
		return refuse("protocol_mismatch", fmt.Sprintf("this chief speaks protocol %d, not %s; reinstall it", chief.Protocol, chief.Sanitize(protocol)))
	}
	// A malformed request is a usage error, found before anything is read.
	// The protocol comes first: a definition of another protocol may write
	// a request this one refuses, and it must be told to reinstall.
	req, err := parseRequests(subcommand, flags)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "chief:", err)
		return exitUsage
	}
	// Outside Herdr nothing is read: no file, no command.
	if env.PaneID == "" {
		return refuse("not_in_herdr", "chief runs only in a Herdr pane")
	}
	base, err := chief.StateBase(env)
	if err != nil {
		return refuse("no_state_base", err.Error())
	}
	store, err := chief.OpenStore(base)
	switch {
	case errors.Is(err, chief.ErrNoStateBase):
		return refuse("no_state_base", err.Error())
	case err != nil:
		return fail(err)
	}
	cmds := chief.NewCommands(factory, environ)
	if isStaff(subcommand) {
		deps := chief.Deps{Env: env, Cmds: cmds, Store: store, Now: now, Sleep: sleep}
		return runStaff(ctx, subcommand, req, deps, stdout, stderr, refuse, fail)
	}
	owner, err := chief.ResolveOwner(ctx, cmds, env)
	switch {
	case errors.Is(err, chief.ErrNoSession):
		return refuse("no_session", err.Error())
	case errors.Is(err, chief.ErrPaneMismatch):
		return refuse("pane_mismatch", chief.Sanitize(err.Error()))
	case err != nil:
		return fail(err)
	}
	if subcommand == cmdStart {
		return runStart(ctx, stdout, stderr, store, cmds, owner, now, refuse, fail)
	}
	if code, ok := requireOwner(store, owner, refuse, fail); !ok {
		return code
	}
	deps := chief.Deps{Env: env, Cmds: cmds, Store: store, Now: now, Sleep: sleep}
	out, err := dispatch(ctx, subcommand, flags, req, deps, owner)
	switch {
	case errors.Is(err, chief.ErrWaitTimeout):
		return write(stdout, stderr, result{Protocol: chief.Protocol, Outcome: "timeout", Message: err.Error()}, exitFailure)
	case err != nil:
		// A wait that runs on can find the lock taken over by another
		// session; that is a refusal, as at the start of any subcommand.
		if code, refused := refuseOwner(err, refuse); refused {
			return code
		}
		return fail(err)
	}
	return write(stdout, stderr, out, exitOK)
}

// requests are the validated requests of the subcommands that take one.
type requests struct {
	send  chief.SendRequest
	relay chief.RelayRequest
	reset chief.OfferedResetRequest
	wait  chief.WaitRequest
	pr    fixprguard.PRNumber
}

// parseRequests validates the request of a subcommand that takes one; the
// other subcommands have none and pass.
func parseRequests(subcommand string, flags map[string]string) (requests, error) {
	var req requests
	var err error
	switch subcommand {
	case cmdSend:
		req.send, err = chief.ParseSendRequest(flags[flagWorkspace], flags[flagCommand], flags[flagIssue], flags[flagPR], flags[flagItem])
	case cmdRelay:
		req.relay, err = chief.ParseRelayRequest(flags[flagWorkspace], flags[flagCheck], flags[flagAnswer])
	case cmdReset:
		req.reset, err = chief.ParseOfferedResetRequest(flags[flagWorkspace], flags[flagCheck])
	case cmdWait:
		req.wait, err = chief.ParseWaitRequest(flags[flagSince], flags[flagTimeout])
	case cmdStaffStart:
		req.pr, err = fixprguard.ParsePRNumber(flags[flagPR])
	}
	return req, err
}

// dispatch runs a subcommand other than start, once its caller is known to
// own the lock, and returns its output.
func dispatch(ctx context.Context, subcommand string, flags map[string]string, req requests, deps chief.Deps, owner chief.Owner) (any, error) {
	switch subcommand {
	case cmdSnapshot:
		snap, err := chief.TakeSnapshot(ctx, deps, owner)
		return snap.Output(), err
	case cmdTick:
		out, err := chief.Tick(ctx, deps, owner)
		return out.Output(), err
	case cmdWait:
		out, err := chief.Wait(ctx, deps, owner, req.wait)
		return out.Output(), err
	case cmdSend:
		out, err := chief.Send(ctx, deps, owner, req.send)
		return out.Output(), err
	case cmdRelay:
		out, err := chief.Relay(ctx, deps, req.relay)
		return out.Output(), err
	case cmdReset:
		out, err := chief.SendOfferedReset(ctx, deps, owner, req.reset)
		return out.Output(), err
	case cmdDetail:
		out, err := chief.Detail(ctx, deps, flags[flagWorkspace])
		return out.Output(), err
	case cmdRelease:
		out, err := chief.Release(ctx, deps, flags[flagWorkspace])
		return out.Output(), err
	case cmdTargets:
		out, err := chief.Targets(ctx, deps, flags[flagIssue])
		return out.Output(), err
	case cmdCreate:
		out, err := chief.Create(ctx, deps, flags[flagIssue])
		return out.Output(), err
	case cmdRemove:
		out, err := chief.Remove(ctx, deps, flags[flagWorkspace])
		return out.Output(), err
	default:
		return nil, errUsage
	}
}

// isStaff reports whether subcommand is one of the staff subcommands.
func isStaff(subcommand string) bool {
	return subcommand == cmdStaffStart || subcommand == cmdStaffNext || subcommand == cmdStaffRelease
}

// runStaff runs a staff subcommand. Contract: it reads no chief lock and
// resolves no chief session; a caller the ancestry check does not pass is
// refused as not_staff_pane with the check's kind, and a staff-next already
// running for the worktree as staff_next_running, with exit code 3.
func runStaff(ctx context.Context, subcommand string, req requests, deps chief.Deps, stdout, stderr io.Writer, refuse func(string, string) int, fail func(error) int) int {
	var out any
	var err error
	switch subcommand {
	case cmdStaffStart:
		var o chief.StaffStartOutcome
		o, err = chief.StaffStart(ctx, deps, req.pr)
		out = o.Output()
	case cmdStaffNext:
		var o chief.StaffNextOutcome
		o, err = chief.StaffNext(ctx, deps)
		out = o.Output()
	default:
		var o chief.StaffReleaseOutcome
		o, err = chief.StaffRelease(ctx, deps)
		out = o.Output()
	}
	if detail, ok := chief.StaffRefusal(err); ok {
		return write(stdout, stderr, result{Protocol: chief.Protocol, Outcome: "refused", Reason: "not_staff_pane", Detail: detail, Message: chief.Sanitize(err.Error())}, exitRefused)
	}
	switch {
	case errors.Is(err, chief.ErrStaffNextRunning):
		return refuse("staff_next_running", err.Error())
	case err != nil:
		return fail(err)
	}
	return write(stdout, stderr, out, exitOK)
}

// requireOwner refuses a subcommand other than start when start has not run
// in this session or the caller is not the lock's owner.
func requireOwner(store chief.Store, owner chief.Owner, refuse func(string, string) int, fail func(error) int) (int, bool) {
	err := store.Require(owner)
	if err == nil {
		return 0, true
	}
	if code, refused := refuseOwner(err, refuse); refused {
		return code, false
	}
	return fail(err), false
}

// refuseOwner refuses for an error that says the caller does not own the
// lock: start has not run, another session owns it, or it cannot be read.
func refuseOwner(err error, refuse func(string, string) int) (int, bool) {
	switch {
	case errors.Is(err, chief.ErrNotStarted):
		return refuse("not_started", err.Error()), true
	case errors.Is(err, chief.ErrNotOwner):
		return refuse("not_owner", err.Error()), true
	case errors.Is(err, chief.ErrLockUnverifiable):
		return refuse("lock_unverifiable", err.Error()), true
	default:
		return 0, false
	}
}

func runStart(ctx context.Context, stdout, stderr io.Writer, store chief.Store, cmds chief.Commands, owner chief.Owner, now func() time.Time, refuse func(string, string) int, fail func(error) int) int {
	res, err := store.Start(ctx, chief.NewHerdr(cmds), owner, now())
	switch {
	case errors.Is(err, chief.ErrLockHeld):
		return refuse("lock_held", err.Error())
	case errors.Is(err, chief.ErrLockUnverifiable):
		return refuse("lock_unverifiable", err.Error())
	case err != nil:
		return fail(err)
	}
	out := result{Protocol: chief.Protocol, Outcome: "started", StateDir: store.Dir(), TookOver: res.TookOver, Removed: res.Removed, Stopped: res.Stopped, RemovedSends: res.RemovedSends}
	if res.CleanupError != nil {
		out.Message = "a record could not be settled or removed: " + chief.Sanitize(res.CleanupError.Error())
	}
	return write(stdout, stderr, out, exitOK)
}

// write prints v as one JSON line and returns code, or exitFailure when the
// output cannot be written.
func write(stdout, stderr io.Writer, v any, code int) int {
	data, err := json.Marshal(v)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "chief:", err)
		return exitFailure
	}
	if _, err := stdout.Write(append(data, '\n')); err != nil {
		_, _ = fmt.Fprintln(stderr, "chief: write the result:", err)
		return exitFailure
	}
	return code
}
