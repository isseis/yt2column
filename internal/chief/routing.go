package chief

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/harnessmapping"
	"github.com/isseis/yt2column/internal/modelpattern"
)

// errRouting reports a routing table the tool cannot read. While it cannot be
// read, no command is offered or sent.
var errRouting = errors.New("unreadable routing table")

// contextPath is the repository path of _context.md.
const contextPath = ".claude/commands/_context.md"

// The Agent cells of the routing table, which are also the Harness cells of
// the "Harness model mapping" table for the same agents, so they take their
// values from harnessmapping.
const (
	agentCellClaudeCode = harnessmapping.HarnessClaudeCode
	agentCellOpenCode   = harnessmapping.HarnessOpenCode
)

// The routing table's heading, its fixed header rows, and the staff row's name.
const (
	routingHeading   = "### Command routing"
	routingHeader    = "| Row | Command | Agent | Model | Effort |"
	routingSeparator = "|---|---|---|---|---|"
	staffRowName     = "staff"
	noEffortCell     = "-"
)

// routingRows names each route key's row in the table.
var routingRows = map[string]paneinput.RouteKey{
	"task-documents":                       paneinput.RouteTaskDocuments,
	"runplan-high":                         paneinput.RouteRunplanHigh,
	"runplan-standard+high-review":         paneinput.RouteRunplanStandardReview,
	"runplan-low":                          paneinput.RouteRunplanLow,
	"runplan-takeover":                     paneinput.RouteRunplanTakeover,
	"runpr":                                paneinput.RouteRunpr,
	"runpr-merge-gate":                     paneinput.RouteRunprMergeGate,
	"mergemain":                            paneinput.RouteMergemain,
	fixprroute.ClassDocuments.RoutingRow(): paneinput.RouteFixprDocuments,
	fixprroute.ClassHigh.RoutingRow():      paneinput.RouteFixprHigh,
	fixprroute.ClassStandardHighReview.RoutingRow(): paneinput.RouteFixprStandardReview,
	fixprroute.ClassLow.RoutingRow():                paneinput.RouteFixprLow,
	fixprroute.ClassOther.RoutingRow():              paneinput.RouteFixprOther,
}

// fixprRoute maps a routing class to the route key of its /fixpr row. A
// class with no row (ClassUnknown, or a value outside the range) has no key.
// This is the one place that turns a class into a key.
func fixprRoute(c fixprroute.Class) (paneinput.RouteKey, bool) {
	key, ok := routingRows[c.RoutingRow()]
	if !ok || c.RoutingRow() == "" {
		return paneinput.RouteUnknown, false
	}
	switch key {
	case paneinput.RouteFixprDocuments, paneinput.RouteFixprHigh, paneinput.RouteFixprStandardReview, paneinput.RouteFixprLow, paneinput.RouteFixprOther:
		return key, true
	default:
		return paneinput.RouteUnknown, false
	}
}

// StaffRoute is the staff row of the routing table: the agent staff runs on
// and the model ID pattern its session model must match. It is no
// paneinput.Route: chief never sends to it, and its Model cell is a pattern,
// not a /model argument. Only newStaffRoute makes one.
type StaffRoute struct {
	agent   paneinput.AgentKind
	pattern modelpattern.Pattern
	raw     string
}

// newStaffRoute validates agent and patternText (in the modelpattern grammar:
// a literal model ID or a prefix ending in "*") and returns a StaffRoute.
func newStaffRoute(agent paneinput.AgentKind, patternText string) (StaffRoute, error) {
	switch agent {
	case paneinput.AgentClaudeCode, paneinput.AgentOpenCode:
	default:
		return StaffRoute{}, fmt.Errorf("%w: staff agent %d", errRouting, int(agent))
	}
	if prefix, ok := strings.CutSuffix(patternText, "*"); ok {
		if !modelpattern.ValidPrefix(prefix) {
			return StaffRoute{}, fmt.Errorf("%w: staff model pattern %q", errRouting, patternText)
		}
	} else if !modelpattern.ValidLiteral(patternText) {
		return StaffRoute{}, fmt.Errorf("%w: staff model pattern %q", errRouting, patternText)
	}
	return StaffRoute{agent: agent, pattern: modelpattern.New(patternText), raw: patternText}, nil
}

// Agent returns the staff row's agent, AgentUnknown for the zero value.
func (s StaffRoute) Agent() paneinput.AgentKind { return s.agent }

// Pattern returns the validated model ID pattern of the staff row.
func (s StaffRoute) Pattern() modelpattern.Pattern { return s.pattern }

// PatternText returns the model ID pattern as written in the routing table, or
// "" for the zero value.
func (s StaffRoute) PatternText() string { return s.raw }

