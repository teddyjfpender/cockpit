package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const logBytes = 4 << 20 // of a log, from its end: that is where it says what went wrong

// errLogGone is GitHub's answer once a log is too old.
var errLogGone = errors.New("GitHub keeps logs only for a while, and has deleted this one")

// tail keeps the last bytes that are written to it.
type tail struct {
	b   []byte
	cut bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2*logBytes {
		t.b, t.cut = append(t.b[:0], t.b[len(t.b)-logBytes:]...), true
	}
	return len(p), nil
}

func (t *tail) text() (string, bool) {
	if len(t.b) > logBytes {
		return string(t.b[len(t.b)-logBytes:]), true
	}
	return string(t.b), t.cut
}

// Log reads what a job has printed.
func (c *Client) Log(ctx context.Context, ref forge.Ref, job int64) (forge.Log, error) {
	res, err := c.download(ctx, fmt.Sprintf("%s/actions/jobs/%d/logs", repoPath(ref), job))
	if err != nil {
		return forge.Log{}, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusGone:
		return forge.Log{}, errLogGone
	case res.StatusCode != http.StatusOK:
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16)) // the status is enough
		return forge.Log{}, failure(res, data)
	}
	var t tail
	if _, err := io.Copy(&t, res.Body); err != nil {
		return forge.Log{}, fmt.Errorf("%w: the log ended in the middle", port.ErrOffline)
	}
	return forge.ParseLog(t.text()), nil
}

// download asks for something that GitHub keeps in a store of another company. It answers
// with an address there that is good for a minute. The token must not go along. The caller
// looks at the status, and closes the body.
func (c *Client) download(ctx context.Context, path string) (*http.Response, error) {
	req, err := c.request(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.fetch(req)
	if err != nil {
		return nil, err
	}
	c.note(res.Header)
	if res.StatusCode != http.StatusFound && res.StatusCode != http.StatusTemporaryRedirect {
		return res, nil
	}
	_ = res.Body.Close()
	return c.stored(ctx, res.Header.Get("Location"))
}

// stored asks for a file at the address that GitHub gave.
func (c *Client) stored(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" && !strings.HasPrefix(c.api, "http://") {
		return nil, errors.New("GitHub gave no usable address for the file")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("GitHub gave no usable address for the file")
	}
	req.Header.Set("User-Agent", agent)
	return c.fetch(req)
}

// fetch sends a request that only reads. Its errors never hold the address, because a
// signed one is a key.
func (c *Client) fetch(req *http.Request) (*http.Response, error) {
	res, err := c.http.Do(req) //nolint:gosec // the address comes from GitHub, over TLS, and no token goes there
	if err == nil {
		return res, nil
	}
	if e := req.Context().Err(); e != nil {
		return nil, fmt.Errorf("ask GitHub: %w", e)
	}
	if ue, ok := errors.AsType[*url.Error](err); ok {
		err = ue.Err
	}
	return nil, fmt.Errorf("%w: %w", port.ErrOffline, err)
}

// jobOf finds the run and the job in the address of a check. Checks of other services
// have neither.
func jobOf(address string) (run, job int64) {
	_, rest, ok := strings.Cut(address, "/actions/runs/")
	if !ok {
		return 0, 0
	}
	if n, _ := fmt.Sscanf(rest, "%d/job/%d", &run, &job); n != 2 {
		return 0, 0
	}
	return run, job
}
