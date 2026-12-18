package fixprguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/ghci"
	"github.com/isseis/yt2column/internal/strictjson"
)

// WaitTarget is what wait waits for. The zero value is not a target, so an
// unparsed --for value names none.
type WaitTarget int

// The targets of wait.
const (
	WaitTargetCI           WaitTarget = iota + 1 // "ci"
	WaitTargetReviews                            // "reviews"
	WaitTargetChosenReview                       // "chosen-review"
)

// MarshalText names the target. The zero value and any value outside the
// list are an error.
func (t WaitTarget) MarshalText() ([]byte, error) {
	switch t {
	case WaitTargetCI:
		return []byte("ci"), nil
	case WaitTargetReviews:
		return []byte("reviews"), nil
	case WaitTargetChosenReview:
		return []byte("chosen-review"), nil
	default:
		return nil, fmt.Errorf("%w: wait target", errUnknownEnum)
	}
}

// WaitTargets lists every target, for the guide's document guard and the
// --for parse.
func WaitTargets() []WaitTarget {
	return []WaitTarget{WaitTargetCI, WaitTargetReviews, WaitTargetChosenReview}
}

// WaitReturn is why wait returned. The zero value is stop-result, the reason
// that assumes least: a judgment that names no reason never reads as a reason
// to wait on.
type WaitReturn int

// The reasons wait returns.
const (
	WaitReturnStopResult      WaitReturn = iota // "stop-result"
	WaitReturnFinished                          // "finished"
	WaitReturnNewThread                         // "new-thread"
	WaitReturnHeadChanged                       // "head-changed"
	WaitReturnMention                           // "mention"
	WaitReturnRequestReplaced                   // "request-replaced"
	WaitReturnCallLimit                         // "call-limit"
	WaitReturnWaitLimit                         // "wait-limit"
)

// MarshalText names the reason. A value outside the list is an error.
func (r WaitReturn) MarshalText() ([]byte, error) {
	switch r {
	case WaitReturnStopResult:
		return []byte("stop-result"), nil
	case WaitReturnFinished:
		return []byte("finished"), nil
	case WaitReturnNewThread:
		return []byte("new-thread"), nil
	case WaitReturnHeadChanged:
		return []byte("head-changed"), nil
	case WaitReturnMention:
		return []byte("mention"), nil
	case WaitReturnRequestReplaced:
		return []byte("request-replaced"), nil
	case WaitReturnCallLimit:
		return []byte("call-limit"), nil
	case WaitReturnWaitLimit:
		return []byte("wait-limit"), nil
	default:
		return nil, fmt.Errorf("%w: wait return", errUnknownEnum)
	}
}

// WaitReturns lists every reason, for the guide's document guard.
func WaitReturns() []WaitReturn {
	return []WaitReturn{
		WaitReturnStopResult, WaitReturnFinished, WaitReturnNewThread, WaitReturnHeadChanged,
		WaitReturnMention, WaitReturnRequestReplaced, WaitReturnCallLimit, WaitReturnWaitLimit,
	}
}

// WaitLimit is the whole-wait limit a wait-limit return reached; it is empty
// for any other return.
type WaitLimit int

// The whole-wait limits.
const (
	WaitLimitNone          WaitLimit = iota // ""
	WaitLimitCIOverall                      // "ci-overall"
	WaitLimitNoSuites                       // "no-suites"
	WaitLimitCallFailed                     // "call-failed"
	WaitLimitRequestAbsent                  // "request-absent"
)

// MarshalText names the limit. A value outside the list is an error.
func (l WaitLimit) MarshalText() ([]byte, error) {
	switch l {
	case WaitLimitNone:
		return []byte(""), nil
	case WaitLimitCIOverall:
		return []byte("ci-overall"), nil
	case WaitLimitNoSuites:
		return []byte("no-suites"), nil
	case WaitLimitCallFailed:
		return []byte("call-failed"), nil
	case WaitLimitRequestAbsent:
		return []byte("request-absent"), nil
	default:
		return nil, fmt.Errorf("%w: wait limit", errUnknownEnum)
	}
}

// WaitLimits lists every non-empty limit, for the guide's document guard.
func WaitLimits() []WaitLimit {
	return []WaitLimit{WaitLimitCIOverall, WaitLimitNoSuites, WaitLimitCallFailed, WaitLimitRequestAbsent}
}

// WaitLimitItem is the item whose call-failed streak reached the limit; it is
// empty unless the limit is call-failed.
type WaitLimitItem int

// The items a call-failed streak is counted for.
const (
	WaitLimitItemNone        WaitLimitItem = iota // ""
	WaitLimitItemMentions                         // "mentions"
	WaitLimitItemReviewState                      // "review-state"
	WaitLimitItemCIChecks                         // "ci-checks"
	WaitLimitItemList                             // "list"
	WaitLimitItemBaseHead                         // "base-head"
)

// MarshalText names the item. A value outside the list is an error.
func (i WaitLimitItem) MarshalText() ([]byte, error) {
	switch i {
	case WaitLimitItemNone:
		return []byte(""), nil
	case WaitLimitItemMentions:
		return []byte("mentions"), nil
	case WaitLimitItemReviewState:
		return []byte("review-state"), nil
	case WaitLimitItemCIChecks:
		return []byte("ci-checks"), nil
	case WaitLimitItemList:
		return []byte("list"), nil
	case WaitLimitItemBaseHead:
		return []byte("base-head"), nil
	default:
		return nil, fmt.Errorf("%w: wait limit item", errUnknownEnum)
	}
}

// WaitLimitItems lists every non-empty item, for the guide's document guard.
func WaitLimitItems() []WaitLimitItem {
	return []WaitLimitItem{
		WaitLimitItemMentions, WaitLimitItemReviewState, WaitLimitItemCIChecks,
		WaitLimitItemList, WaitLimitItemBaseHead,
	}
}

const (
	// maxRequestIDDigits is the number of digits of the largest int64, the
	// range of review-state's request.id.
	maxRequestIDDigits = 19
	// maxApprovedURLs is the number of URLs mentions can report: the sum of
	// the caps of the three lists it reads.
	maxApprovedURLs = 3 * maxRESTItems
)

// The rules of the caller's lists. Each wraps ErrInvalidInput, and an error
// adds only the flag's name, never a value.
var (
	errListEmptyElement = fmt.Errorf("%w: empty list element", ErrInvalidInput)
	errListDuplicate    = fmt.Errorf("%w: list element repeated", ErrInvalidInput)
	errListForm         = fmt.Errorf("%w: list element form", ErrInvalidInput)
	errListCount        = fmt.Errorf("%w: list over its cap", ErrInvalidInput)
	errListNotReviewed  = fmt.Errorf("%w: waiting row not among --review", ErrInvalidInput)
)

