package opencode

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const (
	passwordEnv = "OPENCODE_SERVER_PASSWORD"
	userEnv     = "OPENCODE_SERVER_USERNAME"
	patience    = 20 * time.Second // how long a server may take to start
)

// Finder implements port.Runners.
type Finder struct {
	Server string   // the address of a server that runs already; empty to start one
	Home   string   // the user's home directory
	Work   string   // an empty directory for the server to live in
	Env    []string // the environment of the server that is started; nil for the cockpit's own
}

var _ port.Runners = Finder{}

// where finds the program. Its installer puts it in a place that not every shell knows.
func (f Finder) where() string {
	if p, err := exec.LookPath("opencode"); err == nil {
		return p
	}
	for _, dir := range []string{filepath.Join(f.Home, ".opencode", "bin"), filepath.Join(f.Home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
		p := filepath.Join(dir, "opencode")
		if s, err := os.Stat(p); err == nil && !s.IsDir() && s.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

func (f Finder) env() []string {
	if f.Env != nil {
		return f.Env
	}
	return os.Environ()
}

// public is an address without the password that somebody may have put in it.
func public(address string) string {
	if address == "" {
		return ""
	}
	u, err := url.Parse(address)
	if err != nil {
		return "an address that can't be read"
	}
	u.User = nil
	return u.String()
}

// Find implements port.Runners.
func (f Finder) Find(ctx context.Context) (model.Program, error) {
	p := model.Program{Name: "opencode", Path: f.where(), Server: public(f.Server)}
	if p.Path == "" {
		if f.Server != "" {
			return p, nil
		}
		return p, port.ErrNotInstalled
	}
	cmd := exec.CommandContext(ctx, p.Path, "--version") //nolint:gosec // found in a fixed place or on the user's path
	cmd.Env = f.env()
	out, err := cmd.Output()
	if err != nil {
		return p, fmt.Errorf("ask %s for its version: %w", p.Path, err)
	}
	p.Version = strings.TrimSpace(string(out))
	return p, nil
}

// Connect implements port.Runners.
func (f Finder) Connect(ctx context.Context) (port.Runner, error) {
	if f.Server != "" {
		return f.attach(ctx)
	}
	return f.start(ctx)
}

func (f Finder) attach(ctx context.Context) (*Client, error) {
	if err := model.CheckURL(f.Server); err != nil {
		return nil, fmt.Errorf("the address of the opencode server: %w", err)
	}
	user := os.Getenv(userEnv)
	if user == "" {
		user = "opencode"
	}
	c := newClient(f.Server, user, os.Getenv(passwordEnv), nil)
	if err := c.healthy(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// start runs a server that only this computer can reach, and only with a password that
// is made up for it. The password goes through the environment, because everybody on a
// computer can read the arguments of its programs.
func (f Finder) start(ctx context.Context) (*Client, error) {
	path := f.where()
	if path == "" {
		return nil, port.ErrNotInstalled
	}
	if err := os.MkdirAll(f.Work, 0o700); err != nil {
		return nil, fmt.Errorf("make a place for opencode: %w", err)
	}
	at, err := freePort(ctx)
	if err != nil {
		return nil, err
	}
	password := rand.Text()
	// The server outlives this call, so the context doesn't end it. It is alone in a
	// process group: ctrl+c in a tool that has the terminal must not end the runs. So the
	// cockpit has to stop it, however it leaves.
	cmd := exec.Command(path, "serve", "--hostname", "127.0.0.1", "--port", strconv.Itoa(at)) //nolint:gosec,noctx // as in Find
	cmd.Dir = f.Work
	cmd.Env = append(slices.DeleteFunc(slices.Clone(f.env()), func(s string) bool {
		return strings.HasPrefix(s, passwordEnv+"=") || strings.HasPrefix(s, userEnv+"=")
	}), passwordEnv+"="+password)
	cmd.WaitDelay = 2 * time.Second
	alone(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start opencode: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	c := newClient("http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(at)), "opencode", password, func() error { return end(cmd, done) })
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	for {
		err := c.healthy(ctx)
		if err == nil {
			return c, nil
		}
		select {
		case <-done:
			done <- nil // for end, should anybody call it
			return nil, errors.New("opencode ended at once: run it by itself to see why")
		case <-ctx.Done():
			return nil, errors.Join(fmt.Errorf("opencode did not get ready: %w", err), c.Close())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// end asks the server to stop, and makes it stop if it takes too long.
func end(cmd *exec.Cmd, done chan error) error {
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		_ = cmd.Process.Kill() // Windows knows no other way
	}
	select {
	case err := <-done:
		done <- err
		return nil
	case <-time.After(3 * time.Second):
	}
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("stop opencode: %w", err)
	}
	return nil
}

func freePort(ctx context.Context) (int, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("find a free port: %w", err)
	}
	defer l.Close()
	a, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("find a free port: no address")
	}
	return a.Port, nil
}

func (c *Client) healthy(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var h struct {
		Healthy bool `json:"healthy"`
	}
	if err := c.call(ctx, http.MethodGet, "/global/health", nil, &h); err != nil {
		return err
	}
	if !h.Healthy {
		return errors.New("opencode says that it is not well")
	}
	return nil
}

// Probe implements port.Runners. The cockpit asks the server itself, so that a wrong
// address or key shows before anything is written.
func (f Finder) Probe(ctx context.Context, c model.Custom) ([]model.Model, error) {
	if err := model.CheckURL(c.URL); err != nil {
		return nil, fmt.Errorf("the address: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(c.URL, "/")+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("make request: %w", err)
	}
	key := c.Key
	if c.Env != "" {
		key = os.Getenv(c.Env)
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	if key != "" && c.Dialect == model.Messages {
		req.Header.Set("X-Api-Key", key)
		req.Header.Set("Anthropic-Version", "2023-06-01")
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("User-Agent", "cockpit-tui")
	// A redirect could take the key to another place.
	h := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := h.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return nil, hide(fmt.Errorf("nothing answers there: %w", err), key)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, errors.New("the server refused the key")
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the server has no list of models: it answered %d", res.StatusCode)
	}
	var list struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"display_name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&list); err != nil {
		return nil, errors.New("the server's list of models can't be read: is this the right address?")
	}
	out := make([]model.Model, 0, len(list.Data))
	for _, m := range list.Data {
		if m.ID != "" {
			out = append(out, model.Model{ID: m.ID, Name: m.Name})
		}
	}
	slices.SortFunc(out, func(a, b model.Model) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}
