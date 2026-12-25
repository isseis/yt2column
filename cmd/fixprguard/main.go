// Package main is the entry point of fixprguard, the guard tool /fixpr and
// /runpr call for every decision that must not depend on a session's reading
// of untrusted text: which review threads are trusted, which changes are in
// scope, whether the git state still matches the baseline, and the guarded
// commit, push and GitHub writes.
//
// Every subcommand takes the state it compares with from its arguments: a
// baseline or a token the caller passes, or a record file in the git directory
// whose digest an argument carries. Standard output is JSON (fence prints the
// fenced block itself) and carries the protocol number; a one-line diagnostic
// goes to standard error. The exit code is 0 to continue, 1 to stop (the
// output's stop field names why), 2 for a usage error, and 3 when inspect,
// relay-prompt, or relay-changes needs the user's answer.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// Exit codes.
const (
	exitContinue = 0
	exitStop     = 1
	exitUsage    = 2
	exitAsk      = 3
)

const (
	// ghMaxOutput is above the 16 MiB response cap the library enforces, so an
	// oversized response is rejected by that check, not cut short here.
	ghMaxOutput = 32 << 20
	// gitMaxOutput caps git's output; Worktree needs a cap so truncated output
	// cannot hide a change, and over it the run stops.
	gitMaxOutput = 64 << 20
	// makeMaxOutput caps a build check's output, which comes from code the
	// round may have changed; over it the target counts as failed without
	// output. Only the tail of a failed target is reported.
	makeMaxOutput = 64 << 20
	// waitDelay bounds the wait for a cancelled command's pipes.
	waitDelay = 10 * time.Second
	// maxFenceInput caps the file fence reads.
	maxFenceInput = 16 << 20
)

// The subcommands.
const (
	cmdHead    = "head"
	cmdList    = "list"
	cmdBegin   = "begin"
	cmdFence   = "fence"
	cmdInspect = "inspect"
	cmdFinish  = "finish"
	cmdPush    = "push"
	// cmdReviewBegin, cmdReviewCheck and cmdReviewPush serve /runpr's merge
	// gate: review-begin takes a baseline of its own kind at the pushed HEAD,
	// and review-check and review-push compare the git state with it and push
	// the commits made after it.
	cmdReviewBegin = "review-begin"
	cmdReviewCheck = "review-check"
	cmdReviewPush  = "review-push"
	cmdReply       = "reply"
	cmdEditPR      = "edit-pr"
	cmdAppendPR    = "append-pr"

	cmdInteractionLimits = "interaction-limits"
	cmdReviewState       = "review-state"
	cmdMentions          = "mentions"
	cmdCIChecks          = "ci-checks"
	// cmdPRState reads the items its --read flags name in one run, each as
	// the standalone subcommand of the same name does.
	cmdPRState = "pr-state"
	// cmdWait reads the items of one target every round, as pr-state does,
	// until a round gives a reason to return or the call's limit passes.
	cmdWait = "wait"

	// The relay review's subcommands (/relayreview).
	cmdRelayCheck   = "relay-check"
	cmdRelayPrompt  = "relay-prompt"
	cmdRelayTake    = "relay-take"
	cmdRelayChanges = "relay-changes"
	cmdRelayFinish  = "relay-finish"
	cmdRelayRecord  = "relay-record"
	cmdRelayPush    = "relay-push"
	cmdRelaySection = "relay-section"
)

// The flags.
const (
	flagProtocol    = "protocol"
	flagReviewer    = "reviewer"
	flagAccept      = "accept"
	flagBaseline    = "baseline"
	flagThread      = "thread"
	flagJudgedSet   = "judged-set"
	flagCommit      = "commit"
	flagThreadID    = "thread-id"
	flagCommentID   = "comment-id"
	flagFingerprint = "fingerprint"
	flagBodyFile    = "body-file"
	flagTitleFile   = "title-file"
	flagProfile     = "profile"
	flagRequest     = "request"
	flagObservedBot = "observed-bot"
	flagHead        = "head"
	// flagRead names an item pr-state reads; flagReview and
	// flagReviewRequest give one review-state row's PROFILE=LOGIN and its
	// PROFILE=TEXT request texts.
	flagRead          = "read"
	flagReview        = "review"
	flagReviewRequest = "review-request"

	flagInputs          = "inputs"
	flagAnswers         = "answers"
	flagMaterial        = "material"
	flagAcceptOpen      = "accept-open"
	flagFindingsOut     = "findings-out"
	flagToken           = "token"
	flagResultDigest    = "result-digest"
	flagFix             = "fix"
	flagAcceptExecution = "accept-execution"
	flagMessageFile     = "message-file"
	flagNecessary       = "necessary"
	flagOptional        = "optional"
	flagRejected        = "rejected"
	flagUnverified      = "unverified"
	flagFixed           = "fixed"
	flagSectionFile     = "section-file"
	flagCorrectionFile  = "correction-file"
	flagExpectHead      = "expect-head"
	flagCheck           = "check"

	// wait's flags: the target, whether the call starts a wait or continues
	// one with a token, and the caller's lists and posted request ID.
	flagFor           = "for"
	flagStart         = "start"
	flagResume        = "resume"
	flagKnownThreads  = "known-threads"
	flagWaitingRows   = "waiting-rows"
	flagApprovedURLs  = "approved-urls"
	flagPostedRequest = "posted-request"
)

