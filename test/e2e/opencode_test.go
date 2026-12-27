//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// opencode finds the real program, and skips the test if this computer has none.
func opencode(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("opencode"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, ".opencode", "bin", "opencode")
	if _, err := os.Stat(p); err != nil {
		t.Skip("opencode is not on this computer")
	}
	return p
}

// child is the opencode that a cockpit has started, or 0.
func child(cockpit int) int {
	out, _ := exec.Command("pgrep", "-P", strconv.Itoa(cockpit), "-f", "opencode serve").Output()
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return pid
}

// The program that the cockpit starts must never outlive it, however it ends.
func TestOpencodeEndsWithTheCockpit(t *testing.T) {
	t.Parallel()
	path := opencode(t)
	for name, end := range map[string]func(s *session){
		"by leaving":              func(s *session) { s.leave() },
		"by being told to end":    func(s *session) { _ = s.cmd.Process.Signal(syscall.SIGTERM) },
		"by closing the terminal": func(s *session) { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := start(t, 150, 44, "crew", "PATH="+filepath.Dir(path)+":/usr/bin:/bin")
			s.wait("Connect it to see your own")
			s.press("c")
			s.wait("OPENCODE LIVE")
			s.wait("PROVIDERS")
			pid := child(s.cmd.Process.Pid)
			if pid == 0 {
				t.Fatal("no opencode was started")
			}
			if g, err := syscall.Getpgid(pid); err != nil || g != pid {
				t.Errorf("ctrl+c in the terminal would reach opencode: group %d, %v", g, err)
			}
			end(s)
			for range 100 {
				if syscall.Kill(pid, 0) != nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Error("opencode goes on alone")
		})
	}
}
