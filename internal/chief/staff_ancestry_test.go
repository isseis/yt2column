//go:build test && unix

package chief

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"testing/fstest"
)

// TestParsePSParents checks the lines of `ps -A -o pid=,ppid=` the reader
// accepts (the blanks ps puts before a right-aligned column included) and
// that any other line or shape makes the whole list unreadable.
func TestParsePSParents(t *testing.T) {
	t.Parallel()
	got, err := parsePSParents([]byte("    1     0\n  512     1\n12345   512\n"))
	if err != nil {
		t.Fatalf("parsePSParents: %v", err)
	}
	if want := (parentTable{1: 0, 512: 1, 12345: 512}); !maps.Equal(got, want) {
		t.Errorf("table = %v, want %v", got, want)
	}
	for name, out := range map[string]string{
		"empty":                 "",
		"no final newline":      "    1     0",
		"blank line":            "    1     0\n\n  512     1\n",
		"tab separator":         "    1\t0\n",
		"third column":          "    1     0     3\n",
		"signed number":         "   +1     0\n",
		"leading zero":          "   01     0\n",
		"trailing blank":        "    1     0 \n",
		"word":                  "  PID  PPID\n",
		"process listed twice":  "    1     0\n    1     0\n",
		"number too long":       "    1 99999999999999999999\n",
		"carriage return":       "    1     0\r\n",
		"leading tab before id": "\t1     0\n",
	} {
		if _, err := parsePSParents([]byte(out)); !errors.Is(err, errProcessList) {
			t.Errorf("%s: error = %v, want errProcessList", name, err)
		}
	}
}

// procStatus is a /proc/<pid>/status with the given PPid line.
func procStatus(ppidLine string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("Name:\tbash\nState:\tS (sleeping)\nTgid:\t7\n" + ppidLine + "TracerPid:\t0\n")}
}

// TestReadProcParents checks the /proc reader: the parent of each process
// from its status file, a process that ended after the listing left out, a
// name that is not decimal not read, and a status without exactly one PPid
// line of the accepted form unreadable.
func TestReadProcParents(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"1/status":   procStatus("PPid:\t0\n"),
		"7/status":   procStatus("PPid:\t1\n"),
		"300/status": procStatus("PPid:\t7\n"),
		// 400 ended after the listing: its directory is listed, its status
		// is gone.
		"400/cmdline": &fstest.MapFile{Data: []byte("x")},
		// Not a process: a name that is not decimal is never read, so its
		// unreadable status does not matter.
		"self/status":  procStatus("PPid:\tnot a number\n"),
		"0123/status":  procStatus("PPid:\tbad\n"),
		"sys/kernel/x": &fstest.MapFile{Data: []byte("x")},
	}
	got, err := procParents(fsys)(context.Background())
	if err != nil {
		t.Fatalf("procParents: %v", err)
	}
	if want := (parentTable{1: 0, 7: 1, 300: 7}); !maps.Equal(got, want) {
		t.Errorf("table = %v, want %v", got, want)
	}
	if _, err := got.ancestorsOf(400); !errors.Is(err, errProcessList) {
		t.Errorf("walking from the ended process 400: error = %v, want errProcessList", err)
	}
	for name, line := range map[string]string{
		"no PPid line":   "",
		"two PPid lines": "PPid:\t1\nPPid:\t1\n",
		"not a number":   "PPid:\tseven\n",
		"blank not tab":  "PPid: 1\n",
		"negative":       "PPid:\t-1\n",
		"trailing blank": "PPid:\t1 \n",
	} {
		bad := fstest.MapFS{"1/status": procStatus("PPid:\t0\n"), "9/status": procStatus(line)}
		if _, err := readProcParents(bad); !errors.Is(err, errProcessList) {
			t.Errorf("%s: error = %v, want errProcessList", name, err)
		}
	}
}

// esrchFS is a /proc whose status of one process fails to read with ESRCH,
// as a read does when the process is reaped after the open.
type esrchFS struct {
	fstest.MapFS
	pid string
}

type esrchFile struct{ fs.File }

func (esrchFile) Read([]byte) (int, error) { return 0, syscall.ESRCH }

func (f esrchFS) Open(name string) (fs.File, error) {
	file, err := f.MapFS.Open(name)
	if err == nil && name == f.pid+"/status" {
		return esrchFile{file}, nil
	}
	return file, err
}

// hiddenFS is a /proc whose status of one process cannot be opened, as
// hidepid makes another user's process.
type hiddenFS struct {
	fstest.MapFS
	pid string
}

