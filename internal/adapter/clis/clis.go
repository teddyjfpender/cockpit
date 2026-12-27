// Package clis implements port.Toolbox: it finds the AI command-line tools on this
// computer, and runs their own sign-in.
//
// Contract: a tool is only asked questions with the commands it documents for that. No
// file of a tool is opened, and no answer that names the user or an account is kept.
package clis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const patience = 8 * time.Second // some tools take their time to say who they are

type tool struct {
	id       string
	programs []string // the names it goes by, the usual one first
	signIn   []string
	ask      []string // asks whether it is signed in
	read     func(out string, ok bool) (crew.Login, string)
}

var tools = []tool{
	{id: "claude", programs: []string{"claude"}, signIn: []string{"auth", "login"}, ask: []string{"auth", "status", "--json"}, read: claude},
	{id: "codex", programs: []string{"codex"}, signIn: []string{"login"}, ask: []string{"login", "status"}, read: codex},
	{id: "antigravity", programs: []string{"agy", "antigravity"}},
	{id: "grok", programs: []string{"grok"}},
	{id: "cursor", programs: []string{"cursor-agent"}, signIn: []string{"login"}},
	{id: "opencode", programs: []string{"opencode"}, signIn: []string{"auth", "login"}},
	{id: "crush", programs: []string{"crush"}},
}

// claude reads the answer of `claude auth status --json`.
func claude(out string, _ bool) (crew.Login, string) {
	var s struct {
		In     bool   `json:"loggedIn"`
		Method string `json:"authMethod"`
		Plan   string `json:"subscriptionType"`
	}
	switch {
	case json.Unmarshal([]byte(out), &s) != nil:
		return crew.Unasked, ""
	case !s.In:
		return crew.Out, ""
	case s.Plan != "":
		return crew.In, "with a " + strings.ToUpper(s.Plan[:1]) + s.Plan[1:] + " plan"
	}
	if s.Method == "claude.ai" {
		return crew.In, "with a Claude account"
	}
	return crew.In, "with an API key"
}

// codex reads the answer of `codex login status`. The key it may end in is left out.
func codex(out string, ok bool) (crew.Login, string) {
	switch {
	case strings.Contains(out, "Not logged in"):
		return crew.Out, ""
	case !ok:
		return crew.Unasked, ""
	case strings.Contains(out, "ChatGPT"):
		return crew.In, "with ChatGPT"
	case strings.Contains(out, "API key"):
		return crew.In, "with an API key"
	}
	return crew.In, ""
}

// Box implements port.Toolbox.
type Box struct{ Home string }

var _ port.Toolbox = Box{}

// where finds a program: on the path, or where the tools' own installers put them.
func (b Box) where(t tool) string {
	for _, name := range t.programs {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		for _, dir := range []string{filepath.Join(b.Home, "."+name, "bin"), filepath.Join(b.Home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
			p := filepath.Join(dir, name)
			if s, err := os.Stat(p); err == nil && !s.IsDir() && s.Mode()&0o111 != 0 {
				return p
			}
		}
	}
	return ""
}

var version = regexp.MustCompile(`\d+\.\d+(\.\d+)?([-+][0-9A-Za-z.]+)?`)

// Tools implements port.Toolbox. The tools are asked at the same time.
func (b Box) Tools(ctx context.Context) ([]crew.Found, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	out := make([]crew.Found, len(tools))
	var wg sync.WaitGroup
	for i, t := range tools {
		out[i] = crew.Found{ID: t.id, Path: b.where(t)}
		if out[i].Path == "" {
			continue
		}
		wg.Go(func() {
			said, _ := run(ctx, out[i].Path, "--version")
			out[i].Version = version.FindString(said)
		})
		if t.ask == nil {
			continue
		}
		wg.Go(func() {
			said, err := run(ctx, out[i].Path, t.ask...)
			out[i].Login, out[i].How = t.read(said, err == nil)
		})
	}
	wg.Wait()
	return out, nil
}

func run(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // a tool from the table above
	cmd.WaitDelay = time.Second
	b, err := cmd.CombinedOutput()
	if err != nil {
		return string(b), fmt.Errorf("run %s: %w", filepath.Base(path), err)
	}
	return string(b), nil
}

// Command is the tool itself, or its own sign-in, ready to take over the terminal.
func (b Box) Command(id string, act port.ToolAct) (*exec.Cmd, error) {
	for _, t := range tools {
		if t.id != id {
			continue
		}
		path := b.where(t)
		if path == "" {
			return nil, port.ErrNotInstalled
		}
		var args []string
		if act == port.ToolSignIn {
			if args = t.signIn; args == nil {
				return nil, errors.New("open it, and sign in there")
			}
		}
		return exec.Command(path, args...), nil //nolint:gosec,noctx // a tool from the table above, which the user ends
	}
	return nil, fmt.Errorf("no tool is called %s", id)
}
