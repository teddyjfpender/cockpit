package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const secret = "tok-for-tests"

var ref = forge.Ref{Owner: "acme", Name: "vm"}

// serve starts a fake GitHub that answers every request with f.
func serve(t *testing.T, f http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("X-RateLimit-Limit", "5000")
		w.Header().Set("X-RateLimit-Remaining", "4321")
		w.Header().Set("X-RateLimit-Reset", "1800000000")
		f(w, r)
	}))
	t.Cleanup(s.Close)
	return newClient(s.URL, secret)
}

func say(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func TestPullsReadsStateReviewAndCI(t *testing.T) {
	c := serve(t, say(`{"data":{"repository":{"pullRequests":{"nodes":[
	 {"number":7,"title":"Faster","state":"OPEN","isDraft":true,"author":null,"mergeable":"CONFLICTING",
	  "reviewDecision":"CHANGES_REQUESTED","labels":{"nodes":[{"name":"perf","color":"ff8800"}]},
	  "commits":{"nodes":[{"commit":{"oid":"abc","statusCheckRollup":{"state":"FAILURE"}}}]}},
	 {"number":6,"title":"Done","state":"MERGED","author":{"login":"ada"},"commits":{"nodes":[{"commit":{}}]}}]}}}}`))
	ps, err := c.Pulls(t.Context(), ref, port.AnyState)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("got %d pulls", len(ps))
	}
	p := ps[0]
	if p.State != forge.Draft || p.Review != forge.ChangesRequested || p.CI != forge.Failed || !p.Conflicts || p.Author != "ghost" {
		t.Errorf("draft read wrongly: %+v", p)
	}
	if p.Labels[0].Color != 0xff8800 {
		t.Errorf("label colour = %x", p.Labels[0].Color)
	}
	if ps[1].State != forge.Merged || ps[1].CI != forge.NoChecks {
		t.Errorf("merged read wrongly: %+v", ps[1])
	}
	if q := c.Quota(); q.Left != 4321 {
		t.Errorf("quota = %+v", q)
	}
}

func TestInboxKeepsWhereThingsAre(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := `{"number":9,"title":"Slow","state":"OPEN","repository":{"name":"vm","owner":{"login":"acme"}}}`
		switch q := string(b); {
		case strings.Contains(q, "review-requested:@me"):
			body = `{"number":7,"title":"Faster","state":"OPEN","repository":{"name":"vm","owner":{"login":"acme"}}},{}`
		case strings.Contains(q, "author:@me"):
			body = `{"number":8,"state":"OPEN","repository":{"name":"os","owner":{"login":"acme"}},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE"}}}]}}`
		}
		_, _ = io.WriteString(w, `{"data":{"search":{"nodes":[`+body+`]}}}`)
	})
	b, err := c.Inbox(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Review) != 1 || b.Review[0].Ref != ref || len(b.Mine) != 1 || b.Mine[0].Ref.Name != "os" || b.Mine[0].CI != forge.Failed || len(b.Issues) != 1 || b.Issues[0].Ref != ref {
		t.Errorf("got %+v", b)
	}
}

func TestFilesKeepsPatchAndSaysWhyNot(t *testing.T) {
	c := serve(t, say(`[{"filename":"a.c","status":"modified","additions":1,"deletions":1,"patch":"@@ -1,2 +1,2 @@ int f\n ctx\n-old x\n+new x","contents_url":"https://x/contents/a.c?ref=c0ffee"},
	 {"filename":"b.bin","status":"added","additions":9,"deletions":0}]`))
	p, err := c.Files(t.Context(), ref, 1, 1)
	fs := p.Files
	if err != nil || p.Next != 0 || len(fs) != 2 || p.Head != "c0ffee" {
		t.Fatalf("%+v err=%v", p, err)
	}
	if fs[0].Hunks[0].Section != "int f" || len(fs[0].Hunks[0].Lines) != 3 {
		t.Errorf("hunk = %+v", fs[0].Hunks[0])
	}
	if fs[1].Status != diff.Added || fs[1].Note == "" {
		t.Errorf("a file without a patch must say why: %+v", fs[1])
	}
}

