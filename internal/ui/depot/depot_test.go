package depot

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
)

// stub is a runner that only counts how often it is closed. What a test doesn't use is
// left to the nil interface.
type stub struct {
	port.Runner
	live bool
	mu   sync.Mutex
	shut int
	runs []model.Run
}

func (s *stub) Live() bool { return s.live }
func (s *stub) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shut++
	return nil
}
func (s *stub) Runs(context.Context) ([]model.Run, error) { return s.runs, nil }

type starter struct {
	port.Runners
	give  *stub
	err   error
	ready chan struct{} // Connect waits for it, if there is one
}

func (s *starter) Find(context.Context) (model.Program, error) {
	return model.Program{Version: "1"}, nil
}

func (s *starter) Connect(context.Context) (port.Runner, error) {
	if s.ready != nil {
		<-s.ready
	}
	if s.err != nil {
		return nil, s.err
	}
	return s.give, nil
}

func fresh(t *testing.T, s *starter) *Depot {
	t.Helper()
	c, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	d := New(c, s, &stub{})
	d.Phase = Off
	return d
}

func give(t *testing.T, d *Depot, cmd tea.Cmd) {
	t.Helper()
	m, ok := cmd().(Msg)
	if !ok {
		t.Fatal("no message for the depot")
	}
	d.Update(m)
}

func TestAProgramThatStartsTooLateIsStopped(t *testing.T) {
	r := &stub{live: true}
	s := &starter{give: r, ready: make(chan struct{})}
	d := fresh(t, s)
	connect := d.Connect()
	got := make(chan tea.Msg)
	go func() { got <- connect() }()
	time.Sleep(10 * time.Millisecond) // it is starting
	old := d.life
	d.Disconnect()
	stopped := make(chan error)
	go func() { stopped <- old.stop() }()
	close(s.ready)
	m, ok := (<-got).(Msg)
	if !ok {
		t.Fatal("no message for the depot")
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	d.Update(m)
	if r.shut != 1 {
		t.Errorf("the program was stopped %d times", r.shut)
	}
	if d.Live() || d.Phase != Off {
		t.Errorf("it is connected although the user said no: phase %d", d.Phase)
	}
}

func TestAFailureCanBeTriedAgain(t *testing.T) {
	s := &starter{err: errors.New("no luck"), give: &stub{live: true}}
	d := fresh(t, s)
	give(t, d, d.Connect())
	if d.Phase != Off || d.Err == nil || d.config.OpenCode.Connect {
		t.Fatalf("phase %d, %v", d.Phase, d.Err)
	}
	s.err = nil
	give(t, d, d.Connect())
	if d.Phase != On || d.Err != nil || !d.Live() || !d.config.OpenCode.Connect {
		t.Errorf("phase %d, %v", d.Phase, d.Err)
	}
}

func TestAnswersFromBeforeAreDropped(t *testing.T) {
	d := fresh(t, &starter{give: &stub{live: true}})
	d.sample.(*stub).runs = []model.Run{{ID: "sample"}}
	late := d.readRuns()
	give(t, d, d.Connect())
	give(t, d, late)
	if len(d.Runs().Val) != 0 {
		t.Error("a sample stands among real runs")
	}
}

func TestAReloadEndsWhatWasGoingOn(t *testing.T) {
	d := fresh(t, &starter{give: &stub{live: true}})
	give(t, d, d.Connect())
	d.hear(port.RunEvent{Run: &model.Run{ID: "r"}})
	d.hear(port.RunEvent{ID: "r", State: &port.StateEvent{To: model.Working}})
	d.hear(port.RunEvent{ID: "r", Ask: &model.Ask{ID: "a", Run: "r", Questions: []model.Question{{}}}})
	if d.Working() != 1 || len(d.Asks("r")) != 1 {
		t.Fatal("it doesn't work")
	}
	d.hear(port.RunEvent{Models: true})
	if r := d.Run("r"); r.State != model.Failed || r.Why == "" || len(d.Asks("")) != 0 {
		t.Errorf("got %+v", r)
	}
}

func TestFind(t *testing.T) {
	ps := []model.Provider{
		{ID: "a", Name: "Router", Models: []model.Model{{ID: "claude-x"}}}, {ID: "claude", Name: "Claude"}, {ID: "z", Name: "Zed"},
	}
	got := Find(ps, "claude")
	if len(got) != 2 || got[0].ID != "claude" || got[1].ID != "a" {
		t.Errorf("got %+v", got)
	}
}

// An answer that was on its way while an event came is older than the event.
func TestAnEventBeatsAnOlderAnswer(t *testing.T) {
	r := &stub{live: true, runs: []model.Run{{ID: "r"}}}
	d := fresh(t, &starter{give: r})
	give(t, d, d.Connect())
	d.runs = hub.Slot[[]model.Run]{Known: true, Val: []model.Run{{ID: "r"}}}
	answer := d.readRuns()()
	d.hear(port.RunEvent{ID: "r", State: &port.StateEvent{To: model.Working}})
	m, ok := answer.(Msg)
	if !ok {
		t.Fatal("no message for the depot")
	}
	d.Update(m)
	if d.Working() != 1 {
		t.Error("a run that works looks idle")
	}
}

func TestANewConnectionReadsEverythingAgain(t *testing.T) {
	d := fresh(t, &starter{give: &stub{live: true}})
	give(t, d, d.Connect())
	d.runs = hub.Slot[[]model.Run]{Known: true, At: time.Now()}
	d.Steps("r").At = time.Now()
	d.heard(heard{gen: d.gen}) // it broke
	if d.Err == nil {
		t.Fatal("nobody is told")
	}
	d.heard(heard{gen: d.gen, open: true, more: make(chan port.RunEvent)})
	if d.Err != nil || !d.runs.Loading || !d.Steps("r").At.IsZero() {
		t.Errorf("err %v, loading %v", d.Err, d.runs.Loading)
	}
}

// On Windows an event and a question may carry the same time.
func TestAnEventBeatsAnAnswerOfTheSameMoment(t *testing.T) {
	d := fresh(t, &starter{give: &stub{live: true}})
	now := time.Now()
	d.runs.Val = []model.Run{{ID: "r", State: model.Working}, {ID: "new", State: model.Working}}
	d.news = map[string]time.Time{"r": now, "new": now}
	rs := d.mendRuns([]model.Run{{ID: "r"}}, now)
	if len(rs) != 2 || rs[0].State != model.Working || rs[1].State != model.Working {
		t.Errorf("got %+v", rs)
	}
}