// Routing is the parsed routing table: one route for each route key and the
// staff row.
type Routing struct {
	routes   map[paneinput.RouteKey]paneinput.Route
	staff    StaffRoute
	hasStaff bool
}

// Route returns the route of key. The zero key, a key outside the range, and
// the zero Routing have none.
func (r Routing) Route(key paneinput.RouteKey) (paneinput.Route, error) {
	route, ok := r.routes[key]
	if !ok {
		return paneinput.Route{}, fmt.Errorf("%w: no route %d", errRouting, int(key))
	}
	return route, nil
}

// Staff returns the staff row of the routing table. The zero Routing has none.
func (r Routing) Staff() (StaffRoute, error) {
	if !r.hasStaff {
		var zero StaffRoute
		return zero, fmt.Errorf("%w: no %q row", errRouting, staffRowName)
	}
	return r.staff, nil
}

// findRoutingTable locates the single "### Command routing" section in
// contextDoc and returns its contiguous table lines.
func findRoutingTable(contextDoc []byte) ([]string, error) {
	lines := docLines(contextDoc)
	start := -1
	for i, l := range lines {
		if l.fenced || l.text != routingHeading {
			continue
		}
		if start >= 0 {
			return nil, fmt.Errorf("%w: %q twice", errRouting, routingHeading)
		}
		start = i + 1
	}
	if start < 0 {
		return nil, fmt.Errorf("%w: no %q", errRouting, routingHeading)
	}
	var table []string
	for _, l := range lines[start:] {
		if l.fenced || anyHeading.MatchString(l.text) {
			break
		}
		if strings.HasPrefix(l.text, "|") {
			table = append(table, l.text)
			continue
		}
		if len(table) > 0 {
			break
		}
	}
	if len(table) < 2 || table[0] != routingHeader || table[1] != routingSeparator {
		return nil, fmt.Errorf("%w: header", errRouting)
	}
	return table, nil
}

// ParseRouting reads the routing table of _context.md. Contract: the table is
// read only in its fixed five-column shape (its heading once, its header, then
// exactly one row for each route key and one staff row and nothing else before
// a non-table line), and every agent, model, and effort must be in the fixed
// sets; anything else rejects the whole table, so no command is sent by a
// table read in part.
func ParseRouting(contextDoc []byte) (Routing, error) {
	table, err := findRoutingTable(contextDoc)
	if err != nil {
		return Routing{}, err
	}
	routes := map[paneinput.RouteKey]paneinput.Route{}
	var staff StaffRoute
	hasStaff := false
	for _, row := range table[2:] {
		parsed, err := parseRoutingRow(row)
		if err != nil {
			return Routing{}, err
		}
		if parsed.isStaff {
			if hasStaff {
				return Routing{}, fmt.Errorf("%w: row %q twice", errRouting, staffRowName)
			}
			staff, hasStaff = parsed.staff, true
			continue
		}
		if _, dup := routes[parsed.key]; dup {
			return Routing{}, fmt.Errorf("%w: row %d twice", errRouting, int(parsed.key))
		}
		routes[parsed.key] = parsed.route
	}
	for _, key := range paneinput.RouteKeys() {
		if _, ok := routes[key]; !ok {
			return Routing{}, fmt.Errorf("%w: no row for route %d", errRouting, int(key))
		}
	}
	if !hasStaff {
		return Routing{}, fmt.Errorf("%w: no row for %q", errRouting, staffRowName)
	}
	return Routing{routes: routes, staff: staff, hasStaff: true}, nil
}

// parsedRoutingRow holds one parsed row of the routing table: either a route
// row or the staff row.
type parsedRoutingRow struct {
	isStaff bool
	key     paneinput.RouteKey
	route   paneinput.Route
	staff   StaffRoute
}

// parseRoutingRow reads one row:
// "| `<row>` | <command> | <agent> | `<model>` | `<effort>` |".
func parseRoutingRow(row string) (parsedRoutingRow, error) {
	inner, ok := strings.CutPrefix(row, "| ")
	if ok {
		inner, ok = strings.CutSuffix(inner, " |")
	}
	cells := strings.Split(inner, " | ")
	if !ok || len(cells) != 5 || strings.TrimSpace(cells[1]) == "" {
		return parsedRoutingRow{}, fmt.Errorf("%w: row %q", errRouting, row)
	}
	name, ok := codeSpan(cells[0])
	if !ok {
		return parsedRoutingRow{}, fmt.Errorf("%w: row name %q", errRouting, cells[0])
	}
	model, ok := codeSpan(cells[3])
	if !ok {
		return parsedRoutingRow{}, fmt.Errorf("%w: model %q", errRouting, cells[3])
	}
	effort, ok := codeSpan(cells[4])
	if !ok {
		return parsedRoutingRow{}, fmt.Errorf("%w: effort %q", errRouting, cells[4])
	}
	if name == staffRowName {
		sr, err := parseStaffRoutingRow(cells[2], model, effort)
		if err != nil {
			return parsedRoutingRow{}, err
		}
		return parsedRoutingRow{isStaff: true, staff: sr}, nil
	}
	key, known := routingRows[name]
	if !known {
		return parsedRoutingRow{}, fmt.Errorf("%w: row name %q", errRouting, cells[0])
	}
	route, err := parseRouteCells(cells[2], model, effort)
	if err != nil {
		return parsedRoutingRow{}, err
	}
	return parsedRoutingRow{key: key, route: route}, nil
}

