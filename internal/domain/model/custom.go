package model

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Dialect is the language a server speaks.
type Dialect string

// Dialects.
const (
	Chat      Dialect = "chat"      // OpenAI's chat completions, which nearly everybody speaks
	Responses Dialect = "responses" // OpenAI's responses
	Messages  Dialect = "messages"  // Anthropic's messages
)

// Custom is a provider that the person adds.
type Custom struct {
	ID      string
	Name    string
	URL     string
	Dialect Dialect
	Key     string `json:"-"` // a secret: never shown, logged, or written to a settings file
	Env     string // the environment variable that holds the key instead
	Headers map[string]string
	Models  []Model
}

// Preset fills in what is known about a common server.
type Preset struct {
	ID, Name, URL string
	Dialect       Dialect
	Local         bool // runs on this computer, and needs no key
	What          string
}

// Presets are the servers people run most.
var Presets = []Preset{
	{ID: "ollama", Name: "Ollama", URL: "http://127.0.0.1:11434/v1", Dialect: Chat, Local: true, What: "models on this computer"},
	{ID: "lmstudio-local", Name: "LM Studio", URL: "http://127.0.0.1:1234/v1", Dialect: Chat, Local: true, What: "models on this computer"},
	{ID: "llama-cpp", Name: "llama.cpp", URL: "http://127.0.0.1:8080/v1", Dialect: Chat, Local: true, What: "llama-server on this computer"},
	{ID: "vllm", Name: "vLLM", URL: "http://127.0.0.1:8000/v1", Dialect: Chat, Local: true, What: "your own GPU server"},
	{ID: "", Name: "Speaks like OpenAI", URL: "", Dialect: Chat, What: "any server with /chat/completions: gateways, proxies, hosted models"},
	{ID: "", Name: "Speaks like OpenAI, responses", URL: "", Dialect: Responses, What: "a server with /responses"},
	{ID: "", Name: "Speaks like Anthropic", URL: "", Dialect: Messages, What: "a server with /messages"},
}

var (
	idRule     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	envRule    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	headerRule = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")
	notID      = regexp.MustCompile(`[^a-z0-9]+`)
)

// MakeID turns a name into an ID.
func MakeID(name string) string {
	s := strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	return strings.Trim(s[:min(len(s), 40)], "-")
}

// CheckID says what is wrong with a provider's ID.
func CheckID(id string) error {
	if !idRule.MatchString(id) {
		return errors.New("use small letters, digits, - and _, at most 40")
	}
	return nil
}

// CheckEnv says what is wrong with the name of an environment variable.
func CheckEnv(name string) error {
	if !envRule.MatchString(name) {
		return errors.New("that is not the name of an environment variable")
	}
	return nil
}

// CheckURL says what is wrong with a server's address. Plain http would show a key and
// every prompt to anybody on the way, so it is only for this computer and the local
// network.
func CheckURL(s string) error {
	u, err := url.Parse(s)
	switch {
	case err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http":
		return errors.New("write a full address, such as https://models.example.com/v1")
	case u.User != nil:
		return errors.New("leave the password out of the address, and give it as the key")
	case u.RawQuery != "" || u.Fragment != "":
		return errors.New("leave out what follows ? or #")
	case u.Scheme == "http" && !near(u.Hostname()):
		return errors.New("use https: over http anybody on the way could read your key and prompts")
	}
	return nil
}

// near reports whether a host is this computer or on the local network.
func near(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// ParseHeaders reads headers written as "Name: value", one on each line.
func ParseHeaders(s string) (map[string]string, error) {
	out := map[string]string{}
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || !headerRule.MatchString(k) || v == "" {
			return nil, errors.New("write each header as Name: value")
		}
		if slices.Contains([]string{"authorization", "x-api-key"}, strings.ToLower(k)) {
			return nil, fmt.Errorf("give %s as the key: headers are kept in a readable file", k)
		}
		out[k] = v
	}
	return out, nil
}

// Check says what is wrong with a provider before it is added.
func (c *Custom) Check() error {
	if err := CheckID(c.ID); err != nil {
		return fmt.Errorf("the ID: %w", err)
	}
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("the provider needs a name")
	}
	if err := CheckURL(c.URL); err != nil {
		return fmt.Errorf("the address: %w", err)
	}
	if c.Key != "" && c.Env != "" {
		return errors.New("give a key or an environment variable, not both")
	}
	if c.Env != "" {
		if err := CheckEnv(c.Env); err != nil {
			return err
		}
	}
	if len(c.Models) == 0 {
		return errors.New("choose at least one model")
	}
	for _, m := range c.Models {
		if m.ID == "" {
			return errors.New("a model has no ID")
		}
		if (m.Context > 0) != (m.Output > 0) {
			return fmt.Errorf("%s needs both limits or none", m.ID)
		}
	}
	return nil
}
