package sim

import (
	"fmt"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// names are the rock cores that the Perseverance rover collected around Jezero crater.
var names = []string{
	"montdenier", "montagnac", "salette", "coulettes", "robine", "malay", "hahonih", "atsah",
	"swiftrun", "skyland", "hazeltop", "bearwallow", "shuyak", "mageik", "kukaklek", "melyn",
	"otis", "pilot", "pelican", "lefroy", "comet", "sapphire", "silver", "greengarden",
	"bellisland", "mainriver", "roubion", "bellegarde", "belva", "neretva", "wildcat", "skinner",
	"berea", "yori", "novarupta", "hogwallow", "tenby", "amalik", "jenkins", "bunsen",
}

var roster = []struct {
	role  string
	repo  stack.RepoID
	count int
}{
	{"engineer", stack.Hairy, 4},
	{"prover", stack.Hairy, 2},
	{"prover", stack.Lean, 4},
	{"engineer", stack.VM, 5},
	{"judge", stack.VM, 1},
	{"engineer", stack.Blockifier, 4},
	{"engineer", stack.SNOS, 3},
	{"engineer", stack.Persevere, 6},
	{"reviewer", stack.Persevere, 2},
	{"engineer", stack.Jezero, 3},
	{"researcher", stack.VM, 1},
	{"researcher", stack.Persevere, 1},
}

func (s *Sim) hire(role string, repo stack.RepoID, tool, host, goal string) *swarm.Agent {
	n := names[s.names%len(names)]
	if round := s.names / len(names); round > 0 {
		n = fmt.Sprintf("%s-%d", n, round+1)
	}
	s.names++
	t := s.tool(tool)
	if t == nil {
		t = s.shareOut()
	}
	h := s.host(host)
	if h == nil {
		h = s.roomiest()
	}
	h.Agents++
	a := &swarm.Agent{
		ID: swarm.AgentID(n), Role: role, Repo: repo, Provider: t.ID, Model: t.Models[0], Host: h.Name,
		Tokens: 20000 + s.rng.IntN(900000), Context: 0.1 + 0.5*s.rng.Float64(), Merged: s.rng.IntN(9),
		Since: s.w.Clock,
	}
	a.Cost = float64(a.Tokens) * 4.2e-6
	s.newTask(a, goal)
	a.Progress = s.rng.Float64() * 0.8
	s.w.Agents = append(s.w.Agents, a)
	s.begin(a, swarm.Thinking)
	return a
}

// shareOut picks a tool in proportion to its share of new work.
func (s *Sim) shareOut() *crew.Tool {
	total := 0
	for _, t := range s.w.Tools {
		if t.Status == crew.Ready {
			total += t.Share
		}
	}
	if total == 0 {
		return s.w.Tools[0]
	}
	n := s.rng.IntN(total)
	for _, t := range s.w.Tools {
		if t.Status != crew.Ready {
			continue
		}
		if n -= t.Share; n < 0 {
			return t
		}
	}
	return s.w.Tools[0]
}

func (s *Sim) roomiest() *fleet.Host {
	best := s.w.Hosts[0]
	for _, h := range s.w.Hosts {
		if h.Status == fleet.Up && (best.Status != fleet.Up || h.Slots-h.Agents > best.Slots-best.Agents) {
			best = h
		}
	}
	return best
}

func (s *Sim) newTask(a *swarm.Agent, goal string) {
	t := pick(s, tasks[a.Repo])
	a.Task, a.Station = t.text, t.station
	if goal != "" {
		a.Task = goal
	}
	a.Branch = "swarm/" + string(a.ID) + "/" + slug(a.Task)
	a.Progress = 0
	a.Stage = swarm.Hypothesis
}

func slug(s string) string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	return strings.Join(f[:min(3, len(f))], "-")
}

// habits are the activities each role spends its time on.
var habits = map[string][]swarm.Activity{
	"engineer":   {swarm.Reading, swarm.Editing, swarm.Editing, swarm.Editing, swarm.Testing, swarm.Testing, swarm.Thinking, swarm.Timing},
	"prover":     {swarm.Proving, swarm.Proving, swarm.Proving, swarm.Editing, swarm.Thinking, swarm.Reading},
	"judge":      {swarm.Timing, swarm.Timing, swarm.Timing, swarm.Reviewing},
	"reviewer":   {swarm.Reviewing, swarm.Reviewing, swarm.Reading, swarm.Thinking},
	"lead":       {swarm.Reviewing, swarm.Reviewing, swarm.Reading, swarm.Thinking},
	"researcher": {swarm.Thinking, swarm.Thinking, swarm.Reading, swarm.Timing},
}

func (s *Sim) stepAgent(a *swarm.Agent) {
	if a.Activity == swarm.Paused {
		a.Rate *= 0.8
		return
	}
	aim := 0.0
	if a.Activity.Busy() {
		aim = 45 + 70*s.rng.Float64()
		if a.Activity == swarm.Testing || a.Activity == swarm.Timing {
			aim *= 0.15
		}
		a.Progress += tick.Seconds() / 260 * (0.5 + s.rng.Float64())
	}
	a.Rate += (aim - a.Rate) * 0.12
	used := a.Rate * tick.Seconds()
	a.Tokens += int(used)
	a.Cost += used * 4.2e-6
	a.Context += used / 200000
	if a.Context > 0.92 {
		a.Context = 0.18 // compacted
		s.log(a, "context compacted, 18% kept")
	}
	a.Stage = min(swarm.Judge, swarm.Hypothesis+swarm.Stage(a.Progress*4))
	if a.Progress >= 1 {
		s.land(a)
	}
	if s.w.Clock >= s.until[a.ID] {
		next := pick(s, habits[a.Role])
		switch r := s.rng.Float64(); {
		case r < 0.03:
			next = swarm.Blocked
		case r < 0.09:
			next = swarm.Waiting
		}
		s.begin(a, next)
	}
}

