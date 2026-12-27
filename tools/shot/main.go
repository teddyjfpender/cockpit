// Command shot draws the cockpit into pictures and films, without a terminal.
//
//	go run ./tools/shot -do "4 down enter wait:1" -size 180x50 -o github.png
//	go run ./tools/shot -do "2" -film 4 -o swarm.gif
//
// It is always signed out unless -live is given.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/app"
	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/driver"
)

// nobody is a keyring without keys.
type nobody struct{}

func (nobody) Available(context.Context) map[port.SignInMethod]error {
	return map[port.SignInMethod]error{
		port.ViaCLI: nil, port.ViaToken: nil,
		port.ViaEnv:    errors.New("neither GH_TOKEN nor GITHUB_TOKEN is set"),
		port.ViaDevice: errors.New("this needs the client ID of a GitHub OAuth app in the settings"),
	}
}
func (nobody) Resume(context.Context) (port.Forge, error) { return nil, port.ErrSignedOut }
func (nobody) SignIn(context.Context, port.SignInMethod) (port.Forge, error) {
	return nil, port.ErrSignedOut
}

func (nobody) SignInToken(context.Context, string) (port.Forge, error) {
	return nil, port.ErrSignedOut
}

func (nobody) StartDevice(context.Context) (port.DeviceCode, error) {
	return port.DeviceCode{UserCode: "WDJB-MJHT", URL: "https://github.com/login/device", Every: 5, Expires: 899}, nil
}

func (nobody) PollDevice(context.Context, port.DeviceCode) (port.Forge, error) {
	return nil, port.ErrPending
}
func (nobody) SignOut(context.Context) error { return nil }

// parked is a computer that has opencode, which is never started.
type parked struct{}

func (parked) Find(context.Context) (model.Program, error) {
	return model.Program{Name: "opencode", Path: "/usr/local/bin/opencode", Version: "1.17.13"}, nil
}

func (parked) Connect(context.Context) (port.Runner, error) {
	return nil, errors.New("pictures are taken without opencode")
}

func (parked) Probe(context.Context, model.Custom) ([]model.Model, error) { return nil, port.ErrSample }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "shot:", err)
		os.Exit(1)
	}
}

func run() error {
	home, _ := os.UserHomeDir()
	fonts := filepath.Join(home, "Library/Fonts/JetBrainsMonoNerdFontMono-")
	var (
		do     = flag.String("do", "", "what to do first: keys, wait:SECONDS, settle:SECONDS, type:TEXT, click:X,Y, move:X,Y, wheel:X,Y,N")
		size   = flag.String("size", "160x45", "columns x rows")
		th     = flag.String("theme", "dusk", "theme")
		pixels = flag.String("pixels", "solid", "solid or dots")
		icons  = flag.String("icons", "on", "on or off")
		out    = flag.String("o", "shot.png", "file to write: .png, .gif or .txt")
		film   = flag.Float64("film", 0, "seconds to film into a .gif")
		scale  = flag.Float64("pt", 15, "font size")
		splash = flag.Bool("splash", false, "start with the splash")
		live   = flag.Bool("live", false, "use this computer's GitHub sign-in, read only")
		reg    = flag.String("font", fonts+"Regular.ttf", "font")
		bold   = flag.String("bold", fonts+"Bold.ttf", "bold font")
	)
	mine := flag.Bool("mine", false, "show the tools and the load of this computer")
	coder := flag.Bool("opencode", false, "use the opencode of this computer")
	flag.Parse()
	var w, h int
	if _, err := fmt.Sscanf(*size, "%dx%d", &w, &h); err != nil {
		return fmt.Errorf("size: %w", err)
	}
	c := config.Default()
	c.Theme, c.Pixels, c.Icons = *th, *pixels, *icons
	o := app.Options{Config: c, Seed: 7, Splash: *splash, Keys: nobody{}, Runners: parked{}, Here: staged{}.all(), Open: func(string) error { return nil }}
	if *live {
		o.Keys = nil
		if err := c.SetSignIn("gh"); err != nil { // in memory: these settings have no file
			return err
		}
	}
	if *coder {
		o.Runners = nil
	}
	if *mine {
		o.Here = nil
	}
	m, err := app.New(o)
	if err != nil {
		return err
	}
	defer func() { _ = m.Depot.Close() }()
	d := driver.New(m, w, h)
	if *live {
		d.Settle(9 * time.Second)
	}
	if !*splash {
		d.Run(1)
	}
	for a := range strings.FieldsSeq(*do) {
		if err := act(d, a, *live); err != nil {
			return err
		}
	}
	if strings.HasSuffix(*out, ".txt") {
		return os.WriteFile(*out, []byte(d.Text()), 0o600)
	}
	p, err := newPainter(*reg, *bold, *scale)
	if err != nil {
		return err
	}
	if *film > 0 {
		return shoot(d, p, *film, *out)
	}
	return save(p, d, *out)
}

func act(d *driver.Driver, a string, live bool) error {
	verb, arg, _ := strings.Cut(a, ":")
	at := strings.Split(arg, ",")
	num := func(i int) int {
		if i >= len(at) {
			return 0
		}
		n, _ := strconv.Atoi(at[i])
		return n
	}
	switch verb {
	case "wait":
		s, err := strconv.ParseFloat(arg, 64)
		if err != nil {
			return err
		}
		d.Run(s)
	case "settle": // real time, for programs that take some
		s, err := strconv.ParseFloat(arg, 64)
		if err != nil {
			return err
		}
		d.Settle(time.Duration(s * float64(time.Second)))
	case "type":
		d.Type(strings.ReplaceAll(arg, "_", " "))
	case "click":
		d.Click(num(0), num(1))
	case "move":
		d.Send(tea.MouseMotionMsg{X: num(0), Y: num(1)})
	case "wheel":
		for range max(num(2), -num(2)) {
			b := tea.MouseWheelDown
			if num(2) < 0 {
				b = tea.MouseWheelUp
			}
			d.Send(tea.MouseWheelMsg{X: num(0), Y: num(1), Button: b})
		}
	default:
		d.Key(a)
		if live {
			d.Settle(5 * time.Second)
		}
		d.Run(0.05)
	}
	return nil
}

func save(p *painter, d *driver.Driver, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, p.paint(d.Shell.Canvas())); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

// shoot films at 20 frames a second and leaves the palette to ffmpeg.
func shoot(d *driver.Driver, p *painter, seconds float64, out string) error {
	const fps = 20
	dir, err := os.MkdirTemp("", "shot")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for i := range int(seconds * fps) {
		d.Run(1.0 / fps)
		if err := save(p, d, filepath.Join(dir, fmt.Sprintf("%04d.png", i))); err != nil {
			return err
		}
	}
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-framerate", strconv.Itoa(fps), "-i", filepath.Join(dir, "%04d.png"),
		"-vf", "split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=none", out)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
