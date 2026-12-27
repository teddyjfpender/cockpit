package github

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/port"
)

func pack(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, text)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestArtifactsAreReadOnceAndWithoutTheToken(t *testing.T) {
	var reads atomic.Int32
	good := pack(t, map[string]string{"out/result.json": `{"n":1}`})
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("the store was sent %q", got)
		}
		reads.Add(1)
		_, _ = w.Write(good)
	}))
	defer store.Close()
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/zip") {
			http.Redirect(w, r, store.URL+"/x?sig=s", http.StatusFound)
			return
		}
		if got := r.URL.Query().Get("name"); got != "a b" {
			t.Errorf("name = %q", got)
		}
		run := `"workflow_run":{"head_branch":"fast","head_sha":"abc"}`
		_, _ = io.WriteString(w, `{"artifacts":[{"id":1,"size_in_bytes":9,`+run+`},{"id":2,"expired":true,`+run+`},{"id":3,"size_in_bytes":999999999,`+run+`}]}`)
	})
	for range 2 {
		vs, err := c.Artifacts(t.Context(), ref, "a b", "result.json", 5)
		if err != nil || len(vs) != 1 || vs[0].Text != `{"n":1}` || vs[0].Branch != "fast" {
			t.Fatalf("got %+v, %v", vs, err)
		}
	}
	if reads.Load() != 1 {
		t.Errorf("read the same artifact %d times", reads.Load())
	}
}

func TestABadArtifactIsReadOnce(t *testing.T) {
	var reads atomic.Int32
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		_, _ = io.WriteString(w, "no archive")
	}))
	defer store.Close()
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/zip") {
			http.Redirect(w, r, store.URL, http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, `{"artifacts":[{"id":1,"workflow_run":{}}]}`)
	})
	for range 3 {
		_, _ = c.Artifacts(t.Context(), ref, "a", "f", 5)
	}
	if reads.Load() != 1 {
		t.Errorf("read %d times", reads.Load())
	}
}

func TestArchivesAreNotTrusted(t *testing.T) {
	if _, err := unzip([]byte("no archive"), "f"); err == nil {
		t.Error("reads what is no archive")
	}
	if _, err := unzip(pack(t, map[string]string{"g": "x"}), "f"); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("a missing file gives %v", err)
	}
	if _, err := unzip(pack(t, map[string]string{"f": strings.Repeat("0", unpacked+1)}), "f"); err == nil {
		t.Error("unpacks without a limit")
	}
}

func TestMergedCountsEachDay(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Variables map[string]string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		if got, want := q.Variables["d1"], "repo:acme/vm is:pr is:merged merged:2026-05-03T12:00:00Z..2026-05-04T11:59:59Z"; got != want {
			t.Errorf("asks %q, want %q", got, want)
		}
		_, _ = fmt.Fprint(w, `{"data":{"d0":{"issueCount":3},"d1":{"issueCount":120}}}`)
	})
	got, err := c.Merged(t.Context(), ref, now, 2)
	if err != nil || len(got) != 2 || got[0] != 3 || got[1] != 120 {
		t.Errorf("got %v, %v", got, err)
	}
	c = serve(t, say(`{"data":{"d0":{"issueCount":3},"d1":null}}`))
	if got, err = c.Merged(t.Context(), ref, now, 2); err == nil {
		t.Errorf("a day without a count gives %v", got)
	}
}
