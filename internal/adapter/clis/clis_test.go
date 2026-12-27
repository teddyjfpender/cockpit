//go:build !windows

package clis

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// put makes a program that answers as the real one does.
func put(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestTools(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "claude", `case "$*" in
--version) echo "2.1.358 (Claude Code)";;
"auth status --json") echo '{"loggedIn":true,"authMethod":"claude.ai","email":"someone@example.com","orgName":"Hush","subscriptionType":"max"}';;
*) exit 9;; esac`)
	put(t, dir, "codex", `case "$*" in
--version) echo "codex-cli 0.179.0";;
"login status") echo "Not logged in" >&2; exit 1;; esac`)
	put(t, dir, "grok", `exit 3`)
	t.Setenv("PATH", dir+":/bin")
	fs, err := Box{Home: t.TempDir()}.Tools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]crew.Found{}
	for _, f := range fs {
		by[f.ID] = f
	}
	if c := by["claude"]; c.Version != "2.1.358" || c.Login != crew.In || c.How != "with a Max plan" {
		t.Errorf("got %+v", c)
	}
	if c := by["codex"]; c.Version != "0.179.0" || c.Login != crew.Out {
		t.Errorf("got %+v", c)
	}
	if c := by["grok"]; c.Path == "" || c.Version != "" || c.Login != crew.Unasked {
		t.Errorf("got %+v", c)
	}
	if s := fmt.Sprintf("%+v", fs); strings.Contains(s, "example.com") || strings.Contains(s, "Hush") {
		t.Error("it kept who the user is")
	}
}

func TestCodexKeysStayOut(t *testing.T) {
	if in, how := codex("Logged in using an API key - sk-abc***xyz", true); in != crew.In || strings.Contains(how, "sk-") {
		t.Errorf("got %v %q", in, how)
	}
}

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "claude", "")
	put(t, dir, "grok", "")
	t.Setenv("PATH", dir)
	b := Box{Home: t.TempDir()}
	if c, err := b.Command("claude", port.ToolSignIn); err != nil || strings.Join(c.Args[1:], " ") != "auth login" {
		t.Errorf("got %v, %v", c, err)
	}
	if c, err := b.Command("claude", port.ToolOpen); err != nil || len(c.Args) != 1 {
		t.Errorf("got %v, %v", c, err)
	}
	if _, err := b.Command("grok", port.ToolSignIn); err == nil {
		t.Error("it made up a way to sign in")
	}
	if _, err := b.Command("rm", port.ToolOpen); err == nil || errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("got %v", err)
	}
}