// RequestID is a checked --posted-request value: a positive decimal int64
// without a sign or a leading zero. The zero value is not usable; only
// ParseRequestID builds one.
type RequestID struct {
	requestN int64
}

// ParseRequestID checks a --posted-request value.
func ParseRequestID(value string) (RequestID, error) {
	n, ok := parseDecimal(value, maxRequestIDDigits)
	if !ok {
		return RequestID{}, fmt.Errorf("%w: posted request ID grammar", ErrInvalidInput)
	}
	return RequestID{requestN: n}, nil
}

func (r RequestID) usable() bool { return r.requestN > 0 }

// number is the ID, compared with review-state's request.id.
func (r RequestID) number() int64 { return r.requestN }

// KnownThreads is a checked --known-threads list. The zero value is the empty
// list, which is what an empty value means.
type KnownThreads struct {
	knownIDs map[string]struct{}
}

// ParseKnownThreads checks a --known-threads value; "" is the empty list.
// Each element has the form list prints as threadId, and the list holds at
// most as many as list reads.
func ParseKnownThreads(value string) (KnownThreads, error) {
	set, err := parseWaitList("known threads", value, maxListThreads, validThreadID)
	if err != nil {
		return KnownThreads{}, err
	}
	return KnownThreads{knownIDs: set}, nil
}

// has reports whether id is one of the known thread IDs, compared as bytes.
func (k KnownThreads) has(id string) bool {
	_, ok := k.knownIDs[id]
	return ok
}

// ApprovedURLs is a checked --approved-urls list. The zero value is the empty
// list, which is what an empty value means.
type ApprovedURLs struct {
	approvedSet map[string]struct{}
}

// ParseApprovedURLs checks an --approved-urls value; "" is the empty list.
// Each element has the form mentions prints as url, and the list holds at
// most as many as mentions can report.
func ParseApprovedURLs(value string) (ApprovedURLs, error) {
	set, err := parseWaitList("approved URLs", value, maxApprovedURLs, validCommentURL)
	if err != nil {
		return ApprovedURLs{}, err
	}
	return ApprovedURLs{approvedSet: set}, nil
}

// has reports whether url is one of the approved URLs, compared as bytes.
func (a ApprovedURLs) has(url string) bool {
	_, ok := a.approvedSet[url]
	return ok
}

// ParseWaitingRows checks a --waiting-rows value against the --review
// profiles; "" is the empty list. Each element names a profile given with
// --review, at most once.
func ParseWaitingRows(value string, reviews []ReviewProfile) ([]ReviewProfile, error) {
	names, err := splitWaitList("waiting rows", value, len(reviews))
	if err != nil {
		return nil, err
	}
	rows := make([]ReviewProfile, 0, len(names))
	seen := map[ReviewProfile]struct{}{}
	for _, name := range names {
		profile, err := ParseReviewProfile(name)
		if err != nil {
			return nil, fmt.Errorf("%w: waiting rows", errListForm)
		}
		if _, dup := seen[profile]; dup {
			return nil, fmt.Errorf("%w: waiting rows", errListDuplicate)
		}
		if !slices.Contains(reviews, profile) {
			return nil, fmt.Errorf("%w: waiting rows", errListNotReviewed)
		}
		seen[profile] = struct{}{}
		rows = append(rows, profile)
	}
	return rows, nil
}

// WaitLists are the caller's lists, which may change between calls. A list
// the target does not take is empty; the shape check decides which flags a
// target takes.
type WaitLists struct {
	KnownThreads KnownThreads
	ApprovedURLs ApprovedURLs
}

// parseWaitList splits value and checks each element with valid, rejecting a
// repeated element. It returns nil for the empty list.
func parseWaitList(flag, value string, maxCount int, valid func(string) bool) (map[string]struct{}, error) {
	elements, err := splitWaitList(flag, value, maxCount)
	if err != nil || len(elements) == 0 {
		return nil, err
	}
	set := make(map[string]struct{}, len(elements))
	for _, e := range elements {
		if !valid(e) {
			return nil, fmt.Errorf("%w: %s", errListForm, flag)
		}
		if _, dup := set[e]; dup {
			return nil, fmt.Errorf("%w: %s", errListDuplicate, flag)
		}
		set[e] = struct{}{}
	}
	return set, nil
}

// splitWaitList splits a comma-separated value without repairing it: "" is
// the empty list, an empty element (a leading, trailing, or doubled comma) is
// rejected, and so is a list of more than maxCount elements, before it is
// split.
func splitWaitList(flag, value string, maxCount int) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	if strings.Count(value, ",")+1 > maxCount {
		return nil, fmt.Errorf("%w: %s", errListCount, flag)
	}
	elements := strings.Split(value, ",")
	if slices.Contains(elements, "") {
		return nil, fmt.Errorf("%w: %s", errListEmptyElement, flag)
	}
	return elements, nil
}

// WaitItemValues are the checked item values in the order given on the
// command line. Only the binding digest reads them. The zero value is not
// usable; only NewWaitItemValues builds one.
type WaitItemValues struct {
	itemsBuilt bool
	itemHead   string
	// itemLists holds --reviewer, --observed-bot, --request, --review, and
	// --review-request, in that order.
	itemLists [5][]string
}

// NewWaitItemValues builds the item values from the values of --head,
// --reviewer, --observed-bot, --request, --review, and --review-request,
// each flag's values in the order given, after cmd/fixprguard checked them
// as pr-state does. A flag the target does not take is empty.
func NewWaitItemValues(head string, reviewer, observedBot, request, review, reviewRequest []string) WaitItemValues {
	return WaitItemValues{
		itemsBuilt: true,
		itemHead:   head,
		itemLists: [5][]string{
			slices.Clone(reviewer), slices.Clone(observedBot), slices.Clone(request),
			slices.Clone(review), slices.Clone(reviewRequest),
		},
	}
}

func (v WaitItemValues) usable() bool { return v.itemsBuilt }

// reviewProfiles returns the profile of each --review value, in the order
// given. It reports false when a value is not in the PROFILE=LOGIN form or
// two values name one profile, which cmd/fixprguard rejects before it
// builds the values.
func (v WaitItemValues) reviewProfiles() ([]ReviewProfile, bool) {
	reviews := v.itemLists[3]
	profiles := make([]ReviewProfile, 0, len(reviews))
	for _, raw := range reviews {
		bot, err := ParseObservedBot(raw)
		if err != nil || slices.Contains(profiles, bot.Profile) {
			return nil, false
		}
		profiles = append(profiles, bot.Profile)
	}
	return profiles, true
}

// appendEncoding appends the six flags in their fixed order. Each flag is
// its value count, then each value prefixed with its byte length, both as
// fixed-width integers, so no byte a value holds can move a boundary. An
// empty --head is a flag with no value.
//
// Contract: two item values encode to the same bytes only when every flag
// holds the same values in the same order.
func (v WaitItemValues) appendEncoding(buf []byte) []byte {
	var head []string
	if v.itemHead != "" {
		head = []string{v.itemHead}
	}
	buf = appendWaitStrings(buf, head)
	for _, values := range v.itemLists {
		buf = appendWaitStrings(buf, values)
	}
	return buf
}

