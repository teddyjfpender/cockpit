package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/driver"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// yard is an opencode that remembers what it was told, and says what the test wants.
type yard struct {
	mu        sync.Mutex
	did       []string
	custom    model.Custom
	key       string
	providers []model.Provider
	runs      []model.Run
	events    chan port.RunEvent
	closed    bool
	probe     []model.Model
	probeErr  error
}

func newYard() *yard {
	return &yard{
		events: make(chan port.RunEvent, 16),
		providers: []model.Provider{
			{ID: "acme", Name: "Acme", Ready: true, Source: "api", Models: []model.Model{{ID: "large", Name: "Acme Large", In: 3, Out: 15, Priced: true}}},
			{ID: "other", Name: "Other", Env: []string{"OTHER_KEY"}},
		},
	}
}

func (y *yard) note(s string) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.did = append(y.did, s)
}

func (y *yard) told(prefix string) string {
	y.mu.Lock()
	defer y.mu.Unlock()
	for _, d := range y.did {
		if strings.HasPrefix(d, prefix) {
			return d
		}
	}
	return ""
}

func (y *yard) Find(context.Context) (model.Program, error) {
	return model.Program{Name: "opencode", Path: "/x/opencode", Version: "9.9"}, nil
}
func (y *yard) Connect(context.Context) (port.Runner, error) { y.note("connect"); return y, nil }
func (y *yard) Probe(_ context.Context, c model.Custom) ([]model.Model, error) {
	if c.Name == "" {
		return nil, context.DeadlineExceeded // nothing runs nearby
	}
	return y.probe, y.probeErr
}
func (y *yard) Live() bool { return true }
func (y *yard) Providers(context.Context) ([]model.Provider, error) {
	y.mu.Lock()
	defer y.mu.Unlock()
	return slices.Clone(y.providers), nil
}

func (y *yard) SetKey(_ context.Context, p, key string) error {
	y.key = key
	y.note("key " + p)
	return nil
}

func (y *yard) Consent(context.Context, string, int, map[string]string) (model.Consent, error) {
	return model.Consent{}, nil
}
func (y *yard) Finish(context.Context, string, int, string) error { return nil }
func (y *yard) Reload(context.Context) error                      { y.note("reload"); return nil }
func (y *yard) Add(_ context.Context, c model.Custom) error {
	y.mu.Lock()
	y.custom = c
	y.providers = append(y.providers, model.Provider{ID: c.ID, Name: c.Name, Ready: true, Custom: true, URL: c.URL, Models: c.Models})
	y.mu.Unlock()
	y.note("add " + c.ID)
	return nil
}

func (y *yard) Remove(_ context.Context, p model.Provider) error {
	y.note("remove " + p.ID)
	return nil
}
func (y *yard) Runs(context.Context) ([]model.Run, error) { return y.runs, nil }
func (y *yard) Steps(context.Context, model.Run) ([]model.Step, error) {
	return []model.Step{{ID: "p0", Kind: model.Said, Text: "Please do it"}}, nil
}

func (y *yard) Changes(context.Context, model.Run) ([]diff.File, error) {
	return diff.Parse("diff --git a/sheep.txt b/sheep.txt\n--- a/sheep.txt\n+++ b/sheep.txt\n@@ -1,2 +1,2 @@\n one\n-tow\n+two\n"), nil
}
func (y *yard) Asks(context.Context) ([]model.Ask, error) { return nil, nil }
func (y *yard) Answer(_ context.Context, a model.Ask, answers [][]string) error {
	y.note("answer " + a.ID + " " + strings.Join(answers[0], ","))
	return nil
}

func (y *yard) Start(_ context.Context, t model.Task) (model.Run, error) {
	y.note("start " + t.Model.String() + " " + t.Dir + " " + t.Text)
	return model.Run{ID: "r1", Title: "New work", Dir: t.Dir, Model: t.Model}, nil
}

func (y *yard) Say(_ context.Context, r model.Run, text string) error {
	y.note("say " + r.ID + " " + text)
	return nil
}
func (y *yard) Stop(_ context.Context, r model.Run) error { y.note("stop " + r.ID); return nil }
func (y *yard) Events(context.Context) (<-chan port.RunEvent, error) {
	return y.events, nil
}
func (y *yard) Close() error { y.closed = true; return nil }

func crewWith(t *testing.T, y *yard) *driver.Driver {
	t.Helper()
	d := cockpit(t, 150, 44, func(o *Options) { o.Start, o.Runners = frame.Crew, y })
	d.Run(0.2)
	return d
}

func see(t *testing.T, d *driver.Driver, want ...string) {
	t.Helper()
	d.Run(0.3)
	for _, w := range want {
		if !strings.Contains(d.Text(), w) {
			t.Fatalf("%q is not on the screen:\n%s", w, d.Text())
		}
	}
}

