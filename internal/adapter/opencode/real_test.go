package opencode

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
)

// brain is a model server that speaks OpenAI's language and costs nothing.
type brain struct {
	mu   sync.Mutex
	auth string
	team string
	file string // that it writes to when asked for a line
}

func (b *brain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/models") {
		fmt.Fprint(w, `{"data":[{"id":"tiny"}]}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	b.auth, b.team = r.Header.Get("Authorization"), r.Header.Get("X-Team")
	b.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	say := func(delta map[string]any, end any) {
		j, _ := json.Marshal(map[string]any{
			"id": "x", "object": "chat.completion.chunk", "created": 1, "model": "tiny",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": end}},
		})
		fmt.Fprintf(w, "data: %s\n\n", j)
	}
	var q struct {
		Tools    []any `json:"tools"`
		Messages []struct {
			Role string `json:"role"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &q)
	fresh := q.Messages[len(q.Messages)-1].Role != "tool"
	switch {
	case fresh && strings.Contains(string(body), "write a line"):
		args, _ := json.Marshal(map[string]string{"filePath": b.file, "content": "one\ntwo\n"})
		say(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
			"index": 0, "id": "c2", "type": "function", "function": map[string]string{"name": "write", "arguments": string(args)},
		}}}, nil)
		say(map[string]any{}, "tool_calls")
	case fresh && len(q.Tools) > 0:
		say(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
			"index": 0, "id": "c1", "type": "function",
			"function": map[string]string{"name": "bash", "arguments": `{"command":"touch /cockpit-outside/x","description":"Writes outside"}`},
		}}}, nil)
		say(map[string]any{}, "tool_calls")
	default:
		say(map[string]any{"role": "assistant", "content": "All "}, nil)
		say(map[string]any{"content": "done."}, nil)
		say(map[string]any{}, "stop")
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// This runs the opencode of this computer, if there is one, with a home, settings and
// keys of its own. The model is made up, so nothing leaves the computer but opencode's
// own look at its public list of models.
func TestWithTheRealProgram(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a program")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	own, err := filepath.EvalSymlinks(t.TempDir()) // or its own directory is an outside one
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(own, "project")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "start"}} {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", work, "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git: %v, %s", err, out)
		}
	}
	f := Finder{Home: home, Work: filepath.Join(own, "work"), Env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + own, "XDG_CONFIG_HOME=" + own + "/c", "XDG_DATA_HOME=" + own + "/d",
		"XDG_STATE_HOME=" + own + "/s", "XDG_CACHE_HOME=" + own + "/k", "TMPDIR=" + os.TempDir(), "OPENCODE_DISABLE_AUTOUPDATE=1",
	}}
	if f.where() == "" {
		t.Skip("opencode is not on this computer")
	}
	p, err := f.Find(t.Context())
	if err != nil || p.Version == "" {
		t.Fatalf("got %+v, %v", p, err)
	}
	r, err := f.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()

	b := &brain{file: filepath.Join(work, "new.txt")}
	s := httptest.NewServer(b)
	defer s.Close()
	ctx := within(t, 25*time.Second)
	c := model.Custom{ID: "lab", Name: "Lab", URL: s.URL + "/v1", Dialect: model.Chat, Key: secret, Headers: map[string]string{"X-Team": "core"}}
	if c.Models, err = f.Probe(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := r.Add(ctx, c); err != nil {
		t.Fatal(err)
	}
	find := func() *model.Provider {
		ps, err := r.Providers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i := range ps {
			if ps[i].ID == "lab" {
				return &ps[i]
			}
		}
		return nil
	}
	mine := find()
	if mine == nil || !mine.Ready || !mine.Custom || len(mine.Models) != 1 {
		t.Fatalf("the new provider is %+v", mine)
	}
	set, err := os.ReadFile(filepath.Join(own, "c", "opencode", "opencode.jsonc"))
	if err != nil || strings.Contains(string(set), secret) || !strings.Contains(string(set), s.URL) {
		t.Errorf("the settings are %s, %v", set, err)
	}

	events, err := r.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	run, err := r.Start(ctx, model.Task{Dir: work, Text: "look outside", Model: model.Ref{Provider: "lab", Model: "tiny"}})
	if err != nil {
		t.Fatal(err)
	}
	asked, worked := false, false
	for done := false; !done; {
		select {
		case <-ctx.Done():
			t.Fatalf("time is up: asked %v, worked %v", asked, worked)
		case e, ok := <-events:
			switch {
			case !ok:
				t.Fatal("the events ended")
			case e.Ask != nil:
				asked = true
				if q := e.Ask.Questions[0]; !e.Ask.Leave || e.Ask.Run != run.ID || !strings.Contains(strings.Join(q.Detail, " "), "/cockpit-outside") {
					t.Errorf("got %+v", e.Ask)
				}
				if err := r.Answer(ctx, *e.Ask, [][]string{{model.Reject}}); err != nil {
					t.Fatal(err)
				}
			case e.State != nil && e.ID == run.ID:
				worked = worked || e.State.To == model.Working
				done = asked && worked && e.State.To == model.Idle
			}
		}
	}
	if err := r.Say(ctx, model.Run{ID: run.ID, Dir: run.Dir, Model: run.Model}, "write a line"); err != nil {
		t.Error(err)
	}
	for changed := false; !changed; {
		select {
		case <-ctx.Done():
			t.Fatal("time is up: nothing was changed")
		case e := <-events:
			if e.Ask != nil {
				t.Fatalf("it asks: %+v", e.Ask)
			}
			changed = e.Changed && e.ID == run.ID
		}
	}
	files, err := r.Changes(ctx, run)
	if err != nil || len(files) != 1 || files[0].Path != "new.txt" || files[0].Status != diff.Added || files[0].Additions != 2 || len(files[0].Hunks) != 1 {
		t.Errorf("got %+v, %v", files, err)
	}
	steps, err := r.Steps(ctx, run)
	if err != nil || len(steps) < 2 || steps[0].Kind != model.Said || steps[0].Text != "look outside" || steps[1].Tool != "bash" {
		t.Errorf("got %+v, %v", steps, err)
	}
	if err := r.Stop(ctx, run); err != nil {
		t.Error(err)
	}
	runs, err := r.Runs(ctx)
	if err != nil || len(runs) != 1 || runs[0].Model.String() != "lab/tiny" {
		t.Errorf("got %+v, %v", runs, err)
	}
	b.mu.Lock()
	if b.auth != "Bearer "+secret || b.team != "core" {
		t.Errorf("the model server got %q and %q", b.auth, b.team)
	}
	b.mu.Unlock()
	if err := r.Remove(ctx, *mine); err != nil {
		t.Error(err)
	}
	if p := find(); p != nil && p.Ready {
		t.Error("the provider is still there")
	}
}
