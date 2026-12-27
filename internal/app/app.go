// Package app puts the cockpit together. It is the only place that knows which adapter
// stands behind which port.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/adapter/clis"
	"github.com/teddyjfpender/cockpit/internal/adapter/clouds"
	"github.com/teddyjfpender/cockpit/internal/adapter/desktop"
	"github.com/teddyjfpender/cockpit/internal/adapter/github"
	"github.com/teddyjfpender/cockpit/internal/adapter/machine"
	"github.com/teddyjfpender/cockpit/internal/adapter/opencode"
	"github.com/teddyjfpender/cockpit/internal/adapter/sample"
	"github.com/teddyjfpender/cockpit/internal/adapter/sim"
	"github.com/teddyjfpender/cockpit/internal/adapter/vault"
	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/ground"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/live"
	"github.com/teddyjfpender/cockpit/internal/ui/screens"
	"github.com/teddyjfpender/cockpit/internal/ui/shell"
)

// Options choose how the cockpit starts.
type Options struct {
	Config *config.Config
	Seed   uint64
	Splash bool
	Start  frame.Route
	Solid  bool // the terminal draws octants itself
	Icons  bool // the terminal brings icons along
	// Keys signs in to GitHub. Nil means this computer's keychain and tools.
	Keys port.Keyring
	Open func(url string) error // nil for this computer's browser
	// Runners finds the program that runs real agents. Nil means opencode on this computer.
	Runners port.Runners
	// Here tells about this computer. Nil means the real one.
	Here *port.Here
	Wall func() time.Time // nil for the real time
}

// New builds the cockpit's model.
func New(o Options) (*shell.Shell, error) {
	atlas, err := stack.Load()
	if err != nil {
		return nil, fmt.Errorf("load the map of the stack: %w", err)
	}
	samples, err := sample.New()
	if err != nil {
		return nil, fmt.Errorf("load the samples: %w", err)
	}
	if o.Keys == nil {
		id := o.Config.GitHub.ClientID
		if v := os.Getenv("COCKPIT_GITHUB_CLIENT_ID"); v != "" {
			id = v
		}
		o.Keys = github.NewKeyring(id, vault.Vault{Service: "cockpit", Account: "github"}, o.Config)
	}
	if o.Open == nil {
		o.Open = desktop.Open
	}
	if o.Runners == nil {
		if o.Runners, err = finder(o.Config); err != nil {
			return nil, err
		}
	}
	var hand func(string, port.ToolAct, func(error) tea.Msg) (tea.Cmd, error)
	if o.Here == nil {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("find your home directory: %w", err)
		}
		box := clis.Box{Home: home}
		o.Here = &port.Here{Tools: box, Machine: &machine.Computer{}, Clouds: clouds.CLIs{}}
		hand = func(id string, act port.ToolAct, done func(error) tea.Msg) (tea.Cmd, error) {
			c, err := box.Command(id, act)
			if err != nil {
				return nil, fmt.Errorf("start it: %w", err)
			}
			return tea.ExecProcess(c, done), nil
		}
	}
	wall := time.Now()
	if o.Wall != nil {
		wall = o.Wall()
	}
	dep := depot.New(o.Config, o.Runners, sample.NewRunner(wall))
	h := hub.New(o.Config, o.Keys, samples)
	return shell.New(shell.Options{
		Config: o.Config, Hub: h, Depot: dep, Swarm: live.New(h, dep, atlas, sim.New(o.Seed), o.Wall), Atlas: atlas, Screens: screens.All(h, dep, ground.New(o.Config, *o.Here), atlas),
		Open: o.Open, Hand: hand, Solid: o.Solid, Icons: o.Icons, Splash: o.Splash, Start: o.Start, Wall: o.Wall,
	}), nil
}

func finder(c *config.Config) (port.Runners, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find your home directory: %w", err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("find a place for opencode: %w", err)
	}
	return opencode.Finder{Server: c.OpenCode.Server, Home: home, Work: filepath.Join(cache, "cockpit", "opencode")}, nil
}

// HasIcons reports whether a terminal is known to bring the icons of Nerd Fonts along,
// whatever font is set. env looks up an environment variable.
func HasIcons(env func(string) string) bool {
	return DrawsOctants(env) || strings.EqualFold(env("TERM_PROGRAM"), "WezTerm")
}

// DrawsOctants reports whether a terminal is known to draw Unicode 16 octants itself,
// whatever its font holds. env looks up an environment variable.
func DrawsOctants(env func(string) string) bool {
	t := strings.ToLower(env("TERM") + " " + env("TERM_PROGRAM"))
	return strings.Contains(t, "kitty") || strings.Contains(t, "ghostty")
}
