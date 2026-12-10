//go:build !windows

package resume_test

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"

	"github.com/kyleking/aragonite/tui/resume"
)

const childEnv = "ARAGONITE_RESUME_CHILD"

type page struct{}

func (page) Init() tea.Cmd { return nil }

func (m page) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "q" {
		return m, tea.Quit
	}

	return m, nil
}

func (page) View() tea.View {
	v := tea.NewView("resume-marker")
	v.AltScreen = true

	return v
}

func TestChild(t *testing.T) {
	t.Parallel()

	if os.Getenv(childEnv) == "" {
		t.Skip("runs only as the child of TestWatch_RedrawsAfterStopAndContinue")
	}

	p := tea.NewProgram(page{})
	stop := resume.Watch(p)

	defer stop()

	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestWatch_RedrawsAfterStopAndContinue(t *testing.T) {
	t.Parallel()

	const cols, rows = 40, 10

	cmd := exec.CommandContext(t.Context(), os.Args[0], //nolint:gosec // re-executes this test binary
		"-test.run=^TestChild$")
	cmd.Env = append(os.Environ(), childEnv+"=1", "TERM=xterm-256color")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		t.Fatalf("start child: %v", err)
	}

	t.Cleanup(func() {
		if err := ptmx.Close(); err != nil {
			t.Logf("close pty: %v", err)
		}
	})

	term := &screen{emu: vt.NewSafeEmulator(cols, rows)}

	go io.Copy(io.Discard, term.emu) //nolint:errcheck // ends with the test binary
	go io.Copy(term, ptmx)           //nolint:errcheck // ends when the pty closes

	awaitFrame(t, term, "resume-marker")

	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatalf("stop: %v", err)
	}

	if _, err := term.Write([]byte("\x1b[2J\x1b[H")); err != nil {
		t.Fatalf("reset terminal: %v", err)
	}

	if strings.Contains(term.String(), "resume-marker") {
		t.Fatal("frame still shows the marker after the reset")
	}

	if err := cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatalf("continue: %v", err)
	}

	awaitFrame(t, term, "resume-marker")

	if _, err := ptmx.WriteString("q"); err != nil {
		t.Fatalf("quit: %v", err)
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("child exit: %v", err)
	}
}

// screen serializes the emulator, whose String reads without the lock its Write holds.
type screen struct {
	emu *vt.SafeEmulator
	mu  sync.Mutex
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n, err := s.emu.Write(p)
	if err != nil {
		return n, fmt.Errorf("emulator write: %w", err)
	}

	return n, nil
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.emu.String()
}

func awaitFrame(t *testing.T, term *screen, want string) {
	t.Helper()

	deadline := time.Now().Add(15 * time.Second)

	for !strings.Contains(term.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("frame never showed %q:\n%s", want, term.String())
		}

		time.Sleep(20 * time.Millisecond)
	}
}
