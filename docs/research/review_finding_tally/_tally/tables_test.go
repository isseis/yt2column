//go:build test

package main

import (
	"errors"
	"slices"
	"testing"
)

func TestTableLines(t *testing.T) {
	const (
		header = "| a | b |\n"
		start  = "text\n\n" + header + "|---|---|\n"
	)
	columns := []string{"a", "b"}
	for name, tc := range map[string]struct {
		text string
		bad  []int
	}{
		"no table":              {"text\n", nil},
		"empty":                 {"", []int{1}},
		"header only":           {header, nil},
		"another header":        {"| a | c |\n|---|---|\n", nil},
		"two headers":           {start + header, []int{5}},
		"no separator":          {"text\n" + header + "| 1 | 2 |\n", []int{3}},
		"space at a line end":   {"text \ntext\t\ntext\v\ntext\f\n" + header + "|---|---|\n| 1 | 2 | \n", []int{1, 2, 3, 4, 7}},
		"CR at the line ends":   {"text\n" + header + "|---|---|\n| 1 | 2 |\r\n", []int{4}},
		"no final newline":      {start + "| 1 | 2 |\n| 3 | 4 |", []int{6}},
		"text after the table":  {start + "| 1 | 2 |\n\ntext\n", []int{6, 7}},
		"other number of cells": {start + "| 1 |\n| 1 | 2 | 3 |\n| 1 | 2 | 3\n", []int{5, 6, 7}},
	} {
		file, err := readTable("--flag", "file", []byte(tc.text), columns)
		if err == nil {
			err = file.stop()
		}
		stop, ok := errors.AsType[*StopError](err)
		if !ok || stop.Rule != ErrBadTableRow || stop.Flag != "--flag" || stop.File != "file" || !slices.Equal(stop.Lines, tc.bad) {
			t.Errorf("%s: got %+v, want the lines %v", name, err, tc.bad)
			continue
		}
		// Without a table there may be no line to show, so a cause is shown.
		if noTable := slices.Contains([]string{"no table", "empty", "header only", "another header"}, name); (stop.Cause != "") != noTable {
			t.Errorf("%s: got the cause %q", name, stop.Cause)
		}
	}

	file, err := readTable("--flag", "file", []byte(start+`| 1 \| 2 |  |`+"\n|3|4|\n"), columns)
	if err != nil || file.stop() != nil {
		t.Fatalf("%v, %+v", err, file)
	}
	got := [][]string{file.rows[0].cells, file.rows[1].cells}
	if want := [][]string{{"1 | 2", ""}, {"3", "4"}}; !slices.EqualFunc(got, want, slices.Equal) || file.rows[1].line != 6 {
		t.Errorf("got %q, line %d", got, file.rows[1].line)
	}
}

