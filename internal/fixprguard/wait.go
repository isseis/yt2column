package fixprguard

import (
	"fmt"
	"slices"
	"strings"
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
