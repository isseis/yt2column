//go:build test

package terminaltestutil

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The environment variables that tell a copy of the test binary what to be.
const (
	roleVariable    = "TERMINAL_TEST_ROLE"
	programVariable = "TERMINAL_TEST_PROGRAM"
	roleShell       = "shell"
	roleProgram     = "program"
)

// The file descriptors a copy gets besides the terminal.
const (
	shellCommands = 3
	shellEvents   = 4
	programGate   = 3
)

// stopSignalShift is where a wait status holds the signal that stopped the
// process, on macOS and Linux.
const stopSignalShift = 8

// The commands a Shell sends its process.
const (
	commandForeground = "fg"
	commandBackground = "bg"
)

// RunChild makes a copy of the test binary that StartShell started the shell,
// or the named program, and ends the process. In any other process it returns
// at once. A test package that uses StartShell calls it first in TestMain,
// before any setup a copy must not repeat. A program's result is its exit code.
func RunChild(programs map[string]func() int) {
	switch os.Getenv(roleVariable) {
	case roleShell:
		os.Exit(runShell())
	case roleProgram:
		// The program starts once the shell has put it in the foreground.
		gate := os.NewFile(programGate, "gate")
		_, _ = gate.Read(make([]byte, 1))
		_ = gate.Close()
		program, ok := programs[os.Getenv(programVariable)]
		if !ok {
			fmt.Fprintln(os.Stderr, "no such test program")
			os.Exit(1)
		}
		os.Exit(program())
	}
}

// EventKind says what happened to the program a Shell runs. The zero value is
// no event.
type EventKind int

// The kinds of an Event.
const (
	EventNone    EventKind = iota
	EventStopped           // Code is the signal that stopped it
	EventExited            // Code is its exit code
	EventKilled            // Code is the signal that ended it
)

// Event is a change of the program's state, as a shell sees it with waitpid.
type Event struct {
	Kind EventKind
	Code int
}

// Shell is a process that stands in for an interactive shell: it leads the
// session of the pseudo-terminal and runs one program in a process group of
// its own, first in the foreground. When the program stops or ends, the shell
// takes the foreground back. Unlike a real shell it leaves the terminal's
// settings as the program left them, so a test can see them.
type Shell struct {
	// PID is the process ID of the shell, and of its process group.
	PID int
	// Program is the process ID of the program, and of its process group.
	Program int

	commands *os.File
	events   *os.File
	lines    *bufio.Reader
}

// StartShell starts a shell on the pseudo-terminal that runs the program
// RunChild knows by name.
func (p *PTY) StartShell(t *testing.T, program string) *Shell {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}
	commandsOut, commands := pipe(t)
	events, eventsIn := pipe(t)
	cmd := exec.Command(exe) //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), roleVariable+"="+roleShell, programVariable+"="+program)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = p.Slave, p.Slave, p.Slave
	cmd.ExtraFiles = []*os.File{commandsOut, eventsIn}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the shell: %v", err)
	}
	_ = commandsOut.Close()
	_ = eventsIn.Close()
	t.Cleanup(func() {
		// The shell kills its program and ends when the commands end.
		_ = commands.Close()
		timer := time.AfterFunc(waitLimit, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		_ = cmd.Wait()
	})
	s := &Shell{PID: cmd.Process.Pid, commands: commands, events: events, lines: bufio.NewReader(events)}
	s.read(t, "%d\n", &s.Program)
	return s
}

// pipe makes a pipe whose ends are closed when the test ends.
func pipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("make a pipe: %v", err)
	}
	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})
	return r, w
}

// Foreground puts the program in the foreground, as fg does. Like the bash and
// the zsh of macOS, it sends SIGCONT only to a stopped program; bash 5.3 sends
// it to a running one too.
func (s *Shell) Foreground(t *testing.T) {
	t.Helper()
	s.command(t, commandForeground)
}

// Background continues the program without the foreground, as bg does.
func (s *Shell) Background(t *testing.T) {
	t.Helper()
	s.command(t, commandBackground)
}

func (s *Shell) command(t *testing.T, command string) {
	t.Helper()
	if _, err := fmt.Fprintln(s.commands, command); err != nil {
		t.Fatalf("send %s to the shell: %v", command, err)
	}
}