func appendWaitStrings(buf []byte, values []string) []byte {
	buf = binary.BigEndian.AppendUint64(buf, uint64(len(values)))
	for _, s := range values {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(s)))
		buf = append(buf, s...)
	}
	return buf
}

// WaitBinding is what a wait is bound to: the target, the PR, the item
// values, and the posted request ID, kept as the digest of their encoding.
// A continuation whose binding differs from its token's is ErrInvalidInput.
// The zero value is not usable; only NewWaitBinding builds one.
type WaitBinding struct {
	bindTarget WaitTarget
	bindDigest [sha256.Size]byte
	// bindPosted and bindReviews are what a continuation checks the token's
	// values against: whether --posted-request was given and the profiles
	// of --review, in the order given.
	bindPosted  bool
	bindReviews []ReviewProfile
	// bindPostedID is the --posted-request ID, which a chosen-review wait
	// compares with review-state's request.id; zero when bindPosted is false.
	bindPostedID int64
}

// NewWaitBinding builds a binding from checked values. posted is nil when
// --posted-request is absent. An undeclared target, an unusable PR number,
// item values, or posted request ID, --review values that do not name
// distinct profiles in the PROFILE=LOGIN form pr-state takes, a review
// wait without the --review count its target takes (one or more for
// reviews, exactly one for chosen-review), and a posted request ID for a
// target other than chosen-review give an unusable binding.
//
// Contract: the digest covers the target, the PR number, every item value
// with its flag and position, and whether and which request ID was posted,
// in an encoding whose element boundaries no value can move.
func NewWaitBinding(target WaitTarget, pr PRNumber, items WaitItemValues, posted *RequestID) WaitBinding {
	name, err := target.MarshalText()
	if err != nil || !pr.usable() || !items.usable() || (posted != nil && (!posted.usable() || target != WaitTargetChosenReview)) {
		return WaitBinding{}
	}
	reviews, ok := items.reviewProfiles()
	if !ok || (target == WaitTargetChosenReview && len(reviews) != 1) || (target == WaitTargetReviews && len(reviews) == 0) {
		return WaitBinding{}
	}
	// The target and the PR number are one value each, and the posted
	// request ID is a list of none or one, so its absence and an ID differ.
	buf := appendWaitStrings(nil, []string{string(name)})
	buf = appendWaitStrings(buf, []string{pr.String()})
	buf = items.appendEncoding(buf)
	var postedValue []string
	var postedID int64
	if posted != nil {
		postedID = posted.number()
		postedValue = []string{strconv.FormatInt(postedID, 10)}
	}
	buf = appendWaitStrings(buf, postedValue)
	return WaitBinding{
		bindTarget:   target,
		bindDigest:   sha256.Sum256(buf),
		bindPosted:   posted != nil,
		bindReviews:  reviews,
		bindPostedID: postedID,
	}
}

func (b WaitBinding) usable() bool { return b.bindTarget != 0 }

// Target returns the target the binding names; the zero value names none.
func (b WaitBinding) Target() WaitTarget { return b.bindTarget }

// digest is the SHA-256 of the binding's encoding.
func (b WaitBinding) digest() [sha256.Size]byte { return b.bindDigest }

// posted reports whether the wait was given --posted-request.
func (b WaitBinding) posted() bool { return b.bindPosted }

// postedID returns the --posted-request ID, or zero when it was not given.
func (b WaitBinding) postedID() int64 { return b.bindPostedID }

// reviews returns the profiles of --review in the order given.
func (b WaitBinding) reviews() []ReviewProfile { return b.bindReviews }

const (
	// maxWaitTokenBytes is the longest --resume token accepted or written.
	maxWaitTokenBytes = 4096
	// waitTokenCheckBytes is how many leading bytes of the payload's SHA-256
	// the token's check part holds.
	waitTokenCheckBytes = 16
	// waitClockTolerance is how far the cumulative elapsed time may exceed
	// the wall-clock time since the start: the truncation to milliseconds
	// and small clock adjustments.
	waitClockTolerance = time.Second
	// waitListInterval is the in-call time after which a ci wait reads list
	// again.
	waitListInterval = 2 * time.Minute
)

// The rules a --resume token is checked by. Each wraps ErrInvalidInput, and
// an error names the rule only, never a value of the token.
var (
	errWaitBindingUnusable = fmt.Errorf("%w: wait binding unusable", ErrInvalidInput)
	errTokenLength         = fmt.Errorf("%w: resume token too long", ErrInvalidInput)
	errTokenAlphabet       = fmt.Errorf("%w: resume token character", ErrInvalidInput)
	errTokenParts          = fmt.Errorf("%w: resume token parts", ErrInvalidInput)
	errTokenEncoding       = fmt.Errorf("%w: resume token encoding", ErrInvalidInput)
	errTokenCheck          = fmt.Errorf("%w: resume token check", ErrInvalidInput)
	errTokenPayload        = fmt.Errorf("%w: resume token payload", ErrInvalidInput)
	errTokenFuture         = fmt.Errorf("%w: resume token start in the future", ErrInvalidInput)
	errTokenElapsed        = fmt.Errorf("%w: resume token elapsed exceeds wall clock", ErrInvalidInput)
	errTokenStreak         = fmt.Errorf("%w: resume token streak exceeds elapsed", ErrInvalidInput)
	errTokenWaitingRows    = fmt.Errorf("%w: resume token waiting rows", ErrInvalidInput)
	errTokenPosted         = fmt.Errorf("%w: resume token posted request state", ErrInvalidInput)
	errTokenTarget         = fmt.Errorf("%w: resume token target", ErrInvalidInput)
	errTokenBinding        = fmt.Errorf("%w: resume token binding", ErrInvalidInput)
)

// errWaitStateUnusable is Token's error for a state no constructor built or
// one built from an unusable binding.
var errWaitStateUnusable = errors.New("wait state unusable")

// waitTokenEncoding is the token's base64url form. Strict rejects nonzero
// trailing bits; it still skips line feeds and carriage returns, which the
// alphabet check rejects first.
var waitTokenEncoding = base64.RawURLEncoding.Strict()

// waitPosted is the state of the request a chosen-review wait posted.
type waitPosted int

const (
	waitPostedUnread   waitPosted = iota // "unread"
	waitPostedRead                       // "read"
	waitPostedReplaced                   // "replaced"
)

var waitPostedNames = [...]string{"unread", "read", "replaced"}

// waitStreak is how long an item has kept its condition without a break, in
// cumulative elapsed time. The zero value is no streak.
type waitStreak struct {
	streakOn  bool
	streakLen time.Duration
}

