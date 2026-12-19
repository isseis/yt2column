//go:build test

package paneinput_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// task0088 returns the task number 0088.
func task0088(t *testing.T) paneinput.TaskID {
	t.Helper()
	task, err := paneinput.ParseTaskID("0088")
	if err != nil {
		t.Fatalf("ParseTaskID: %v", err)
	}
	return task
}

func mustPR(t *testing.T, s string) fixprguard.PRNumber {
	t.Helper()
	pr, err := fixprguard.ParsePRNumber(s)
	if err != nil {
		t.Fatalf("ParsePRNumber(%q): %v", s, err)
	}
	return pr
}

func TestParseNumbers(t *testing.T) {
	t.Run("task", func(t *testing.T) {
		if got := task0088(t).String(); got != "0088" {
			t.Errorf("ParseTaskID(0088) = %q", got)
		}
		for _, s := range []string{"", "88", "00888", "008a", "-088", "0\uff18\uff188", " 088"} {
			if _, err := paneinput.ParseTaskID(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseTaskID(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
	t.Run("issue", func(t *testing.T) {
		issue, err := paneinput.ParseIssueNumber("836")
		if err != nil || issue.String() != "836" {
			t.Errorf("ParseIssueNumber(836) = %q, %v", issue.String(), err)
		}
		for _, s := range []string{"", "0", "0836", "+1", "-1", "1e3", "#836", "1234567890"} {
			if _, err := paneinput.ParseIssueNumber(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseIssueNumber(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
	t.Run("OpenCode model", func(t *testing.T) {
		const name = "DeepSeek V4.1 Flash 1017 OpenCode Go"
		m, err := paneinput.ParseOpenCodeModel(name)
		if err != nil || m.String() != name {
			t.Fatalf("ParseOpenCodeModel(%q) = %q, %v", name, m.String(), err)
		}
		for _, s := range []string{"", " DeepSeek", "DeepSeek ", "DeepSeek  V4.1", "DeepSeek\tV4.1", "DeepSeek \u00b7 V4.1", "a\x7f"} {
			if _, err := paneinput.ParseOpenCodeModel(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseOpenCodeModel(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
	t.Run("OpenCode effort", func(t *testing.T) {
		e, err := paneinput.ParseOpenCodeEffort("high")
		if err != nil || e.String() != "high" || !e.Matches("high") || e.Matches("medium") || e.Matches("") {
			t.Fatalf("ParseOpenCodeEffort(high) = %q, %v", e.String(), err)
		}
		none, err := paneinput.ParseOpenCodeEffort("-")
		if err != nil || none.String() != "-" || !none.Matches("") || none.Matches("-") || none.Matches("high") {
			t.Fatalf("ParseOpenCodeEffort(-) = %q, %v", none.String(), err)
		}
		if (paneinput.OpenCodeEffort{}).Matches("") || (paneinput.OpenCodeEffort{}).String() != "" {
			t.Error("zero OpenCodeEffort matched or had non-empty String")
		}
		for _, s := range []string{"", " high", "high ", "high medium", "high\tlow", "a\x7f", "high\u00b7low"} {
			if _, err := paneinput.ParseOpenCodeEffort(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseOpenCodeEffort(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
	t.Run("Claude effort", func(t *testing.T) {
		for _, want := range []struct {
			text   string
			effort paneinput.ClaudeEffort
		}{
			{"low", paneinput.ClaudeEffortLow},
			{"medium", paneinput.ClaudeEffortMedium},
			{"high", paneinput.ClaudeEffortHigh},
			{"xhigh", paneinput.ClaudeEffortXHigh},
			{"max", paneinput.ClaudeEffortMax},
		} {
			got, err := paneinput.ParseClaudeEffort(want.text)
			if err != nil || got != want.effort || got.String() != want.text {
				t.Errorf("ParseClaudeEffort(%q) = %d (%q), %v; want %d", want.text, got, got.String(), err, want.effort)
			}
		}
		if paneinput.ClaudeEffortUnknown.String() != "" || paneinput.ClaudeEffort(99).String() != "" {
			t.Error("invalid ClaudeEffort had non-empty String")
		}
		for _, s := range []string{"", "-", "Medium", "medium ", "ultra", "none"} {
			if _, err := paneinput.ParseClaudeEffort(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseClaudeEffort(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
}

// TestOpenCodeModelMatchesWhole pins the whole-text comparison: a model name
// that is a prefix of the shown text does not match it.
func TestOpenCodeModelMatchesWhole(t *testing.T) {
	short, err := paneinput.ParseOpenCodeModel("DeepSeek V4.1")
	if err != nil {
		t.Fatal(err)
	}
	if short.Matches("DeepSeek V4.1 Flash 1017 OpenCode Go") {
		t.Error("a prefix of the shown model matched it")
	}
	if !short.Matches("DeepSeek V4.1") {
		t.Error("the same text did not match")
	}
	if (paneinput.OpenCodeModel{}).Matches("") {
		t.Error("the zero model matched an empty status line")
	}
}

// TestOpenCodeModelPattern pins the version placeholder: which cells parse as a
// pattern, which are rejected, and the exact texts a pattern matches.
func TestOpenCodeModelPattern(t *testing.T) {
	t.Run("parse", func(t *testing.T) {
		for _, s := range []string{
			"DeepSeek V4.1 Flash {version} OpenCode Go",
			"{version} OpenCode Go",
			"DeepSeek V4.1 Flash {version}",
		} {
			// String is the routing cell as written, {version} included: chief
			// shows it as the expected model.
			m, err := paneinput.ParseOpenCodeModel(s)
			if err != nil || m.String() != s {
				t.Errorf("ParseOpenCodeModel(%q) = %q, %v", s, m.String(), err)
			}
		}
		for _, s := range []string{
			"DeepSeek {version} Flash {version}",
			"{version}",
			"DeepSeek V4.1 Flash {Version} OpenCode Go",
			"DeepSeek V4.1 Flash {version}x OpenCode Go",
			"DeepSeek V4.1 Flash x{version} OpenCode Go",
		} {
			if _, err := paneinput.ParseOpenCodeModel(s); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("ParseOpenCodeModel(%q) error = %v, want ErrInvalid", s, err)
			}
		}
	})
	for _, tc := range []struct {
		name    string
		cell    string
		shown   string
		matches bool
	}{
		{"new version", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214 OpenCode Go", true},
		{"old version", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1017 OpenCode Go", true},
		{"no version word", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash OpenCode Go", true},
		{"non-digit word", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash beta OpenCode Go", false},
		{"full-width digits", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash \uff11\uff12\uff11\uff14 OpenCode Go", false},
		{"signed digits", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash +1214 OpenCode Go", false},
		{"two words", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214 1 OpenCode Go", false},
		{"other word before", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Pro 1214 OpenCode Go", false},
		{"missing last word", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214 OpenCode", false},
		{"two spaces after version", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214  OpenCode Go", false},
		{"empty version word", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash  OpenCode Go", false},
		{"changed word before", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Fla5h 1214 OpenCode Go", false},
		{"changed word after", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214 OpenCode Gx", false},
		{"extra word before", "DeepSeek V4.1 Flash {version} OpenCode Go", "Big DeepSeek V4.1 Flash 1214 OpenCode Go", false},
		{"extra word after", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek V4.1 Flash 1214 OpenCode Go Go", false},
		{"shorter than the words", "DeepSeek V4.1 Flash {version} OpenCode Go", "DeepSeek Go", false},
		{"overlap with version", "A B {version} B C", "A B 7 B C", true},
		{"overlap without version", "A B {version} B C", "A B B C", true},
		{"overlap shorter", "A B {version} B C", "A B C", false},
		{"first with version", "{version} Go", "12 Go", true},
		{"first without version", "{version} Go", "Go", true},
		{"first leading space", "{version} Go", " Go", false},
		{"last with version", "Go {version}", "Go 12", true},
		{"last without version", "Go {version}", "Go", true},
		{"last trailing space", "Go {version}", "Go ", false},
		{"name is exact", "DeepSeek V4.1 Flash 1017 OpenCode Go", "DeepSeek V4.1 Flash 1214 OpenCode Go", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := paneinput.ParseOpenCodeModel(tc.cell)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Matches(tc.shown); got != tc.matches {
				t.Errorf("ParseOpenCodeModel(%q).Matches(%q) = %t, want %t", tc.cell, tc.shown, got, tc.matches)
			}
		})
	}
}

// TestCommandText checks the line each constructor's command types.
func TestCommandText(t *testing.T) {
	task := task0088(t)
	issue, err := paneinput.ParseIssueNumber("836")
	if err != nil {
		t.Fatal(err)
	}
	build := map[string]struct {
		make  func() (paneinput.Command, error)
		text  string
		route paneinput.RouteKey
		kind  paneinput.CommandKind
		arg   string
	}{
		"mkreq":     {func() (paneinput.Command, error) { return paneinput.NewMkreq(issue) }, "/mkreq 836", paneinput.RouteTaskDocuments, paneinput.CommandMkreq, "836"},
		"mkarch":    {func() (paneinput.Command, error) { return paneinput.NewMkarch(task) }, "/mkarch 0088", paneinput.RouteTaskDocuments, paneinput.CommandMkarch, "0088"},
		"mkplan":    {func() (paneinput.Command, error) { return paneinput.NewMkplan(task) }, "/mkplan 0088", paneinput.RouteTaskDocuments, paneinput.CommandMkplan, "0088"},
		"runplan":   {func() (paneinput.Command, error) { return paneinput.NewRunplan(task, paneinput.RouteRunplanLow) }, "/runplan 0088", paneinput.RouteRunplanLow, paneinput.CommandRunplan, "0088"},
		"takeover":  {func() (paneinput.Command, error) { return paneinput.NewRunplan(task, paneinput.RouteRunplanTakeover) }, "/runplan 0088", paneinput.RouteRunplanTakeover, paneinput.CommandRunplan, "0088"},
		"runpr":     {func() (paneinput.Command, error) { return paneinput.NewRunpr(mustPR(t, "870")) }, "/runpr 870", paneinput.RouteRunpr, paneinput.CommandRunpr, "870"},
		"mergemain": {func() (paneinput.Command, error) { return paneinput.NewMergemain(mustPR(t, "1019")) }, "/mergemain 1019", paneinput.RouteMergemain, paneinput.CommandMergemain, "1019"},
		"fixpr documents": {func() (paneinput.Command, error) {
			return paneinput.NewFixpr(mustPR(t, "1230"), paneinput.RouteFixprDocuments)
		}, "/fixpr 1230", paneinput.RouteFixprDocuments, paneinput.CommandFixpr, "1230"},
		"fixpr low": {func() (paneinput.Command, error) {
			return paneinput.NewFixpr(mustPR(t, "1230"), paneinput.RouteFixprLow)
		}, "/fixpr 1230", paneinput.RouteFixprLow, paneinput.CommandFixpr, "1230"},
	}
	for name, tc := range build {
		t.Run(name, func(t *testing.T) {
			c, err := tc.make()
			if err != nil {
				t.Fatalf("constructor: %v", err)
			}
			text, err := c.Text()
			if err != nil || text != tc.text {
				t.Errorf("Text() = %q, %v; want %q", text, err, tc.text)
			}
			if c.Route() != tc.route {
				t.Errorf("Route() = %d, want %d", c.Route(), tc.route)
			}
			kind, arg, err := c.Parts()
			if err != nil || kind != tc.kind || arg != tc.arg {
				t.Errorf("Parts() = %d, %q, %v; want %d, %q", kind, arg, err, tc.kind, tc.arg)
			}
		})
	}
}

// TestNewStaffRunpr checks the staff /runpr: it types the PR with --staff,
// goes by the routing row it was built with, which is the runpr row or the
// runpr-merge-gate row and no other, gives the argument ParseRunprArg reads
// as staff mode, and needs a PR.
func TestNewStaffRunpr(t *testing.T) {
	for _, route := range []paneinput.RouteKey{paneinput.RouteRunpr, paneinput.RouteRunprMergeGate} {
		c, err := paneinput.NewStaffRunpr(mustPR(t, "870"), route)
		if err != nil {
			t.Fatalf("route %d: %v", route, err)
		}
		prompt, err := paneinput.TypeCommand(c)
		if err != nil {
			t.Fatal(err)
		}
		if text, err := prompt.Text(); err != nil || text != "/runpr 870 --staff" {
			t.Errorf("route %d: typed %q, %v; want /runpr 870 --staff", route, text, err)
		}
		if c.Route() != route {
			t.Errorf("Route() = %d, want %d", c.Route(), route)
		}
		kind, arg, err := c.Parts()
		if err != nil || kind != paneinput.CommandRunpr || arg != "870 --staff" {
			t.Fatalf("Parts() = %d, %q, %v; want runpr and 870 --staff", kind, arg, err)
		}
		if parsed, err := paneinput.ParseRunprArg(arg); err != nil || parsed.Mode() != paneinput.RunprModeStaff || parsed.PR() != mustPR(t, "870") {
			t.Errorf("ParseRunprArg(%q) = %+v, %v; want PR 870 in staff mode", arg, parsed, err)
		}
	}
	if _, err := paneinput.NewStaffRunpr(fixprguard.PRNumber{}, paneinput.RouteRunpr); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("without a PR: error = %v, want ErrInvalid", err)
	}
	for _, route := range []paneinput.RouteKey{paneinput.RouteUnknown, paneinput.RouteMergemain, paneinput.RouteFixprHigh} {
		if c, err := paneinput.NewStaffRunpr(mustPR(t, "870"), route); !errors.Is(err, paneinput.ErrInvalid) {
			t.Errorf("route %d: NewStaffRunpr = %+v, %v; want ErrInvalid", route, c, err)
		}
	}
}

// TestParseCommandKind checks that each kind's name reads back as the kind
// and that no other text, a near miss included, reads as one.
func TestParseCommandKind(t *testing.T) {
	for _, kind := range []paneinput.CommandKind{paneinput.CommandMkreq, paneinput.CommandMkarch, paneinput.CommandMkplan, paneinput.CommandRunplan, paneinput.CommandRunpr, paneinput.CommandMergemain, paneinput.CommandFixpr} {
		got, err := paneinput.ParseCommandKind(kind.Name())
		if err != nil || got != kind {
			t.Errorf("ParseCommandKind(%q) = %d, %v; want %d", kind.Name(), got, err, kind)
		}
	}
	for _, name := range []string{"", "runplan-takeover", "Runplan", "/runplan", "runplan ", "Fixpr", "/fixpr", "fixpr ", "clear", "Mergemain", "/mergemain", "mergemain ", "mergepr"} {
		if got, err := paneinput.ParseCommandKind(name); !errors.Is(err, paneinput.ErrInvalid) || got != paneinput.CommandUnknown {
			t.Errorf("ParseCommandKind(%q) = %d, %v; want CommandUnknown and ErrInvalid", name, got, err)
		}
	}
}

// TestIsConditionTaskCommand checks that exactly the six task commands are
// condition task commands: /fixpr, which is read for display, is not, and a
// kind outside the seven is not.
func TestIsConditionTaskCommand(t *testing.T) {
	cases := []struct {
		kind paneinput.CommandKind
		want bool
	}{
		{paneinput.CommandMkreq, true},
		{paneinput.CommandMkarch, true},
		{paneinput.CommandMkplan, true},
		{paneinput.CommandRunplan, true},
		{paneinput.CommandRunpr, true},
		{paneinput.CommandMergemain, true},
		{paneinput.CommandFixpr, false},
		{paneinput.CommandUnknown, false},
		{paneinput.CommandKind(99), false},
	}
	for _, c := range cases {
		if got := c.kind.IsConditionTaskCommand(); got != c.want {
			t.Errorf("CommandKind(%d).IsConditionTaskCommand() = %t, want %t", int(c.kind), got, c.want)
		}
	}
}

// TestConstructorsRejectInvalid checks that each constructor rejects a zero
// argument and a route that does not belong to its command.
func TestConstructorsRejectInvalid(t *testing.T) {
	task := task0088(t)
	cases := map[string]func() error{
		"mkreq without issue": func() error { _, err := paneinput.NewMkreq(paneinput.IssueNumber{}); return err },
		"mkarch without task": func() error { _, err := paneinput.NewMkarch(paneinput.TaskID{}); return err },
		"mkplan without task": func() error { _, err := paneinput.NewMkplan(paneinput.TaskID{}); return err },
		"runplan without task": func() error {
			_, err := paneinput.NewRunplan(paneinput.TaskID{}, paneinput.RouteRunplanHigh)
			return err
		},
		"runplan on docs route":   func() error { _, err := paneinput.NewRunplan(task, paneinput.RouteTaskDocuments); return err },
		"runplan on runpr route":  func() error { _, err := paneinput.NewRunplan(task, paneinput.RouteRunpr); return err },
		"runplan on zero route":   func() error { _, err := paneinput.NewRunplan(task, paneinput.RouteUnknown); return err },
		"runplan on out of range": func() error { _, err := paneinput.NewRunplan(task, paneinput.RouteKey(99)); return err },
		"runpr without PR":        func() error { _, err := paneinput.NewRunpr(fixprguard.PRNumber{}); return err },
		"mergemain without PR":    func() error { _, err := paneinput.NewMergemain(fixprguard.PRNumber{}); return err },
		"fixpr without PR": func() error {
			_, err := paneinput.NewFixpr(fixprguard.PRNumber{}, paneinput.RouteFixprHigh)
			return err
		},
		"fixpr on runplan route": func() error {
			_, err := paneinput.NewFixpr(mustPR(t, "5"), paneinput.RouteRunplanHigh)
			return err
		},
		"fixpr on mergemain route": func() error {
			_, err := paneinput.NewFixpr(mustPR(t, "5"), paneinput.RouteMergemain)
			return err
		},
		"fixpr on zero route": func() error {
			_, err := paneinput.NewFixpr(mustPR(t, "5"), paneinput.RouteUnknown)
			return err
		},
		"fixpr on out of range": func() error {
			_, err := paneinput.NewFixpr(mustPR(t, "5"), paneinput.RouteKey(99))
			return err
		},
		"Claude route zero model": func() error {
			_, err := paneinput.NewClaudeRoute(paneinput.ClaudeModelUnknown, paneinput.ClaudeEffortMedium)
			return err
		},
		"Claude route out of range": func() error {
			_, err := paneinput.NewClaudeRoute(paneinput.ClaudeModel(7), paneinput.ClaudeEffortMedium)
			return err
		},
		"Claude route zero effort": func() error {
			_, err := paneinput.NewClaudeRoute(paneinput.ClaudeModelOpus, paneinput.ClaudeEffortUnknown)
			return err
		},
		"Claude route effort out of range": func() error {
			_, err := paneinput.NewClaudeRoute(paneinput.ClaudeModelOpus, paneinput.ClaudeEffort(99))
			return err
		},
		"OpenCode route zero model": func() error {
			e, _ := paneinput.ParseOpenCodeEffort("high")
			_, err := paneinput.NewOpenCodeRoute(paneinput.OpenCodeModel{}, e)
			return err
		},
		"OpenCode route zero effort": func() error {
			m, _ := paneinput.ParseOpenCodeModel("DeepSeek V4.1")
			_, err := paneinput.NewOpenCodeRoute(m, paneinput.OpenCodeEffort{})
			return err
		},
		"model switch zero":          func() error { _, err := paneinput.SwitchModel(paneinput.ClaudeModelUnknown); return err },
		"model switch out of range":  func() error { _, err := paneinput.SwitchModel(paneinput.ClaudeModel(-1)); return err },
		"effort switch zero":         func() error { _, err := paneinput.SwitchEffort(paneinput.ClaudeEffortUnknown); return err },
		"effort switch out of range": func() error { _, err := paneinput.SwitchEffort(paneinput.ClaudeEffort(99)); return err },
		"command prompt of zero":     func() error { _, err := paneinput.TypeCommand(paneinput.Command{}); return err },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, paneinput.ErrInvalid) {
				t.Errorf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

// TestZeroValuesAreUnusable checks that the zero values, which no
// constructor makes, yield no text to type. Enumeration values outside their
// range are rejected by the constructors (TestConstructorsRejectInvalid).
func TestZeroValuesAreUnusable(t *testing.T) {
	if _, err := (paneinput.Command{}).Text(); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("zero Command Text error = %v, want ErrInvalid", err)
	}
	if kind, arg, err := (paneinput.Command{}).Parts(); !errors.Is(err, paneinput.ErrInvalid) || kind != paneinput.CommandUnknown || arg != "" {
		t.Errorf("zero Command Parts = %d, %q, %v; want CommandUnknown, \"\", and ErrInvalid", kind, arg, err)
	}
	if _, err := (paneinput.Prompt{}).Text(); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("zero Prompt Text error = %v, want ErrInvalid", err)
	}
	if _, err := (paneinput.Route{}).ModelText(); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("zero Route ModelText error = %v, want ErrInvalid", err)
	}
	if _, err := (paneinput.Route{}).EffortText(); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("zero Route EffortText error = %v, want ErrInvalid", err)
	}
}

// TestPromptText checks the line each prompt types.
func TestPromptText(t *testing.T) {
	runplan, err := paneinput.NewRunplan(task0088(t), paneinput.RouteRunplanHigh)
	if err != nil {
		t.Fatal(err)
	}
	command, err := paneinput.TypeCommand(runplan)
	if err != nil {
		t.Fatal(err)
	}
	opus, err := paneinput.SwitchModel(paneinput.ClaudeModelOpus)
	if err != nil {
		t.Fatal(err)
	}
	sonnet, err := paneinput.SwitchModel(paneinput.ClaudeModelSonnet)
	if err != nil {
		t.Fatal(err)
	}
	prompts := map[string]paneinput.Prompt{
		"/clear":        paneinput.ClearSession(),
		"/new":          paneinput.NewSession(),
		"/model opus":   opus,
		"/model sonnet": sonnet,
		"/runplan 0088": command,
	}
	for _, eff := range []struct {
		level paneinput.ClaudeEffort
		want  string
	}{
		{paneinput.ClaudeEffortLow, "/effort low"},
		{paneinput.ClaudeEffortMedium, "/effort medium"},
		{paneinput.ClaudeEffortHigh, "/effort high"},
		{paneinput.ClaudeEffortXHigh, "/effort xhigh"},
		{paneinput.ClaudeEffortMax, "/effort max"},
	} {
		p, err := paneinput.SwitchEffort(eff.level)
		if err != nil {
			t.Fatalf("SwitchEffort(%v): %v", eff.level, err)
		}
		prompts[eff.want] = p
	}
	for want, p := range prompts {
		if got, err := p.Text(); err != nil || got != want {
			t.Errorf("Text() = %q, %v; want %q", got, err, want)
		}
	}
}

// TestRouteModelText checks the display form of each kind of route and that
// ParseClaudeModel accepts only the two arguments.
func TestRouteModelText(t *testing.T) {
	sonnet, err := paneinput.ParseClaudeModel("sonnet")
	if err != nil {
		t.Fatal(err)
	}
	claude, err := paneinput.NewClaudeRoute(sonnet, paneinput.ClaudeEffortMedium)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := claude.ModelText(); err != nil || got != "sonnet" || claude.Agent() != paneinput.AgentClaudeCode || claude.ClaudeEffort() != paneinput.ClaudeEffortMedium {
		t.Errorf("Claude route = %d %q %v, %v", claude.Agent(), got, claude.ClaudeEffort(), err)
	}
	if got, err := claude.EffortText(); err != nil || got != "medium" {
		t.Errorf("Claude EffortText() = %q, %v; want medium", got, err)
	}
	m, err := paneinput.ParseOpenCodeModel("DeepSeek V4.1 Flash 1017 OpenCode Go")
	if err != nil {
		t.Fatal(err)
	}
	oe, err := paneinput.ParseOpenCodeEffort("high")
	if err != nil {
		t.Fatal(err)
	}
	open, err := paneinput.NewOpenCodeRoute(m, oe)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := open.ModelText(); err != nil || got != m.String() || open.Agent() != paneinput.AgentOpenCode || open.OpenCodeEffort() != oe {
		t.Errorf("OpenCode route = %d %q %v, %v", open.Agent(), got, open.OpenCodeEffort(), err)
	}
	if got, err := open.EffortText(); err != nil || got != "high" {
		t.Errorf("OpenCode EffortText() = %q, %v; want high", got, err)
	}
	for _, s := range []string{"", "Opus", "haiku", "opus ", "claude-opus-5-5"} {
		if _, err := paneinput.ParseClaudeModel(s); !errors.Is(err, paneinput.ErrInvalid) {
			t.Errorf("ParseClaudeModel(%q) error = %v, want ErrInvalid", s, err)
		}
	}
}

// TestRelayKeysFromNumbersOnly checks that a relay key is made only from an
// agent whose keys were checked and an option number of one digit, and that
// its key is that number.
func TestRelayKeysFromNumbersOnly(t *testing.T) {
	for _, agent := range []paneinput.AgentKind{paneinput.AgentClaudeCode, paneinput.AgentOpenCode} {
		for n := 1; n <= paneinput.MaxOptionNumber; n++ {
			k, err := paneinput.SelectOption(agent, n)
			if err != nil {
				t.Fatalf("SelectOption(%d, %d): %v", agent, n, err)
			}
			if key, err := k.Key(); err != nil || key != string(rune('0'+n)) {
				t.Errorf("SelectOption(%d, %d).Key() = %q, %v", agent, n, key, err)
			}
		}
	}
	for _, c := range []struct {
		agent  paneinput.AgentKind
		number int
	}{
		{paneinput.AgentClaudeCode, 0},
		{paneinput.AgentClaudeCode, -1},
		{paneinput.AgentOpenCode, paneinput.MaxOptionNumber + 1},
		{paneinput.AgentUnknown, 1},
		{paneinput.AgentKind(9), 1},
	} {
		if _, err := paneinput.SelectOption(c.agent, c.number); !errors.Is(err, paneinput.ErrInvalid) {
			t.Errorf("SelectOption(%d, %d) error = %v, want ErrInvalid", c.agent, c.number, err)
		}
	}
	if _, err := (paneinput.RelayKey{}).Key(); !errors.Is(err, paneinput.ErrInvalid) {
		t.Errorf("zero RelayKey Key error = %v, want ErrInvalid", err)
	}
}

// TestRouteKeysAreTheThirteenRows checks the list of route keys the routing
// table must have a row for: the seven task rows, the row of the /runpr staff
// sends after a stopped /runpr, and the five /fixpr rows.
func TestRouteKeysAreTheThirteenRows(t *testing.T) {
	want := []paneinput.RouteKey{
		paneinput.RouteTaskDocuments, paneinput.RouteRunplanHigh, paneinput.RouteRunplanStandardReview,
		paneinput.RouteRunplanLow, paneinput.RouteRunplanTakeover, paneinput.RouteRunpr, paneinput.RouteRunprMergeGate,
		paneinput.RouteMergemain,
		paneinput.RouteFixprDocuments, paneinput.RouteFixprHigh, paneinput.RouteFixprStandardReview,
		paneinput.RouteFixprLow, paneinput.RouteFixprOther,
	}
	if got := paneinput.RouteKeys(); !slices.Equal(got, want) {
		t.Errorf("RouteKeys() = %v, want %v", got, want)
	}
}

// TestParseRunprArg checks valid normal and staff /runpr arguments and rejects
// malformed flags, extra tokens, and invalid PR numbers.
func TestParseRunprArg(t *testing.T) {
	if got := (paneinput.RunprArg{}).String(); got != "" {
		t.Errorf("zero RunprArg.String() = %q, want empty", got)
	}
	normal, err := paneinput.ParseRunprArg("42")
	if err != nil || normal.PR().String() != "42" || normal.Mode() != paneinput.RunprModeNormal || normal.String() != "42" {
		t.Fatalf("ParseRunprArg(42) = %+v, %v", normal, err)
	}
	staff, err := paneinput.ParseRunprArg("42 --staff")
	if err != nil || staff.PR().String() != "42" || staff.Mode() != paneinput.RunprModeStaff || staff.String() != "42 --staff" {
		t.Fatalf("ParseRunprArg(42 --staff) = %+v, %v", staff, err)
	}
	for _, bad := range []string{"", "--staff", "0", "0 --staff", "42 --other", "42 --staff extra", "42  --staff", "main --staff", "42\n--staff"} {
		if _, err := paneinput.ParseRunprArg(bad); !errors.Is(err, paneinput.ErrInvalid) {
			t.Errorf("ParseRunprArg(%q) = %v, want ErrInvalid", bad, err)
		}
	}
}