func (f hiddenFS) Open(name string) (fs.File, error) {
	if name == f.pid+"/status" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return f.MapFS.Open(name)
}

// TestReadProcParentsHiddenProcess checks that a process hidepid hides is
// left out of the table, and that a walk reaching it is unreadable.
func TestReadProcParentsHiddenProcess(t *testing.T) {
	t.Parallel()
	fsys := hiddenFS{MapFS: fstest.MapFS{"1/status": procStatus("PPid:\t0\n"), "5/status": procStatus("PPid:\t1\n"), "7/status": procStatus("PPid:\t5\n")}, pid: "5"}
	got, err := readProcParents(fsys)
	if err != nil {
		t.Fatalf("readProcParents: %v", err)
	}
	if want := (parentTable{1: 0, 7: 5}); !maps.Equal(got, want) {
		t.Errorf("table = %v, want %v", got, want)
	}
	if _, err := got.ancestorsOf(7); !errors.Is(err, errProcessList) {
		t.Errorf("walk through the hidden process: %v, want errProcessList", err)
	}
}

// TestReadProcParentsProcessReapedWhileRead checks that a process reaped
// between the open and the read of its status is left out as ended.
func TestReadProcParentsProcessReapedWhileRead(t *testing.T) {
	t.Parallel()
	fsys := esrchFS{MapFS: fstest.MapFS{"1/status": procStatus("PPid:\t0\n"), "7/status": procStatus("PPid:\t1\n")}, pid: "7"}
	got, err := readProcParents(fsys)
	if err != nil {
		t.Fatalf("readProcParents: %v", err)
	}
	if want := (parentTable{1: 0}); !maps.Equal(got, want) {
		t.Errorf("table = %v, want %v", got, want)
	}
}

// TestAncestorsOf checks the walk up the parents: it stops at PID 1 or 0,
// and a process not in the table or a loop makes the chain unreadable.
func TestAncestorsOf(t *testing.T) {
	t.Parallel()
	table := parentTable{1: 0, 50: 1, 60: 50, 70: 60, 80: 81, 81: 80, 90: 99}
	chain, err := table.ancestorsOf(70)
	if err != nil {
		t.Fatalf("ancestorsOf(70): %v", err)
	}
	if want := map[int64]struct{}{70: {}, 60: {}, 50: {}}; !maps.Equal(chain, want) {
		t.Errorf("chain = %v, want %v", chain, want)
	}
	for name, from := range map[string]int64{"loop": 80, "parent not listed": 90, "start not listed": 1000} {
		if _, err := table.ancestorsOf(from); !errors.Is(err, errProcessList) {
			t.Errorf("%s: error = %v, want errProcessList", name, err)
		}
	}
}

// ancestryWorld is a fake Herdr and ps for the ancestry check: the tool's
// parent chain is 900 (the Claude Code process of the staff pane w1:p1, whose
// shell is 800) up to the terminal 700 and launchd.
type ancestryWorld struct {
	rec *recorder
	a   staffAncestry
}

// standardPS is the process list of ancestryWorld: the staff pane's shell 800
// and Claude Code 900 (its foreground group), the tool's own Bash 950, a
// worker pane's shell 810 and Claude Code 910, and a shell pane 820.
const standardPS = "    1     0\n  700     1\n  800   700\n  900   800\n  950   900\n  810   700\n  910   810\n  820   700\n"

// newAncestryWorld returns the world with environ as the process environment
// of the commands (so a test can set HERDR_PANE_ID and PATH) and ps as the
// process list.
func newAncestryWorld(t *testing.T, environ []string, ps string) *ancestryWorld {
	t.Helper()
	rec := newRecorder(t)
	rec.reply("/bin/ps -A -o pid=,ppid=", []byte(ps))
	rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 800, 900, 900))
	rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 810, 910, 910))
	rec.reply("herdr pane process-info --pane w1:p3", processInfoOutput("w1:p3", 820, 820, 820))
	cmds := rec.commands(environ)
	return &ancestryWorld{rec: rec, a: staffAncestry{herdr: NewHerdr(cmds), parents: psParents(cmds), ppid: 950}}
}

// ancestryPanes are the panes of workspace w1 in ancestryWorld, and one of
// w2.
var ancestryPanes = []fakePane{
	{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: "/work/tree", Agent: "claude"},
	{Pane: "w1:p2", Tab: "w1:t1", Workspace: "w1", Dir: "/work/tree", Agent: "claude"},
	{Pane: "w1:p3", Tab: "w1:t1", Workspace: "w1", Dir: "/work/tree"},
	{Pane: "w2:p1", Tab: "w2:t1", Workspace: "w2", Dir: "/other"},
}

