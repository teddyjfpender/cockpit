// Package sim is a made-up swarm. It implements port.Swarm without a network, so the
// cockpit can be designed, tried and tested before any real agent is connected.
//
// Contract: the same seed and the same calls always give the same world. Time only
// passes in Advance.
package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const (
	tick      = 100 * time.Millisecond
	sampling  = 500 * time.Millisecond // how often histories get a new value
	histories = 160                    // values kept in each history
	keepPosts = 240
)

// Sim is the simulated swarm.
type Sim struct {
	rng      *rand.Rand
	w        port.World
	debt     time.Duration
	events   []port.Event
	until    map[swarm.AgentID]time.Duration
	nextPost time.Duration
	nextID   int
	names    int
	hostNo   int
	pending  []later
	desks    map[brief.TeamID]*desk
	briefNo  int
	more     map[int]string // what a lead will add to a brief if it is sent back
}

// later is something that happens at a set time.
type later struct {
	at time.Duration
	do func()
}

var _ port.Swarm = (*Sim)(nil)

// New makes a swarm that has already been running for a while.
func New(seed uint64) *Sim {
	s := &Sim{
		rng:   rand.New(rand.NewPCG(seed, 2026)),
		until: map[swarm.AgentID]time.Duration{},
		desks: map[brief.TeamID]*desk{},
		more:  map[int]string{},
	}
	s.w = port.World{Simulated: true, Running: true, Speed: 1, Health: map[stack.RepoID]port.Health{}}
	s.w.Series = makeSeries(s.rng)
	s.w.Hosts, s.w.Budget = makeFleet(s.rng)
	s.w.Tools = makeTools()
	s.w.Loop = swarm.Loop{Generation: 1, Speedup: 1, Gains: []float64{1}}
	for range 46 {
		s.gain()
	}
	for i := range roster {
		for range roster[i].count {
			s.hire(roster[i].role, roster[i].repo, "", "", "")
		}
	}
	s.w.Teams = makeTeams()
	for i, t := range s.w.Teams {
		s.desks[t.ID] = &desk{at: time.Duration(i*7+4) * time.Second}
	}
	for s.w.Clock < warmUp {
		s.step()
	}
	s.events = nil
	return s
}

// Advance implements port.Swarm.
func (s *Sim) Advance(dt time.Duration) (*port.World, []port.Event) {
	if s.w.Running {
		s.debt += time.Duration(float64(min(dt, time.Second)) * s.w.Speed)
	}
	for s.debt >= tick {
		s.debt -= tick
		s.step()
	}
	ev := s.events
	s.events = nil
	return &s.w, ev
}

func (s *Sim) emit(e port.Event) { s.events = append(s.events, e) }

func (s *Sim) after(d time.Duration, do func()) {
	s.pending = append(s.pending, later{s.w.Clock + d, do})
}

func (s *Sim) step() {
	s.w.Clock += tick
	for i := 0; i < len(s.pending); {
		if p := s.pending[i]; p.at <= s.w.Clock {
			s.pending = append(s.pending[:i], s.pending[i+1:]...)
			p.do()
			continue
		}
		i++
	}
	for _, a := range s.w.Agents {
		s.stepAgent(a)
	}
	s.stepLeads()
	s.stepLoop()
	if s.w.Clock >= s.nextPost {
		s.chatter()
		s.nextPost = s.w.Clock + s.between(4000, 9500)
	}
	s.stepFleet()
	if s.w.Clock%sampling == 0 {
		s.sample()
	}
}

// between is a random time in milliseconds.
func (s *Sim) between(lo, hi int) time.Duration {
	return time.Duration(lo+s.rng.IntN(hi-lo+1)) * time.Millisecond
}

func pick[T any](s *Sim, xs []T) T { return xs[s.rng.IntN(len(xs))] }

func push(xs []float64, v float64) []float64 {
	xs = append(xs, v)
	if len(xs) > histories {
		xs = append(xs[:0], xs[len(xs)-histories:]...)
	}
	return xs
}

func (s *Sim) sample() {
	total := 0.0
	busy := map[stack.RepoID]float64{}
	count := map[stack.RepoID]int{}
	blocked := map[stack.RepoID]int{}
	perTool := map[string]float64{}
	for _, a := range s.w.Agents {
		total += a.Rate
		count[a.Repo]++
		perTool[a.Provider] += a.Rate
		if a.Activity.Busy() {
			busy[a.Repo]++
		}
		if a.Activity == swarm.Blocked {
			blocked[a.Repo]++
		}
	}
	s.w.Tokens = push(s.w.Tokens, total)
	for _, t := range s.w.Tools {
		t.Spark = push(t.Spark, perTool[t.ID])
		t.Agents = 0
	}
	for _, a := range s.w.Agents {
		if t := s.tool(a.Provider); t != nil {
			t.Agents++
		}
	}
	for _, r := range stack.Repos {
		h := s.w.Health[r.ID]
		h.Agents = count[r.ID]
		load := 0.0
		if h.Agents > 0 {
			load = busy[r.ID] / float64(h.Agents)
		}
		h.Pulse = push(h.Pulse, load*(0.75+0.25*s.rng.Float64()))
		h.Score = 1 - 0.3*float64(min(blocked[r.ID], 3))
		switch {
		case h.Agents == 0:
			h.Word = "NO AGENTS"
		case blocked[r.ID] > 1:
			h.Word = "HELD UP"
		case load < 0.4:
			h.Word = "QUIET"
		default:
			h.Word = "MOVING"
		}
		s.w.Health[r.ID] = h
	}
}

// stepLoop moves the improvement loop on. A generation takes about a minute.
func (s *Sim) stepLoop() {
	l := &s.w.Loop
	l.Progress += tick.Seconds() / 9 * (0.6 + 0.8*s.rng.Float64())
	if l.Progress < 1 {
		return
	}
	l.Progress = 0
	l.Stage = (l.Stage + 1) % swarm.Stages
	if l.Stage != swarm.Measure {
		return
	}
	s.gain()
	s.emit(port.Event{Kind: port.RolledOver, Text: fmt.Sprintf("Generation %d", l.Generation)})
	s.post(board.Message{
		Kind: board.Finding, Channel: "speed", From: "judge",
		Body: fmt.Sprintf("Generation **%d** is in. The stack is **%.2f×** faster than generation 1.", l.Generation, l.Speedup),
	})
}

func (s *Sim) gain() {
	l := &s.w.Loop
	l.Generation++
	step := math.Max(-0.006, 0.026+0.022*s.rng.NormFloat64()) / (1 + float64(l.Generation)/60)
	l.Speedup *= 1 + step
	l.Gains = push(l.Gains, l.Speedup)
	for _, x := range s.w.Series {
		if s.rng.Float64() < 0.4 {
			s.measure(x, step)
		}
	}
}
