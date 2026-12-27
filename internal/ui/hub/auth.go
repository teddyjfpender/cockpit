package hub

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

type authed struct {
	try    int
	forge  port.Forge
	user   forge.User
	device *port.DeviceCode
	quiet  bool // a failure is no surprise
	err    error
}

type methods struct{ can map[port.SignInMethod]error }

type pollNow struct{ try int }

func (authed) hub()  {}
func (methods) hub() {}
func (pollNow) hub() {}

// Start repeats the last sign-in and looks for ways to sign in.
func (h *Hub) Start() tea.Cmd {
	h.Phase = Resuming
	return tea.Batch(h.try(true, h.keys.Resume), h.Look())
}

// Look finds out again which ways of signing in work here.
func (h *Hub) Look() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		return methods{h.keys.Available(ctx)}
	}
}

// try runs a sign-in and reads who it is.
func (h *Hub) try(quiet bool, in func(context.Context) (port.Forge, error)) tea.Cmd {
	h.attempt++
	at := h.attempt
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		f, err := in(ctx)
		if err != nil {
			return authed{try: at, quiet: quiet, err: err}
		}
		u, err := f.Viewer(ctx)
		return authed{try: at, forge: f, user: u, err: err}
	}
}

func (h *Hub) authed(m authed) tea.Cmd {
	if m.try != h.attempt {
		return nil
	}
	switch {
	case m.device != nil:
		h.Phase, h.Device, h.DeviceEnd = AwaitingCode, *m.device, time.Now().Add(time.Duration(m.device.Expires)*time.Second)
		return h.wait()
	case errors.Is(m.err, port.ErrPending):
		if errors.Is(m.err, port.ErrSlowDown) {
			h.Device.Every += 5
		}
		if time.Now().After(h.DeviceEnd) {
			h.Phase, h.Err = SignedOut, errors.New("the code has expired: start again")
			return nil
		}
		return h.wait()
	case m.err != nil:
		h.Phase = SignedOut
		if !m.quiet || !errors.Is(m.err, port.ErrSignedOut) {
			h.Err = m.err
		}
		return nil
	}
	h.Phase, h.Err, h.Viewer = SignedIn, nil, m.user
	h.use(m.forge)
	return h.WantRepos()
}

// SignIn uses the GitHub CLI's login or a token from the environment.
func (h *Hub) SignIn(m port.SignInMethod) tea.Cmd {
	h.Phase, h.Err = Working, nil
	return h.try(false, func(ctx context.Context) (port.Forge, error) { return h.keys.SignIn(ctx, m) })
}

// SignInToken uses a pasted token.
func (h *Hub) SignInToken(token string) tea.Cmd {
	h.Phase, h.Err = Working, nil
	return h.try(false, func(ctx context.Context) (port.Forge, error) { return h.keys.SignInToken(ctx, token) })
}

// SignInDevice asks GitHub for a code and then waits for the user to type it there.
func (h *Hub) SignInDevice() tea.Cmd {
	h.Phase, h.Err = Working, nil
	h.attempt++
	at := h.attempt
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		dc, err := h.keys.StartDevice(ctx)
		if err != nil {
			return authed{try: at, err: err}
		}
		return authed{try: at, device: &dc}
	}
}

func (h *Hub) wait() tea.Cmd {
	at := h.attempt
	return tea.Tick(time.Duration(h.Device.Every)*time.Second, func(time.Time) tea.Msg { return pollNow{at} })
}

func (h *Hub) poll(try int) tea.Cmd {
	if try != h.attempt || h.Phase != AwaitingCode {
		return nil
	}
	dc := h.Device
	return h.try(false, func(ctx context.Context) (port.Forge, error) { return h.keys.PollDevice(ctx, dc) })
}

// Cancel stops waiting for a sign-in.
func (h *Hub) Cancel() {
	h.attempt++
	h.Phase, h.Err = SignedOut, nil
}

type leave struct{}

func (leave) hub() {}

// SignOut forgets the sign-in and goes back to samples, once the command runs.
func (h *Hub) SignOut() tea.Cmd { return func() tea.Msg { return leave{} } }

func (h *Hub) signOut() tea.Cmd {
	h.Phase, h.Err, h.Viewer = SignedOut, nil, forge.User{}
	h.use(h.sample)
	h.attempt++
	at := h.attempt
	return func() tea.Msg {
		if err := h.keys.SignOut(context.Background()); err != nil {
			return authed{try: at, err: err}
		}
		return nil
	}
}