// WaitEvent waits until the program stops or ends.
func (s *Shell) WaitEvent(t *testing.T) Event {
	t.Helper()
	var e Event
	s.read(t, "%d %d\n", &e.Kind, &e.Code)
	return e
}

// read reads one line the shell reports.
func (s *Shell) read(t *testing.T, format string, values ...any) {
	t.Helper()
	if err := s.events.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		t.Fatalf("limit the wait for the shell: %v", err)
	}
	line, err := s.lines.ReadString('\n')
	if err != nil {
		t.Fatalf("read what the shell reports: %v", err)
	}
	if _, err := fmt.Sscanf(line, format, values...); err != nil {
		t.Fatalf("the shell reported %q: %v", line, err)
	}
}

// runShell is the shell's process. Its standard input is the terminal of the
// session it leads.
func runShell() int {
	syscall.CloseOnExec(shellCommands)
	syscall.CloseOnExec(shellEvents)
	commands := bufio.NewScanner(os.NewFile(shellCommands, "commands"))
	events := os.NewFile(shellEvents, "events")

	// A caught signal is the default again in the program, while an ignored
	// one, which the test run may have inherited, would stay ignored.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTSTP)
	program, err := startProgram()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shell:", err)
		return 1
	}
	_, _ = fmt.Fprintln(events, program)
	ended := make(chan struct{})
	var stopped atomic.Bool
	go func() {
		defer close(ended)
		watchProgram(program, &stopped, events)
	}()
	// Once the program has ended, its ID may belong to another process group.
	hasEnded := func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}
	for commands.Scan() {
		if hasEnded() {
			continue
		}
		if commands.Text() == commandForeground {
			if err := setForeground(program); err != nil {
				fmt.Fprintln(os.Stderr, "shell: foreground:", err)
			}
		}
		if stopped.Swap(false) {
			_ = syscall.Kill(-program, syscall.SIGCONT)
		}
	}
	if !hasEnded() {
		_ = syscall.Kill(-program, syscall.SIGKILL)
	}
	// The program does not outlive the shell. A process it leaves behind in its
	// group when it ends by itself does: a program ends its own children.
	<-ended
	return 0
}

// startProgram starts the program in a process group of its own, puts it in
// the foreground, and only then lets it run.
func startProgram() (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	gateOut, gate, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(exe) //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), roleVariable+"="+roleProgram)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{gateOut}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	// Taking the foreground back happens from the background, where the OS
	// would stop a process that does not ignore SIGTTOU. The program was
	// started before this, so it does not inherit it.
	signal.Ignore(syscall.SIGTTOU)
	if err := setForeground(cmd.Process.Pid); err != nil {
		return 0, err
	}
	_ = gateOut.Close()
	return cmd.Process.Pid, gate.Close()
}

// watchProgram reports each stop of the program, after setting stopped, and its
// end.
func watchProgram(program int, stopped *atomic.Bool, events *os.File) {
	for {
		var status syscall.WaitStatus
		_, err := syscall.Wait4(program, &status, syscall.WUNTRACED, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "shell: wait:", err)
			return
		}
		if err := setForeground(syscall.Getpgrp()); err != nil {
			fmt.Fprintln(os.Stderr, "shell: foreground:", err)
		}
		e := Event{Kind: EventExited, Code: status.ExitStatus()}
		switch {
		case status.Stopped(), status.Continued():
			// On macOS the syscall package reads a stop by SIGSTOP as
			// Continued, which the wait above never asks for.
			e = Event{Kind: EventStopped, Code: int(uint8(status >> stopSignalShift))}
			stopped.Store(true)
		case status.Signaled():
			e = Event{Kind: EventKilled, Code: int(status.Signal())}
		}
		_, _ = fmt.Fprintln(events, int(e.Kind), e.Code)
		if e.Kind != EventStopped {
			return
		}
	}
}

// setForeground makes group the terminal's foreground process group.
func setForeground(group int) error {
	id := int32(group)                                                  //nolint:gosec // a process ID fits 32 bits
	return ioctl(os.Stdin.Fd(), syscall.TIOCSPGRP, unsafe.Pointer(&id)) //nolint:gosec // the OS reads a pid_t for this request
}
