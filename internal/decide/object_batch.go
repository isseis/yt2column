package decide

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// The stop values of the git cat-file --batch process, as worktree-state's
// git commands have them, and the part of its standard error kept for a
// failure.
const (
	batchWaitDelay      = 5 * time.Second
	batchGroupStopGrace = time.Second
	batchStderrKeep     = 64 << 10
	// batchHeaderSlack is how far the first line of an answer may run past
	// the length of its query: "<query> ambiguous" or "<40 hex> <type>
	// <size>".
	batchHeaderSlack = 64
)

// batchKind is the kind of one cat-file --batch answer. The zero value is
// invalid.
type batchKind int

const (
	batchFound batchKind = iota + 1
	batchMissing
	batchAmbiguous
)

// batchResult is one answer of git cat-file --batch.
type batchResult struct {
	kind    batchKind
	id      string // set when kind is batchFound
	objType string // set when kind is batchFound
	content []byte // set when kind is batchFound
}

// objectBatch answers the object reads of one gitClient through one
// git cat-file --batch process.
type objectBatch interface {
	read(query string) (batchResult, error)
	close() error
}

// batchStarter starts the object batch of a client: git with args in dir
// under env.
type batchStarter func(ctx context.Context, dir string, env, args []string) (objectBatch, error)

// canBatch reports whether query may be sent to the batch: git reads a
// query as one line, drops a CR at its end, and reads a name starting with
// '-' as a name, unlike the commands the batch replaces. Such a query, and
// an empty one, fails without reaching git: decide's own runs pass none,
// and the failure is the safe side of every subcommand's contract.
func canBatch(query string) bool {
	return query != "" && query[0] != '-' && !strings.ContainsAny(query, "\n\r\x00")
}

// startCatFileBatch starts git cat-file --batch with args (which end in
// "cat-file", "--batch") in dir under env.
func startCatFileBatch(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
	s, err := cmdrunner.Start(ctx, cmdrunner.Options{
		Dir:            dir,
		Env:            env,
		MaxOutput:      batchStderrKeep,
		ProcessGroup:   true,
		GroupStopGrace: batchGroupStopGrace,
		WaitDelay:      batchWaitDelay,
	}, "git", args...)
	if err != nil {
		return nil, fmt.Errorf("%w: start cat-file --batch: %w", errGit, err)
	}
	return newCatFileBatch(ctx, s), nil
}

// catFileBatch reads the answers of git cat-file --batch: one query sent,
// one answer read, in order.
//
// Contract: an answer is accepted only in one of the forms of the
// architecture's table (found, missing, ambiguous); any other output, a
// failed write or read, or a done context marks the batch broken, and every
// later read fails without asking the process, so an answer is never
// matched to the wrong query.
type catFileBatch struct {
	ctx    context.Context
	s      cmdrunner.Stream
	r      *bufio.Reader
	broken bool
}

func newCatFileBatch(ctx context.Context, s cmdrunner.Stream) *catFileBatch {
	return &catFileBatch{ctx: ctx, s: s, r: bufio.NewReader(s)}
}

// errBatchBroken is the failure of a read after the batch broke.
var errBatchBroken = errors.New("cat-file --batch is broken")

func (b *catFileBatch) read(query string) (batchResult, error) {
	if b.broken {
		return batchResult{}, fmt.Errorf("%w: %w", errGit, errBatchBroken)
	}
	if !canBatch(query) {
		return batchResult{}, fmt.Errorf("%w: query %q cannot be sent to cat-file --batch", errGit, query)
	}
	res, err := b.exchange(query)
	if err == nil {
		// An answer read as the context ended is not used: the read fails
		// closed, as the commands it replaces do.
		err = b.ctx.Err()
	}
	if err != nil {
		b.broken = true
		return batchResult{}, fmt.Errorf("%w: cat-file --batch: %w", errGit, err)
	}
	return res, nil
}

var errBatchAnswer = errors.New("answer of another form")