func (w *waitStreak) add(d time.Duration) {
	if w.streakOn {
		w.streakLen += d
	}
}

// WaitState is the state carried across the calls of one wait, and the
// in-call state that is not carried (whether and how long ago this call read
// list, and the count of reads made at once). The zero value is not usable;
// only NewWaitState and DecodeWaitState build one.
type WaitState struct {
	stateBinding WaitBinding
	// stateStartMs is the wall-clock start of the wait in UNIX milliseconds.
	stateStartMs int64
	stateElapsed time.Duration
	// stateNoSuites, stateCIChecks, and stateList are a ci wait's streaks;
	// stateMentions, stateBaseHead, and stateRows a review wait's, with one
	// row streak per binding review, in the binding's order.
	stateNoSuites waitStreak
	stateCIChecks waitStreak
	stateList     waitStreak
	stateMentions waitStreak
	stateBaseHead waitStreak
	stateRows     []waitStreak
	// stateWaiting is the --waiting-rows list of a reviews wait.
	stateWaiting []ReviewProfile
	statePosted  waitPosted
	// stateListRead, stateSinceList, and stateAtOnce are in-call: whether
	// this call has read list yet, the in-call time since it last did, and how
	// many rounds in a row asked to read again at once.
	stateListRead  bool
	stateSinceList time.Duration
	stateAtOnce    int
}

// NewWaitState starts a wait at the wall-clock time start. waitingRows is
// the --waiting-rows list for the reviews target and nil otherwise; both
// are already checked. An unusable binding, a start before the UNIX epoch,
// or waiting rows the binding's target does not take or its --review does
// not name once each give an unusable state.
func NewWaitState(b WaitBinding, start time.Time, waitingRows []ReviewProfile) WaitState {
	startMs := start.UnixMilli()
	if !b.usable() || startMs < 0 || !validWaitingRows(b, waitingRows) {
		return WaitState{}
	}
	return WaitState{
		stateBinding: b,
		stateStartMs: startMs,
		stateRows:    make([]waitStreak, len(b.reviews())),
		stateWaiting: slices.Clone(waitingRows),
	}
}

// validWaitingRows reports whether rows name distinct profiles of the
// binding's --review, and are empty unless the target is reviews.
func validWaitingRows(b WaitBinding, rows []ReviewProfile) bool {
	if b.Target() != WaitTargetReviews && len(rows) > 0 {
		return false
	}
	for i, row := range rows {
		if !slices.Contains(b.reviews(), row) || slices.Contains(rows[:i], row) {
			return false
		}
	}
	return true
}

func (s WaitState) usable() bool { return s.stateBinding.usable() }

// AddElapsed adds in-call time to the cumulative elapsed time, to every
// running streak, and to the time since this call last read list. wait
// calls it before each judgment, before ListDue, and before Token, each
// time with the in-call time since its previous call. An unusable state and
// a negative d are left as they are.
func (s *WaitState) AddElapsed(d time.Duration) {
	if !s.usable() || d < 0 {
		return
	}
	s.stateRows = slices.Clone(s.stateRows) // a value copy shares the rows; keep each state's own
	s.stateElapsed += d
	s.stateSinceList += d
	for _, w := range s.streaks() {
		w.add(d)
	}
}

// streaks returns the streaks of the state's target, row streaks last; the
// others stay zero.
func (s *WaitState) streaks() []*waitStreak {
	if s.stateBinding.Target() == WaitTargetCI {
		return []*waitStreak{&s.stateNoSuites, &s.stateCIChecks, &s.stateList}
	}
	out := []*waitStreak{&s.stateMentions, &s.stateBaseHead}
	for i := range s.stateRows {
		out = append(out, &s.stateRows[i])
	}
	return out
}

// ListDue reports whether the next round of a ci wait reads list: the first
// round of the call, or the first after two minutes of in-call time since
// this call last read list. wait calls it once per round and reads list
// when it reports true, so a true answer starts the two minutes again. It
// counts only the time AddElapsed added, so wait adds the time up to the
// round's start first; otherwise each read comes one wait interval late. An
// unusable state reports false.
func (s *WaitState) ListDue() bool {
	if !s.usable() || (s.stateListRead && s.stateSinceList < waitListInterval) {
		return false
	}
	s.stateListRead = true
	s.stateSinceList = 0
	return true
}

// Token encodes the carried part of the state for the resume member: the
// strict JSON payload in base64url, a '.', and the first 16 bytes of the
// payload's SHA-256 in base64url. Times and durations are whole
// milliseconds, truncated.
func (s WaitState) Token() (string, error) {
	if !s.usable() {
		return "", errWaitStateUnusable
	}
	b := s.stateBinding
	digest := b.digest()
	target, err := b.Target().MarshalText()
	if err != nil {
		return "", err
	}
	members := map[string]any{
		"target":  string(target),
		"binding": hex.EncodeToString(digest[:]),
		"start":   s.stateStartMs,
		"elapsed": s.stateElapsed.Milliseconds(),
	}
	switch b.Target() {
	case WaitTargetCI:
		members["noSuites"] = streakJSON(s.stateNoSuites)
		members["ciChecks"] = streakJSON(s.stateCIChecks)
		members["list"] = streakJSON(s.stateList)
	case WaitTargetReviews, WaitTargetChosenReview:
		members["mentions"] = streakJSON(s.stateMentions)
		members["baseHead"] = streakJSON(s.stateBaseHead)
		rows := make(map[string]any, len(s.stateRows))
		for i, profile := range b.reviews() {
			rows[profileName(profile)] = streakJSON(s.stateRows[i])
		}
		members["reviewState"] = rows
		if b.Target() == WaitTargetReviews {
			names := make([]string, len(s.stateWaiting))
			for i, row := range s.stateWaiting {
				names[i] = profileName(row)
			}
			members["waitingRows"] = names
		} else {
			members["posted"] = waitPostedNames[s.statePosted]
		}
	default:
		return "", errWaitStateUnusable
	}
	payload, err := json.Marshal(members)
	if err != nil {
		return "", err
	}
	check := sha256.Sum256(payload)
	token := waitTokenEncoding.EncodeToString(payload) + "." + waitTokenEncoding.EncodeToString(check[:waitTokenCheckBytes])
	if len(token) > maxWaitTokenBytes {
		return "", errWaitStateUnusable
	}
	return token, nil
}

// profileName is a declared profile's name; a binding holds declared
// profiles only.
func profileName(p ReviewProfile) string {
	text, _ := p.MarshalText()
	return string(text)
}

// streakJSON is a streak's token value: null when it is not running, else
// its whole milliseconds.
func streakJSON(w waitStreak) any {
	if !w.streakOn {
		return nil
	}
	return w.streakLen.Milliseconds()
}

