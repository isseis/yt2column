//go:build test

package chief

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TestStaffTextCoversEveryKind: every kind the view asks a text for has a
// text of its own, so a new kind cannot show as another one's words.
func TestStaffTextCoversEveryKind(t *testing.T) {
	t.Parallel()
	for s := range staffRowStateCount {
		if got := rowStateTexts[s]; got.symbol == "" || got.word == "" {
			t.Errorf("row state %d has no mark or word", s)
		}
	}
	for p := staffPhaseBeforeSend; p < staffPhaseCount; p++ {
		if staffPhaseTexts[p] == "" {
			t.Errorf("phase %d has no text", p)
		}
	}
	for s := range staffCIStateCount {
		if staffCIStateTexts[s] == "" {
			t.Errorf("CI state %d has no text", s)
		}
	}
	for _, s := range prStates {
		if staffPRStateTexts[s] == "" {
			t.Errorf("PR state %d has no text", s)
		}
	}
	for k := range relayBlockKindCount {
		if relayBlockTexts[k] == "" {
			t.Errorf("relay block %d has no text", k)
		}
	}
	for n := staffNoticeQuestionChanged; n < staffNoticeCount; n++ {
		if staffNoticeTexts[n] == "" {
			t.Errorf("notice %d has no text", n)
		}
	}
	for r, name := range staffStopNames {
		if got := stopTexts[r]; got.reason == "" || got.remedy == "" {
			t.Errorf("stop reason %s has no reason or remedy", name)
		}
	}
	for m := staffRemedyHarnessMapping; m < staffRemedyCount; m++ {
		if staffRemedyTexts[m] == "" {
			t.Errorf("remedy %d has no text", m)
		}
	}
	for c := range staffCondCount {
		if staffConditionTexts[c] == "" {
			t.Errorf("start condition %d has no text", c)
		}
	}
	for k := range staffRefusalKindCount {
		if staffRefusalTexts[k] == "" {
			t.Errorf("refusal %d has no text", k)
		}
	}
}

// TestStaffRefusalOfCaller: each refusal of the caller check shows its own
// words, and one with none, the zero value included, says that the check could
// not be made.
func TestStaffRefusalOfCaller(t *testing.T) {
	t.Parallel()
	for r, want := range map[AncestryRefusal]staffRefusalKind{
		AncestryUnverifiable:   staffRefusalUnverified,
		AncestryNotAncestor:    staffRefusalCaller,
		AncestryAgentPane:      staffRefusalAgentPane,
		AncestryNotForeground:  staffRefusalNotForeground,
		AncestryWorkspaceCount: staffRefusalWorkspaceCount,
		AncestryProcessChanged: staffRefusalUnverified,
		AncestryRefusal(99):    staffRefusalUnverified,
	} {
		if got := staffRefusalOfCaller(r); got != want {
			t.Errorf("%v shows refusal %d, want %d", r, got, want)
		}
	}
}

// TestJapaneseLiteralsLiveInStaffText: the only staff source file that holds
// a literal outside ASCII is staff_text.go.
func TestJapaneseLiteralsLiveInStaffText(t *testing.T) {
	t.Parallel()
	fset, files := parsePackageSources(t)
	var checked []string
	textHasJapanese := false
	for _, file := range files {
		name := filepath.Base(fset.Position(file.Pos()).Filename)
		if !strings.HasPrefix(name, "staff") {
			continue
		}
		checked = append(checked, name)
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING && lit.Kind != token.CHAR {
				return true
			}
			value, err := strconv.Unquote(lit.Value)
			if err != nil || !strings.ContainsFunc(value, func(r rune) bool { return r > unicode.MaxASCII }) {
				return true
			}
			if name == "staff_text.go" {
				textHasJapanese = true
				return true
			}
			t.Errorf("%s: a literal outside ASCII: move it to staff_text.go", fset.Position(lit.Pos()))
			return true
		})
	}
	for _, want := range []string{"staff_text.go", "staff_view.go", "staff_view_input.go", "staff_workflow.go"} {
		if !slices.Contains(checked, want) {
			t.Errorf("%s was not checked", want)
		}
	}
	if !textHasJapanese {
		t.Error("staff_text.go holds no literal outside ASCII, so the check reads nothing")
	}
}
