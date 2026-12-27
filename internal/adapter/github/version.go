package github

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const (
	packed   = 8 << 20 // of an artifact, at most
	unpacked = 4 << 20 // of the file in it
)

// History reads a file as each of the latest commits that changed it left it.
func (c *Client) History(ctx context.Context, ref forge.Ref, branch, file string, n int) ([]forge.Version, error) {
	type head struct {
		Name   string `json:"name"`
		Target struct {
			History struct {
				Nodes []struct {
					OID  string    `json:"oid"`
					Date time.Time `json:"committedDate"`
				} `json:"nodes"`
			} `json:"history"`
		} `json:"target"`
	}
	var res struct {
		Repository struct {
			Default *head `json:"defaultBranchRef"`
			Ref     *head `json:"ref"`
		} `json:"repository"`
	}
	const what = `name target{... on Commit{history(first:$n,path:$p){nodes{oid committedDate}}}}`
	vars := map[string]any{"n": n, "p": file}
	params, body := ",$n:Int!,$p:String!", `defaultBranchRef{`+what+`}`
	if branch != "" {
		params += ",$b:String!"
		vars["b"] = "refs/heads/" + branch
		body = `defaultBranchRef{name} ref(qualifiedName:$b){` + what + `}`
	}
	if err := c.inRepo(ctx, ref, params, body, vars, &res); err != nil {
		return nil, err
	}
	at := res.Repository.Default
	if branch != "" {
		at = res.Repository.Ref
	}
	if at == nil || len(at.Target.History.Nodes) == 0 {
		return nil, fmt.Errorf("%s in %s: %w", file, ref, port.ErrNotFound)
	}
	out := make([]forge.Version, 0, len(at.Target.History.Nodes))
	var q, ps strings.Builder
	vars = map[string]any{}
	for i, x := range at.Target.History.Nodes {
		out = append(out, forge.Version{SHA: x.OID, Branch: at.Name, Main: branch == "" || branch == res.Repository.Default.Name, At: x.Date})
		fmt.Fprintf(&q, "v%d:object(expression:$e%d){... on Blob{text isTruncated}} ", i, i)
		fmt.Fprintf(&ps, ",$e%d:String!", i)
		vars[fmt.Sprintf("e%d", i)] = x.OID + ":" + file
	}
	var texts struct {
		Repository map[string]*struct {
			Text      string `json:"text"`
			Truncated bool   `json:"isTruncated"`
		} `json:"repository"`
	}
	if err := c.inRepo(ctx, ref, ps.String(), q.String(), vars, &texts); err != nil {
		return nil, err
	}
	kept := out[:0]
	for i, v := range out {
		// A commit that deleted the file has none, and part of one would mislead.
		if t := texts.Repository[fmt.Sprintf("v%d", i)]; t != nil && !t.Truncated {
			v.Text = t.Text
			kept = append(kept, v)
		}
	}
	return kept, nil
}

// Artifacts reads one file out of each of the latest artifacts of a name. An artifact
// never changes, so each is read only once.
func (c *Client) Artifacts(ctx context.Context, ref forge.Ref, name, file string, n int) ([]forge.Version, error) {
	var res struct {
		Artifacts []struct {
			ID      int64     `json:"id"`
			Size    int64     `json:"size_in_bytes"`
			Expired bool      `json:"expired"`
			Created time.Time `json:"created_at"`
			Run     *struct {
				Branch string `json:"head_branch"`
				SHA    string `json:"head_sha"`
			} `json:"workflow_run"`
		} `json:"artifacts"`
	}
	if err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/actions/artifacts?per_page=%d&name=%s", repoPath(ref), n, url.QueryEscape(name)), nil, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Version, len(res.Artifacts))
	errs := make([]error, len(res.Artifacts))
	var all sync.WaitGroup
	few := make(chan struct{}, 4) // GitHub dislikes many requests at once
	for i, a := range res.Artifacts {
		if a.Expired || a.Size > packed || a.Run == nil {
			continue
		}
		out[i] = forge.Version{SHA: a.Run.SHA, Branch: a.Run.Branch, At: a.Created}
		all.Go(func() {
			few <- struct{}{}
			defer func() { <-few }()
			out[i].Text, errs[i] = c.artifact(ctx, ref, a.ID, file)
		})
	}
	all.Wait()
	kept, bad := out[:0], error(nil)
	for i, v := range out {
		if errs[i] != nil {
			bad = errs[i]
		} else if v.Text != "" {
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 && bad != nil {
		return nil, bad
	}
	return kept, nil
}

func (c *Client) artifact(ctx context.Context, ref forge.Ref, id int64, file string) (string, error) {
	key := fmt.Sprintf("%s %d %s", ref, id, file)
	if t, ok := c.stock.Load(key); ok {
		return t.(string), nil //nolint:forcetypeassert // only strings go in, below
	}
	res, err := c.download(ctx, fmt.Sprintf("%s/actions/artifacts/%d/zip", repoPath(ref), id))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16)) // the status is enough
		return "", failure(res, data)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, packed+1))
	if err != nil {
		return "", fmt.Errorf("%w: the artifact ended in the middle", port.ErrOffline)
	}
	text, err := unzip(data, file)
	if err != nil {
		c.stock.Store(key, "") // it will never get better, so it is not read again
		return "", err
	}
	c.stock.Store(key, text)
	return text, nil
}

// unzip reads one file of an archive, by its path or by its name alone.
func unzip(data []byte, file string) (string, error) {
	if len(data) > packed {
		return "", fmt.Errorf("the artifact is larger than %d MB", packed>>20)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open the artifact: %w", err)
	}
	for _, f := range z.File {
		if f.Name != file && path.Base(f.Name) != file {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return "", fmt.Errorf("open %s: %w", file, err)
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, unpacked+1)) // whatever the archive claims
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}
		if len(b) > unpacked {
			return "", fmt.Errorf("%s is larger than %d MB", file, unpacked>>20)
		}
		return string(b), nil
	}
	return "", fmt.Errorf("%s in the artifact: %w", file, port.ErrNotFound)
}