// positional says what positional argument a subcommand takes.
type positional int

const (
	argNone       positional = iota
	argOptionalPR            // a PR number; the current branch's PR when omitted
	argRequiredPR
	argFile
	argPRAndToken // relay-take: the PR, then the take token
)

// spec declares a subcommand's flags, the ones it requires (--protocol is
// always required), its positional argument, and whether it runs gh.
type spec struct {
	flags    []string
	required []string
	arg      positional
	usesGH   bool
}

var specs = map[string]spec{
	cmdHead:    {arg: argOptionalPR, usesGH: true},
	cmdList:    {flags: []string{flagReviewer}, required: []string{flagReviewer}, arg: argOptionalPR, usesGH: true},
	cmdBegin:   {flags: []string{flagReviewer, flagAccept}, required: []string{flagReviewer}, arg: argOptionalPR, usesGH: true},
	cmdFence:   {arg: argFile},
	cmdInspect: {flags: []string{flagReviewer, flagBaseline, flagThread}, required: []string{flagReviewer, flagBaseline}, arg: argOptionalPR, usesGH: true},
	cmdFinish:  {flags: []string{flagBaseline, flagJudgedSet, flagBodyFile}, required: []string{flagBaseline, flagJudgedSet}, arg: argRequiredPR},
	cmdPush:    {flags: []string{flagBaseline, flagCommit}, required: []string{flagBaseline, flagCommit}},
	// review-begin judges no thread, so it takes no --reviewer; it runs gh
	// for the fork check. review-check and review-push run no gh.
	cmdReviewBegin: {arg: argOptionalPR, usesGH: true},
	cmdReviewCheck: {flags: []string{flagBaseline}, required: []string{flagBaseline}},
	cmdReviewPush:  {flags: []string{flagBaseline}, required: []string{flagBaseline}},
	cmdReply: {
		flags:    []string{flagReviewer, flagThreadID, flagCommentID, flagFingerprint, flagBodyFile, flagAccept},
		required: []string{flagReviewer, flagThreadID, flagCommentID, flagFingerprint, flagBodyFile},
		arg:      argOptionalPR,
		usesGH:   true,
	},
	cmdEditPR:   {flags: []string{flagTitleFile, flagBodyFile}, required: []string{flagTitleFile, flagBodyFile}, arg: argOptionalPR, usesGH: true},
	cmdAppendPR: {flags: []string{flagBodyFile}, required: []string{flagBodyFile}, arg: argOptionalPR, usesGH: true},
	// interaction-limits reads only; it judges no thread, so it takes no
	// --reviewer, and /runpr always names the PR.
	cmdInteractionLimits: {arg: argRequiredPR, usesGH: true},
	// review-state reads the state of the latest review request comment (and
	// for sourcery, any automatic check run on head). It judges no thread,
	// takes one --profile and one --reviewer, and one or more --request values.
	cmdReviewState: {
		flags:    []string{flagProfile, flagReviewer, flagRequest},
		required: []string{flagProfile, flagReviewer, flagRequest},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	// mentions scans conversation comments, line comments, and PR reviews for
	// rejected mentions outside observed status posts and manual requests.
	cmdMentions: {
		flags:    []string{flagObservedBot, flagRequest},
		required: []string{flagObservedBot, flagRequest},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	// ci-checks reads GitHub Actions check suites on the PR head commit.
	cmdCIChecks: {
		flags:  []string{flagHead},
		arg:    argRequiredPR,
		usesGH: true,
	},
	// pr-state reads several of the subcommands above in one run; which
	// value flags it requires depends on its --read items, which
	// prStateItemsOf checks after parse.
	cmdPRState: {
		flags:    []string{flagRead, flagObservedBot, flagRequest, flagReview, flagReviewRequest, flagReviewer, flagHead},
		required: []string{flagRead},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	// wait reads the items of its --for target; which flags it requires and
	// refuses depends on the target and on --start or --resume, which
	// waitTargetOf checks after parse.
	cmdWait: {
		flags: []string{
			flagFor, flagStart, flagResume, flagHead, flagReviewer, flagObservedBot, flagRequest, flagReview,
			flagReviewRequest, flagKnownThreads, flagWaitingRows, flagApprovedURLs, flagPostedRequest,
		},
		required: []string{flagFor},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	cmdRelayCheck: {arg: argRequiredPR, usesGH: true},
	cmdRelayPrompt: {
		flags:    []string{flagInputs, flagAnswers, flagMaterial, flagAcceptOpen},
		required: []string{flagInputs, flagAnswers, flagMaterial},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	cmdRelayTake: {flags: []string{flagFindingsOut}, required: []string{flagFindingsOut}, arg: argPRAndToken, usesGH: true},
	cmdRelayChanges: {
		flags:    []string{flagToken, flagResultDigest, flagFix},
		required: []string{flagToken, flagResultDigest, flagFix},
		arg:      argRequiredPR,
	},
	cmdRelayFinish: {
		flags:    []string{flagToken, flagResultDigest, flagFix, flagJudgedSet, flagAcceptExecution, flagMessageFile},
		required: []string{flagToken, flagResultDigest, flagFix, flagJudgedSet, flagMessageFile},
		arg:      argRequiredPR,
	},
	cmdRelayRecord: {
		flags:    []string{flagToken, flagResultDigest, flagNecessary, flagOptional, flagRejected, flagUnverified, flagFixed},
		required: []string{flagToken, flagResultDigest, flagNecessary, flagOptional, flagRejected, flagUnverified, flagFixed},
		arg:      argRequiredPR,
	},
	cmdRelayPush: {
		flags:    []string{flagToken, flagResultDigest, flagCommit},
		required: []string{flagToken, flagResultDigest, flagCommit},
		arg:      argRequiredPR,
		usesGH:   true,
	},
	cmdRelaySection: {
		flags:    []string{flagToken, flagResultDigest, flagSectionFile, flagCorrectionFile, flagExpectHead, flagCheck},
		required: []string{flagToken, flagResultDigest, flagSectionFile, flagExpectHead},
		arg:      argRequiredPR,
		usesGH:   true,
	},
}

// ghTargetVariables point gh at another repository or host than the work
// tree's; with either set, the tool would judge one repository's threads and
// change another's files.
var ghTargetVariables = []string{"GH_REPO", "GH_HOST"}

var (
	errUsage     = errors.New("usage")
	errFlagTwice = errors.New("flag given twice")
)

// guidePath is where the parse diagnostic points for the usage.
const guidePath = "docs/dev/guides/fixprguard_guide.md"

// env is what a run reaches outside the process; tests replace each part.
type env struct {
	dir       fixprguard.WorktreeDir
	gh        cmdrunner.InputRunner
	git       cmdrunner.Runner
	gitList   cmdrunner.Runner
	make      cmdrunner.Runner
	stdout    io.Writer
	stderr    io.Writer
	rand      io.Reader
	lookupEnv func(string) (string, bool)
	// prStateLimit bounds one pr-state run. It is never read from the
	// environment: osEnv sets the constant, and only tests a shorter one.
	prStateLimit time.Duration
	// waitCallLimit bounds one wait call, and clock is the time wait reads
	// and waits on. Neither is read from the environment: osEnv sets the
	// constant and the system clock, and only tests others.
	waitCallLimit time.Duration
	clock         waitClock
}

// waitClock is the time wait counts and waits on. now gives the wall-clock
// time with its monotonic reading; sleep waits d, but returns at deadline
// or when ctx is done if either comes first; readContext is ctx bounded by
// the time left until deadline, which every read of a round runs under.
type waitClock interface {
	now() time.Time
	sleep(ctx context.Context, d time.Duration, deadline time.Time)
	readContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc)
}

// systemClock is the waitClock of a real run.
type systemClock struct{}

func (systemClock) now() time.Time { return time.Now() }

func (c systemClock) sleep(ctx context.Context, d time.Duration, deadline time.Time) {
	d = min(d, deadline.Sub(c.now()))
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (c systemClock) readContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, deadline.Sub(c.now()))
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], osEnv()))
}

