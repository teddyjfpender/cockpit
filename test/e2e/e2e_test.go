//go:build !windows

// Package e2e runs the built program in a real pseudo-terminal and reads the screen back
// through a terminal emulator.
package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/xpty"
)

type session struct {
	t     *testing.T
	term  *cvt.SafeEmulator
	pty   *xpty.UnixPty
	cmd   *exec.Cmd
	bytes atomic.Int64
	done  chan error
}

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cockpit-e2e")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "cockpit")
	out, err := exec.Command("go", "build", "-o", binary, "../../cmd/cockpit").CombinedOutput()
	if err != nil {
		panic(string(out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// start runs the program in an empty home, where no sign-in can be found. Arguments of
// the form NAME=value go into its environment.
func start(t *testing.T, w, h int, args ...string) *session {
	t.Helper()
	p, err := xpty.NewUnixPty(w, h)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	s := &session{t: t, term: cvt.NewSafeEmulator(w, h), pty: p, done: make(chan error, 1)}
	env := []string{
		"TERM=xterm-kitty", "COLORTERM=truecolor", "HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home,
		"XDG_STATE_HOME=" + home, "XDG_CACHE_HOME=" + home, "PATH=/usr/bin:/bin", "GH_CONFIG_DIR=" + home,
	}
	args = slices.DeleteFunc(args, func(a string) bool {
		if strings.Contains(a, "=") && !strings.HasPrefix(a, "-") {
			env = append(env, a)
			return true
		}
		return false
	})
	s.cmd = exec.Command(binary, args...)
	s.cmd.Env = env
	// Its own session with this terminal in control, or a resize would never reach it.
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := p.Start(s.cmd); err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 1<<16)
		for {
			n, err := p.Read(buf)
			s.bytes.Add(int64(n))
			_, _ = s.term.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	go func() { // what the terminal answers to the program's questions
		buf := make([]byte, 1<<12)
		for {
			n, err := s.term.Read(buf)
			if err != nil {
				return
			}
			_, _ = p.Write(buf[:n])
		}
	}()
	go func() { s.done <- s.cmd.Wait() }()
	t.Cleanup(func() {
		_ = s.cmd.Process.Kill()
		_ = p.Close()
	})
	return s
}

func (s *session) screen() string { return s.term.String() }

func (s *session) press(keys string) {
	s.t.Helper()
	if _, err := s.pty.Write([]byte(keys)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) wait(want string) {
	s.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
		if strings.Contains(s.screen(), want) {
			return
		}
	}
	s.t.Fatalf("%q never appeared. The screen:\n%s", want, s.screen())
}

func (s *session) leave() {
	s.t.Helper()
	s.press("q")
	select {
	case err := <-s.done:
		if err != nil {
			s.t.Errorf("it left with %v", err)
		}
	case <-time.After(5 * time.Second):
		s.t.Error("it did not leave")
	}
}

func TestATourOfEveryScreen(t *testing.T) {
	t.Parallel()
	s := start(t, 150, 44, "--no-splash")
	s.wait("GENERATION")
	for _, x := range [][2]string{
		{"2", "Roster"},
		{"3", "Improvement loop"},
		{"4", "SAMPLE DATA"},
		{"5", "THE WHOLE STACK"},
		{"6", "Discussion"},
		{"7", "Services"},
		{"8", "PROVIDERS"},
		{"1", "THE STACK"},
	} {
		s.press(x[0])
		s.wait(x[1])
	}
	s.leave()
}

func TestAPullRequestFromTheListToTheDiff(t *testing.T) {
	t.Parallel()
	s := start(t, 150, 44, "github", "--motion", "off")
	s.wait("SAMPLE DATA")
	s.press("jj")
	s.press("\r")
	s.wait("Fuse assert-equal pairs")
	s.press("\r")
	s.wait("STATIONS TOUCHED")
	s.press("d")
	s.wait("plan_pair")
	s.press("M")
	s.wait("Merge sample/cairo-vm-c #41?")
	s.press("n")
	s.leave()
}

func TestTheSplashAndASmallWindow(t *testing.T) {
	t.Parallel()
	s := start(t, 100, 30)
	s.wait("any key")
	s.press("x")
	s.wait("Bridge")
	s.term.Resize(50, 12)
	if err := s.pty.Resize(50, 12); err != nil {
		t.Fatal(err)
	}
	s.wait("A little more room")
	s.leave()
}

// The cockpit runs beside the work it watches, so it may not eat the computer.
func TestItIsLightOnTheComputer(t *testing.T) {
	if testing.Short() {
		t.Skip("takes five seconds")
	}
	s := start(t, 180, 50, "swarm")
	s.wait("Roster")
	time.Sleep(time.Second)
	from, bytes := cpu(t, s.cmd.Process.Pid), s.bytes.Load()
	const watch = 4
	time.Sleep(watch * time.Second)
	used := (cpu(t, s.cmd.Process.Pid) - from) / watch
	rate := float64(s.bytes.Load()-bytes) / watch / 1024
	t.Logf("%.0f%% of a core, %.0f KB a second", used*100, rate)
	if used > 0.8 {
		t.Errorf("it uses %.0f%% of a core", used*100)
	}
	s.leave()
}

// cpu is the processor time a process has used, in seconds.
func cpu(t *testing.T, pid int) float64 {
	t.Helper()
	out, err := exec.Command("ps", "-o", "time=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	total := 0.0
	for p := range strings.SplitSeq(strings.TrimSpace(string(out)), ":") {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			t.Fatal(err)
		}
		total = total*60 + v
	}
	return total
}
