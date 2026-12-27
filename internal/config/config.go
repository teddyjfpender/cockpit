// Package config reads and writes the cockpit's settings file. It never holds a secret.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// GitHub holds the settings of the GitHub integration.
type GitHub struct {
	// ClientID is a GitHub OAuth app's public ID. It turns on signing in by code.
	ClientID string `json:"client_id,omitempty"`
	// SignIn is how the user last chose to sign in.
	SignIn string `json:"sign_in,omitempty"`
	// Repos says where each repository of the stack lives, as owner/name. An empty
	// string means that it does not exist yet.
	Repos map[stack.RepoID]string `json:"repos"`
}

// OpenCode holds the settings of the opencode integration. Its keys and providers are
// kept by opencode itself.
type OpenCode struct {
	// Connect is set once the user has connected, so that the cockpit does so by itself.
	Connect bool `json:"connect,omitempty"`
	// Server is the address of a server that runs already. Without it the cockpit starts
	// one. The password comes from OPENCODE_SERVER_PASSWORD.
	Server string `json:"server,omitempty"`
}

// Config is the settings file.
type Config struct {
	Theme  string `json:"theme"`
	Pixels string `json:"pixels"` // auto, dots or solid
	Icons  string `json:"icons"`  // auto, on or off
	Motion string `json:"motion"` // full, calm or off
	FPS    int    `json:"fps"`
	GitHub GitHub `json:"github"`

	OpenCode OpenCode `json:"opencode"`

	// Bench says where repositories keep their benchmarks. Without it, the cockpit looks
	// where it knows some to be.
	Bench []bench.Source `json:"bench,omitempty"`

	// Clouds lists the clouds whose machines the user wants to see.
	Clouds []fleet.Place `json:"clouds,omitempty"`

	file *file
}

// file is where the settings are kept. Several goroutines write it.
type file struct {
	path string
	mu   sync.Mutex
	last Config // what belongs in it
}

// Default is what a new user gets.
func Default() *Config {
	return &Config{
		file:  &file{},
		Theme: "dusk", Pixels: "auto", Icons: "auto", Motion: "full", FPS: 30,
		GitHub: GitHub{Repos: map[stack.RepoID]string{
			stack.Hairy:      "teddyjfpender/hairy-cairo",
			stack.Lean:       "",
			stack.VM:         "teddyjfpender/cairo-vm-c",
			stack.Blockifier: "",
			stack.SNOS:       "",
			stack.Persevere:  "starknet-innovation/perseverance",
			stack.Jezero:     "teddyjfpender/jezero",
		}},
	}
}

// DefaultPath is where the settings file lives unless told otherwise.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the settings directory: %w", err)
	}
	return filepath.Join(dir, "cockpit", "config.json"), nil
}

// Load reads the file at path over the defaults. A missing file is not an error. With an
// empty path nothing is read, and Save does nothing.
func Load(path string) (*Config, error) {
	c := Default()
	c.file.path = path
	c.file.last = c.copied()
	if path == "" {
		return c, nil
	}
	b, err := os.ReadFile(path) //nolint:gosec // the user's own settings file
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("the settings file %s is not valid: %w", path, err)
	}
	c.FPS = min(max(c.FPS, 5), 60)
	for id, s := range c.GitHub.Repos {
		if s == "" {
			continue
		}
		if _, err := forge.ParseRef(s); err != nil {
			return nil, fmt.Errorf("the settings file %s: %s: %w", path, id, err)
		}
	}
	c.file.last = c.copied()
	return c, nil
}

// Save takes the settings as they are now, and returns what writes them. Call Save where
// the settings are changed, and the rest wherever it may take time. If several saves
// overlap, the latest settings win.
func (c *Config) Save() (write func() error) {
	f := c.file
	f.mu.Lock()
	defer f.mu.Unlock()
	now := c.copied()
	now.GitHub.SignIn = f.last.GitHub.SignIn // SetSignIn takes care of it
	f.last = now
	return f.write
}

// write replaces the file in one step, so that a crash can't leave half of it.
func (f *file) write() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(f.last, "", "  ")
	if err != nil {
		return fmt.Errorf("write the settings: %w", err)
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("write the settings: %w", err)
	}
	t, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return fmt.Errorf("write the settings: %w", err)
	}
	_, err = t.Write(append(b, '\n'))
	if err = errors.Join(err, t.Close()); err == nil {
		err = os.Rename(t.Name(), f.path)
	}
	if err != nil {
		_ = os.Remove(t.Name())
		return fmt.Errorf("write the settings: %w", err)
	}
	return nil
}

// SignIn and SetSignIn make Config the GitHub adapter's memory. Any goroutine may call
// them.
func (c *Config) SignIn() string {
	c.file.mu.Lock()
	defer c.file.mu.Unlock()
	return c.file.last.GitHub.SignIn
}

// SetSignIn remembers how the user signed in.
func (c *Config) SetSignIn(m string) error {
	c.file.mu.Lock()
	c.file.last.GitHub.SignIn = m
	c.file.mu.Unlock()
	return c.file.write()
}

// Sources says where benchmarks are kept.
func (c *Config) Sources() []bench.Source {
	if c.Bench != nil {
		return c.Bench
	}
	return bench.Sources
}

// Ref is where a repository of the stack lives. It is zero if there is none yet.
func (c *Config) Ref(id stack.RepoID) forge.Ref {
	r, err := forge.ParseRef(c.GitHub.Repos[id])
	if err != nil {
		return forge.Ref{}
	}
	return r
}

// copied shares nothing that can change with the original.
func (c *Config) copied() Config {
	n := *c
	n.file = nil
	n.GitHub.Repos = maps.Clone(c.GitHub.Repos)
	n.Clouds = slices.Clone(c.Clouds)
	return n
}

// Detached is a copy that is never written to a file, and knows none of the accounts.
func (c *Config) Detached() *Config {
	n := c.copied()
	n.file = &file{}
	n.GitHub.SignIn, n.OpenCode, n.Clouds = "", OpenCode{}, nil
	n.file.last = n.copied()
	return &n
}