func TestJudgmentsTable(t *testing.T) {
	f := newFixture(t)
	const finding = "Cross-check finding: a.go:1 criterion=prior-docs kind=go severity=major local=none handling=fixed\n"
	m := f.addPR(1, owner)
	before := f.addCommit(m, at(9, 0), finding+finding+testRun, nil)
	thread := func(id string, hour int, authors ...actor) threadItem {
		item := threadItem{ID: id, Path: "b.go", Comments: []threadComment{}}
		for _, a := range authors {
			c := comment(a, at(10, hour))
			c.ID = id
			item.Comments = append(item.Comments, c)
		}
		return item
	}
	stranger := actor{Login: "stranger", Kind: "User"}
	m.Threads = []threadItem{thread("T1", 5, owner), thread("T2", 5, owner), thread("T3", 6, owner), thread("TX", 5, owner, stranger)}
	f.addPR(2, owner).Threads = []threadItem{thread("T4", 4, owner)}
	f.addPR(3, stranger)
	record, second, run := string(recordFindingID(1, before, 1)), string(recordFindingID(1, before, 2)), string(recordFindingID(1, before, 3))

	row := func(cells ...string) []string { return cells }
	good := [][]string{
		row("F-004", "1:tT1", record, "same", "", "", "", "text"),
		row("F-004", "1:tT1", second, "different", "", "", "", "text"),
		row("F-004", "1:tT3", "1:tT1", "same", "", "", "", "text"),
		row("F-005", "1:tT1", "", "", "b", "major", "docs/a.md", "text"),
		row("F-005", "1:tT2", "", "", "b", "", "", "text"),
		row("F-005", record, "", "", "a", "critical", "", "text"),
		row("F-005", "2:tT4", "", "", "c", "minor", "", "text"),
	}
	bad := [][]string{
		row("F-006", "1:tT3", "", "", "a", "", "", "text"),
		row("F-004", "1:tT3", record, "", "", "", "", "text"),
		row("F-004", "1:tT3", second, "Same", "", "", "", "text"),
		row("F-004", "1:tT3", record, "same", "a", "", "", "text"),
		row("F-004", "1:tT3", record, "same", "", "major", "", "text"),
		row("F-004", "1:tT3", record, "same", "", "", "docs/a.md", "text"),
		row("F-004", "1:tT3", record, "same", "", "", "", ""),
		row("F-004", "1:tT3", "", "same", "", "", "", "text"),
		row("F-004", "1:tT3", run, "same", "", "", "", "text"),     // no finding
		row("F-004", "1:tT3", "1:tTX", "same", "", "", "", "text"), // an unexpected thread
		row("F-004", "1:tTX", record, "same", "", "", "", "text"),
		row("F-004", "3:tT1", record, "same", "", "", "", "text"),  // an unexpected PR
		row("F-004", "1:tT3", "2:tT4", "same", "", "", "", "text"), // another PR
		row("F-004", "1:tT2", "1:tT1", "same", "", "", "", "text"), // the same time
		row("F-004", "1:tT1", "1:tT3", "same", "", "", "", "text"), // later
		row("F-004", record, second, "same", "", "", "", "text"),   // the first stage
		row("F-005", "1:tT3", "", "", "", "", "", "text"),
		row("F-005", second, "", "", "d", "", "", "text"),
		row("F-005", "1:tT3", record, "", "a", "", "", "text"),
		row("F-005", "1:tT3", "", "same", "a", "", "", "text"),
		row("F-005", "1:tT3", "", "", "a", "unreadable", "", "text"),
		row("F-005", "1:tT3", "", "", "a", "", "docs/a.md", "text"),
		row("F-005", "1:tT3", "", "", "c", "", "docs/a.md", "text"),
		row("F-005", "1:tT3", "", "", "b", "", "/docs/a.md", "text"),
		row("F-005", "1:tT3", "", "", "b", "", ".", "text"),
		row("F-005", "1:tT3", "", "", "a", "", "", ""),
		row("F-005", run, "", "", "a", "", "", "text"),
	}
	f.judge(good...)
	f.save()
	if r := f.run(f.repo); r.code != exitOK {
		t.Fatalf("the rows of the form: %v", r.err)
	}

	var want []int
	for i := range bad {
		want = append(want, 3+len(good)+i)
	}
	stops := func(name string, rows [][]string, want []int) {
		t.Helper()
		f.judge(rows...)
		r := f.run(f.repo)
		stop, ok := errors.AsType[*StopError](r.err)
		if !ok || stop.Rule != ErrBadTableRow || stop.Flag != "--judgments" || stop.File != f.judgments || !slices.Equal(stop.Lines, want) {
			t.Errorf("%s: got %v, want the lines %v", name, r.err, want)
		}
	}
	stops("rows of another form", slices.Concat(good, bad), want)
	// Two rows about the same thing, whether they agree or not.
	stops("repeated rows", slices.Concat(good, [][]string{good[0], row("F-005", "1:tT2", "", "", "c", "", "", "text")}), []int{3, 7, 10, 11})
}

func TestLeaksTable(t *testing.T) {
	good := [][]string{
		{"leak", "2026-02-28", "999999999", "human-review", "critical", "a", "text", "#1"},
		{"leak", "2026-01-01", "1", "pr-review", "major", "b", "text", "#2"},
		{"not-leak", "2026-01-01", "2", "next-task", "minor", "c", "text", "#3"},
		{"leak", "2026-01-01", "3", "other", "", "a", "text", "#4"},
	}
	bad := [][]string{}
	// Each bad row differs from the second good one in one cell.
	for column, values := range [][]string{
		{"", "Leak"},
		{"", "2026-1-01", "2026-02-29", "2026-01-01T00:00:00Z"},
		{"", "#1", "0", "01", "-1", "1000000000"},
		{"", "review"},
		{"unreadable"},
		{"", "d"},
		{""},
		{"", "1", "#", "#0", "#01", "##1", "#a"},
	} {
		for _, value := range values {
			row := slices.Clone(good[1])
			row[column] = value
			bad = append(bad, row)
		}
	}
	bad = append(bad, good[1][:7], append(slices.Clone(good[1]), "x"))

	leaks, err := readLeaks("--leaks", "file", []byte(table(leakColumns, good)))
	want := leakRow{Status: StatusNotLeak, LeakedPR: 2, Route: RouteNextTask, Severity: SeverityMinor, Kind: JudgedC, Ref: 3}
	if err != nil || len(leaks) != len(good) || leaks[2] != want || leaks[3].Severity != SeverityNone {
		t.Fatalf("the rows of the form: %+v, %v", leaks, err)
	}
	var lines []int
	for i := range bad {
		lines = append(lines, 3+len(good)+i)
	}
	rows := slices.Concat(good, bad)
	_, err = readLeaks("--leaks", "file", []byte(table(leakColumns, rows)))
	stop, ok := errors.AsType[*StopError](err)
	if !ok || stop.Rule != ErrBadTableRow || stop.Flag != "--leaks" || !slices.Equal(stop.Lines, lines) {
		t.Errorf("got %v, want the lines %v", err, lines)
	}
}