func TestErrorsAreThePortsAndHoldNoToken(t *testing.T) {
	for _, tc := range []struct {
		code int
		head map[string]string
		want error
	}{
		{401, nil, port.ErrSignedOut},
		{403, map[string]string{"X-RateLimit-Remaining": "5"}, port.ErrForbidden},
		{403, map[string]string{"X-RateLimit-Remaining": "0"}, port.ErrRateLimited},
		{404, nil, port.ErrNotFound},
	} {
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range tc.head {
				w.Header().Set(k, v)
			}
			w.WriteHeader(tc.code)
			_, _ = io.WriteString(w, `{"message":"no"}`)
		})
		_, err := c.Viewer(t.Context())
		if !errors.Is(err, tc.want) {
			t.Errorf("%d: got %v, want %v", tc.code, err, tc.want)
		}
		if strings.Contains(err.Error(), secret) {
			t.Error("the error holds the token")
		}
	}
	c := newClient("http://127.0.0.1:1", secret)
	if _, err := c.Viewer(t.Context()); !errors.Is(err, port.ErrOffline) || strings.Contains(err.Error(), secret) {
		t.Errorf("offline: %v", err)
	}
}

func TestMergeNamesTheHeadItWasShown(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		if r.Method != http.MethodPut || r.URL.Path != "/repos/acme/vm/pulls/3/merge" || b["sha"] != "deadbeef" {
			t.Errorf("%s %s %v", r.Method, r.URL.Path, b)
		}
		w.WriteHeader(http.StatusOK)
	})
	if err := c.Merge(t.Context(), ref, 3, "deadbeef"); err != nil {
		t.Fatal(err)
	}
}

// An approval of a commit nobody named would cover whatever was pushed last.
func TestNoCommitNoVerdict(t *testing.T) {
	c := serve(t, func(_ http.ResponseWriter, r *http.Request) { t.Errorf("it sent %s", r.URL.Path) })
	if c.Merge(t.Context(), ref, 3, "") == nil || c.Review(t.Context(), ref, 3, forge.Approved, "", "") == nil {
		t.Error("it said yes")
	}
}

func TestAChangeWithoutAnAnswer(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	if err := c.Comment(t.Context(), ref, 1, "hi"); !errors.Is(err, port.ErrNoAnswer) {
		t.Errorf("the connection broke: %v", err)
	}
	c = newClient("http://127.0.0.1:1", secret)
	if err := c.Comment(t.Context(), ref, 1, "hi"); !errors.Is(err, port.ErrOffline) {
		t.Errorf("it never left: %v", err)
	}
}

// What GitHub refuses must not hide the rest, nor look like an answer.
func TestAPartialAnswer(t *testing.T) {
	c := serve(t, say(`{"data":{"viewer":{"repositories":{"nodes":[null,{"name":"vm","owner":{"login":"acme"}}]}}},
	 "errors":[{"type":"FORBIDDEN","message":"SAML","path":["viewer","repositories","nodes",0]}]}`))
	if rs, err := c.Repos(t.Context()); err != nil || len(rs) != 1 || rs[0].Ref != ref {
		t.Errorf("%+v %v", rs, err)
	}
	c = serve(t, say(`{"data":{"repository":{"name":"vm","owner":{"login":"acme"},"defaultBranchRef":{"name":"main","target":{"oid":"abc","statusCheckRollup":null}}}},
	 "errors":[{"type":"FORBIDDEN","message":"no checks","path":["repository","defaultBranchRef","target","statusCheckRollup"]}]}`))
	if r, err := c.Repo(t.Context(), ref); err != nil || r.CI != forge.Unread || r.Head.SHA != "abc" {
		t.Errorf("%+v %v", r, err)
	}
	c = serve(t, say(`{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","message":"no","path":["repository"]}]}`))
	if _, err := c.Repo(t.Context(), ref); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("a repository that isn't there: %v", err)
	}
}

type fakeVault struct{ s string }

func (v *fakeVault) Load() (string, error) {
	if v.s == "" {
		return "", errors.New("empty")
	}
	return v.s, nil
}
func (v *fakeVault) Save(s string) error { v.s = s; return nil }
func (v *fakeVault) Forget() error       { v.s = ""; return nil }

type fakeMemory struct{ m string }

func (f *fakeMemory) SignIn() string           { return f.m }
func (f *fakeMemory) SetSignIn(s string) error { f.m = s; return nil }

