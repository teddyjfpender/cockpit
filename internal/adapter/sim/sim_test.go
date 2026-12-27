package sim

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

func run(s *Sim, d time.Duration) (w *port.World, all []port.Event) {
	for ; d > 0; d -= tick {
		var ev []port.Event
		w, ev = s.Advance(tick)
		all = append(all, ev...)
	}
	return w, all
}

func TestTheSameSeedGivesTheSameWorld(t *testing.T) {
	a, ea := run(New(7), 30*time.Second)
	b, eb := run(New(7), 30*time.Second)
	if len(ea) != len(eb) || a.Loop.Speedup != b.Loop.Speedup || a.Agents[3].Task != b.Agents[3].Task {
		t.Error("two runs of one seed differ")
	}
}

func TestTasksAreAtRealStations(t *testing.T) {
	at, err := stack.Load()
	if err != nil {
		t.Fatal(err)
	}
	for repo, ts := range tasks {
		for _, x := range ts {
			if _, ok := at.Map(stack.RootMap).Stop(x.station); !ok {
				t.Errorf("%s: %q is at %q, which is not on the stack map", repo, x.text, x.station)
			}
		}
	}
}

func TestTheSwarmMergesTalksAndTurnsOver(t *testing.T) {
	_, ev := run(New(1), 3*time.Minute)
	seen := map[port.EventKind]int{}
	for _, e := range ev {
		seen[e.Kind]++
	}
	if seen[port.Merged] == 0 || seen[port.Posted] == 0 || seen[port.RolledOver] == 0 {
		t.Errorf("events = %v", seen)
	}
}

func TestPauseStopsTheClock(t *testing.T) {
	s := New(1)
	_ = s.Do(port.SetRunning{On: false})
	w, _ := s.Advance(0)
	at := w.Clock
	if w, _ = run(s, 2*time.Second); w.Clock != at {
		t.Error("time passed while paused")
	}
}

func TestLaunchDrainAndRetireKeepTheHeadCount(t *testing.T) {
	s := New(1)
	if err := s.Do(port.Launch{Repo: stack.VM, Count: 3, Goal: "Go faster"}); err != nil {
		t.Fatal(err)
	}
	run(s, 3*time.Second)
	if err := s.Do(port.SetHost{Name: "forge-01", To: fleet.Stopped}); err == nil {
		t.Error("a host with agents was stopped")
	}
	if err := s.Do(port.SetHost{Name: "forge-01", To: fleet.Draining}); err != nil {
		t.Fatal(err)
	}
	w, _ := run(s, 30*time.Second)
	if err := s.Do(port.RetireAgent{ID: w.Agents[0].ID}); err != nil {
		t.Fatal(err)
	}
	on := map[string]int{}
	for _, a := range w.Agents {
		on[a.Host]++
	}
	for _, h := range w.Hosts {
		if h.Agents != on[h.Name] {
			t.Errorf("%s says %d agents, but has %d", h.Name, h.Agents, on[h.Name])
		}
	}
	if s.host("forge-01").Agents != 0 {
		t.Error("the drained host still has agents")
	}
	if err := s.Do(port.PauseAgent{ID: swarm.AgentID("nobody"), On: true}); err == nil {
		t.Error("pausing nobody worked")
	}
}

func TestLeadsBringOnlyWhatTheyMayNotSettle(t *testing.T) {
	s := New(7)
	w, _ := run(s, 10*time.Minute)
	alone, brought := 0, 0
	for _, b := range w.Briefs {
		if b.Stakes == brief.Easy {
			alone++
			if b.By == "" || b.By == board.You {
				t.Errorf("%q waits for a person", b.Question)
			}
			continue
		}
		brought++
		if b.State != brief.Waiting {
			t.Errorf("%q was settled by %q", b.Question, b.By)
		}
	}
	if alone == 0 || brought == 0 {
		t.Fatalf("%d settled, %d brought", alone, brought)
	}
	for _, r := range w.Requests {
		if b := s.brief(r.Brief); b != nil && r.Open() != (b.State != brief.Settled) {
			t.Errorf("request %d and its brief don't agree", r.ID)
		}
	}
}