func (s *Sim) begin(a *swarm.Agent, act swarm.Activity) {
	if n := len(a.History); n > 0 {
		a.History[n-1].To = s.w.Clock
	}
	a.History = append(a.History, swarm.Span{Activity: act, From: s.w.Clock, To: s.w.Clock})
	if len(a.History) > 60 {
		a.History = append(a.History[:0], a.History[len(a.History)-60:]...)
	}
	a.Activity, a.Since = act, s.w.Clock
	s.until[a.ID] = s.w.Clock + s.between(5000, 26000)
	s.log(a, s.logLine(a, act))
}

func (s *Sim) log(a *swarm.Agent, line string) {
	a.Log = append(a.Log, line)
	if len(a.Log) > 80 {
		a.Log = append(a.Log[:0], a.Log[len(a.Log)-80:]...)
	}
}

func (s *Sim) logLine(a *swarm.Agent, act swarm.Activity) string {
	file := pick(s, sources[a.Repo])
	switch act {
	case swarm.Reading:
		return "read  " + file
	case swarm.Editing:
		return fmt.Sprintf("edit  %s  +%d −%d", file, 2+s.rng.IntN(60), s.rng.IntN(30))
	case swarm.Testing:
		n := 40 + s.rng.IntN(900)
		return fmt.Sprintf("test  %d passed in %.1f s", n, float64(n)*0.013)
	case swarm.Proving:
		return "prove " + pick(s, lemmas) + "  " + pick(s, []string{"closed", "closed", "2 goals left", "simp made no progress"})
	case swarm.Timing:
		return fmt.Sprintf("bench %d paired runs, %+.1f%%", 5+s.rng.IntN(20), 9*(s.rng.Float64()-0.35))
	case swarm.Reviewing:
		return "review " + file
	case swarm.Waiting:
		return "wait  for " + string(s.someoneElse(a))
	case swarm.Blocked:
		return "block waits for another branch"
	case swarm.Thinking, swarm.Paused:
	}
	return "think " + a.Task
}

// land merges an agent's work and gives it something new.
func (s *Sim) land(a *swarm.Agent) {
	a.Merged++
	s.log(a, "merge "+a.Branch)
	s.emit(port.Event{Kind: port.Merged, From: a.ID, Repo: a.Repo, Text: a.Task})
	s.post(board.Message{Kind: board.Merge, Channel: "releases", From: string(a.ID), Body: "Landed in **" + string(a.Repo) + "**: " + a.Task + "."})
	for _, x := range s.w.Series {
		if x.Repo == a.Repo && s.rng.Float64() < 0.5 {
			gain := 0.012*s.rng.NormFloat64() + 0.006
			if s.rng.Float64() < 0.12 { // the judge exists for a reason
				gain = -0.05 - 0.04*s.rng.Float64()
			}
			s.measure(x, gain)
		}
	}
	s.newTask(a, "")
}

func (s *Sim) retire(id swarm.AgentID) {
	for i, a := range s.w.Agents {
		if a.ID != id {
			continue
		}
		if h := s.host(a.Host); h != nil {
			h.Agents--
		}
		s.w.Agents = append(s.w.Agents[:i], s.w.Agents[i+1:]...)
		delete(s.until, id)
		s.emit(port.Event{Kind: port.Left, From: id, Repo: a.Repo})
		return
	}
}

// chatter makes one agent say something.
func (s *Sim) chatter() {
	if len(s.w.Agents) < 2 {
		return
	}
	a := pick(s, s.w.Agents)
	l := pick(s, lines[a.Repo])
	m := board.Message{Kind: l.kind, Channel: l.channel, From: string(a.ID), Body: l.body}
	if l.kind == board.Handoff || l.kind == board.Question || s.rng.Float64() < 0.4 {
		m.To = string(pick(s, others(s.w.Agents, a)).ID)
	}
	if n := len(s.w.Messages); n > 6 && s.rng.Float64() < 0.25 {
		if q := s.w.Messages[n-1-s.rng.IntN(6)]; q.Kind != board.Merge && q.From != m.From {
			m = board.Message{Kind: board.Note, Channel: q.Channel, From: string(a.ID), To: q.From, Reply: q.ID, Body: pick(s, replies)}
			q.Done = q.Done || q.Kind == board.Question
		}
	}
	s.post(m)
}

func others(all []*swarm.Agent, not *swarm.Agent) []*swarm.Agent {
	out := make([]*swarm.Agent, 0, len(all))
	for _, a := range all {
		if a != not {
			out = append(out, a)
		}
	}
	return out
}

func (s *Sim) post(m board.Message) {
	s.nextID++
	m.ID, m.At = s.nextID, s.w.Clock
	if m.Kind != board.Merge {
		m.Votes = s.rng.IntN(4)
	}
	s.w.Messages = append(s.w.Messages, &m)
	if n := len(s.w.Messages); n > keepPosts {
		s.w.Messages = append(s.w.Messages[:0], s.w.Messages[n-keepPosts:]...)
	}
	kind := port.Posted
	if m.Kind == board.Alert {
		kind = port.Alarmed
	}
	s.emit(port.Event{Kind: kind, From: swarm.AgentID(m.From), To: swarm.AgentID(m.To), Text: m.Body})
}

// age is a helper for histories that should look older than the simulation.
func age(days float64) time.Time {
	return time.Now().Add(-time.Duration(days * 24 * float64(time.Hour)))
}

func (s *Sim) someoneElse(a *swarm.Agent) swarm.AgentID {
	if o := others(s.w.Agents, a); len(o) > 0 {
		return pick(s, o).ID
	}
	return "a reviewer"
}
