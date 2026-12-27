package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	teassh "charm.land/wish/v2/bubbletea"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const fps = 60

// Run shows the cockpit in this terminal until the user leaves.
func Run(ctx context.Context, o Options) error {
	m, err := New(o)
	if err != nil {
		return err
	}
	log.Info("Starting", "theme", o.Config.Theme, "seed", o.Seed)
	// When the terminal closes, the program that runs agents has to be told.
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGHUP)
	defer stop()
	_, err = tea.NewProgram(m, tea.WithContext(ctx), tea.WithFPS(fps)).Run()
	closed := m.Depot.Close()
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, tea.ErrInterrupted) {
		return fmt.Errorf("run the cockpit: %w", err)
	}
	if closed != nil {
		return fmt.Errorf("leave: %w", closed)
	}
	return nil
}

// ServeOptions configure the SSH server.
type ServeOptions struct {
	Listen         string
	AuthorizedKeys string // a file; may only be empty on a loopback address
	HostKey        string // created if it does not exist
	Config         config.Config
	Seed           uint64
	Ready          func(address string)
}

// Serve offers the cockpit over SSH until the context ends.
func Serve(ctx context.Context, o ServeOptions) error {
	if o.AuthorizedKeys == "" && !loopback(o.Listen) {
		return fmt.Errorf("%s can be reached from other computers: name the keys that may connect with --authorized-keys", o.Listen)
	}
	if err := os.MkdirAll(filepath.Dir(o.HostKey), 0o700); err != nil {
		return fmt.Errorf("make a place for the host key: %w", err)
	}
	opts := []ssh.Option{
		wish.WithAddress(o.Listen), wish.WithHostKeyPath(o.HostKey), wish.WithIdleTimeout(time.Hour),
		wish.WithMiddleware(teassh.Middleware(func(s ssh.Session) (tea.Model, []tea.ProgramOption) { return guestModel(o, s) }), activeterm.Middleware()),
	}
	if o.AuthorizedKeys != "" {
		opts = append(opts, wish.WithAuthorizedKeys(o.AuthorizedKeys))
	}
	srv, err := wish.NewServer(opts...)
	if err != nil {
		return fmt.Errorf("set up the SSH server: %w", err)
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", o.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", o.Listen, err)
	}
	if o.Ready != nil {
		o.Ready(l.Addr().String())
	}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(l); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func guestModel(o ServeOptions, s ssh.Session) (tea.Model, []tea.ProgramOption) {
	env := map[string]string{}
	if p, _, ok := s.Pty(); ok {
		env["TERM"] = p.Term
	}
	c := o.Config.Detached()
	c.FPS = min(c.FPS, 15) // every frame has to cross the network
	m, err := New(Options{
		Config: c, Seed: o.Seed, Splash: true, Keys: guest{}, Runners: guestRunners{}, Here: guestHere(), Solid: DrawsOctants(func(k string) string { return env[k] }), Icons: HasIcons(func(k string) string { return env[k] }),
		Open: func(string) error { return errors.New("a visitor can't open pages on the host") },
	})
	if err != nil {
		wish.Fatalln(s, err)
		return nil, nil
	}
	return visitor{m}, []tea.ProgramOption{tea.WithFPS(fps)}
}

// visitor keeps the host's clipboard out of reach. Text fields read it on ctrl+v, and it
// would be the host's, not the visitor's. What a visitor pastes in their own terminal
// comes as text.
type visitor struct{ tea.Model }

// Update implements tea.Model.
func (v visitor) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "ctrl+v" {
		return v, nil
	}
	m, cmd := v.Model.Update(msg)
	return visitor{m}, cmd
}

func loopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// guest is the keyring of somebody who came in over SSH. It must never reach the host's
// own sign-ins, nor put a visitor's token into the host's keychain.
type guest struct{}

var errGuest = errors.New("not offered over SSH: run the cockpit on your own computer to sign in")

func (guest) Available(context.Context) map[port.SignInMethod]error {
	return map[port.SignInMethod]error{port.ViaCLI: errGuest, port.ViaDevice: errGuest, port.ViaEnv: errGuest, port.ViaToken: errGuest}
}
func (guest) Resume(context.Context) (port.Forge, error) { return nil, port.ErrSignedOut }
func (guest) SignIn(context.Context, port.SignInMethod) (port.Forge, error) {
	return nil, errGuest
}
func (guest) SignInToken(context.Context, string) (port.Forge, error) { return nil, errGuest }
func (guest) StartDevice(context.Context) (port.DeviceCode, error) {
	return port.DeviceCode{}, errGuest
}

func (guest) PollDevice(context.Context, port.DeviceCode) (port.Forge, error) { return nil, errGuest }
func (guest) SignOut(context.Context) error                                   { return nil }

// guestRunners keeps visitors away from the host's models and files.
type guestRunners struct{}

var errGuestRuns = errors.New("not offered over SSH: run the cockpit on your own computer to use your models")

func (guestRunners) Find(context.Context) (model.Program, error) {
	return model.Program{}, errGuestRuns
}
func (guestRunners) Connect(context.Context) (port.Runner, error) { return nil, errGuestRuns }
func (guestRunners) Probe(context.Context, model.Custom) ([]model.Model, error) {
	return nil, errGuestRuns
}

// nowhere keeps visitors from learning about the host.
type nowhere struct{}

var errGuestHere = errors.New("not shown over SSH: run the cockpit on your own computer to see it")

func guestHere() *port.Here {
	return &port.Here{Tools: nowhere{}, Machine: nowhere{}, Clouds: nowhere{}}
}

func (nowhere) Tools(context.Context) ([]crew.Found, error)  { return nil, errGuestHere }
func (nowhere) Vitals(context.Context) (fleet.Vitals, error) { return fleet.Vitals{}, errGuestHere }
func (nowhere) Servers(context.Context, fleet.Place) ([]fleet.Rented, error) {
	return nil, errGuestHere
}
