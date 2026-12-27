package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const secret = "sk-very-secret"

// fake is an opencode server that answers with what the real one has been seen to answer.
type fake struct {
	mu     sync.Mutex
	got    []string // "METHOD path body"
	answer map[string]string
	status map[string]int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if u, p, _ := r.BasicAuth(); u != "opencode" || p != "pw" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	b, _ := io.ReadAll(r.Body)
	k := r.Method + " " + r.URL.RequestURI()
	f.mu.Lock()
	f.got = append(f.got, strings.TrimSpace(k+" "+string(b)))
	f.mu.Unlock()
	if s := f.status[k]; s != 0 {
		w.WriteHeader(s)
	}
	fmt.Fprint(w, f.answer[k])
}

func (f *fake) asked(prefix string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.got {
		if strings.HasPrefix(g, prefix) {
			return g
		}
	}
	return ""
}

func serve(t *testing.T, answer map[string]string, status map[string]int) (*fake, *Client) {
	t.Helper()
	f := &fake{answer: answer, status: status}
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	return f, newClient(s.URL, "opencode", "pw", func() error { return nil })
}

const providers = `{"all":[
 {"id":"zeta","name":"Zeta","source":"custom","env":["ZETA_KEY"],"options":{},"models":{}},
 {"id":"lab","name":"Lab","source":"config","env":[],"key":"` + secret + `","options":{"baseURL":"http://127.0.0.1:1/v1","apiKey":"` + secret + `"},
  "models":{"tiny":{"id":"tiny","name":"Tiny","capabilities":{"toolcall":true,"input":{}},"cost":{"input":0,"output":0},"limit":{"context":32000,"output":4000},"status":"active","release_date":""}}}
],"default":{},"connected":["lab"]}`

func TestProvidersNeverCarryAKey(t *testing.T) {
	_, c := serve(t, map[string]string{
		"GET /provider":      providers,
		"GET /provider/auth": `{"zeta":[{"type":"oauth","label":"Browser","prompts":[{"type":"text","key":"url","message":"Where?","when":{"key":"kind","op":"eq","value":"own"}}]},{"type":"api","label":"Key"}]}`,
	}, nil)
	ps, err := c.Providers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprintf("%#v", ps), secret) {
		t.Error("a key got out of the adapter")
	}
	if len(ps) != 2 || ps[0].ID != "lab" || !ps[0].Ready || !ps[0].Custom || ps[0].Models[0].Context != 32000 || ps[0].Models[0].Priced {
		t.Errorf("got %+v", ps)
	}
	if z := ps[1]; z.Ready || len(z.Ways) != 2 || z.Ways[0].Key || !z.Ways[1].Key || z.Ways[0].Fields[0].WhenIs != "own" {
		t.Errorf("got %+v", z)
	}
}

func lab() model.Custom {
	return model.Custom{ID: "lab", Name: "Lab", URL: "https://lab.example.com/v1", Dialect: model.Chat, Key: secret, Headers: map[string]string{"X-Team": "core"}, Models: []model.Model{{ID: "tiny", Context: 32000, Output: 4000}, {ID: "big"}}}
}