func TestDeviceFlowStoresAndResumes(t *testing.T) {
	polls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/device/code":
			_, _ = io.WriteString(w, `{"device_code":"D","user_code":"AB-12","verification_uri":"https://x/device","interval":5,"expires_in":900}`)
		case "/login/oauth/access_token":
			polls++
			answers := []string{`{"error":"authorization_pending"}`, `{"error":"slow_down"}`, `{"access_token":"` + secret + `"}`}
			_, _ = io.WriteString(w, answers[polls-1])
		case "/user":
			_, _ = io.WriteString(w, `{"login":"ada"}`)
		}
	}))
	defer s.Close()
	v, m := &fakeVault{}, &fakeMemory{}
	k := &Keyring{ClientID: "app", Vault: v, Memory: m, api: s.URL, web: s.URL}
	dc, err := k.StartDevice(t.Context())
	if err != nil || dc.UserCode != "AB-12" {
		t.Fatalf("%+v %v", dc, err)
	}
	if _, err := k.PollDevice(t.Context(), dc); !errors.Is(err, port.ErrPending) || errors.Is(err, port.ErrSlowDown) {
		t.Fatalf("first poll: %v", err)
	}
	if _, err := k.PollDevice(t.Context(), dc); !errors.Is(err, port.ErrSlowDown) {
		t.Fatalf("second poll: %v", err)
	}
	if _, err := k.PollDevice(t.Context(), dc); err != nil {
		t.Fatal(err)
	}
	if v.s != secret || m.m != string(port.ViaDevice) {
		t.Errorf("vault=%q memory=%q", v.s, m.m)
	}
	if _, err := k.Resume(t.Context()); err != nil {
		t.Errorf("resume: %v", err)
	}
	if err := k.SignOut(t.Context()); err != nil || v.s != "" {
		t.Errorf("sign out: %v, vault=%q", err, v.s)
	}
	if _, err := k.Resume(t.Context()); !errors.Is(err, port.ErrSignedOut) {
		t.Errorf("resume after signing out: %v", err)
	}
}

func TestBorrowedTokensAreNotStored(t *testing.T) {
	s := httptest.NewServer(say(`{"login":"ada"}`))
	defer s.Close()
	v, m := &fakeVault{}, &fakeMemory{}
	k := &Keyring{Vault: v, Memory: m, api: s.URL, cli: func(context.Context) (string, error) { return secret, nil }}
	if _, err := k.SignIn(t.Context(), port.ViaCLI); err != nil {
		t.Fatal(err)
	}
	if v.s != "" {
		t.Error("the CLI's token was stored")
	}
}

// TestLive reads real repositories with the GitHub CLI's login. It writes nothing.
// Run it with COCKPIT_LIVE=owner/name go test -run Live -v ./internal/adapter/github.
func TestLive(t *testing.T) {
	name := os.Getenv("COCKPIT_LIVE")
	if name == "" {
		t.Skip("set COCKPIT_LIVE=owner/name to read the real GitHub")
	}
	r, err := forge.ParseRef(name)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := cliToken(t.Context())
	if err != nil {
		t.Skip(err)
	}
	c := newClient(defaultAPI, tok)
	step := func(what string, f func() (int, error)) {
		t.Helper()
		start := time.Now()
		n, err := f()
		if err != nil {
			t.Errorf("%s: %v", what, err)
			return
		}
		t.Logf("%-8s %3d  %v", what, n, time.Since(start).Round(time.Millisecond))
	}
	step("repos", func() (int, error) { x, err := c.Repos(t.Context()); return len(x), err })
	step("inbox", func() (int, error) {
		x, err := c.Inbox(t.Context())
		return len(x.Review) + len(x.Mine) + len(x.Issues), err
	})
	step("repo", func() (int, error) { x, err := c.Repo(t.Context(), r); return x.OpenPulls, err })
	step("issues", func() (int, error) { x, err := c.Issues(t.Context(), r, port.AnyState); return len(x), err })
	var pulls []forge.Pull
	step("pulls", func() (int, error) { pulls, err = c.Pulls(t.Context(), r, port.AnyState); return len(pulls), err })
	if len(pulls) > 0 {
		n := pulls[0].Number
		step("pull", func() (int, error) { x, err := c.Pull(t.Context(), r, n); return len(x.Checks), err })
		for _, p := range pulls[:min(len(pulls), 8)] {
			step("threads", func() (int, error) { x, err := c.Pull(t.Context(), r, p.Number); return len(x.Threads), err })
		}
		step("files", func() (int, error) { x, err := c.Files(t.Context(), r, n, 1); return len(x.Files), err })
	}
	var runs []forge.Run
	step("runs", func() (int, error) { runs, err = c.Runs(t.Context(), r); return len(runs), err })
	if len(runs) > 0 {
		var jobs []forge.Job
		step("jobs", func() (int, error) { jobs, err = c.Jobs(t.Context(), r, runs[0].ID); return len(jobs), err })
		for _, j := range jobs {
			if j.State == forge.Passed || j.State == forge.Failed {
				step("log", func() (int, error) { x, err := c.Log(t.Context(), r, j.ID); return len(x.Lines), err })
				break
			}
		}
	}
	for _, s := range bench.Sources {
		read := make([][]forge.Version, len(s.From))
		for i, from := range s.From {
			step(from.Artifact+" "+from.File, func() (n int, err error) {
				if from.Artifact != "" {
					read[i], err = c.Artifacts(t.Context(), r, from.Artifact, from.File, 20)
				} else {
					read[i], err = c.History(t.Context(), r, from.Branch, from.File, 20)
				}
				return len(read[i]), err
			})
		}
		xs, err := s.Read(r, read)
		if err != nil {
			t.Error(err)
		}
		for _, x := range xs {
			v, ch := x.Judge()
			last, _ := x.Last()
			t.Logf("%s %s: %d points, last %.0f ± %.0f on %s, target %.0f, %s %.2f%%", x.Suite, x.Name, len(x.Points), last.Value, last.Spread, last.Branch, x.Target, v, ch*100)
		}
		for _, b := range bench.Standings(xs) {
			t.Logf("  %-34s %+.2f%% %d faster %d slower %d same %s", b.Branch, b.Mean*100, b.Faster, b.Slower, b.Same, b.Note)
		}
	}
	t.Logf("quota %d of %d", c.Quota().Left, c.Quota().Limit)
}