// listed returns the listed panes of fakes.
func listed(t *testing.T, fakes []fakePane) []listedPane {
	t.Helper()
	panes, err := parsePaneList(paneListOutput(fakes))
	if err != nil {
		t.Fatal(err)
	}
	return panes
}

// requireRefusal checks that err is the ancestry check's refusal of kind want.
func requireRefusal(t *testing.T, err error, want AncestryRefusal) {
	t.Helper()
	if !errors.Is(err, errNotStaffPane) {
		t.Fatalf("error = %v, want a refusal (errNotStaffPane)", err)
	}
	if got, ok := ancestryRefusalOf(err); !ok || got != want {
		t.Errorf("refusal = %v, %v; want %v", got, ok, want)
	}
}

// TestAncestryRefusalNames pins the not_staff_pane detail names the output
// carries, the zero value included.
func TestAncestryRefusalNames(t *testing.T) {
	t.Parallel()
	for r, want := range map[AncestryRefusal]string{AncestryUnverifiable: "unverifiable", AncestryNotAncestor: "not_ancestor", AncestryProcessChanged: "process_changed", AncestryAgentPane: "agent_pane", AncestryNotForeground: "not_foreground", AncestryWorkspaceCount: "workspace_count", AncestryRefusal(99): "unverifiable"} {
		if got := r.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", int(r), got, want)
		}
	}
	if _, ok := ancestryRefusalOf(errors.New("other")); ok {
		t.Error("an error that is no refusal was read as one")
	}
}

// TestIdentifyStaffCaller checks how staff-start finds the pane that called
// it: by the shell or the foreground process group in the tool's parent
// chain, exactly one pane, whatever HERDR_PANE_ID and PATH say, and ps run
// from its fixed path.
func TestIdentifyStaffCaller(t *testing.T) {
	t.Parallel()
	// HERDR_PANE_ID names the worker pane and PATH puts a fake ps first:
	// neither may change the answer.
	environ := []string{"HERDR_PANE_ID=w1:p2", "PATH=/tmp/fake-bin:/usr/bin"}
	candidates := func(t *testing.T) []listedPane { return listed(t, ancestryPanes[:3]) }

	t.Run("the pane whose process is an ancestor", func(t *testing.T) {
		w := newAncestryWorld(t, environ, standardPS)
		got, err := identifyStaffCaller(context.Background(), w.a, candidates(t))
		if err != nil {
			t.Fatalf("identifyStaffCaller: %v", err)
		}
		if got.Process() != (staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 900}) || got.ViaShell() {
			t.Errorf("caller = %+v, want w1:p1 with group 900", got)
		}
		for _, c := range w.rec.recorded() {
			if c.name != herdrProgram && c.name != "/bin/ps" {
				t.Errorf("ran %q, want only herdr and the absolute /bin/ps", c.name)
			}
		}
	})
	t.Run("the shell alone in the chain", func(t *testing.T) {
		// The tool runs under the shell 800 directly, not under Claude Code.
		w := newAncestryWorld(t, environ, standardPS)
		w.a.ppid = 800
		got, err := identifyStaffCaller(context.Background(), w.a, candidates(t))
		if err != nil || got.Process().pane.id != "w1:p1" {
			t.Fatalf("caller = %+v, %v; want w1:p1", got, err)
		}
	})
	t.Run("a worker's call names the worker pane, never the staff pane", func(t *testing.T) {
		w := newAncestryWorld(t, environ, standardPS+"  960   910\n")
		w.a.ppid = 960
		got, err := identifyStaffCaller(context.Background(), w.a, candidates(t))
		if err != nil || got.Process().pane.id != "w1:p2" {
			t.Fatalf("caller = %+v, %v; want w1:p2", got, err)
		}
	})
	t.Run("no pane in the chain", func(t *testing.T) {
		w := newAncestryWorld(t, environ, standardPS+"  970   700\n")
		w.a.ppid = 970
		_, err := identifyStaffCaller(context.Background(), w.a, candidates(t))
		requireRefusal(t, err, AncestryNotAncestor)
	})
	t.Run("two panes in the chain", func(t *testing.T) {
		// A process under the worker's Claude Code whose parent chain also
		// passes the staff pane cannot happen, so the fake gives the worker
		// pane the staff pane's shell.
		w := newAncestryWorld(t, environ, standardPS)
		w.rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 800, 910, 910))
		_, err := identifyStaffCaller(context.Background(), w.a, candidates(t))
		requireRefusal(t, err, AncestryUnverifiable)
	})
}

