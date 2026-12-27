package opencode

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
)

const mostRuns = 100 // how many of the latest runs are read

// known are the providers that most people look for. There are hundreds more.
var known = []string{
	"anthropic", "openai", "google", "github-copilot", "openrouter", "xai", "mistral", "deepseek", "groq", "amazon-bedrock", "azure", "google-vertex",
}

// Providers implements port.Runner. Those that can be used come first, then the ones
// that most people look for.
func (c *Client) Providers(ctx context.Context) ([]model.Provider, error) {
	var all struct {
		All       []wireProvider `json:"all"`
		Connected []string       `json:"connected"`
	}
	if err := c.call(ctx, http.MethodGet, "/provider", nil, &all); err != nil {
		return nil, err
	}
	var ways map[string][]wireWay
	if err := c.call(ctx, http.MethodGet, "/provider/auth", nil, &ways); err != nil {
		return nil, err
	}
	out := make([]model.Provider, 0, len(all.All))
	for _, w := range all.All {
		out = append(out, w.provider(slices.Contains(all.Connected, w.ID), ways[w.ID]))
	}
	slices.SortFunc(out, func(a, b model.Provider) int {
		rank := func(p model.Provider) int {
			i := slices.Index(known, p.ID)
			switch {
			case p.Ready:
				return -1
			case i < 0:
				return len(known)
			}
			return i
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return out, nil
}

func auth(provider string) string { return "/auth/" + url.PathEscape(provider) }

// reload makes opencode read its settings and keys again. It ends every run.
func (c *Client) reload(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/global/dispose", nil, nil)
}

func (c *Client) storeKey(ctx context.Context, provider, key string) error {
	err := c.call(ctx, http.MethodPut, auth(provider), map[string]string{"type": "api", "key": key}, nil)
	return hide(err, key)
}

// SetKey implements port.Runner. opencode keeps the key in a file that only the user may
// read.
func (c *Client) SetKey(ctx context.Context, provider, key string) error {
	if err := c.storeKey(ctx, provider, key); err != nil {
		return err
	}
	return c.reload(ctx)
}

// Consent implements port.Runner.
func (c *Client) Consent(ctx context.Context, provider string, way int, fields map[string]string) (model.Consent, error) {
	var a struct {
		URL          string `json:"url"`
		Method       string `json:"method"`
		Instructions string `json:"instructions"`
	}
	body := map[string]any{"method": way}
	if len(fields) > 0 {
		body["inputs"] = fields
	}
	if err := c.call(ctx, http.MethodPost, "/provider/"+url.PathEscape(provider)+"/oauth/authorize", body, &a); err != nil {
		return model.Consent{}, err
	}
	if a.URL == "" {
		return model.Consent{}, errors.New("opencode gave no page to sign in on")
	}
	return model.Consent{URL: a.URL, Text: a.Instructions, Code: a.Method == "code"}, nil
}

// Finish implements port.Runner.
func (c *Client) Finish(ctx context.Context, provider string, way int, code string) error {
	body := map[string]any{"method": way}
	if code != "" {
		body["code"] = code
	}
	if err := c.call(ctx, http.MethodPost, "/provider/"+url.PathEscape(provider)+"/oauth/callback", body, nil); err != nil {
		return hide(err, code)
	}
	return nil
}

// Reload implements port.Runner.
func (c *Client) Reload(ctx context.Context) error { return c.reload(ctx) }

type wireConfig struct {
	Disabled []string `json:"disabled_providers"`
}

// Add implements port.Runner. The key is stored first, because changing the settings
// makes opencode read both again.
func (c *Client) Add(ctx context.Context, p model.Custom) error {
	if err := p.Check(); err != nil {
		return fmt.Errorf("add the provider: %w", err)
	}
	set, err := settings(p)
	if err != nil {
		return err
	}
	var now wireConfig
	if err := c.call(ctx, http.MethodGet, "/global/config", nil, &now); err != nil {
		return err
	}
	if p.Key != "" {
		if err := c.storeKey(ctx, p.ID, p.Key); err != nil {
			return err
		}
	}
	change := map[string]any{"provider": map[string]any{p.ID: set}}
	if slices.Contains(now.Disabled, p.ID) {
		change["disabled_providers"] = slices.DeleteFunc(now.Disabled, func(id string) bool { return id == p.ID })
	}
	if err := c.call(ctx, http.MethodPatch, "/global/config", change, nil); err != nil {
		if p.Key != "" { // leave nothing behind
			err = errors.Join(err, c.call(ctx, http.MethodDelete, auth(p.ID), nil, nil))
		}
		return hide(err, p.Key)
	}
	return nil
}

// Remove implements port.Runner. opencode can't take a provider out of its settings, so
// one of the user's own is listed there as disabled.
func (c *Client) Remove(ctx context.Context, p model.Provider) error {
	if err := c.call(ctx, http.MethodDelete, auth(p.ID), nil, nil); err != nil {
		return err
	}
	if !p.Custom {
		return c.reload(ctx)
	}
	var now wireConfig
	if err := c.call(ctx, http.MethodGet, "/global/config", nil, &now); err != nil {
		return err
	}
	if !slices.Contains(now.Disabled, p.ID) {
		now.Disabled = append(now.Disabled, p.ID)
	}
	return c.call(ctx, http.MethodPatch, "/global/config", map[string]any{"disabled_providers": now.Disabled}, nil)
}

// Runs implements port.Runner: the latest runs in every directory, newest first.
func (c *Client) Runs(ctx context.Context) ([]model.Run, error) {
	var ws []wireRun
	if err := c.call(ctx, http.MethodGet, fmt.Sprintf("/experimental/session?limit=%d", mostRuns), nil, &ws); err != nil {
		return nil, err
	}
	out := make([]model.Run, 0, len(ws))
	for _, w := range ws {
		if r := w.run(); !r.Archived {
			out = append(out, r)
		}
	}
	for _, dir := range c.busy(out) {
		var st map[string]wireStatus
		if err := c.call(ctx, http.MethodGet, in("/session/status", dir), nil, &st); err != nil {
			return nil, err
		}
		for i := range out {
			if s, ok := st[out[i].ID]; ok {
				e := s.state()
				out[i].State, out[i].Why = e.To, e.Why
			}
		}
	}
	return out, nil
}

// busy lists the directories where something may be going on. Asking about a directory
// makes opencode load that project, so old ones are left alone. A server that the
// cockpit has just started itself has nothing going on yet.
func (c *Client) busy(runs []model.Run) []string {
	if first := !c.read.Swap(true); first && c.stop != nil {
		return nil
	}
	var dirs []string
	for _, r := range runs {
		if time.Since(r.Changed) < time.Hour && !slices.Contains(dirs, r.Dir) && len(dirs) < 8 {
			dirs = append(dirs, r.Dir)
		}
	}
	return dirs
}

func session(id string) string { return "/session/" + url.PathEscape(id) }

// Steps implements port.Runner. The directory is not named, so that looking at an old
// run does not load its project.
func (c *Client) Steps(ctx context.Context, r model.Run) ([]model.Step, error) {
	var ms []struct {
		Info  wireMessage `json:"info"`
		Parts []wirePart  `json:"parts"`
	}
	if err := c.call(ctx, http.MethodGet, session(r.ID)+"/message?limit=200", nil, &ms); err != nil {
		return nil, err
	}
	var out []model.Step
	for _, m := range ms {
		c.note(m.Info)
		for _, p := range m.Parts {
			s, ok := p.step(m.Info.Role)
			if !ok {
				continue
			}
			if s.At.IsZero() {
				s.At = fromMillis(m.Info.Time.Created)
			}
			out = append(out, s)
		}
		if why := m.Info.Error.words(); why != "" {
			out = append(out, model.Step{ID: m.Info.ID, Reply: m.Info.ID, Kind: model.Broke, Text: why, At: fromMillis(m.Info.Time.Created)})
		}
	}
	return out, nil
}

// Changes implements port.Runner. opencode compares snapshots that it takes with git, so
// there are none outside a repository. It keeps them reply by reply, and so a file that two
// replies have changed comes twice.
func (c *Client) Changes(ctx context.Context, r model.Run) ([]diff.File, error) {
	var ms []struct {
		Info wireMessage `json:"info"`
	}
	if err := c.call(ctx, http.MethodGet, session(r.ID)+"/message", nil, &ms); err != nil {
		return nil, err
	}
	var out []diff.File
	for _, m := range ms {
		for _, w := range m.Info.Summary.Diffs {
			out = append(out, w.file())
		}
	}
	return out, nil
}

// Asks implements port.Runner.
func (c *Client) Asks(ctx context.Context) ([]model.Ask, error) {
	if c.stop != nil {
		return nil, nil
	}
	runs, err := c.Runs(ctx)
	if err != nil {
		return nil, err
	}
	var out []model.Ask
	for _, dir := range c.busy(runs) {
		for _, path := range []string{"/permission", "/question"} {
			var ws []wireAsk
			if err := c.call(ctx, http.MethodGet, in(path, dir), nil, &ws); err != nil {
				return nil, err
			}
			for _, w := range ws {
				out = append(out, *w.ask(dir))
			}
		}
	}
	return out, nil
}

// Answer implements port.Runner.
func (c *Client) Answer(ctx context.Context, a model.Ask, answers [][]string) error {
	id := url.PathEscape(a.ID)
	switch {
	case a.Leave:
		reply := model.Reject
		if len(answers) > 0 && len(answers[0]) > 0 {
			reply = answers[0][0]
		}
		return c.call(ctx, http.MethodPost, in("/permission/"+id+"/reply", a.Dir), map[string]string{"reply": reply}, nil)
	case len(answers) == 0:
		return c.call(ctx, http.MethodPost, in("/question/"+id+"/reject", a.Dir), nil, nil)
	}
	return c.call(ctx, http.MethodPost, in("/question/"+id+"/reply", a.Dir), map[string]any{"answers": answers}, nil)
}

func (c *Client) prompt(ctx context.Context, r model.Run, text string) error {
	body := map[string]any{"parts": []any{map[string]string{"type": "text", "text": text}}}
	if !r.Model.IsZero() {
		body["model"] = map[string]string{"providerID": r.Model.Provider, "modelID": r.Model.Model}
	}
	if r.Agent != "" {
		body["agent"] = r.Agent
	}
	return c.call(ctx, http.MethodPost, in(session(r.ID)+"/prompt_async", r.Dir), body, nil)
}

// Start implements port.Runner.
func (c *Client) Start(ctx context.Context, t model.Task) (model.Run, error) {
	if c.stop != nil { // it is this computer
		dir, err := directory(t.Dir)
		if err != nil {
			return model.Run{}, err
		}
		t.Dir = dir
	}
	var w wireRun
	if err := c.call(ctx, http.MethodPost, in("/session", t.Dir), map[string]any{"title": title(t.Text)}, &w); err != nil {
		return model.Run{}, err
	}
	r := w.run()
	r.Model, r.Agent = t.Model, t.Agent
	return r, c.prompt(ctx, r, t.Text)
}

// title names a run after its task. Otherwise opencode would ask a model for a name.
func title(task string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(task), "\n")
	if r := []rune(first); len(r) > 80 {
		first = strings.TrimSpace(string(r[:79])) + "…"
	}
	return first
}

// directory finds the directory that the user means. ~ stands for their home.
func directory(s string) (string, error) {
	if rest, ok := strings.CutPrefix(s, "~"); ok && (rest == "" || rest[0] == '/') {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find your home directory: %w", err)
		}
		s = home + rest
	}
	if !filepath.IsAbs(s) {
		return "", errors.New("write the whole path of the directory, from / or ~")
	}
	if i, err := os.Stat(s); err != nil || !i.IsDir() {
		return "", fmt.Errorf("there is no directory %s", s)
	}
	return filepath.Clean(s), nil
}

// Say implements port.Runner.
func (c *Client) Say(ctx context.Context, r model.Run, text string) error {
	return c.prompt(ctx, r, text)
}

// Stop implements port.Runner.
func (c *Client) Stop(ctx context.Context, r model.Run) error {
	return c.call(ctx, http.MethodPost, in(session(r.ID)+"/abort", r.Dir), nil, nil)
}
