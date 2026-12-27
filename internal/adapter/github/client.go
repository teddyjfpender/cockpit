// Package github implements port.Forge and port.Keyring against GitHub's API.
//
// Contract: this is the only package that knows GitHub's wire format or holds a token.
// A token is never logged, never put in an error, and only sent to the API's own host.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const (
	defaultAPI = "https://api.github.com"
	agent      = "cockpit-tui"
	maxBody    = 32 << 20 // no single answer should be larger than this
)

// Client talks to GitHub for one signed-in user.
type Client struct {
	api   string
	token string
	http  *http.Client

	mu    sync.Mutex
	quota forge.Quota

	stock sync.Map // files out of artifacts, which never change
}

var _ port.Forge = (*Client)(nil)

// newClient makes a client. api is the root of the REST API, without a final slash.
func newClient(api, token string) *Client {
	c := &Client{api: api, token: token}
	c.http = &http.Client{
		Timeout: 30 * time.Second,
		// A redirect to another host must not take the token along. Go drops the header by
		// itself for foreign domains; refusing outright leaves nothing to get wrong.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Host != via[0].URL.Host || len(via) > 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	return c
}

// Live is always true: every answer comes from GitHub.
func (c *Client) Live() bool { return true }

// Quota is the REST allowance as of the last answer.
func (c *Client) Quota() forge.Quota {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.quota
}

// request makes a request to the API, with the token.
func (c *Client) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, body) //nolint:gosec // the host is fixed, and repoPath escapes the names in the path
	if err != nil {
		return nil, fmt.Errorf("make request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", agent)
	return req, nil
}

// rest calls the REST API. body and out may be nil.
func (c *Client) rest(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := c.request(ctx, method, path, rd)
	if err != nil {
		return err
	}
	writes := method != http.MethodGet && path != "/graphql" // the cockpit only reads with GraphQL
	res, err := c.http.Do(req)                               //nolint:gosec // as above
	if err != nil {
		if ctx.Err() != nil && !writes {
			return fmt.Errorf("ask GitHub: %w", ctx.Err())
		}
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err // the address adds nothing for the reader
		}
		if op, ok := errors.AsType[*net.OpError](err); writes && (!ok || op.Op != "dial") {
			return fmt.Errorf("%w (%w)", port.ErrNoAnswer, err)
		}
		return fmt.Errorf("%w: %w", port.ErrOffline, err)
	}
	defer res.Body.Close()
	c.note(res.Header)
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if res.StatusCode >= 300 {
		return failure(res, data)
	}
	if writes {
		return nil // it is done, whatever the rest says
	}
	if err != nil {
		return fmt.Errorf("%w: %w", port.ErrOffline, err)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("read GitHub's answer: %w", err)
	}
	return nil
}

// note remembers the allowance GitHub reports with every REST answer.
func (c *Client) note(h http.Header) {
	limit, err1 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	left, err2 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, err3 := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return
	}
	c.mu.Lock()
	c.quota = forge.Quota{Limit: limit, Left: left, Resets: time.Unix(reset, 0)}
	c.mu.Unlock()
}

// failure turns an error status into one of the port's errors, with GitHub's own words.
func failure(res *http.Response, data []byte) error {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &e) // no message is fine
	kind := errors.New("GitHub answered " + strconv.Itoa(res.StatusCode))
	switch res.StatusCode {
	case http.StatusUnauthorized:
		kind = port.ErrSignedOut
	case http.StatusForbidden, http.StatusTooManyRequests:
		kind = port.ErrForbidden
		if res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != "" {
			kind = port.ErrRateLimited
		}
	case http.StatusNotFound:
		kind = port.ErrNotFound
	}
	if e.Message == "" {
		return kind
	}
	return fmt.Errorf("%w (%s)", kind, e.Message)
}