// TestStaffNextRefusesOtherPane checks the staff-next check against the
// staff-active record: it passes only for the recorded process in the
// tool's chain, refuses a changed process or a call from another pane
// whatever HERDR_PANE_ID says, and whatever it answers leaves the records as
// they were.
func TestStaffNextRefusesOtherPane(t *testing.T) {
	t.Parallel()
	environ := []string{"HERDR_PANE_ID=w1:p1"}
	cases := []struct {
		name    string
		active  []byte // nil: no record
		ps      string
		ppid    int64
		setup   func(w *ancestryWorld)
		want    AncestryRefusal
		wantErr error // a failure that is no refusal
		pass    bool
	}{
		{name: "the recorded process is an ancestor", active: validStaffActiveJSON("w1:p1", 900), ps: standardPS, ppid: 950, pass: true},
		{
			name: "the staff pane runs another process", active: validStaffActiveJSON("w1:p1", 900), ps: standardPS, ppid: 950,
			setup: func(w *ancestryWorld) {
				w.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 800, 905, 905))
			},
			want: AncestryProcessChanged,
		},
		// A worker calls staff-next with HERDR_PANE_ID set to the staff pane.
		{name: "a worker's call", active: validStaffActiveJSON("w1:p1", 900), ps: standardPS + "  960   910\n", ppid: 960, want: AncestryNotAncestor},
		// The shell of the staff pane is in the chain but the recorded
		// process is not: the staff session's process must be the caller.
		{name: "the staff pane's shell without its process", active: validStaffActiveJSON("w1:p1", 900), ps: standardPS + "  961   800\n", ppid: 961, want: AncestryNotAncestor},
		{name: "no staff-active record", ps: standardPS, ppid: 950, wantErr: errNoStaffActive},
		{name: "an unreadable staff-active record", active: []byte(`{"version":1}`), ps: standardPS, ppid: 950, wantErr: errRecord},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			records := newTestWorkspaceRecords(t)
			if c.active != nil {
				writeStaffFile(t, records, staffActiveFile, c.active)
			}
			writeStaffFile(t, records, staffPaneFile, validStaffPaneJSON("w1:p1", 900))
			before := recordsSnapshot(t, records)
			w := newAncestryWorld(t, environ, c.ps)
			w.a.ppid = c.ppid
			if c.setup != nil {
				c.setup(w)
			}
			got, rec, err := checkStaffNextCaller(context.Background(), w.a, records)
			switch {
			case c.pass:
				if err != nil || rec == nil || got.Process() != (staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 900}) || got.ViaShell() {
					t.Fatalf("check = %+v, %+v, %v; want a pass for w1:p1 and 900", got, rec, err)
				}
			case c.wantErr != nil:
				if !errors.Is(err, c.wantErr) || errors.Is(err, errNotStaffPane) {
					t.Fatalf("error = %v, want %v", err, c.wantErr)
				}
			default:
				requireRefusal(t, err, c.want)
			}
			if after := recordsSnapshot(t, records); !maps.Equal(after, before) {
				t.Errorf("records changed: before %v, after %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			}
		})
	}
}