func TestNothingIsStartedBeforeTheUserConnects(t *testing.T) {
	y := newYard()
	d := crewWith(t, y)
	see(t, d, "SAMPLE", "opencode 9.9 is on this computer")
	d.Key("n")
	see(t, d, "this is sample data")
	if y.told("") != "" {
		t.Errorf("it did %v", y.did)
	}
	d.Key("c")
	see(t, d, "LIVE", "Acme", "OPENCODE LIVE")
	if !d.Shell.Config.OpenCode.Connect {
		t.Error("the cockpit will not connect by itself next time")
	}
	if err := d.Shell.Depot.Close(); err != nil || !y.closed {
		t.Errorf("closed %v, %v", y.closed, err)
	}
}

func TestAddAProviderOfOnesOwn(t *testing.T) {
	y := newYard()
	y.probe = []model.Model{{ID: "tiny"}, {ID: "big"}}
	d := crewWith(t, y)
	d.Key("c", "a")
	see(t, d, "What do you want to add?", "Ollama", "Speaks like OpenAI")
	d.Key("down", "down", "down", "down", "enter")
	see(t, d, "Address")
	d.Type("My Lab")
	d.Key("enter")
	d.Type("http://lab.example.com/v1")
	d.Key("enter")
	see(t, d, "use https")
	d.Key(slices.Repeat([]string{"backspace"}, len("http://lab.example.com/v1"))...)
	d.Type("https://lab.example.com/v1")
	d.Key("enter", "enter") // the key is typed
	see(t, d, "API key")
	d.Type("sk-hush")
	see(t, d)
	if strings.Contains(d.Text(), "sk-hush") {
		t.Error("the key is on the screen")
	}
	d.Key("enter")
	see(t, d, "Extra headers")
	d.Key("enter")
	see(t, d, "It answers, and has 2 models", "tiny")
	d.Key("enter", "enter", "enter")
	see(t, d, "Add My Lab?", "tiny, big", "https://lab.example.com/v1")
	if strings.Contains(d.Text(), "sk-hush") {
		t.Error("the key is on the screen")
	}
	if y.told("add") != "" {
		t.Error("it was added before the user said yes")
	}
	d.Key("y")
	see(t, d, "My Lab is ready", "MY LAB")
	if y.custom.ID != "my-lab" || y.custom.Key != "sk-hush" || len(y.custom.Models) != 2 || y.custom.Dialect != model.Chat {
		t.Errorf("got %+v", y.custom)
	}
}

func TestSignInWithAKey(t *testing.T) {
	y := newYard()
	d := crewWith(t, y)
	d.Key("c", "down", "enter")
	see(t, d, "SIGN IN TO OTHER", "OTHER_KEY")
	d.Type("sk-hush")
	d.Key("enter")
	see(t, d, "Other is ready")
	if y.key != "sk-hush" || y.told("key other") == "" {
		t.Errorf("got %q, %v", y.key, y.did)
	}
}

func TestARealRun(t *testing.T) {
	y := newYard()
	d := crewWith(t, y)
	d.Key("c", "n")
	see(t, d, "What should it do?")
	d.Type("Count sheep")
	d.Key("tab")
	d.Type("/w")
	d.Key("enter")
	see(t, d, "On which model?", "acme/large")
	d.Key("enter", "enter")
	see(t, d, "Start this run?", "$3 to read", "Count sheep")
	d.Key("enter") // the safe answer is selected
	d.Run(0.2)
	if y.told("start") != "" {
		t.Fatal("money was spent without a yes")
	}
	d.Key("n")
	d.Type("Count sheep")
	d.Key("tab")
	d.Type("/w")
	d.Key("enter", "enter", "enter", "y")
	see(t, d, "New work", "Please do it")
	if got := y.told("start"); got != "start acme/large /w Count sheep" {
		t.Errorf("got %q", got)
	}

	send := func(e port.RunEvent) { y.events <- e; d.Run(0.2) }
	send(port.RunEvent{ID: "r1", State: &port.StateEvent{To: model.Working}})
	send(port.RunEvent{ID: "r1", Step: &model.Step{ID: "p1", Kind: model.Spoke, Text: "One"}})
	send(port.RunEvent{ID: "r1", Delta: &port.Delta{Step: "p1", Text: " sheep"}})
	see(t, d, "WORKING", "One sheep", "OPENCODE 1 WORKING")

	d.Key("q")
	see(t, d, "Leave while agents work?")
	d.Key("esc")
	if d.Quit {
		t.Fatal("it left")
	}

	ask := func(id string) {
		send(port.RunEvent{ID: "r1", Ask: &model.Ask{ID: id, Run: "r1", Leave: true, Questions: []model.Question{{
			Text: "May I run a command?", Detail: []string{"rm -rf \u202e/tmp/x\nand more"},
			Options: []model.Choice{{Value: model.Once, Label: "Yes, this once"}, {Value: model.Always, Label: "Yes, always"}, {Value: model.Reject, Label: "No"}},
		}}}})
	}
	ask("a1")
	see(t, d, "Crew 1", "May I run a command?", "rm -rf �/tmp/x", "and more", "ASKS YOU")
	d.Key("enter")
	d.Run(0.2)
	if got := y.told("answer a1"); got != "answer a1 reject" {
		t.Errorf("enter alone gave %q", got)
	}
	ask("a2")
	d.Key("y") // a key pressed twice must not answer what has just come
	d.Run(0.2)
	if got := y.told("answer a2"); got != "" {
		t.Errorf("a question nobody has read got %q", got)
	}
	d.Run(0.5)
	d.Key("y")
	d.Run(0.2)
	if got := y.told("answer a2"); got != "answer a2 once" {
		t.Errorf("y gave %q", got)
	}

	d.Key("x")
	see(t, d, "Stop this run?")
	d.Key("y")
	send(port.RunEvent{ID: "r1", State: &port.StateEvent{To: model.Idle}})
	if y.told("stop r1") == "" {
		t.Error("it was not stopped")
	}
	d.Key("q")
	if !d.Quit {
		t.Error("it stayed, although nobody works")
	}
}