// osEnv runs every command with an output cap and without the inherited
// GIT_* variables: gh and the make targets start git too, and GIT_DIR or
// GIT_WORK_TREE would point it at another repository than the one the tool
// checks and pushes. The git that lists ignored files also fails on any
// standard error output: git skips an unreadable directory with only a
// warning there.
func osEnv() env {
	gitEnv := cmdrunner.GitEnv(os.Environ())
	return env{
		dir:       fixprguard.CurrentDir(),
		gh:        cmdrunner.NewOS(cmdrunner.Options{MaxOutput: ghMaxOutput, WaitDelay: waitDelay, Env: gitEnv}),
		git:       cmdrunner.NewOS(cmdrunner.Options{MaxOutput: gitMaxOutput, WaitDelay: waitDelay, Env: gitEnv}),
		gitList:   cmdrunner.NewOS(cmdrunner.Options{MaxOutput: gitMaxOutput, WaitDelay: waitDelay, Env: gitEnv, StderrIsFailure: true}),
		make:      cmdrunner.NewOS(cmdrunner.Options{MaxOutput: makeMaxOutput, WaitDelay: waitDelay, Env: gitEnv}),
		stdout:    os.Stdout,
		stderr:    os.Stderr,
		rand:      rand.Reader,
		lookupEnv: os.LookupEnv,

		prStateLimit:  prStateLimit,
		waitCallLimit: waitCallLimit,
		clock:         systemClock{},
	}
}

// invocation is a parsed command line. Flag values are still raw strings;
// execute checks each against its grammar.
type invocation struct {
	name   string
	values map[string]string
	multi  map[string][]string
	arg    string
	// arg2 is the second positional argument, of the subcommands that take
	// two (relay-take's token).
	arg2 string
}

// multiFlags are the flags that may be given more than once; each collects
// every value in order. --reviewer is one of them: a name given twice is
// refused by fixprguard.ParseReviewers, not here, so the one check of the
// list covers both the command line and the documents' guard.
var multiFlags = map[string]struct{}{
	flagAccept:        {},
	flagThread:        {},
	flagReviewer:      {},
	flagRequest:       {},
	flagObservedBot:   {},
	flagAcceptOpen:    {},
	flagFix:           {},
	flagFixed:         {},
	flagRead:          {},
	flagReview:        {},
	flagReviewRequest: {},
}