// TestCheckStaffReleaseCaller checks the staff-release check: the recorded
// staff pane passes by its shell or its current process, whatever the record
// says; when that pane is gone, or only an unfinished assignment is left,
// only a shell pane with no agent passes; and the records are left as they
// were.
func TestCheckStaffReleaseCaller(t *testing.T) {
	t.Parallel()
	shellPS := standardPS + "  830   820\n"
	cases := []struct {
		name     string
		active   []byte
		pane     []byte
		panes    []fakePane
		ps       string
		ppid     int64
		setup    func(w *ancestryWorld)
		want     AncestryRefusal
		wantErr  error
		pass     *staffProcess
		viaShell bool
	}{
		{
			name: "the recorded staff pane's process", active: validStaffActiveJSON("w1:p1", 900), panes: ancestryPanes, ps: standardPS, ppid: 950,
			pass: &staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 900},
		},
		{
			// The staff session crashed and the human started a new one in
			// the same pane: the record names 900, the pane now runs 905.
			name: "a new session in the staff pane", active: validStaffActiveJSON("w1:p1", 900), panes: ancestryPanes, ps: standardPS + "  905   800\n  955   905\n", ppid: 955,
			setup: func(w *ancestryWorld) {
				w.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 800, 905, 905))
			},
			pass: &staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 905},
		},
		{
			name: "the staff pane record when no workflow is active", pane: validStaffPaneJSON("w1:p1", 900), panes: ancestryPanes, ps: standardPS, ppid: 950,
			pass: &staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 900},
		},
		{name: "a worker's call", active: validStaffActiveJSON("w1:p1", 900), panes: ancestryPanes, ps: standardPS + "  960   910\n", ppid: 960, want: AncestryNotAncestor},
		{
			// A shell pane with no agent does not pass while the staff pane
			// is still there.
			name: "a shell pane while the staff pane is there", active: validStaffActiveJSON("w1:p1", 900), panes: ancestryPanes, ps: shellPS, ppid: 830, want: AncestryNotAncestor,
		},
		{
			name: "a shell pane after the staff pane is gone", active: validStaffActiveJSON("w1:p9", 900), panes: ancestryPanes, ps: shellPS, ppid: 830,
			pass: &staffProcess{pane: PaneID{id: "w1:p3"}, pgid: 820}, viaShell: true,
		},
		{
			name: "a shell pane when no staff record is left", panes: ancestryPanes, ps: shellPS, ppid: 830,
			pass: &staffProcess{pane: PaneID{id: "w1:p3"}, pgid: 820}, viaShell: true,
		},
		{
			// The tool runs under the staff pane's shell only, not under
			// its recorded process: the shell of the recorded pane passes.
			name: "the recorded staff pane's shell", active: validStaffActiveJSON("w1:p1", 900), panes: ancestryPanes, ps: standardPS + "  961   800\n", ppid: 961,
			pass: &staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 900},
		},
		{
			// Two shell panes of the workspace are ancestors: which one is
			// the caller cannot be told.
			name: "two shell panes after the staff pane is gone", active: validStaffActiveJSON("w1:p9", 900), ps: shellPS, ppid: 830,
			panes: append(slices.Clone(ancestryPanes), fakePane{Pane: "w1:p4", Tab: "w1:t1", Workspace: "w1", Dir: "/work/tree"}),
			setup: func(w *ancestryWorld) {
				w.rec.reply("herdr pane process-info --pane w1:p4", processInfoOutput("w1:p4", 700, 700, 700))
			},
			want: AncestryUnverifiable,
		},
		{
			// The worker's pane has an agent, so its shell never passes.
			name: "a worker's call after the staff pane is gone", active: validStaffActiveJSON("w1:p9", 900), panes: ancestryPanes, ps: standardPS + "  960   910\n", ppid: 960, want: AncestryNotAncestor,
		},
		{
			name: "a shell pane of another workspace", active: validStaffActiveJSON("w1:p9", 900), ps: standardPS + "  830   700\n  840   830\n", ppid: 840,
			panes: append(slices.Clone(ancestryPanes), fakePane{Pane: "w2:p2", Tab: "w2:t1", Workspace: "w2", Dir: "/other"}),
			setup: func(w *ancestryWorld) {
				w.rec.reply("herdr pane process-info --pane w2:p2", processInfoOutput("w2:p2", 830, 830, 830))
			},
			want: AncestryNotAncestor,
		},
		{
			name: "the recorded pane in another workspace", active: validStaffActiveJSON("w2:p1", 900), panes: ancestryPanes, ps: standardPS, ppid: 950,
			want: AncestryUnverifiable,
		},
		{name: "an unreadable staff-active record", active: []byte(`{}`), panes: ancestryPanes, ps: standardPS, ppid: 950, wantErr: errRecord},
		{name: "an unreadable staff pane record", pane: []byte(`{}`), panes: ancestryPanes, ps: standardPS, ppid: 950, wantErr: errRecord},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			records := newTestWorkspaceRecords(t)
			if c.active != nil {
				writeStaffFile(t, records, staffActiveFile, c.active)
			}
			if c.pane != nil {
				writeStaffFile(t, records, staffPaneFile, c.pane)
			}
			before := recordsSnapshot(t, records)
			w := newAncestryWorld(t, []string{"HERDR_PANE_ID=w1:p1"}, c.ps)
			w.rec.reply("herdr pane list", paneListOutput(c.panes))
			w.a.ppid = c.ppid
			if c.setup != nil {
				c.setup(w)
			}
			got, err := checkStaffReleaseCaller(context.Background(), w.a, records, "w1")
			switch {
			case c.pass != nil:
				if err != nil || got.Process() != *c.pass || got.ViaShell() != c.viaShell {
					t.Fatalf("check = %+v, %v; want %+v via shell %v", got, err, *c.pass, c.viaShell)
				}
			case c.wantErr != nil:
				if !errors.Is(err, c.wantErr) || errors.Is(err, errNotStaffPane) {
					t.Fatalf("error = %v, want %v", err, c.wantErr)
				}
			default:
				requireRefusal(t, err, c.want)
			}
			if after := recordsSnapshot(t, records); !maps.Equal(after, before) {
				t.Errorf("records changed: before %v, after %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			}
		})
	}
}