// The harmful part of a command may stand at its end.
func TestALongCommandIsReadToTheEnd(t *testing.T) {
	y := newYard()
	y.runs = []model.Run{{ID: "r1", Title: "Work", Dir: "/w"}}
	d := crewWith(t, y)
	d.Key("c", "tab")
	d.Run(0.5)
	y.events <- port.RunEvent{ID: "r1", Ask: &model.Ask{ID: "a1", Run: "r1", Leave: true, Questions: []model.Question{{
		Text: "May I run a command?", Detail: []string{strings.Repeat("echo fine\n", 60) + "rm -rf ~"},
		Options: []model.Choice{{Value: model.Once, Label: "Yes, this once"}, {Value: model.Reject, Label: "No"}},
	}}}}
	see(t, d, "pgdown shows more")
	d.Run(0.5)
	d.Key("y")
	see(t, d, "Read it to the end first")
	for range 6 {
		d.Key("pgdown")
	}
	d.Run(0.6)
	see(t, d, "rm -rf ~", "Yes, this once")
	d.Run(0.5)
	d.Key("y")
	d.Run(0.2)
	if got := y.told("answer a1"); got != "answer a1 once" {
		t.Errorf("got %q", got)
	}
}

// Ctrl+C over another question is not the second one of leaving.
func TestLeavingAsksEvenOverAQuestion(t *testing.T) {
	y := newYard()
	y.runs = []model.Run{{ID: "r1", Title: "Work", Dir: "/w", State: model.Working}}
	d := crewWith(t, y)
	d.Key("c", "tab")
	d.Run(0.5)
	d.Key("x")
	see(t, d, "Stop this run?")
	d.Key("ctrl+c")
	see(t, d, "Leave while agents work?")
	if d.Quit {
		t.Fatal("it left without asking")
	}
	d.Key("ctrl+c")
	if !d.Quit {
		t.Error("the second ctrl+c stayed")
	}
}

func TestVisitorsCantReachTheHostsModels(t *testing.T) {
	d := cockpit(t, 150, 44, start(frame.Crew))
	see(t, d, "not offered over SSH", "SAMPLE")
	d.Key("c")
	see(t, d, "SAMPLE")
}

// The simulated lead and a real agent never share a conversation, and the real one costs
// money, so it is asked for.
func TestDiscussABrief(t *testing.T) {
	y := newYard()
	d := cockpit(t, 170, 50, func(o *Options) { o.Start, o.Runners = frame.Board, y })
	see(t, d, "Needs you", "Discussion", "SIMULATED", "recommended")
	d.Key("c")
	d.Type("Why should I?")
	d.Key("enter")
	see(t, d, "you", "Why should I?")
	d.Run(4)
	see(t, d, "2 said")
	d.Key("tab")
	see(t, d, "Connect opencode")
	d.Key("esc", "8", "c")
	see(t, d, "OPENCODE LIVE")
	d.Key("6", "c", "tab")
	see(t, d, "with a real agent", "LIVE", "It changes nothing")
	d.Type("Is that true?")
	d.Key("enter")
	see(t, d, "Which repository")
	d.Type("/w")
	d.Key("enter")
	see(t, d, "On which model?")
	d.Key("enter")
	see(t, d, "Start this conversation?", "Is that true?", "changes nothing")
	if y.told("start") != "" {
		t.Fatal("it started without a yes")
	}
	d.Key("y")
	see(t, d, "Please do it") // the run's first step
	got := y.told("start acme/large /w Is that true?")
	if !strings.Contains(got, "come from a simulation") || !strings.Contains(got, "Change nothing") {
		t.Errorf("the agent was told %q", got)
	}
	d.Type("Thanks")
	d.Key("enter")
	d.Run(0.2)
	if y.told("say r1 Thanks") == "" {
		t.Errorf("did %v", y.did)
	}
}
