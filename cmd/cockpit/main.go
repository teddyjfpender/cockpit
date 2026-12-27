// Command cockpit is a terminal cockpit for the swarm that builds the Starknet stack.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"

	"charm.land/fang/v2"
	"charm.land/log/v2"
	"github.com/spf13/cobra"

	"github.com/teddyjfpender/cockpit/internal/app"
	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// version is set when a release is built. Otherwise Go knows which commit this is.
var version = ""

func built() string {
	if version != "" {
		return version
	}
	b, ok := debug.ReadBuildInfo()
	if !ok || b.Main.Version == "" || b.Main.Version == "(devel)" {
		return "dev"
	}
	return b.Main.Version
}

// The screen handles ctrl+c itself. Were it to end everything, stopping an AI tool that
// has the terminal for a while would also stop the cockpit.
func main() {
	if err := fang.Execute(context.Background(), root(), fang.WithVersion(built())); err != nil {
		os.Exit(1)
	}
}

type flags struct {
	config, theme, pixels, icons, motion, logFile string
	noSplash                                      bool
	seed                                          uint64
}

func root() *cobra.Command {
	var f flags
	c := &cobra.Command{
		Use:     "cockpit [screen]",
		Short:   "Watch and steer the swarm that builds the Starknet stack",
		Long:    "A terminal cockpit for a swarm of agents and the seven repositories they work on.\nGitHub is real once you sign in, and so are models and runs once you connect opencode.\nThis computer and your clouds are real too. The swarm and the benchmarks are simulated\nfor now, and say so.",
		Example: "cockpit github\ncockpit doctor\ncockpit schematic --theme blueprint\ncockpit serve --listen 127.0.0.1:2222",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || len(args) == 1 && !slices.Contains(frame.Routes, frame.Route(args[0])) {
				return fmt.Errorf("choose one screen: %s", names(frame.Routes))
			}
			return nil
		},
		ValidArgs: strings.Split(names(frame.Routes), ", "), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			conf, err := f.load()
			if err != nil {
				return err
			}
			closeLog, err := f.log()
			if err != nil {
				return err
			}
			defer closeLog()
			o := app.Options{Config: conf, Seed: f.seed, Splash: !f.noSplash && len(args) == 0, Solid: app.DrawsOctants(os.Getenv), Icons: app.HasIcons(os.Getenv)}
			if len(args) == 1 {
				o.Start = frame.Route(args[0])
			}
			return app.Run(cmd.Context(), o)
		},
	}
	p := c.PersistentFlags()
	p.StringVar(&f.config, "config", "", "settings file (default: in your settings folder)")
	p.StringVar(&f.theme, "theme", "", "theme: "+themes())
	p.StringVar(&f.pixels, "pixels", "", "how pictures are drawn: auto, solid or dots")
	p.StringVar(&f.icons, "icons", "", "icons from Nerd Fonts: auto, on or off")
	p.StringVar(&f.motion, "motion", "", "how much moves: full, calm or off")
	p.StringVar(&f.logFile, "log", "", "write a log to this file")
	p.Uint64Var(&f.seed, "seed", 7, "seed of the simulated swarm")
	c.Flags().BoolVar(&f.noSplash, "no-splash", false, "skip the start-up picture")
	c.AddCommand(serve(&f), doctor(&f))
	return c
}

func doctor(f *flags) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Say what the cockpit finds on this computer",
		Long:  "Looks for the terminal's abilities, ways to sign in to GitHub, opencode, AI tools and cloud programs. It changes nothing, reads no cloud, and shows no account.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conf, err := f.load()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			return app.Doctor(ctx, cmd.OutOrStdout(), conf)
		},
	}
}

func serve(f *flags) *cobra.Command {
	var listen, keys string
	c := &cobra.Command{
		Use:   "serve",
		Short: "Offer the cockpit over SSH",
		Long:  "Every connection gets a cockpit of its own, signed out of GitHub. It listens on this computer only unless told otherwise. Any other address needs a file of authorized keys.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conf, err := f.load()
			if err != nil {
				return err
			}
			dir, err := os.UserConfigDir()
			if err != nil {
				return fmt.Errorf("find the settings directory: %w", err)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return app.Serve(ctx, app.ServeOptions{
				Listen: listen, AuthorizedKeys: keys, HostKey: filepath.Join(dir, "cockpit", "ssh_host_ed25519"), Config: *conf, Seed: f.seed,
				Ready: func(at string) { log.Info("Listening", "address", at) },
			})
		},
	}
	c.Flags().StringVar(&listen, "listen", "127.0.0.1:2222", "address to listen on")
	c.Flags().StringVar(&keys, "authorized-keys", "", "file of the public keys that may connect")
	return c
}

// load reads the settings and lays the flags over them.
func (f *flags) load() (*config.Config, error) {
	path := f.config
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			return nil, err
		}
	}
	c, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	for _, x := range []struct {
		flag  string
		to    *string
		name  string
		allow []string
	}{
		{f.theme, &c.Theme, "theme", strings.Split(themes(), ", ")},
		{f.pixels, &c.Pixels, "pixels", []string{"auto", "solid", "dots"}},
		{f.icons, &c.Icons, "icons", []string{"auto", "on", "off"}},
		{f.motion, &c.Motion, "motion", []string{"full", "calm", "off"}},
	} {
		if x.flag == "" {
			continue
		}
		if !slices.Contains(x.allow, x.flag) {
			return nil, fmt.Errorf("%s is one of %s, not %q", x.name, strings.Join(x.allow, ", "), x.flag)
		}
		*x.to = x.flag
	}
	return c, nil
}

// log sends the log to a file. The screen belongs to the cockpit.
func (f *flags) log() (done func(), err error) {
	if f.logFile == "" {
		return func() {}, nil
	}
	w, err := os.OpenFile(f.logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the log: %w", err)
	}
	log.SetOutput(w)
	log.SetLevel(log.DebugLevel)
	log.SetReportTimestamp(true)
	return func() { _ = w.Close() }, nil
}

func themes() string {
	out := make([]string, len(theme.All))
	for i, t := range theme.All {
		out[i] = t.ID
	}
	return strings.Join(out, ", ")
}

func names(rs []frame.Route) string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = string(r)
	}
	return strings.Join(out, ", ")
}