// TestAncestryUnreadable checks that each of the three checks refuses as
// unverifiable, and leaves the records as they were, when a value it needs
// cannot be read: the process list (a malformed line, a loop, the tool's
// parent not listed, no reader), or Herdr's answer about a pane.
func TestAncestryUnreadable(t *testing.T) {
	t.Parallel()
	checks := map[string]func(t *testing.T, w *ancestryWorld, records WorkspaceRecords) error{
		"staff-start": func(t *testing.T, w *ancestryWorld, _ WorkspaceRecords) error {
			_, err := identifyStaffCaller(context.Background(), w.a, listed(t, ancestryPanes[:3]))
			return err
		},
		"staff-next": func(_ *testing.T, w *ancestryWorld, records WorkspaceRecords) error {
			_, _, err := checkStaffNextCaller(context.Background(), w.a, records)
			return err
		},
		"staff-release": func(_ *testing.T, w *ancestryWorld, records WorkspaceRecords) error {
			_, err := checkStaffReleaseCaller(context.Background(), w.a, records, "w1")
			return err
		},
	}
	breaks := map[string]func(w *ancestryWorld){
		"a malformed ps line": func(w *ancestryWorld) {
			w.rec.reply("/bin/ps -A -o pid=,ppid=", []byte(standardPS+"garbage\n"))
		},
		"a loop in the chain": func(w *ancestryWorld) {
			w.rec.reply("/bin/ps -A -o pid=,ppid=", []byte("  950   951\n  951   950\n"))
		},
		"the tool's parent not listed": func(w *ancestryWorld) {
			w.rec.reply("/bin/ps -A -o pid=,ppid=", []byte("    1     0\n"))
		},
		"ps fails":  func(w *ancestryWorld) { w.rec.fail("/bin/ps -A -o pid=,ppid=", errInjected) },
		"no reader": func(w *ancestryWorld) { w.a.parents = nil },
		"herdr cannot report the staff pane": func(w *ancestryWorld) {
			w.rec.fail("herdr pane process-info --pane w1:p1", errInjected)
		},
		"herdr cannot list the panes": func(w *ancestryWorld) { w.rec.fail("herdr pane list", errInjected) },
	}
	for check, run := range checks {
		for name, breakIt := range breaks {
			if name == "herdr cannot list the panes" && check != "staff-release" {
				continue // only staff-release reads the pane list
			}
			t.Run(check+"/"+name, func(t *testing.T) {
				t.Parallel()
				records := newTestWorkspaceRecords(t)
				writeStaffFile(t, records, staffActiveFile, validStaffActiveJSON("w1:p1", 900))
				writeStaffFile(t, records, staffPaneFile, validStaffPaneJSON("w1:p1", 900))
				before := recordsSnapshot(t, records)
				w := newAncestryWorld(t, []string{"HERDR_PANE_ID=w1:p1"}, standardPS)
				w.rec.reply("herdr pane list", paneListOutput(ancestryPanes))
				breakIt(w)
				requireRefusal(t, run(t, w, records), AncestryUnverifiable)
				if after := recordsSnapshot(t, records); !maps.Equal(after, before) {
					t.Errorf("records changed")
				}
			})
		}
	}
}

// TestHerdrReadRefusalMark checks that only a refusal that came from a failed
// Herdr read carries the mark a wait's poll round tolerates: a changed
// process group, a process that is no ancestor, and a failed process list
// do not.
func TestHerdrReadRefusalMark(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		ps   string
		set  func(w *ancestryWorld)
		want bool
	}{
		{"herdr cannot report the staff pane", standardPS, func(w *ancestryWorld) {
			w.rec.fail("herdr pane process-info --pane w1:p1", errInjected)
		}, true},
		{"process group changed", standardPS, func(w *ancestryWorld) {
			w.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 800, 905, 905))
		}, false},
		{"not an ancestor", standardPS + "  960   910\n", func(w *ancestryWorld) { w.a.ppid = 960 }, false},
		{"ps fails", standardPS, func(w *ancestryWorld) { w.rec.fail("/bin/ps -A -o pid=,ppid=", errInjected) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			records := newTestWorkspaceRecords(t)
			writeStaffFile(t, records, staffActiveFile, validStaffActiveJSON("w1:p1", 900))
			writeStaffFile(t, records, staffPaneFile, validStaffPaneJSON("w1:p1", 900))
			w := newAncestryWorld(t, []string{"HERDR_PANE_ID=w1:p1"}, c.ps)
			w.a.ppid = 950
			c.set(w)
			_, _, err := checkStaffNextCaller(context.Background(), w.a, records)
			if !errors.Is(err, errNotStaffPane) {
				t.Fatalf("error = %v, want a refusal", err)
			}
			if got := herdrReadRefusal(err); got != c.want {
				t.Errorf("herdrReadRefusal = %v, want %v", got, c.want)
			}
		})
	}
}

