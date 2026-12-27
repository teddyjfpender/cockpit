package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/config"
)

// The report is meant for bug reports: it may not leak a token, and works on a computer
// that has nothing.
func TestDoctorOnAnEmptyComputer(t *testing.T) {
	const secret = "ghp_notarealtoken"
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GH_TOKEN", secret)
	c, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Doctor(t.Context(), &b, c); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"TERMINAL", "GITHUB", "AGENTS", "CLOUDS", "not installed"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), secret) {
		t.Error("it shows the token")
	}
}