// DecodeWaitState checks a --resume token against b and the wall-clock time
// now (form, check sum, no future time, consistent values, the binding) and
// returns the state. Any failure is ErrInvalidInput; the error names the rule,
// never a value of the token.
//
// Contract: nothing of the token is repaired. A token is accepted only when
// its payload is strict JSON with exactly the members of b's target, its
// values pass every rule, and its binding digest is b's.
func DecodeWaitState(token string, b WaitBinding, now time.Time) (WaitState, error) {
	if !b.usable() {
		return WaitState{}, errWaitBindingUnusable
	}
	payload, err := decodeWaitToken(token)
	if err != nil {
		return WaitState{}, err
	}
	s := WaitState{stateBinding: b, stateRows: make([]waitStreak, len(b.reviews()))}
	if err := s.readPayload(payload); err != nil {
		return WaitState{}, err
	}
	nowMs := now.UnixMilli()
	if s.stateStartMs > nowMs {
		return WaitState{}, errTokenFuture
	}
	if s.stateElapsed.Milliseconds() > nowMs-s.stateStartMs+waitClockTolerance.Milliseconds() {
		return WaitState{}, errTokenElapsed
	}
	for _, w := range s.streaks() {
		if w.streakLen > s.stateElapsed {
			return WaitState{}, errTokenStreak
		}
	}
	if s.statePosted != waitPostedUnread && !b.posted() {
		return WaitState{}, errTokenPosted
	}
	return s, nil
}

// decodeWaitToken checks the token's form and check part and returns its
// payload.
func decodeWaitToken(token string) ([]byte, error) {
	if len(token) > maxWaitTokenBytes {
		return nil, errTokenLength
	}
	for i := range len(token) {
		if !validWaitTokenByte(token[i]) {
			return nil, errTokenAlphabet
		}
	}
	payloadPart, checkPart, ok := strings.Cut(token, ".")
	if !ok || payloadPart == "" || checkPart == "" || strings.Contains(checkPart, ".") {
		return nil, errTokenParts
	}
	payload, err := waitTokenEncoding.DecodeString(payloadPart)
	if err != nil {
		return nil, errTokenEncoding
	}
	check, err := waitTokenEncoding.DecodeString(checkPart)
	if err != nil {
		return nil, errTokenEncoding
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(check, sum[:waitTokenCheckBytes]) {
		return nil, errTokenCheck
	}
	return payload, nil
}

func validWaitTokenByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.'
}

// readPayload reads the payload as strict JSON with exactly the members of
// the token's target into s, and checks the target, the binding digest, and
// the waiting rows against the state's binding.
func (s *WaitState) readPayload(payload []byte) error {
	b := s.stateBinding
	target, values, err := waitPayloadMembers(payload)
	if err != nil {
		return err
	}
	if target != b.Target() {
		return errTokenTarget
	}
	digest, err := values["binding"].AsString()
	if err != nil || !validHex(digest, hex.EncodedLen(sha256.Size)) {
		return errTokenPayload
	}
	// The binding is compared before the members read against its --review
	// profiles, so a continuation whose --review differs is named a binding
	// difference.
	want := b.digest()
	if digest != hex.EncodeToString(want[:]) {
		return errTokenBinding
	}
	if s.stateStartMs, err = values["start"].AsNonNegativeInt64(); err != nil {
		return errTokenPayload
	}
	elapsed, err := parseWaitMs(values["elapsed"])
	if err != nil {
		return err
	}
	s.stateElapsed = elapsed
	if err := s.readStreaks(values); err != nil {
		return err
	}
	if target == WaitTargetReviews {
		if s.stateWaiting, err = parseTokenWaitingRows(values["waitingRows"], b); err != nil {
			return err
		}
	}
	if target == WaitTargetChosenReview {
		if s.statePosted, err = parseWaitPosted(values["posted"]); err != nil {
			return err
		}
	}
	return nil
}

// waitPayloadMembers parses the payload and returns its target and its
// members, which must be exactly the members of that target.
func waitPayloadMembers(payload []byte) (WaitTarget, map[string]strictjson.Value, error) {
	obj, err := strictjson.ParseObject(payload)
	if err != nil {
		return 0, nil, errTokenPayload
	}
	head, err := obj.Collect("target")
	if err != nil {
		return 0, nil, errTokenPayload
	}
	targetName, err := strictjson.RequiredString(head, "target")
	if err != nil {
		return 0, nil, errTokenPayload
	}
	target, ok := waitTargetByName(targetName)
	if !ok {
		return 0, nil, errTokenPayload
	}
	keys := append([]string{"target", "binding", "start", "elapsed"}, waitTokenStreakKeys(target)...)
	switch target {
	case WaitTargetReviews:
		keys = append(keys, "reviewState", "waitingRows")
	case WaitTargetChosenReview:
		keys = append(keys, "reviewState", "posted")
	}
	members, err := obj.CollectOnly(keys...)
	if err != nil {
		return 0, nil, errTokenPayload
	}
	for _, key := range keys {
		if _, err := strictjson.Required(members, key); err != nil {
			return 0, nil, errTokenPayload
		}
	}
	return target, members, nil
}

// waitTokenStreakKeys names the token members of a target's item streaks,
// in the order of the first streaks streaks returns.
func waitTokenStreakKeys(target WaitTarget) []string {
	if target == WaitTargetCI {
		return []string{"noSuites", "ciChecks", "list"}
	}
	return []string{"mentions", "baseHead"}
}

// readStreaks reads the item streaks and, for a review wait, the row
// streaks of the reviewState member.
func (s *WaitState) readStreaks(values map[string]strictjson.Value) error {
	streaks := s.streaks()
	for i, key := range waitTokenStreakKeys(s.stateBinding.Target()) {
		w, err := parseWaitStreak(values[key])
		if err != nil {
			return err
		}
		*streaks[i] = w
	}
	if s.stateBinding.Target() == WaitTargetCI {
		return nil
	}
	return s.parseRowStreaks(values["reviewState"])
}

// maxWaitMs bounds a duration read from a token, so converting it to a
// time.Duration cannot overflow; the wall-clock check bounds it far below.
const maxWaitMs = math.MaxInt64 / int64(time.Millisecond)

func waitTargetByName(name string) (WaitTarget, bool) {
	for _, t := range WaitTargets() {
		if text, err := t.MarshalText(); err == nil && string(text) == name {
			return t, true
		}
	}
	return 0, false
}

func parseWaitStreak(v strictjson.Value) (waitStreak, error) {
	if v.IsNull() {
		return waitStreak{}, nil
	}
	d, err := parseWaitMs(v)
	if err != nil {
		return waitStreak{}, err
	}
	return waitStreak{streakOn: true, streakLen: d}, nil
}