// callerWorld is a fake Herdr and ps for checkStaffCaller. The human started
// the tool 950 in the shell 800 of pane w1:p1, which works at the root of tree
// beside the worker w1:p2 (shell 810, Claude Code 910); w2:p1 works elsewhere.
type callerWorld struct {
	*ancestryWorld
	tree  Worktree
	panes []fakePane
}

const callerPS = "    1     0\n  700     1\n  800   700\n  950   800\n  810   700\n  910   810\n  820   700\n"

func newCallerWorld(t *testing.T) *callerWorld {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The variable names the worker's pane and a fake ps comes first on PATH:
	// neither may change the answer.
	w := &callerWorld{
		ancestryWorld: newAncestryWorld(t, []string{"HERDR_PANE_ID=w1:p2", "PATH=/tmp/fake-bin:/usr/bin"}, callerPS),
		tree:          Worktree{path: dir},
		panes: []fakePane{
			{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: dir},
			{Pane: "w1:p2", Tab: "w1:t1", Workspace: "w1", Dir: dir, Agent: "claude"},
			{Pane: "w2:p1", Tab: "w2:t1", Workspace: "w2", Dir: t.TempDir()},
		},
	}
	w.a.ppid, w.a.self = 800, 950
	w.processes("w1:p1", 800, 950)
	w.processes("w1:p2", 810, 910)
	w.processes("w2:p1", 820, 820)
	w.rec.replyFunc("herdr pane list", func() reply { return reply{out: paneListOutput(w.panes)} })
	return w
}

// processes sets the shell and the foreground process group of pane.
func (w *callerWorld) processes(pane string, shell, group int) {
	w.rec.reply("herdr pane process-info --pane "+pane, processInfoOutput(pane, shell, group, group))
}

func (w *callerWorld) ps(out string) {
	w.rec.reply("/bin/ps -A -o pid=,ppid=", []byte(out))
}

// wantStaffCaller is the caller of an unchanged callerWorld.
var wantStaffCaller = staffCaller{process: staffProcess{pane: PaneID{id: "w1:p1"}, pgid: 950}, workspace: "w1"}

