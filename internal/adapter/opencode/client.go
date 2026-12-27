// Package opencode implements port.Runners and port.Runner with opencode, an open source
// program that runs agents on the models of more than a hundred providers. The cockpit
// starts its server, or uses one that runs already, and speaks its HTTP interface.
//
// Contract: this is the only package that knows that interface. opencode answers some
// questions about providers with the keys themselves; those fields are never decoded. A
// key only travels from the person to opencode, which keeps it, and never into an error.
package opencode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/teddyjfpender/cockpit/internal/port"
)

const maxBody = 64 << 20 // the list of every model of every provider is large

// Client talks to one opencode server.
type Client struct {
	base, user, password string
	http                 *http.Client
	stop                 func() error // ends the server, if the cockpit started it

	read atomic.Bool // the list of runs has been read once

	mu    sync.Mutex
	roles map[string]string // message to who wrote it: parts don't say
}

var _ port.Runner = (*Client)(nil)

func newClient(base, user, password string, stop func() error) *Client {
	return &Client{
		base: strings.TrimSuffix(base, "/"), user: user, password: password, stop: stop, roles: map[string]string{},
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

// Live is always true: every answer comes from opencode.
func (c *Client) Live() bool { return true }

// Close ends the server if the cockpit started it.
func (c *Client) Close() error {
	if c.stop == nil {
		return nil
	}
	return c.stop()
}

// in adds the directory that a call is about.
func in(path, dir string) string {
	if dir == "" {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "directory=" + url.QueryEscape(dir)
}

func (c *Client) request(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd) //nolint:gosec // the host is this computer, or the one in the user's settings
	if err != nil {
		return nil, fmt.Errorf("make request: %w", err)
	}
	if c.password != "" {
		req.SetBasicAuth(c.user, c.password)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// call makes one request. body and out may be nil.
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	req, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req) //nolint:gosec // as in request
	if err != nil {
		return unreachable(ctx, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return unreachable(ctx, err)
	}
	if res.StatusCode >= 300 {
		return failure(res.StatusCode, data)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("read opencode's answer: %w", err)
	}
	return nil
}

func unreachable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("ask opencode: %w", ctx.Err())
	}
	if ue, ok := errors.AsType[*url.Error](err); ok {
		err = ue.Err // the address adds nothing for the reader
	}
	return fmt.Errorf("opencode does not answer: %w", err)
}

// failure turns an error status into words. opencode's own come first.
func failure(status int, data []byte) error {
	var e struct {
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	_ = json.Unmarshal(data, &e) // no message is fine
	text := e.Data.Message
	if text == "" {
		text = e.Message
	}
	text, _, _ = strings.Cut(text, "\n")
	switch {
	case status == http.StatusUnauthorized:
		return errors.New("opencode refused the password")
	case text != "":
		return errors.New("opencode says: " + text)
	}
	return errors.New("opencode answered " + strconv.Itoa(status))
}

// hide takes a secret out of an error, in case the other side repeated it.
func hide(err error, secret string) error {
	if err == nil || secret == "" || !strings.Contains(err.Error(), secret) {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), secret, "…"))
}

// Events implements port.Runner.
func (c *Client) Events(ctx context.Context) (<-chan port.RunEvent, error) {
	req, err := c.request(ctx, http.MethodGet, "/global/event", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req) //nolint:bodyclose // closed when the stream ends
	if err != nil {
		return nil, unreachable(ctx, err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
		return nil, failure(res.StatusCode, data)
	}
	out := make(chan port.RunEvent, 64)
	go func() {
		defer close(out)
		defer res.Body.Close()
		c.listen(ctx, res.Body, out)
	}()
	return out, nil
}

// listen reads server-sent events. Every event is one line of data.
func (c *Client) listen(ctx context.Context, r io.Reader, out chan<- port.RunEvent) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 1<<16), 16<<20)
	for s.Scan() {
		line, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		e, ok := c.event([]byte(line))
		if !ok {
			continue
		}
		select {
		case out <- e:
		case <-ctx.Done():
			return
		}
	}
}

func fromMillis(ms float64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(ms))
}