// parseWaitMs reads a non-negative whole number of milliseconds that fits a
// time.Duration.
func parseWaitMs(v strictjson.Value) (time.Duration, error) {
	ms, err := v.AsNonNegativeInt64()
	if err != nil || ms > maxWaitMs {
		return 0, errTokenPayload
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// parseRowStreaks reads the reviewState member: an object whose members are
// exactly the binding's --review profiles. A chosen-review wait has one.
func (s *WaitState) parseRowStreaks(v strictjson.Value) error {
	b := s.stateBinding
	obj, err := v.AsObject()
	if err != nil {
		return errTokenPayload
	}
	names := make([]string, len(b.reviews()))
	for i, profile := range b.reviews() {
		names[i] = profileName(profile)
	}
	if b.Target() == WaitTargetChosenReview && len(names) != 1 {
		return errTokenPayload
	}
	members, err := obj.CollectOnly(names...)
	if err != nil {
		return errTokenPayload
	}
	for i, name := range names {
		row, err := strictjson.Required(members, name)
		if err != nil {
			return errTokenPayload
		}
		if s.stateRows[i], err = parseWaitStreak(row); err != nil {
			return err
		}
	}
	return nil
}

// parseTokenWaitingRows reads the waitingRows member: profile names, each a
// distinct profile of the binding's --review.
func parseTokenWaitingRows(v strictjson.Value, b WaitBinding) ([]ReviewProfile, error) {
	items, err := v.AsArray()
	if err != nil {
		return nil, errTokenPayload
	}
	var rows []ReviewProfile
	for _, item := range items {
		name, err := item.AsString()
		if err != nil {
			return nil, errTokenPayload
		}
		profile, err := ParseReviewProfile(name)
		if err != nil {
			return nil, errTokenPayload
		}
		rows = append(rows, profile)
	}
	if !validWaitingRows(b, rows) {
		return nil, errTokenWaitingRows
	}
	return rows, nil
}

func parseWaitPosted(v strictjson.Value) (waitPosted, error) {
	name, err := v.AsString()
	if err != nil {
		return 0, errTokenPayload
	}
	for i, n := range waitPostedNames {
		if n == name {
			return waitPosted(i), nil
		}
	}
	return 0, errTokenPayload
}

// Returns lists the reasons a wait of the target can return, in the order of
// WaitReturns; a value that is not a target has none. JudgeWaitRound returns
// each of them but call-limit, which cmd/fixprguard decides.
func (t WaitTarget) Returns() []WaitReturn {
	switch t {
	case WaitTargetCI:
		return []WaitReturn{
			WaitReturnStopResult, WaitReturnFinished, WaitReturnNewThread, WaitReturnHeadChanged,
			WaitReturnCallLimit, WaitReturnWaitLimit,
		}
	case WaitTargetReviews:
		return []WaitReturn{
			WaitReturnStopResult, WaitReturnFinished, WaitReturnMention, WaitReturnCallLimit, WaitReturnWaitLimit,
		}
	case WaitTargetChosenReview:
		return []WaitReturn{
			WaitReturnStopResult, WaitReturnFinished, WaitReturnMention, WaitReturnRequestReplaced,
			WaitReturnCallLimit, WaitReturnWaitLimit,
		}
	default:
		return nil
	}
}

// Limits lists the whole-wait limits a wait-limit return of the target can
// name, in the order JudgeWaitRound checks them; a value that is not a target
// has none.
func (t WaitTarget) Limits() []WaitLimit {
	switch t {
	case WaitTargetCI:
		return []WaitLimit{WaitLimitCIOverall, WaitLimitNoSuites, WaitLimitCallFailed}
	case WaitTargetReviews:
		return []WaitLimit{WaitLimitCallFailed}
	case WaitTargetChosenReview:
		return []WaitLimit{WaitLimitCallFailed, WaitLimitRequestAbsent}
	default:
		return nil
	}
}

const (
	// waitCIOverallLimit is how long a ci wait waits for suites that run.
	waitCIOverallLimit = 60 * time.Minute
	// waitNoSuitesLimit is how long a ci wait waits for a suite to appear.
	waitNoSuitesLimit = 5 * time.Minute
	// waitCallFailedLimit is how long one item may keep failing to be read.
	waitCallFailedLimit = 15 * time.Minute
	// waitRequestAbsentLimit is how long a chosen-review wait waits for the
	// request it posted to appear.
	waitRequestAbsentLimit = 2 * time.Minute
	// maxWaitAtOnce is how many rounds in a row may read again without the
	// interval; the rounds after them wait it.
	maxWaitAtOnce = 3
)

// WaitRound is what one round read: the results pr-state would print for the
// same items, and the list read's error when it stopped. List and ListErr are
// both nil when the round did not read list; exactly one is set when it did.
// A review wait sets Mentions and one review state per --review; a ci wait
// sets CIChecks.
type WaitRound struct {
	Mentions     *MentionScanResult
	ReviewStates []PRReviewState
	List         *ThreadList
	ListErr      error
	CIChecks     *CIChecksResult
	HeadMatch    HeadMatch
}

// WaitNext is what the judgment says to do after a round. The zero value is
// to return.
type WaitNext int

// What a wait does after a round.
const (
	WaitNextReturn     WaitNext = iota // return with WaitDecision.Return
	WaitNextAfterDelay                 // read again after the interval
	WaitNextAtOnce                     // read again without waiting
)

// WaitDecision is the result of JudgeWaitRound. Return, Limit, and LimitItem
// are meaningful only when Next is WaitNextReturn, and LimitRow only when
// LimitItem is WaitLimitItemReviewState.
type WaitDecision struct {
	Next      WaitNext
	Return    WaitReturn
	Limit     WaitLimit
	LimitItem WaitLimitItem
	LimitRow  ReviewProfile
}

// verdict is what one rule of the round says: nothing, read again, read
// again at once, or return with a reason. The zero value says nothing.
type verdict struct {
	kind   verdictKind
	reason WaitReturn
}

type verdictKind int

const (
	verdictNone verdictKind = iota
	verdictReread
	verdictAtOnce
	verdictReturn
)

func returnWith(r WaitReturn) verdict { return verdict{kind: verdictReturn, reason: r} }

var (
	verdictSilent   = verdict{}
	verdictRereadIt = verdict{kind: verdictReread}
	verdictStop     = returnWith(WaitReturnStopResult)
)

// JudgeWaitRound applies the rules of one round in order, updates the
// streaks, the posted request's state, and the count of reads made at once,
// and, when the round asks to read again, checks the whole-wait limits. The
// caller adds the elapsed time with AddElapsed first. It reads nothing.
//
// Contract: a nil or unusable state, and a round that holds a result the
// rules do not name (a value outside an enum, an item the target does not
// read, a missing item, review states that are not one per --review), return
// stop-result, so no such round reads as a reason to keep waiting. A
// whole-wait limit is a reason only for a round that meets no return rule.
func JudgeWaitRound(s *WaitState, r WaitRound, lists WaitLists) WaitDecision {
	stop := WaitDecision{Next: WaitNextReturn, Return: WaitReturnStopResult}
	if s == nil || !s.usable() {
		return stop
	}
	if !s.roundShapeValid(r) {
		return stop
	}
	s.updateStreaks(r)
	v := s.judgeRules(r, lists)
	switch v.kind {
	case verdictReturn:
		s.stateAtOnce = 0
		return WaitDecision{Next: WaitNextReturn, Return: v.reason}
	case verdictAtOnce:
		s.stateAtOnce++
	default:
		s.stateAtOnce = 0
	}
	if d, ok := s.reachedLimit(r); ok {
		return d
	}
	if v.kind == verdictAtOnce && s.stateAtOnce <= maxWaitAtOnce {
		return WaitDecision{Next: WaitNextAtOnce}
	}
	return WaitDecision{Next: WaitNextAfterDelay}
}

// roundShapeValid reports whether r holds exactly the items the state's
// target reads: for ci, ci-checks and at most one of list and its error; for
// a review wait, mentions and one review state per --review, in any order.
func (s *WaitState) roundShapeValid(r WaitRound) bool {
	b := s.stateBinding
	if b.Target() == WaitTargetCI {
		return r.CIChecks != nil && r.Mentions == nil && len(r.ReviewStates) == 0 &&
			(r.List == nil || r.ListErr == nil)
	}
	if r.Mentions == nil || r.CIChecks != nil || r.List != nil || r.ListErr != nil ||
		len(r.ReviewStates) != len(b.reviews()) {
		return false
	}
	for _, p := range b.reviews() {
		if s.rowIndex(r, p) < 0 {
			return false
		}
	}
	return true
}

// rowIndex returns the index in r of the one review state of profile p, or
// -1 when it has none or more than one.
func (s *WaitState) rowIndex(r WaitRound, p ReviewProfile) int {
	found := -1
	for i, st := range r.ReviewStates {
		if st.Profile != p {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = i
	}
	return found
}

// updateStreaks updates the streak of every item the round read with that
// item's own result, whichever rule decides the round: a call-failed result
// starts a streak that is not running, and any other result ends it. The
// no-suites streak starts on a pending result with no suite and ends only on
// a pending result with one.
func (s *WaitState) updateStreaks(r WaitRound) {
	s.stateRows = slices.Clone(s.stateRows) // a value copy shares the rows; keep each state's own
	if s.stateBinding.Target() == WaitTargetCI {
		ci := r.CIChecks
		setStreak(&s.stateCIChecks, ci.State == ghci.StateUnreadable && ci.Reason == ghci.UnreadableCall)
		if ci.State == ghci.StatePending {
			if ci.Suites == 0 {
				setStreak(&s.stateNoSuites, true)
			} else {
				s.stateNoSuites = waitStreak{}
			}
		}
		if r.List != nil || r.ListErr != nil {
			setStreak(&s.stateList, r.ListErr != nil && IsGHCallFailure(r.ListErr))
		}
		return
	}
	setStreak(&s.stateMentions, r.Mentions.State == MentionScanUnreadable && r.Mentions.Reason == UnreadableCall)
	for i, p := range s.stateBinding.reviews() {
		st := r.ReviewStates[s.rowIndex(r, p)]
		setStreak(&s.stateRows[i], st.State == RequestUnreadable && st.Reason == UnreadableCall)
	}
	setStreak(&s.stateBaseHead, r.HeadMatch.Result == HeadMatchUndecided && r.HeadMatch.Reason == HeadMatchReasonBaseCallFailed)
}

// setStreak starts w when failing and it is not running, and ends it when
// not failing.
func setStreak(w *waitStreak, failing bool) {
	switch {
	case !failing:
		*w = waitStreak{}
	case !w.streakOn:
		*w = waitStreak{streakOn: true}
	}
}

// judgeRules applies rule 0 and rules 1 to 5 of the design in order and
// updates the posted request's state in the rounds that may change it.
func (s *WaitState) judgeRules(r WaitRound, lists WaitLists) verdict {
	b := s.stateBinding
	if b.Target() == WaitTargetCI {
		if v := judgeCI(r, lists.KnownThreads); v.kind != verdictNone {
			return v
		}
		if v := judgeHeadMatch(b.Target(), r.HeadMatch); v.kind != verdictNone {
			return v
		}
		switch r.CIChecks.State {
		case ghci.StatePassed, ghci.StateFailed:
			return returnWith(WaitReturnFinished)
		case ghci.StatePending:
			return verdictSilent
		default:
			return verdictStop
		}
	}
	// Rule 0: a replacement read by an earlier round comes before this
	// round's results.
	if b.posted() && s.statePosted == waitPostedReplaced {
		return returnWith(WaitReturnRequestReplaced)
	}
	mentions := judgeMentions(r.Mentions, lists.ApprovedURLs)
	rows := s.judgeRows(r)
	head := judgeHeadMatch(b.Target(), r.HeadMatch)
	if b.posted() && (mentions.kind == verdictNone || mentions == returnWith(WaitReturnMention)) &&
		rows.kind == verdictNone && head.kind == verdictNone {
		s.updatePosted(r)
	}
	for _, v := range []verdict{mentions, rows, head} {
		if v.kind != verdictNone {
			return v
		}
	}
	return s.judgeReviewsDone(r)
}

// judgeMentions is rule 1: a stop, a mention the caller cannot continue
// past or has not approved, or a read to retry.
func judgeMentions(m *MentionScanResult, approved ApprovedURLs) verdict {
	switch m.State {
	case MentionScanOK:
		for _, f := range m.Mentions {
			if (!f.ByUser && !f.ByBot) || (f.ByBot && !approved.has(f.URL)) {
				return returnWith(WaitReturnMention)
			}
		}
		return verdictSilent
	case MentionScanUnreadable:
		switch m.Reason {
		case UnreadableCall:
			return verdictRereadIt
		default:
			return verdictStop
		}
	default:
		return verdictStop
	}
}

// judgeRows is rule 2: the review states' stops first, whatever the other
// rows hold, then a row's read to retry.
func (s *WaitState) judgeRows(r WaitRound) verdict {
	b := s.stateBinding
	reread := false
	for _, st := range r.ReviewStates {
		waitingAtStart := b.Target() == WaitTargetChosenReview || slices.Contains(s.stateWaiting, st.Profile)
		switch st.State {
		case RequestIndeterminate:
			return verdictStop
		case RequestUnreadable:
			switch st.Reason {
			case UnreadableCall:
				reread = true
			case UnreadableLimit:
				if waitingAtStart {
					return verdictStop
				}
			default:
				return verdictStop
			}
		case RequestRateLimited, RequestSkipped, RequestUnrecognized, RequestTimedOut:
			if b.Target() == WaitTargetReviews && waitingAtStart {
				return verdictStop
			}
		case RequestNone, RequestWaiting, RequestCompleted:
		default:
			return verdictStop
		}
	}
	if reread {
		return verdictRereadIt
	}
	return verdictSilent
}

// judgeCI is rule 3: ci-checks and, when the round read it, list. A return
// of either comes before a retry of the other; of two returns, stop-result,
// head-changed, and new-thread come first in that order.
func judgeCI(r WaitRound, known KnownThreads) verdict {
	ci := verdictSilent
	switch c := r.CIChecks; c.State {
	case ghci.StateUnreadable:
		switch c.Reason {
		case ghci.UnreadableHeadChanged:
			ci = returnWith(WaitReturnHeadChanged)
		case ghci.UnreadableCall:
			ci = verdictRereadIt
		default:
			ci = verdictStop
		}
	case ghci.StatePending, ghci.StatePassed, ghci.StateFailed:
	default:
		ci = verdictStop
	}
	list := verdictSilent
	switch {
	case r.ListErr != nil && IsGHCallFailure(r.ListErr):
		list = verdictRereadIt
	case r.ListErr != nil:
		list = verdictStop
	case r.List != nil:
		for _, th := range r.List.Threads {
			if !known.has(th.ThreadID) {
				list = returnWith(WaitReturnNewThread)
				break
			}
		}
	}
	for _, reason := range []WaitReturn{WaitReturnStopResult, WaitReturnHeadChanged, WaitReturnNewThread} {
		if ci == returnWith(reason) || list == returnWith(reason) {
			return returnWith(reason)
		}
	}
	if ci.kind != verdictNone {
		return ci
	}
	return list
}

// judgeHeadMatch is rule 4, which the caller applies only when the rules
// before it say nothing. A ci wait compares with --head and reads no base
// head, so only a review wait reads base-call-failed or review-state-head,
// and only a ci wait reads ci-head-changed; any other result stops.
func judgeHeadMatch(target WaitTarget, h HeadMatch) verdict {
	ci := target == WaitTargetCI
	switch {
	case h.Result == HeadMatchAgreed && h.Reason == HeadMatchReasonNone:
		return verdictSilent
	case !ci && h.Result == HeadMatchDiffered && h.Reason == HeadMatchReasonReviewStateHead:
		return verdict{kind: verdictAtOnce}
	case ci && h.Result == HeadMatchDiffered && h.Reason == HeadMatchReasonCIHeadChanged:
		return returnWith(WaitReturnHeadChanged)
	case !ci && h.Result == HeadMatchUndecided && h.Reason == HeadMatchReasonBaseCallFailed:
		return verdictRereadIt
	default:
		return verdictStop
	}
}

// updatePosted moves the posted request's state: unread or read becomes read
// when the selected row's request is the posted one, and read becomes
// replaced when it is another or none. The caller calls it only in a round
// whose mentions and selected row were read without a stop and whose head
// match neither stops nor reads again.
func (s *WaitState) updatePosted(r WaitRound) {
	if !s.stateBinding.posted() {
		return
	}
	req := r.ReviewStates[0].Request
	same := req != nil && req.ID == s.stateBinding.postedID()
	switch {
	case same && s.statePosted != waitPostedReplaced:
		s.statePosted = waitPostedRead
	case !same && s.statePosted == waitPostedRead:
		s.statePosted = waitPostedReplaced
	}
}

// judgeReviewsDone is rule 5 of a review wait: a replaced posted request
// first, then the end of the wait.
func (s *WaitState) judgeReviewsDone(r WaitRound) verdict {
	b := s.stateBinding
	if b.Target() == WaitTargetReviews {
		for _, st := range r.ReviewStates {
			if st.State == RequestWaiting {
				return verdictSilent
			}
		}
		return returnWith(WaitReturnFinished)
	}
	row := r.ReviewStates[0]
	if b.posted() {
		if s.statePosted == waitPostedReplaced {
			return returnWith(WaitReturnRequestReplaced)
		}
		if row.Request == nil || row.Request.ID != s.stateBinding.postedID() {
			return verdictSilent
		}
	}
	if row.State == RequestWaiting {
		return verdictSilent
	}
	return returnWith(WaitReturnFinished)
}

// reachedLimit checks the whole-wait limits of the state's target in the
// order of Limits and returns the first reached.
func (s *WaitState) reachedLimit(r WaitRound) (WaitDecision, bool) {
	limit := func(l WaitLimit, item WaitLimitItem, row ReviewProfile) (WaitDecision, bool) {
		return WaitDecision{Next: WaitNextReturn, Return: WaitReturnWaitLimit, Limit: l, LimitItem: item, LimitRow: row}, true
	}
	b := s.stateBinding
	if b.Target() == WaitTargetCI {
		ci := r.CIChecks
		if s.stateElapsed >= waitCIOverallLimit && ci.State == ghci.StatePending && ci.Suites > 0 {
			return limit(WaitLimitCIOverall, WaitLimitItemNone, ProfileUnknown)
		}
		if s.stateNoSuites.streakOn && s.stateNoSuites.streakLen >= waitNoSuitesLimit {
			return limit(WaitLimitNoSuites, WaitLimitItemNone, ProfileUnknown)
		}
	}
	for _, c := range s.callFailedStreaks() {
		if c.streak.streakOn && c.streak.streakLen >= waitCallFailedLimit {
			return limit(WaitLimitCallFailed, c.item, c.row)
		}
	}
	// The posted request is absent only when this round's selected row was
	// read and does not show it; a round that shows it, even one a retry
	// decides without reading it, does not count as absent.
	if b.Target() == WaitTargetChosenReview && b.posted() && s.statePosted == waitPostedUnread &&
		s.stateElapsed >= waitRequestAbsentLimit {
		row := r.ReviewStates[0]
		shown := row.Request != nil && row.Request.ID == b.postedID()
		if !shown && (row.State != RequestUnreadable || row.Reason != UnreadableCall) {
			return limit(WaitLimitRequestAbsent, WaitLimitItemNone, ProfileUnknown)
		}
	}
	return WaitDecision{}, false
}

// itemStreak is one item's call-failed streak and the item it is reported
// as.
type itemStreak struct {
	item   WaitLimitItem
	row    ReviewProfile
	streak waitStreak
}

// callFailedStreaks lists the target's call-failed streaks in the order of
// WaitLimitItems, the review rows in the order of --review.
func (s *WaitState) callFailedStreaks() []itemStreak {
	if s.stateBinding.Target() == WaitTargetCI {
		return []itemStreak{
			{item: WaitLimitItemCIChecks, streak: s.stateCIChecks},
			{item: WaitLimitItemList, streak: s.stateList},
		}
	}
	out := []itemStreak{{item: WaitLimitItemMentions, streak: s.stateMentions}}
	for i, p := range s.stateBinding.reviews() {
		out = append(out, itemStreak{item: WaitLimitItemReviewState, row: p, streak: s.stateRows[i]})
	}
	return append(out, itemStreak{item: WaitLimitItemBaseHead, streak: s.stateBaseHead})
}