// boolFlags are the flags that take no value: given, they hold "true".
var boolFlags = map[string]struct{}{flagCheck: {}, flagStart: {}}

// flagValue stores one flag of an invocation. A multi flag (multiFlags)
// collects every value; any other flag given twice is an error, so a later
// value cannot silently replace an earlier one.
type flagValue struct {
	inv   *invocation
	name  string
	multi bool
}

func (f flagValue) String() string { return "" }

// boolFlagValue is a flag of boolFlags: it takes no value on the command
// line, and the only value it accepts is the one flag passes for none.
type boolFlagValue struct{ flagValue }

func (boolFlagValue) IsBoolFlag() bool { return true }

func (f boolFlagValue) Set(s string) error {
	if s != "true" {
		return fmt.Errorf("%w: --%s takes no value", errUsage, f.name)
	}
	return f.flagValue.Set(s)
}

func (f flagValue) Set(s string) error {
	if f.multi {
		f.inv.multi[f.name] = append(f.inv.multi[f.name], s)
		return nil
	}
	if _, dup := f.inv.values[f.name]; dup {
		return fmt.Errorf("%w: --%s", errFlagTwice, f.name)
	}
	f.inv.values[f.name] = s
	return nil
}

// parse checks the command line's shape: a known subcommand, only its own
// flags, the required flags present, the positional argument it takes, and
// --protocol equal to this binary's. Values are checked by execute.
func parse(args []string) (invocation, error) {
	if len(args) == 0 {
		return invocation{}, errUsage
	}
	sp, ok := specs[args[0]]
	if !ok {
		return invocation{}, errUsage
	}
	inv := invocation{name: args[0], values: map[string]string{}, multi: map[string][]string{}}
	flags := flag.NewFlagSet(inv.name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range append([]string{flagProtocol}, sp.flags...) {
		_, multi := multiFlags[name]
		value := flagValue{inv: &inv, name: name, multi: multi}
		if _, ok := boolFlags[name]; ok {
			flags.Var(boolFlagValue{value}, name, "")
			continue
		}
		flags.Var(value, name, "")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return invocation{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	// A required flag is present when it has a value, single or collected.
	for _, name := range append([]string{flagProtocol}, sp.required...) {
		_, single := inv.values[name]
		if !single && len(inv.multi[name]) == 0 {
			return invocation{}, fmt.Errorf("%w: --%s is required", errUsage, name)
		}
	}
	if inv.values[flagProtocol] != strconv.Itoa(fixprguard.Protocol) {
		return invocation{}, fmt.Errorf("%w: --protocol does not match this binary's %d", errUsage, fixprguard.Protocol)
	}
	if err := readPositional(sp.arg, flags.Args(), &inv); err != nil {
		return invocation{}, err
	}
	return inv, nil
}

// readPositional reads the positional arguments of kind into inv. An empty
// argument is not an omitted one: it is refused, not read as the current
// branch's PR.
func readPositional(kind positional, args []string, inv *invocation) error {
	var want []*string
	switch kind {
	case argNone:
	case argOptionalPR, argRequiredPR, argFile:
		want = []*string{&inv.arg}
	case argPRAndToken:
		want = []*string{&inv.arg, &inv.arg2}
	}
	// The error carries a detail, so the bare usage diagnostic is left to
	// an empty command line and an unknown subcommand: a tool older than a
	// subcommand gives only that one for the subcommand's call.
	if len(args) > len(want) || (kind != argOptionalPR && len(args) != len(want)) {
		return fmt.Errorf("%w: positional arguments", errUsage)
	}
	if slices.Contains(args, "") {
		return fmt.Errorf("%w: empty argument", errUsage)
	}
	for i, a := range args {
		*want[i] = a
	}
	return nil
}

// run parses args, runs the subcommand, writes its output, and returns the
// exit code.
func run(ctx context.Context, args []string, e env) int {
	inv, err := parse(args)
	if err != nil {
		_, _ = fmt.Fprintf(e.stderr, "fixprguard: %v (see %s)\n", err, guidePath)
		return exitUsage
	}
	out, code, err := execute(ctx, inv, e)
	if err != nil {
		return stop(e, err)
	}
	if text, ok := out.(string); ok {
		_, _ = io.WriteString(e.stdout, text)
		return code
	}
	data, err := encode(out)
	if err != nil {
		return stop(e, err)
	}
	_, _ = e.stdout.Write(data)
	return code
}

// stop reports err: a usage error (a value outside its grammar, a text file
// reply, edit-pr or append-pr refuses, a body file finish refuses, or an
// appended PR body over the size cap) exits 2 with the diagnostic only; any
// other error (ErrCurrentBodyMention included) exits 1 with the stop output.
// A reply that may have been posted is a stop whatever it wraps, so the caller
// does not post it again.
func stop(e env, err error) int {
	_, _ = fmt.Fprintln(e.stderr, "fixprguard:", err)
	if !errors.Is(err, fixprguard.ErrReplyNotResolved) &&
		(errors.Is(err, fixprguard.ErrInvalidInput) || errors.Is(err, errUsage)) {
		return exitUsage
	}
	data, encErr := encode(stopOutput(err))
	if encErr != nil {
		data, _ = encode(stopReport{Protocol: fixprguard.Protocol, Stop: fixprguard.StopFailed})
	}
	_, _ = e.stdout.Write(data)
	return exitStop
}

// stopReport is the output of a subcommand that stopped. The details are set
// only for the stop kinds that carry them.
type stopReport struct {
	Protocol int                       `json:"protocol"`
	Stop     string                    `json:"stop"`
	Parts    []string                  `json:"parts,omitempty"`
	Changes  []fixprguard.ScopedChange `json:"changes,omitempty"`
	Stage    string                    `json:"stage,omitempty"`
	// Output is the fenced tail of a failed build check's output: text from
	// code the round may have changed.
	Output string `json:"output,omitempty"`
	// Baseline is the checked baseline record's baseline, on a relay review's
	// git-state-changed, for the record comparison of the guide's 8.1.
	Baseline *fixprguard.Baseline `json:"baseline,omitempty"`
	// Rule names the rule a rejected result file broke (result-rejected).
	Rule fixprguard.RelayRejection `json:"rule,omitempty"`
}

func stopOutput(err error) stopReport {
	report := stopReport{Protocol: fixprguard.Protocol, Stop: fixprguard.StopKind(err)}
	if stateErr, ok := errors.AsType[*fixprguard.GitStateError](err); ok {
		report.Parts = stateErr.Parts
	}
	if setErr, ok := errors.AsType[*fixprguard.JudgedSetError](err); ok {
		report.Changes = setErr.Changes
	}
	if buildErr, ok := errors.AsType[*fixprguard.BuildCheckError](err); ok {
		report.Stage = buildErr.Stage
		report.Output = buildErr.Output.Text
	}
	if relayErr, ok := errors.AsType[*fixprguard.RelayBaselineError](err); ok && report.Stop == fixprguard.StopGitStateChanged {
		base := relayErr.Baseline()
		report.Baseline = &base
	}
	if rejectErr, ok := errors.AsType[*fixprguard.ResultRejectedError](err); ok {
		report.Rule = rejectErr.Rule
	}
	return report
}

// encode writes v as one line of JSON, without escaping HTML characters.
func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// worktreeCommands are the subcommands that start no gh: they take the
// command line and the work tree only.
var worktreeCommands = map[string]func(context.Context, invocation, *fixprguard.Worktree) (any, int, error){
	cmdFinish:       finish,
	cmdPush:         push,
	cmdReviewCheck:  reviewCheck,
	cmdReviewPush:   reviewPush,
	cmdRelayChanges: relayChanges,
	cmdRelayFinish:  relayFinish,
	cmdRelayRecord:  relayRecord,
}

// ghWorktreeCommands are the subcommands that run both gh and git.
var ghWorktreeCommands = map[string]func(context.Context, invocation, env, *fixprguard.Worktree) (any, int, error){
	cmdBegin:        begin,
	cmdInspect:      inspect,
	cmdReviewBegin:  reviewBegin,
	cmdRelayCheck:   relayCheck,
	cmdRelayPrompt:  relayPrompt,
	cmdRelayTake:    relayTake,
	cmdRelayPush:    relayPush,
	cmdRelaySection: relaySection,
}

// execute runs one parsed subcommand. It returns the output (a string is
// printed as it is) and the exit code for success.
func execute(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := checkGHTarget(inv, e); err != nil {
		return nil, 0, err
	}
	w := fixprguard.NewWorktree(e.dir, e.git, e.gitList, e.make)
	if run, ok := worktreeCommands[inv.name]; ok {
		return run(ctx, inv, w)
	}
	if run, ok := ghWorktreeCommands[inv.name]; ok {
		return run(ctx, inv, e, w)
	}
	switch inv.name {
	case cmdHead:
		return head(ctx, inv, e)
	case cmdList:
		return list(ctx, inv, e)
	case cmdFence:
		return fence(inv, e)
	case cmdReply:
		return reply(ctx, inv, e)
	case cmdEditPR:
		return editPR(ctx, inv, e)
	case cmdAppendPR:
		return appendPR(ctx, inv, e)
	case cmdInteractionLimits:
		return interactionLimits(ctx, inv, e)
	case cmdReviewState:
		return reviewState(ctx, inv, e)
	case cmdMentions:
		return mentions(ctx, inv, e)
	case cmdCIChecks:
		return ciChecks(ctx, inv, e)
	case cmdPRState:
		return prState(ctx, inv, e)
	case cmdWait:
		return wait(ctx, inv, e)
	default:
		return nil, 0, errUsage
	}
}

// checkGHTarget refuses a subcommand that starts gh while a variable that
// would point gh at another repository is set.
func checkGHTarget(inv invocation, e env) error {
	if !specs[inv.name].usesGH {
		return nil
	}
	for _, name := range ghTargetVariables {
		if _, set := e.lookupEnv(name); set {
			return fmt.Errorf("%w: %s is set; unset it so gh targets this work tree's repository", fixprguard.ErrInvalidInput, name)
		}
	}
	return nil
}

// prNumber returns the PR the command line names, or, when it names none,
// the current branch's PR as gh resolves it.
func prNumber(ctx context.Context, g *fixprguard.GitHub, arg string) (fixprguard.PRNumber, error) {
	if arg == "" {
		return g.CurrentPR(ctx)
	}
	return fixprguard.ParsePRNumber(arg)
}

// githubFor builds the GitHub of a subcommand that judges threads, from every
// --reviewer value. Each subcommand calls it before touching git or GitHub,
// so an empty, malformed, or repeated name stops the run there. The error
// names the flag and the rule, never a value.
func githubFor(inv invocation, e env) (*fixprguard.GitHub, error) {
	reviewers, err := fixprguard.ParseReviewers(inv.multi[flagReviewer])
	if err != nil {
		return nil, fmt.Errorf("--%s: %w", flagReviewer, err)
	}
	return fixprguard.NewGitHub(e.gh, reviewers)
}

func accepts(raw []string) ([]fixprguard.Accept, error) {
	out := make([]fixprguard.Accept, 0, len(raw))
	for _, s := range raw {
		a, err := fixprguard.ParseAccept(s)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// validatePR checks a PR argument's grammar before any command runs; an
// omitted one is resolved later through gh.
func validatePR(arg string) error {
	if arg == "" {
		return nil
	}
	_, err := fixprguard.ParsePRNumber(arg)
	return err
}

func head(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	info, err := g.Head(ctx, pr)
	return info, exitContinue, err
}

// interactionLimits prints the state of the interaction limits with exit code
// 0 whatever the state, unverifiable included: the caller decides from the
// state whether to stop. A failure is a state with its reason, never an error,
// so nothing reaches standard error.
func interactionLimits(ctx context.Context, inv invocation, e env) (any, int, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	info := g.InteractionLimits(ctx, pr)
	info.Protocol = fixprguard.Protocol
	return info, exitContinue, nil
}

// reviewState prints the state of the latest review request comment (and for
// sourcery, any automatic check run on head) with exit code 0 whatever the
// state, unreadable included: the caller decides from the state what to do.
// Only an argument outside its grammar is an error.
func reviewState(ctx context.Context, inv invocation, e env) (any, int, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return nil, 0, err
	}
	profile, err := fixprguard.ParseReviewProfile(inv.values[flagProfile])
	if err != nil {
		return nil, 0, fmt.Errorf("--%s: %w", flagProfile, err)
	}
	names := inv.multi[flagReviewer]
	if len(names) != 1 {
		return nil, 0, fmt.Errorf("--%s: %w: exactly one name", flagReviewer, fixprguard.ErrInvalidInput)
	}
	reviewer, err := fixprguard.ParseLogin(names[0])
	if err != nil {
		return nil, 0, fmt.Errorf("--%s: %w", flagReviewer, err)
	}
	req, err := reviewStateRequest(pr, profile, reviewer, inv.multi[flagRequest], flagRequest)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	state, err := g.PRReviewState(ctx, req)
	if err != nil {
		return nil, 0, fmt.Errorf("--%s: %w", flagRequest, err)
	}
	state.Protocol = fixprguard.Protocol
	return state, exitContinue, nil
}

// mentions scans conversation comments, line comments, and PR reviews for
// rejected mentions and prints the result with exit code 0 for both ok and
// unreadable states. Only an argument outside its grammar is an error.
func mentions(ctx context.Context, inv invocation, e env) (any, int, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return nil, 0, err
	}
	req, err := mentionScanRequest(pr, inv.multi[flagObservedBot], inv.multi[flagRequest])
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	res, err := g.PRMentions(ctx, req)
	if err != nil {
		return nil, 0, err
	}
	res.Protocol = fixprguard.Protocol
	return res, exitContinue, nil
}

// ciChecks reads GitHub Actions check suites on the PR head commit and prints
// the result with exit code 0 whatever the state, unreadable included. Only an
// argument outside its grammar is an error.
func ciChecks(ctx context.Context, inv invocation, e env) (any, int, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return nil, 0, err
	}
	expectedHead, hasHead := inv.values[flagHead]
	req, err := ciChecksRequest(pr, expectedHead, hasHead)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	res, err := g.CIChecks(ctx, req)
	if err != nil {
		return nil, 0, fmt.Errorf("--%s: %w", flagHead, err)
	}
	res.Protocol = fixprguard.Protocol
	return res, exitContinue, nil
}

// reviewStateRequest builds and checks the request review-state and pr-state
// read one review state with, from values already read by the caller's own
// grammar. requestFlag names the flag of the texts in the error. It runs no
// gh: an invalid value is ErrInvalidInput before the first call.
func reviewStateRequest(pr fixprguard.PRNumber, profile fixprguard.ReviewProfile, reviewer fixprguard.Login, requests []string, requestFlag string) (fixprguard.ReviewStateRequest, error) {
	req := fixprguard.ReviewStateRequest{PR: pr, Profile: profile, Reviewer: reviewer, Requests: requests}
	if err := req.Validate(); err != nil {
		return fixprguard.ReviewStateRequest{}, fmt.Errorf("--%s: %w", requestFlag, err)
	}
	return req, nil
}

// mentionScanRequest builds and checks the request mentions and pr-state scan
// with, from the raw --observed-bot values and the --request texts. It runs
// no gh: an invalid value is ErrInvalidInput before the first call.
func mentionScanRequest(pr fixprguard.PRNumber, rawBots, requests []string) (fixprguard.MentionScanRequest, error) {
	bots := make([]fixprguard.ObservedBot, 0, len(rawBots))
	for _, raw := range rawBots {
		bot, err := fixprguard.ParseObservedBot(raw)
		if err != nil {
			return fixprguard.MentionScanRequest{}, fmt.Errorf("--%s: %w", flagObservedBot, err)
		}
		bots = append(bots, bot)
	}
	req := fixprguard.MentionScanRequest{PR: pr, ObservedBots: bots, Requests: requests}
	if err := req.Validate(); err != nil {
		return fixprguard.MentionScanRequest{}, err
	}
	return req, nil
}

// ciChecksRequest builds the request ci-checks reads with, from the --head
// value when one was given. An empty --head is ErrInvalidInput, not an
// omitted one; CIChecks checks the head's form.
func ciChecksRequest(pr fixprguard.PRNumber, head string, hasHead bool) (fixprguard.CIChecksRequest, error) {
	if hasHead && head == "" {
		return fixprguard.CIChecksRequest{}, fmt.Errorf("--%s: %w: empty head", flagHead, fixprguard.ErrInvalidInput)
	}
	return fixprguard.CIChecksRequest{PR: pr, ExpectedHead: head}, nil
}

func list(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := githubFor(inv, e)
	if err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	threads, err := g.List(ctx, pr)
	return threads, exitContinue, err
}

// beginOutput is the output of begin. Threads is the fenced block of the
// threads to process, bodies included, as one line of JSON between the
// delimiter lines; every other member is the tool's own, with no body.
type beginOutput struct {
	Protocol          int                          `json:"protocol"`
	Baseline          fixprguard.Baseline          `json:"baseline"`
	Number            int                          `json:"number"`
	CapHit            bool                         `json:"capHit"`
	ProcessCount      int                          `json:"processCount"`
	Untrusted         []fixprguard.UntrustedThread `json:"untrusted"`
	Changed           []fixprguard.ChangedThread   `json:"changed"`
	AcceptNotFound    []string                     `json:"acceptNotFound"`
	PermissionLookups fixprguard.LookupBudget      `json:"permissionLookups"`
	Nonce             string                       `json:"nonce"`
	Threads           string                       `json:"threads"`
}

// begin runs in this order: the work tree must be clean (before anything
// reaches GitHub), the PR head must be in this repository, then the baseline
// is taken, the begin record file is written, and the threads are judged and
// fetched. The threads to process are
// encoded as JSON, which escapes every newline and quote in a body, and then
// fenced, so no body can end the block.
func begin(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := githubFor(inv, e)
	if err != nil {
		return nil, 0, err
	}
	named, err := accepts(inv.multi[flagAccept])
	if err != nil {
		return nil, 0, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	if _, err := g.Head(ctx, pr); err != nil {
		return nil, 0, err
	}
	base, err := w.Baseline(ctx)
	if err != nil {
		return nil, 0, err
	}
	// The record is written before the baseline is printed, so no baseline
	// reaches the session without the record it names.
	if err := w.WriteBeginRecord(ctx, base, base.Records()); err != nil {
		return nil, 0, err
	}
	round, err := g.Begin(ctx, pr, named)
	if err != nil {
		return nil, 0, err
	}
	threads, err := json.Marshal(round.Threads)
	if err != nil {
		return nil, 0, err
	}
	block, err := fixprguard.Fence(threads, e.rand)
	if err != nil {
		return nil, 0, err
	}
	return beginOutput{
		Protocol:          fixprguard.Protocol,
		Baseline:          base,
		Number:            round.Number,
		CapHit:            round.CapHit,
		ProcessCount:      len(round.Threads),
		Untrusted:         round.Untrusted,
		Changed:           round.Changed,
		AcceptNotFound:    round.AcceptNotFound,
		PermissionLookups: round.PermissionLookups,
		Nonce:             block.Nonce,
		Threads:           block.Text,
	}, exitContinue, nil
}

// fence prints the file's content in a fenced block. Only a regular file
// (not a symbolic link, FIFO or device) of at most maxFenceInput bytes is
// read.
func fence(inv invocation, e env) (any, int, error) {
	f, err := fixprguard.OpenRegularFile(inv.arg)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: fence file is not a readable regular file", fixprguard.ErrInvalidInput)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFenceInput+1))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: fence file not readable", fixprguard.ErrInvalidInput)
	}
	if len(data) > maxFenceInput {
		return nil, 0, fmt.Errorf("%w: fence file size", fixprguard.ErrInvalidInput)
	}
	block, err := fixprguard.Fence(data, e.rand)
	if err != nil {
		return nil, 0, err
	}
	return block.Text, exitContinue, nil
}

// inspect compares the git state with the baseline before gh runs (gh starts
// git, which would run with a rewritten configuration), then takes the
// threads' paths from GitHub, never from the caller, and judges the changes.
// Out-of-scope changes exit 3: the user is asked before finish.
func inspect(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := githubFor(inv, e)
	if err != nil {
		return nil, 0, err
	}
	base, err := fixprguard.ParseBaseline(inv.values[flagBaseline])
	if err != nil {
		return nil, 0, err
	}
	threads, err := accepts(inv.multi[flagThread])
	if err != nil {
		return nil, 0, err
	}
	if err := w.CheckState(ctx, base, base.Records()); err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	paths, err := g.ThreadPaths(ctx, pr, threads)
	if err != nil {
		return nil, 0, err
	}
	inspection, err := w.Inspect(ctx, base, paths)
	if err != nil {
		return nil, 0, err
	}
	if len(inspection.OutOfScope) > 0 {
		return inspection, exitAsk, nil
	}
	return inspection, exitContinue, nil
}

// finish takes the PR number on the command line: it reads nothing from
// GitHub, so it cannot resolve the current branch's PR. --body-file is
// optional; an empty value is refused rather than read as no body.
func finish(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	bodyFile, given := inv.values[flagBodyFile]
	if given && bodyFile == "" {
		return nil, 0, fmt.Errorf("%w: --%s is empty", fixprguard.ErrInvalidInput, flagBodyFile)
	}
	base, err := fixprguard.ParseBaseline(inv.values[flagBaseline])
	if err != nil {
		return nil, 0, err
	}
	judged, err := fixprguard.ParseJudgedSetID(inv.values[flagJudgedSet])
	if err != nil {
		return nil, 0, err
	}
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return nil, 0, err
	}
	result, err := w.Finish(ctx, base, judged, fixprguard.FinishRequest{PR: pr, BodyFile: bodyFile})
	return result, exitContinue, err
}