func TestOneAnswerSettlesEveryRequestOfABrief(t *testing.T) {
	s := New(7)
	w, _ := s.Advance(0)
	b := w.Waiting()[0]
	if err := s.Do(port.SendBack{Brief: b.ID, Note: "Who is against it?"}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(w.Waiting(), b) {
		t.Error("a brief that was sent back still waits")
	}
	run(s, 15*time.Second)
	if b.State != brief.Waiting || b.More == "" {
		t.Error("the lead never came back")
	}
	if err := s.Do(port.Answer{Brief: b.ID, Option: 1}); err != nil {
		t.Fatal(err)
	}
	for _, r := range b.Requests {
		if r.Answer != b.Options[1].Name || r.By != board.You {
			t.Errorf("request %d got %q from %q", r.ID, r.Answer, r.By)
		}
	}
	if err := s.Do(port.Answer{Brief: b.ID}); err == nil {
		t.Error("a brief was settled twice")
	}
	err := s.Do(port.Reopen{Brief: b.ID})
	if (err == nil) != (b.Stakes != brief.Final) {
		t.Errorf("taking back an answer that %s: %v", b.Stakes, err)
	}
}

func TestNobodyMaySettleWhatCantBeUndone(t *testing.T) {
	s := New(7)
	if err := s.Do(port.Delegate{Team: "node", Alone: brief.Final}); err == nil {
		t.Error("a team may settle everything")
	}
	for _, x := range s.w.Teams {
		if err := s.Do(port.Delegate{Team: x.ID, Alone: brief.Costly}); err != nil {
			t.Fatal(err)
		}
	}
	w, _ := run(s, 20*time.Minute)
	for _, b := range w.Briefs {
		if b.Stakes == brief.Final && b.State == brief.Settled {
			t.Errorf("%q was settled by %s", b.Question, b.By)
		}
	}
}

func TestATeamFindsANewLead(t *testing.T) {
	s := New(7)
	w, _ := s.Advance(0)
	old := w.Teams[0].Lead
	if err := s.Do(port.RetireAgent{ID: old}); err != nil {
		t.Fatal(err)
	}
	run(s, time.Second)
	if now := w.Teams[0].Lead; now == old || w.Agent(now) == nil || w.Agent(now).Role != "lead" {
		t.Errorf("the lead is %q", now)
	}
}

// The lead answers from what is in the brief, and an agent that is named answers itself.
func TestADiscussion(t *testing.T) {
	s := New(3)
	var b *brief.Brief
	for _, x := range s.w.Briefs {
		if x.State == brief.Waiting {
			b = x
		}
	}
	if b == nil {
		t.Fatal("nothing waits")
	}
	asker := string(b.Requests[0].From)
	for _, c := range []struct{ say, from, want string }{
		{"Why now?", string(b.Lead), b.Why},
		{"What is the worst that can happen?", string(b.Lead), b.Against},
		{"@" + asker + " what do you need?", asker, b.Requests[0].Body},
		{"Tell me a joke", string(b.Lead), "I can't answer that"},
		{"How long will it take?", string(b.Lead), "no number"},
	} {
		if err := s.Do(port.Discuss{Brief: b.ID, Body: c.say}); err != nil {
			t.Fatal(err)
		}
		if b.Writing == "" {
			t.Error("nobody is writing")
		}
		for range 4 {
			s.Advance(time.Second)
		}
		got := b.Thread[len(b.Thread)-1]
		if got.From != c.from || !strings.Contains(got.Body, c.want) || b.Writing != "" {
			t.Errorf("%q got %+v", c.say, got)
		}
	}
	if s.Do(port.Discuss{Brief: b.ID, Body: "  "}) == nil || s.Do(port.Discuss{Brief: -1, Body: "x"}) == nil {
		t.Error("nonsense was accepted")
	}
}
