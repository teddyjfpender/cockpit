package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/adapter/clis"
	"github.com/teddyjfpender/cockpit/internal/adapter/github"
	"github.com/teddyjfpender/cockpit/internal/adapter/vault"
	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// Doctor writes what the cockpit finds on this computer. It is for reading and for bug
// reports, so it names no account.
func Doctor(ctx context.Context, w io.Writer, c *config.Config) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find your home directory: %w", err)
	}
	var b strings.Builder
	head := func(s string) { fmt.Fprintf(&b, "\n%s\n", s) }
	row := func(name, state, note string) {
		fmt.Fprintf(&b, "  %-14s %-14s %s\n", name, state, strings.TrimSpace(note))
	}

	b.WriteString("TERMINAL\n")
	row("pictures", map[bool]string{true: "solid", false: "dots"}[c.Pixels == "solid" || c.Pixels == "auto" && DrawsOctants(os.Getenv)], "set with --pixels")
	row("icons", map[bool]string{true: "on", false: "off"}[c.Icons == "on" || c.Icons == "auto" && HasIcons(os.Getenv)], "from Nerd Fonts, set with --icons")
	color := os.Getenv("COLORTERM")
	row("true colour", map[bool]string{true: "yes", false: "not promised"}[color == "truecolor" || color == "24bit"], "COLORTERM="+color)

	head("GITHUB")
	id := c.GitHub.ClientID
	if v := os.Getenv("COCKPIT_GITHUB_CLIENT_ID"); v != "" {
		id = v
	}
	can := github.NewKeyring(id, vault.Vault{Service: "cockpit", Account: "github"}, c).Available(ctx)
	for _, m := range []struct {
		way  port.SignInMethod
		name string
	}{{port.ViaCLI, "GitHub CLI"}, {port.ViaEnv, "environment"}, {port.ViaDevice, "browser code"}, {port.ViaToken, "access token"}} {
		if err := can[m.way]; err != nil {
			row(m.name, "no", err.Error())
			continue
		}
		note := ""
		if c.SignIn() == string(m.way) {
			note = "in use"
		}
		row(m.name, "can sign in", note)
	}

	head("AGENTS")
	fs, err := finder(c)
	if err != nil {
		return err
	}
	switch p, err := fs.Find(ctx); {
	case errors.Is(err, port.ErrNotInstalled):
		row("opencode", "not installed", "https://opencode.ai/docs/")
	case err != nil:
		row("opencode", "trouble", err.Error())
	case p.Server != "":
		row("opencode", "a server", p.Server)
	default:
		row("opencode", p.Version, map[bool]string{true: "connects by itself", false: "connect it with c on screen 8"}[c.OpenCode.Connect])
	}
	tools, err := clis.Box{Home: home}.Tools(ctx)
	if err != nil {
		return fmt.Errorf("look for AI tools: %w", err)
	}
	for _, t := range tools {
		switch {
		case t.ID == "opencode":
		case t.Path == "":
			row(t.ID, "not installed", "")
		default:
			row(t.ID, t.Version, map[crew.Login]string{crew.In: "signed in " + t.How, crew.Out: "signed out"}[t.Login])
		}
	}

	head("CLOUDS")
	for _, p := range []string{"hcloud", "aws", "gcloud"} {
		if _, err := exec.LookPath(p); err != nil {
			row(p, "not installed", "")
			continue
		}
		row(p, "found", "list your machines with it on screen 7")
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}