// The store of the logs belongs to another company. It must never see the token.
func TestLogsAreReadWithoutTheToken(t *testing.T) {
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("the store was sent %q", got)
		}
		if r.URL.Query().Get("sig") != "s3cret" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("noise\n", 2*logBytes/6)+"##[error]Process completed with exit code 2.\n")
	}))
	defer store.Close()
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/vm/actions/jobs/7/logs":
			http.Redirect(w, r, store.URL+"/log?sig=s3cret", http.StatusFound)
		case "/repos/acme/vm/actions/jobs/8/logs":
			w.WriteHeader(http.StatusGone)
		case "/repos/acme/vm/actions/jobs/9/logs":
			http.Redirect(w, r, "http://127.0.0.1:1/log?sig=s3cret", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	l, err := c.Log(t.Context(), ref, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Cut || len(l.Errors()) != 1 || len(l.Lines) > logBytes/6+2 {
		t.Errorf("cut %v, %d lines, errors %v", l.Cut, len(l.Lines), l.Errors())
	}
	if _, err = c.Log(t.Context(), ref, 8); !errors.Is(err, errLogGone) {
		t.Errorf("a deleted log gives %v", err)
	}
	if _, err = c.Log(t.Context(), ref, 9); !errors.Is(err, port.ErrOffline) || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("a store that is away gives %v", err)
	}
	if _, err = c.Log(t.Context(), ref, 10); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("no log gives %v", err)
	}
}

func TestReviewThreadsKnowTheirLines(t *testing.T) {
	c := serve(t, say(`{"data":{"repository":{"pullRequest":{"number":7,"state":"OPEN","reviewThreads":{"totalCount":61,"nodes":[
		{"path":"a.c","line":12,"diffSide":"RIGHT","isResolved":false,"comments":{"totalCount":3,"nodes":[{"author":{"login":"ann"},"body":"why?","createdAt":"2026-03-01T10:00:00Z"}]}},
		{"path":"b.c","line":null,"diffSide":"LEFT","isResolved":true,"comments":{"totalCount":1,"nodes":[{"author":null,"body":"gone","createdAt":"2026-03-01T10:00:00Z"}]}}]}}}}}`))
	d, err := c.Pull(t.Context(), ref, 7)
	if err != nil {
		t.Fatal(err)
	}
	if d.ThreadCount != 61 || len(d.Threads) != 2 {
		t.Fatalf("%d threads of %d", len(d.Threads), d.ThreadCount)
	}
	a, b := d.Threads[0], d.Threads[1]
	if a.Path != "a.c" || a.Line != 12 || a.Old || a.Resolved || a.More != 2 || a.Remarks[0].Author != "ann" {
		t.Errorf("first: %+v", a)
	}
	if b.Line != 0 || !b.Old || !b.Resolved || b.More != 0 {
		t.Errorf("second: %+v", b)
	}
}