func TestAddWritesTheSettingsWithoutTheKey(t *testing.T) {
	f, c := serve(t, map[string]string{"GET /global/config": `{"disabled_providers":["lab","other"]}`}, nil)
	if err := c.Add(t.Context(), lab()); err != nil {
		t.Fatal(err)
	}
	if got := f.asked("PUT /auth/lab"); !strings.Contains(got, secret) {
		t.Errorf("the key was not stored: %s", got)
	}
	patch := f.asked("PATCH /global/config")
	if strings.Contains(patch, secret) {
		t.Error("the key was written to the settings file")
	}
	var got struct {
		Disabled []string `json:"disabled_providers"`
		Provider map[string]struct {
			Package string `json:"npm"`
			Options struct {
				URL     string            `json:"baseURL"`
				Headers map[string]string `json:"headers"`
			} `json:"options"`
			Models map[string]struct {
				Name  string         `json:"name"`
				Limit map[string]int `json:"limit"`
			} `json:"models"`
		} `json:"provider"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(patch, "PATCH /global/config ")), &got); err != nil {
		t.Fatal(err)
	}
	p := got.Provider["lab"]
	if p.Package != "@ai-sdk/openai-compatible" || p.Options.Headers["X-Team"] != "core" || p.Models["big"].Name != "big" || p.Models["tiny"].Limit["context"] != 32000 {
		t.Errorf("got %+v", p)
	}
	if !slices.Equal(got.Disabled, []string{"other"}) {
		t.Errorf("still disabled: %v", got.Disabled)
	}
}

func TestAFailedAddLeavesNoKeyBehind(t *testing.T) {
	f, c := serve(t, map[string]string{
		"GET /global/config": `{}`, "PATCH /global/config": `{"name":"BadRequest","data":{"message":"no good: ` + secret + `"}}`,
	}, map[string]int{"PATCH /global/config": 400})
	err := c.Add(t.Context(), lab())
	if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "no good") {
		t.Errorf("got %v", err)
	}
	if f.asked("DELETE /auth/lab") == "" {
		t.Error("the key stayed")
	}
}

func TestRemoveTurnsOffOnesOwn(t *testing.T) {
	f, c := serve(t, map[string]string{"GET /global/config": `{"disabled_providers":["x"]}`}, nil)
	if err := c.Remove(t.Context(), model.Provider{ID: "lab", Custom: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.asked("PATCH"); !strings.Contains(got, `["x","lab"]`) {
		t.Errorf("got %s", got)
	}
}

func TestEvents(t *testing.T) {
	wrap := func(kind, props string) string {
		return `data: {"directory":"/w","payload":{"id":"e","type":"` + kind + `","properties":` + props + `}}` + "\n\n"
	}
	stream := wrap("server.connected", `{}`) +
		wrap("message.updated", `{"sessionID":"s1","info":{"id":"m1","role":"user"}}`) +
		wrap("message.part.updated", `{"sessionID":"s1","part":{"id":"p1","messageID":"m1","type":"text","text":"do it"}}`) +
		wrap("session.status", `{"sessionID":"s1","status":{"type":"retry","attempt":1,"message":"slow down","next":3}}`) +
		wrap("message.part.updated", `{"sessionID":"s1","part":{"id":"p2","messageID":"m2","type":"tool","tool":"bash","state":{"status":"running","input":{"command":"make"}}}}`) +
		wrap("message.part.delta", `{"sessionID":"s1","messageID":"m2","partID":"p3","field":"text","delta":"Hel"}`) +
		wrap("permission.asked", `{"id":"per1","sessionID":"s1","permission":"bash","patterns":["make *"],"metadata":{"command":"make x"},"always":["make *"]}`) +
		wrap("question.asked", `{"id":"que1","sessionID":"s1","questions":[{"question":"Which?","header":"h","options":[{"label":"A","description":"a"}],"multiple":true}]}`) +
		wrap("permission.replied", `{"sessionID":"s1","requestID":"per1","reply":"once"}`) +
		wrap("session.error", `{"sessionID":"s1","error":{"name":"MessageAbortedError","data":{"message":"x"}}}`) +
		wrap("session.error", `{"sessionID":"s1","error":{"name":"APIError","data":{"message":"no money"}}}`) +
		wrap("not.known", `[]`) + "data: broken\n\n" +
		wrap("global.disposed", `{}`)
	_, c := serve(t, map[string]string{"GET /global/event": stream}, nil)
	ch, err := c.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := make([]port.RunEvent, 0, 10)
	for e := range ch { // the channel must close when the stream ends
		got = append(got, e)
	}
	if len(got) != 9 {
		t.Fatalf("%d events: %+v", len(got), got)
	}
	if s := got[0].Step; s == nil || s.Kind != model.Said || s.Text != "do it" {
		t.Errorf("the person's message became %+v", s)
	}
	if s := got[1].State; s == nil || s.To != model.Retrying || s.Why != "slow down" {
		t.Errorf("got %+v", s)
	}
	if s := got[2].Step; s == nil || s.Kind != model.Used || s.Text != "make" || s.State != "running" {
		t.Errorf("got %+v", s)
	}
	if a := got[4].Ask; a == nil || !a.Leave || a.Dir != "/w" || a.Questions[0].Detail[0] != "make x" || len(a.Questions[0].Options) != 3 {
		t.Errorf("got %+v", a)
	}
	if a := got[5].Ask; a == nil || a.Leave || !a.Questions[0].Several || !a.Questions[0].Free {
		t.Errorf("got %+v", a)
	}
	if got[6].Told != "per1" || got[7].State.Why != "no money" || !got[8].Models {
		t.Errorf("got %+v", got[6:])
	}
}

func TestAWrongPasswordSaysSo(t *testing.T) {
	_, c := serve(t, nil, nil)
	c.password = "other"
	if err := c.healthy(t.Context()); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("got %v", err)
	}
}

func TestProbe(t *testing.T) {
	var auth, second string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { second = r.Header.Get("Authorization") }))
	defer other.Close()
	mode := "ok"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.URL.Path + " " + r.Header.Get("Authorization") + r.Header.Get("X-Api-Key")
		switch mode {
		case "ok":
			fmt.Fprint(w, `{"data":[{"id":"b"},{"id":"a","display_name":"A"},{"id":""}]}`)
		case "no":
			w.WriteHeader(http.StatusUnauthorized)
		case "away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "html":
			fmt.Fprint(w, `<html>`)
		}
	}))
	defer s.Close()
	c := model.Custom{URL: s.URL + "/v1/", Key: secret, Dialect: model.Chat}
	ms, err := Finder{}.Probe(t.Context(), c)
	if err != nil || len(ms) != 2 || ms[0].ID != "a" || auth != "/v1/models Bearer "+secret {
		t.Errorf("got %v, %v, %q", ms, err, auth)
	}
	c.Dialect = model.Messages
	if _, err := (Finder{}).Probe(t.Context(), c); err != nil || auth != "/v1/models "+secret {
		t.Errorf("got %v, %q", err, auth)
	}
	for _, mode = range []string{"no", "away", "html"} {
		if _, err := (Finder{}).Probe(t.Context(), c); err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: got %v", mode, err)
		}
	}
	if second != "" {
		t.Error("the key followed a redirect")
	}
	s.Close()
	if _, err := (Finder{}).Probe(t.Context(), c); err == nil || strings.Contains(err.Error(), s.URL) {
		t.Errorf("got %v", err)
	}
}

func TestNotInstalled(t *testing.T) {
	t.Setenv("PATH", "")
	f := Finder{Home: t.TempDir(), Work: t.TempDir()}
	if f.where() != "" {
		t.Skip("it is in a place for the whole computer")
	}
	if _, err := f.Find(t.Context()); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("got %v", err)
	}
	if _, err := f.Connect(t.Context()); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("got %v", err)
	}
}

func within(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}

// Signing in can take minutes. Runs that were started meanwhile must not end unasked.
func TestFinishStopsNoRuns(t *testing.T) {
	f, c := serve(t, map[string]string{"POST /provider/zeta/oauth/callback": "true", "POST /global/dispose": "true"}, nil)
	if err := c.Finish(t.Context(), "zeta", 0, "code"); err != nil {
		t.Fatal(err)
	}
	if got := f.asked("POST /global/dispose"); got != "" {
		t.Errorf("it reloaded: %s", got)
	}
	if err := c.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.asked("POST /global/dispose") == "" {
		t.Error("it did not reload")
	}
}

// A server that the cockpit has just started has no work. Later it may.
func TestTheListKnowsWhatGoesOn(t *testing.T) {
	now := time.Now().UnixMilli()
	_, c := serve(t, map[string]string{
		fmt.Sprintf("GET /experimental/session?limit=%d", mostRuns): fmt.Sprintf(`[{"id":"s1","title":"Work","directory":"/w","time":{"created":%d,"updated":%d}}]`, now, now),
		"GET " + in("/session/status", "/w"):                        `{"s1":{"type":"busy"}}`,
	}, nil)
	for i, want := range []model.State{model.Idle, model.Working} {
		rs, err := c.Runs(t.Context())
		if err != nil || len(rs) != 1 {
			t.Fatalf("%v, %v", rs, err)
		}
		if rs[0].State != want {
			t.Errorf("reading %d says %s", i+1, rs[0].State)
		}
	}
}

func TestNoPasswordInTheAddressShown(t *testing.T) {
	for _, a := range []string{"http://me:" + secret + "@127.0.0.1:4096", "http://me:" + secret + "@[broken"} {
		if got := public(a); strings.Contains(got, secret) || got == "" {
			t.Errorf("shows %q", got)
		}
	}
}