func push(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	base, err := fixprguard.ParseBaseline(inv.values[flagBaseline])
	if err != nil {
		return nil, 0, err
	}
	result, err := w.Push(ctx, base, inv.values[flagCommit])
	return result, exitContinue, err
}

// reviewBeginOutput is the output of review-begin.
type reviewBeginOutput struct {
	Protocol int                 `json:"protocol"`
	Baseline fixprguard.Baseline `json:"baseline"`
	Head     string              `json:"head"`
}

// reviewBegin runs in begin's order without the threads: the work tree must
// be clean (before anything reaches GitHub), the PR head must be in this
// repository, then the baseline is taken, which stops when HEAD is not the
// push target's OID, and its begin record file is written before the
// baseline is printed.
func reviewBegin(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	if _, err := g.Head(ctx, pr); err != nil {
		return nil, 0, err
	}
	base, err := w.MergeGateBaseline(ctx)
	if err != nil {
		return nil, 0, err
	}
	if err := w.WriteBeginRecord(ctx, base, base.Records()); err != nil {
		return nil, 0, err
	}
	return reviewBeginOutput{Protocol: fixprguard.Protocol, Baseline: base, Head: base.Commit()}, exitContinue, nil
}

func reviewCheck(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	base, err := fixprguard.ParseMergeGateBaseline(inv.values[flagBaseline])
	if err != nil {
		return nil, 0, err
	}
	result, err := w.CheckAfterBaseline(ctx, base)
	return result, exitContinue, err
}

