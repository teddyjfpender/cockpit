package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/port"
)

const defaultWeb = "https://github.com"

// scopes is what the device flow asks for: repositories, and runs of workflows.
const scopes = "repo workflow read:org"

// Vault keeps one secret between runs. The system's credential store implements it.
type Vault interface {
	Load() (string, error)
	Save(secret string) error
	Forget() error
}

// Memory remembers how the user last chose to sign in. It never holds a token.
type Memory interface {
	SignIn() string
	SetSignIn(method string) error
}

// Keyring implements port.Keyring.
type Keyring struct {
	// ClientID is the ID of a GitHub OAuth app with the device flow switched on. It is
	// public, not a secret. Without it, signing in by code is not offered.
	ClientID string
	Vault    Vault
	Memory   Memory

	api, web string
	env      func(string) string
	cli      func(context.Context) (string, error)
}

var _ port.Keyring = (*Keyring)(nil)

// NewKeyring makes a keyring for github.com.
func NewKeyring(clientID string, v Vault, m Memory) *Keyring {
	return &Keyring{ClientID: clientID, Vault: v, Memory: m, api: defaultAPI, web: defaultWeb, env: os.Getenv, cli: cliToken}
}

// cliToken asks the GitHub CLI for the token of its own login.
func cliToken(ctx context.Context) (string, error) {
	path, err := exec.LookPath("gh")
	if err != nil {
		return "", errors.New("the GitHub CLI (gh) is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "auth", "token", "--hostname", "github.com").Output() //nolint:gosec // fixed arguments
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return "", errors.New("the GitHub CLI is not signed in: run gh auth login")
	}
	return strings.TrimSpace(string(out)), nil
}

func (k *Keyring) envToken() (string, error) {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if t := strings.TrimSpace(k.env(name)); t != "" {
			return t, nil
		}
	}
	return "", errors.New("GH_TOKEN and GITHUB_TOKEN are not set")
}

// Available says what can work here.
func (k *Keyring) Available(ctx context.Context) map[port.SignInMethod]error {
	_, cli := k.cli(ctx)
	_, env := k.envToken()
	var device error
	if k.ClientID == "" {
		device = errors.New("needs an OAuth app: set github.client_id in the settings file")
	}
	return map[port.SignInMethod]error{port.ViaCLI: cli, port.ViaEnv: env, port.ViaDevice: device, port.ViaToken: nil}
}

// Resume repeats the last sign-in.
func (k *Keyring) Resume(ctx context.Context) (port.Forge, error) {
	switch m := port.SignInMethod(k.Memory.SignIn()); m {
	case port.ViaCLI, port.ViaEnv:
		return k.SignIn(ctx, m)
	case port.ViaDevice, port.ViaToken:
		t, err := k.Vault.Load()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", port.ErrSignedOut, err)
		}
		return k.check(ctx, t)
	}
	return nil, port.ErrSignedOut
}

// SignIn borrows a token from the GitHub CLI or the environment. It is not stored.
func (k *Keyring) SignIn(ctx context.Context, m port.SignInMethod) (port.Forge, error) {
	var t string
	var err error
	switch m {
	case port.ViaCLI:
		t, err = k.cli(ctx)
	case port.ViaEnv:
		t, err = k.envToken()
	case port.ViaDevice, port.ViaToken:
		return nil, errors.New("this method needs more than one step")
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", port.ErrSignedOut, err)
	}
	return k.keep(ctx, m, t, false)
}

// SignInToken checks a token and stores it.
func (k *Keyring) SignInToken(ctx context.Context, token string) (port.Forge, error) {
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return nil, fmt.Errorf("%w: that is not a token", port.ErrSignedOut)
	}
	return k.keep(ctx, port.ViaToken, token, true)
}

func (k *Keyring) check(ctx context.Context, token string) (*Client, error) {
	c := newClient(k.api, token)
	if _, err := c.Viewer(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (k *Keyring) keep(ctx context.Context, m port.SignInMethod, token string, store bool) (port.Forge, error) {
	c, err := k.check(ctx, token)
	if err != nil {
		return nil, err
	}
	if store {
		if err := k.Vault.Save(token); err != nil {
			return nil, fmt.Errorf("store the token: %w", err)
		}
	}
	if err := k.Memory.SetSignIn(string(m)); err != nil {
		return nil, fmt.Errorf("remember the sign-in: %w", err)
	}
	return c, nil
}

// StartDevice begins signing in by a code typed into the browser.
func (k *Keyring) StartDevice(ctx context.Context) (port.DeviceCode, error) {
	if k.ClientID == "" {
		return port.DeviceCode{}, errors.New("no OAuth app is set up")
	}
	var r struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
		Error           string `json:"error_description"`
	}
	if err := k.post(ctx, "/login/device/code", url.Values{"client_id": {k.ClientID}, "scope": {scopes}}, &r); err != nil {
		return port.DeviceCode{}, err
	}
	if r.DeviceCode == "" {
		return port.DeviceCode{}, errors.New("GitHub gave no code: " + r.Error)
	}
	return port.DeviceCode{UserCode: r.UserCode, URL: r.VerificationURI, Secret: r.DeviceCode, Every: max(r.Interval, 5), Expires: r.ExpiresIn}, nil
}

// PollDevice asks whether the user has approved the code.
func (k *Keyring) PollDevice(ctx context.Context, dc port.DeviceCode) (port.Forge, error) {
	var r struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	form := url.Values{
		"client_id": {k.ClientID}, "device_code": {dc.Secret},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	if err := k.post(ctx, "/login/oauth/access_token", form, &r); err != nil {
		return nil, err
	}
	switch {
	case r.AccessToken != "":
		return k.keep(ctx, port.ViaDevice, r.AccessToken, true)
	case r.Error == "authorization_pending":
		return nil, port.ErrPending
	case r.Error == "slow_down":
		return nil, port.ErrSlowDown
	}
	return nil, fmt.Errorf("%w: %s", port.ErrSignedOut, r.Description)
}

func (k *Keyring) post(ctx context.Context, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.web+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("make request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", agent)
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", port.ErrOffline, err)
	}
	defer res.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("read GitHub's answer: %w", err)
	}
	return nil
}

// SignOut forgets the stored token and the choice of method. It does not sign the
// GitHub CLI out.
func (k *Keyring) SignOut(context.Context) error {
	return errors.Join(k.Vault.Forget(), k.Memory.SetSignIn(""))
}
