package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/port"
)

// gError is a problem that GraphQL reports next to the data.
type gError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Path    []any  `json:"path"`
}

const (
	ciField = "statusCheckRollup"
	unread  = "UNREAD" // the state of a field that GitHub refused to show
)

// partial reports whether the rest of the answer is of use without what failed: an entry
// of a list, or the outcome of the checks. An organisation can refuse a token for its own
// repositories, and a fine-grained token may not read checks at all.
func (e *gError) partial() bool {
	for _, p := range e.Path {
		if _, isIndex := p.(json.Number); isIndex || p == ciField {
			return true
		}
	}
	return false
}

func (e *gError) port() error {
	switch e.Type {
	case "NOT_FOUND":
		return fmt.Errorf("%w (%s)", port.ErrNotFound, e.Message)
	case "FORBIDDEN", "INSUFFICIENT_SCOPES":
		return fmt.Errorf("%w (%s)", port.ErrForbidden, e.Message)
	case "RATE_LIMITED":
		return port.ErrRateLimited
	}
	return errors.New(strings.TrimSpace("GitHub: " + e.Message))
}

// graph runs a GraphQL query and decodes its data. Entries that GitHub refused are left
// null, and checks that it refused are marked as unread.
func (c *Client) graph(ctx context.Context, query string, vars map[string]any, out any) error {
	var raw json.RawMessage
	if err := c.rest(ctx, http.MethodPost, "/graphql", map[string]any{"query": query, "variables": vars}, &raw); err != nil {
		return err
	}
	var res struct {
		Data   json.RawMessage `json:"data"`
		Errors []gError        `json:"errors"`
	}
	if err := exact(raw, &res); err != nil {
		return err
	}
	for i := range res.Errors {
		if e := &res.Errors[i]; !e.partial() || len(res.Data) == 0 || string(res.Data) == "null" {
			return e.port()
		}
	}
	if len(res.Errors) > 0 {
		var tree any
		if err := exact(res.Data, &tree); err != nil {
			return err
		}
		for i := range res.Errors {
			markUnread(tree, res.Errors[i].Path)
		}
		b, err := json.Marshal(tree)
		if err != nil {
			return fmt.Errorf("read GitHub's answer: %w", err)
		}
		res.Data = b
	}
	if err := json.Unmarshal(res.Data, out); err != nil {
		return fmt.Errorf("read GitHub's answer: %w", err)
	}
	return nil
}

// exact decodes JSON and keeps numbers as they are written.
func exact(b []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(out); err != nil {
		return fmt.Errorf("read GitHub's answer: %w", err)
	}
	return nil
}

// markUnread follows a path to the outcome of checks that was refused, and says so there.
func markUnread(at any, path []any) {
	for _, p := range path {
		switch p := p.(type) {
		case string:
			m, ok := at.(map[string]any)
			if !ok {
				return
			}
			if p == ciField && m[p] == nil {
				m[p] = map[string]any{"state": unread}
				return
			}
			at = m[p]
		case json.Number:
			l, ok := at.([]any)
			i, err := p.Int64()
			if !ok || err != nil || i < 0 || int(i) >= len(l) {
				return
			}
			at = l[i]
		}
	}
}