func reviewPush(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	base, err := fixprguard.ParseMergeGateBaseline(inv.values[flagBaseline])
	if err != nil {
		return nil, 0, err
	}
	result, err := w.PushAfterBaseline(ctx, base)
	return result, exitContinue, err
}

// writeOutput is the output of reply, edit-pr and append-pr.
type writeOutput struct {
	Protocol int  `json:"protocol"`
	Written  bool `json:"written"`
}

func reply(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := githubFor(inv, e)
	if err != nil {
		return nil, 0, err
	}
	commentID, err := fixprguard.ParseCommentID(inv.values[flagCommentID])
	if err != nil {
		return nil, 0, err
	}
	named, err := accepts(inv.multi[flagAccept])
	if err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	if err := g.Reply(ctx, fixprguard.ReplyRequest{
		PR:          pr,
		ThreadID:    inv.values[flagThreadID],
		CommentID:   commentID,
		Fingerprint: fixprguard.Fingerprint(inv.values[flagFingerprint]),
		BodyFile:    inv.values[flagBodyFile],
		Accept:      named,
	}); err != nil {
		return nil, 0, err
	}
	return writeOutput{Protocol: fixprguard.Protocol, Written: true}, exitContinue, nil
}

func editPR(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	if err := g.EditPR(ctx, fixprguard.EditPRRequest{PR: pr, TitleFile: inv.values[flagTitleFile], BodyFile: inv.values[flagBodyFile]}); err != nil {
		return nil, 0, err
	}
	return writeOutput{Protocol: fixprguard.Protocol, Written: true}, exitContinue, nil
}

func appendPR(ctx context.Context, inv invocation, e env) (any, int, error) {
	if err := validatePR(inv.arg); err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	pr, err := prNumber(ctx, g, inv.arg)
	if err != nil {
		return nil, 0, err
	}
	if err := g.AppendPR(ctx, fixprguard.AppendPRRequest{PR: pr, BodyFile: inv.values[flagBodyFile]}); err != nil {
		return nil, 0, err
	}
	return writeOutput{Protocol: fixprguard.Protocol, Written: true}, exitContinue, nil
}