// TestCheckStaffCaller checks that the tool started by the human in a shell
// pane passes, and that an input which breaks one condition alone, but for the
// worker's child, is refused for that condition.
func TestCheckStaffCaller(t *testing.T) {
	t.Parallel()
	t.Run("started in the shell", func(t *testing.T) {
		t.Parallel()
		w := newCallerWorld(t)
		got, err := checkStaffCaller(context.Background(), w.a, w.tree)
		if err != nil || got != wantStaffCaller {
			t.Fatalf("caller = %+v, %v; want %+v", got, err, wantStaffCaller)
		}
		for _, c := range w.rec.recorded() {
			if c.name != herdrProgram && c.name != "/bin/ps" {
				t.Errorf("ran %q, want only herdr and the absolute /bin/ps", c.name)
			}
		}
	})
	t.Run("a pane elsewhere in a deleted directory", func(t *testing.T) {
		t.Parallel()
		w := newCallerWorld(t)
		w.panes[2].Dir = w.tree.String() + "/deleted"
		if _, err := checkStaffCaller(context.Background(), w.a, w.tree); err != nil {
			t.Error(err)
		}
	})
	psRead := "/bin/ps -A -o pid=,ppid="
	for name, c := range map[string]struct {
		change func(t *testing.T, w *callerWorld)
		want   AncestryRefusal
	}{
		"no pane at the root": {func(t *testing.T, w *callerWorld) {
			w.panes[0].Dir, w.panes[1].Dir = t.TempDir(), t.TempDir()
		}, AncestryWorkspaceCount},
		"two workspaces at the root": {func(_ *testing.T, w *callerWorld) {
			w.panes[2].Dir = w.tree.String()
		}, AncestryWorkspaceCount},
		"a shell of another workspace": {func(_ *testing.T, w *callerWorld) {
			w.a.ppid = 820
			w.processes("w1:p1", 800, 800)
			w.processes("w2:p1", 820, 950)
		}, AncestryNotAncestor},
		"the shells of two panes": {func(_ *testing.T, w *callerWorld) {
			w.panes = append(w.panes, fakePane{Pane: "w1:p3", Tab: "w1:t1", Workspace: "w1", Dir: w.tree.String()})
			w.processes("w1:p3", 700, 950)
		}, AncestryUnverifiable},
		"an agent reported in the pane": {func(_ *testing.T, w *callerWorld) {
			w.panes[0].Agent = "claude"
		}, AncestryAgentPane},
		// Two conditions fail here, as they do for a real worker's child: the
		// agent reported in the pane is told first.
		"a worker's child": {func(_ *testing.T, w *callerWorld) {
			w.a.ppid = 910
		}, AncestryAgentPane},
		"the child of an agent not reported": {func(_ *testing.T, w *callerWorld) {
			w.ps(callerPS + "  900   800\n")
			w.a.ppid = 900
			w.processes("w1:p1", 800, 900)
		}, AncestryNotForeground},
		"the child of an agent through another terminal": {func(_ *testing.T, w *callerWorld) {
			w.ps(callerPS + "  900   800\n  940   900\n")
			w.a.ppid = 940
			w.processes("w1:p1", 800, 900)
		}, AncestryNotForeground},
		"in the background of the shell": {func(_ *testing.T, w *callerWorld) {
			w.processes("w1:p1", 800, 800)
		}, AncestryNotForeground},
		"own process not known": {func(_ *testing.T, w *callerWorld) { w.a.self = 0 }, AncestryUnverifiable},
		"a malformed ps line":   {func(_ *testing.T, w *callerWorld) { w.ps(callerPS + "garbage\n") }, AncestryUnverifiable},
		"a loop in the chain":   {func(_ *testing.T, w *callerWorld) { w.ps("  800   801\n  801   800\n") }, AncestryUnverifiable},
		"parent not listed":     {func(_ *testing.T, w *callerWorld) { w.ps("    1     0\n") }, AncestryUnverifiable},
		"ps fails":              {func(_ *testing.T, w *callerWorld) { w.rec.fail(psRead, errInjected) }, AncestryUnverifiable},
		"no reader":             {func(_ *testing.T, w *callerWorld) { w.a.parents = nil }, AncestryUnverifiable},
		"herdr cannot list the panes": {func(_ *testing.T, w *callerWorld) {
			w.rec.replyFunc("herdr pane list", func() reply { return reply{err: errInjected} })
		}, AncestryUnverifiable},
		"herdr cannot report the pane": {func(_ *testing.T, w *callerWorld) {
			w.rec.fail("herdr pane process-info --pane w1:p1", errInjected)
		}, AncestryUnverifiable},
		// Whether its shell is an ancestor too stays unknown.
		"herdr cannot report another pane": {func(_ *testing.T, w *callerWorld) {
			w.rec.fail("herdr pane process-info --pane w1:p2", errInjected)
		}, AncestryUnverifiable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newCallerWorld(t)
			c.change(t, w)
			_, err := checkStaffCaller(context.Background(), w.a, w.tree)
			requireRefusal(t, err, c.want)
		})
	}
}

// TestRecheckStaffCaller checks the check right before a send: it passes in
// the pane of the start, refuses in another one, and refuses after a single
// failed read even when the next read would succeed.
func TestRecheckStaffCaller(t *testing.T) {
	t.Parallel()
	recheck := func(w *callerWorld) error {
		return recheckStaffCaller(context.Background(), w.a, w.tree, wantStaffCaller)
	}
	if err := recheck(newCallerWorld(t)); err != nil {
		t.Errorf("in the pane of the start: %v", err)
	}
	w := newCallerWorld(t)
	w.panes[0].Pane = "w1:p4"
	w.processes("w1:p4", 800, 950)
	requireRefusal(t, recheck(w), AncestryNotAncestor)

	for _, line := range []string{"herdr pane list", "herdr pane process-info --pane w1:p1", "/bin/ps -A -o pid=,ppid="} {
		w := newCallerWorld(t)
		out := map[string][]byte{
			"herdr pane list":                      paneListOutput(w.panes),
			"herdr pane process-info --pane w1:p1": processInfoOutput("w1:p1", 800, 950, 950),
			"/bin/ps -A -o pid=,ppid=":             []byte(callerPS),
		}[line]
		reads := 0
		w.rec.replyFunc(line, func() reply {
			if reads++; reads == 1 {
				return reply{err: errInjected}
			}
			return reply{out: out}
		})
		t.Run(line, func(t *testing.T) { requireRefusal(t, recheck(w), AncestryUnverifiable) })
	}
}