func (b *catFileBatch) exchange(query string) (batchResult, error) {
	if err := b.ctx.Err(); err != nil {
		return batchResult{}, err
	}
	if _, err := io.WriteString(b.s, query+"\n"); err != nil {
		return batchResult{}, err
	}
	line, err := b.readLine(len(query) + batchHeaderSlack)
	if err != nil {
		return batchResult{}, err
	}
	switch string(line) {
	case query + " missing":
		return batchResult{kind: batchMissing}, nil
	case query + " ambiguous":
		return batchResult{kind: batchAmbiguous}, nil
	}
	fields := strings.Split(string(line), " ")
	if len(fields) != 3 || !isHex40(fields[0]) || !isBatchObjectType(fields[1]) {
		return batchResult{}, errBatchAnswer
	}
	// A query that is an object ID names that object: an answer for
	// another one belongs to another query.
	if isHex40(query) && fields[0] != query {
		return batchResult{}, errBatchAnswer
	}
	size, ok := batchSize(fields[2])
	if !ok {
		return batchResult{}, errBatchAnswer
	}
	// The declared size is git's claim, not bytes already read: the content
	// grows as it arrives, so a size larger than the output that follows
	// is rejected as a short read instead of being allocated up front.
	var buf bytes.Buffer
	if n, err := io.CopyN(&buf, b.r, int64(size)); err != nil {
		if errors.Is(err, io.EOF) && n < int64(size) {
			err = io.ErrUnexpectedEOF
		}
		return batchResult{}, err
	}
	content := buf.Bytes()
	if end, err := b.r.ReadByte(); err != nil || end != '\n' {
		return batchResult{}, errBatchAnswer
	}
	return batchResult{kind: batchFound, id: fields[0], objType: fields[1], content: content}, nil
}

// readLine reads one line of at most limit bytes before its LF and returns
// it without the LF.
func (b *catFileBatch) readLine(limit int) ([]byte, error) {
	var line []byte
	for {
		c, err := b.r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if c == '\n' {
			return line, nil
		}
		if len(line) == limit {
			return nil, errBatchAnswer
		}
		line = append(line, c)
	}
}

// isBatchObjectType reports whether t is a type git cat-file --batch names
// an object by.
func isBatchObjectType(t string) bool {
	switch t {
	case objectCommit, "tree", objectBlob, "tag":
		return true
	default:
		return false
	}
}

// batchSize parses a size in decimal without a leading 0 (other than "0"
// itself).
func batchSize(s string) (int, bool) {
	if s == "" || (s[0] == '0' && s != "0") {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// close closes the batch: the input is closed and the process waited for,
// or, when the batch is broken and output may be left unread, the process
// is killed and waited for.
func (b *catFileBatch) close() error {
	if b.broken {
		return b.s.Kill()
	}
	return b.s.Close()
}

// batchSlot is the object batch of the client a closing function builds. The
// function makes the slot, passes it to the code that builds the client,
// and closes it before returning, on every path. The process starts at the
// first read, under the context the slot was made with.
type batchSlot struct {
	ctx   context.Context
	start batchStarter
	dir   string
	env   []string
	args  []string
	bound bool
	b     objectBatch
	// err is the failure every read returns once the slot cannot read: a
	// failed start, a second bind, or a close.
	err error
}

func newBatchSlot(ctx context.Context, inv Invocation) *batchSlot {
	start := inv.startBatch
	if start == nil {
		start = startCatFileBatch
	}
	return &batchSlot{ctx: ctx, start: start}
}

// newBatchedGitClient returns a client as newGitClient does whose object
// reads go through slot. A slot serves one client and the copies of it.
func newBatchedGitClient(slot *batchSlot, dir string, env, overrides []string) gitClient {
	g := newGitClient(dir, env, overrides)
	if slot.bound {
		slot.err = fmt.Errorf("%w: an object batch serves one client", errGit)
	}
	slot.bound = true
	slot.dir, slot.env, slot.args = dir, env, g.buildArgs("cat-file", "--batch")
	g.batch = slot
	return g
}

func (s *batchSlot) read(query string) (batchResult, error) {
	if s.err != nil {
		return batchResult{}, s.err
	}
	if s.b == nil {
		b, err := s.start(s.ctx, s.dir, s.env, s.args)
		if err != nil {
			s.err = err
			return batchResult{}, err
		}
		s.b = b
	}
	return s.b.read(query)
}

// closeInto closes the batch if it started and, when *errp is nil, sets it
// to the close's failure: the evaluation's own failure comes first.
func (s *batchSlot) closeInto(errp *error) {
	b := s.b
	s.b = nil
	s.err = fmt.Errorf("%w: the object batch is closed", errGit)
	if b == nil {
		return
	}
	if err := b.close(); err != nil && *errp == nil {
		*errp = fmt.Errorf("%w: close cat-file --batch: %w", errGit, err)
	}
}

// batchRead reads query through the client's batch.
func (g gitClient) batchRead(query string) (batchResult, error) {
	if g.batch == nil {
		return batchResult{}, fmt.Errorf("%w: the client has no object batch", errGit)
	}
	return g.batch.read(query)
}