func parseStaffRoutingRow(agentCell, model, effort string) (StaffRoute, error) {
	var zero StaffRoute
	if effort != noEffortCell {
		return zero, fmt.Errorf("%w: staff effort %q", errRouting, effort)
	}
	var agent paneinput.AgentKind
	switch agentCell {
	case agentCellClaudeCode:
		agent = paneinput.AgentClaudeCode
	case agentCellOpenCode:
		agent = paneinput.AgentOpenCode
	default:
		return zero, fmt.Errorf("%w: agent %q", errRouting, agentCell)
	}
	return newStaffRoute(agent, model)
}

func parseRouteCells(agentCell, model, effort string) (paneinput.Route, error) {
	var route paneinput.Route
	var err error
	switch agentCell {
	case agentCellClaudeCode:
		var m paneinput.ClaudeModel
		var e paneinput.ClaudeEffort
		if m, err = paneinput.ParseClaudeModel(model); err == nil {
			if e, err = paneinput.ParseClaudeEffort(effort); err == nil {
				route, err = paneinput.NewClaudeRoute(m, e)
			}
		}
	case agentCellOpenCode:
		var m paneinput.OpenCodeModel
		var e paneinput.OpenCodeEffort
		if m, err = paneinput.ParseOpenCodeModel(model); err == nil {
			if e, err = paneinput.ParseOpenCodeEffort(effort); err == nil {
				route, err = paneinput.NewOpenCodeRoute(m, e)
			}
		}
	default:
		return paneinput.Route{}, fmt.Errorf("%w: agent %q", errRouting, agentCell)
	}
	if err != nil {
		return paneinput.Route{}, fmt.Errorf("%w: %w", errRouting, err)
	}
	return route, nil
}

// codeSpan returns the text of a cell that is one code span and nothing else.
func codeSpan(cell string) (string, bool) {
	inner, ok := strings.CutPrefix(cell, "`")
	if !ok {
		return "", false
	}
	inner, ok = strings.CutSuffix(inner, "`")
	if !ok || inner == "" || strings.Contains(inner, "`") {
		return "", false
	}
	return inner, true
}

// ReadRouting reads the routing table from origin/main's _context.md in
// worktree, so a branch that edits the table cannot change where its own
// commands go.
func ReadRouting(ctx context.Context, cmds Commands, worktree string) (Routing, error) {
	out, err := cmds.git(ctx, worktree, "show", originMain+":"+contextPath)
	if err != nil {
		return Routing{}, err
	}
	return ParseRouting(out)
}

// ReadRoutingAt reads the routing table from _context.md of commit in
// worktree, so a /fixpr decision reads the table of the same origin/main
// commit its class was decided against, not a ref that may move in between.
func ReadRoutingAt(ctx context.Context, cmds Commands, worktree string, commit fixprroute.CommitID) (Routing, error) {
	if commit.IsZero() {
		return Routing{}, fmt.Errorf("%w: no commit", errRouting)
	}
	out, err := cmds.git(ctx, worktree, "show", commit.String()+":"+contextPath)
	if err != nil {
		return Routing{}, err
	}
	return ParseRouting(out)
}

// ReadHarnessMappingAt reads the "Harness model mapping" table of commit's
// _context.md in the worktree, as ReadRoutingAt reads the routing table, so
// staff reads both tables from the same commit and never from the work tree.
// Contract: only a table harnessmapping.Parse accepts whole is returned; a
// table it cannot read, or a file git cannot show, is an error.
func ReadHarnessMappingAt(ctx context.Context, cmds Commands, worktree string, commit fixprroute.CommitID) (harnessmapping.Table, error) {
	if commit.IsZero() {
		return harnessmapping.Table{}, fmt.Errorf("%w: no commit", harnessmapping.ErrMapping)
	}
	out, err := cmds.git(ctx, worktree, "show", commit.String()+":"+contextPath)
	if err != nil {
		return harnessmapping.Table{}, err
	}
	return harnessmapping.Parse(out)
}
