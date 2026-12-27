package sim

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

var errGone = errors.New("that agent has already left")

// Do implements port.Swarm.
func (s *Sim) Do(cmd port.Command) error {
	switch c := cmd.(type) {
	case port.SetRunning:
		s.w.Running = c.On
	case port.SetSpeed:
		s.w.Speed = min(max(c.Factor, 0.25), 8)
	case port.PauseAgent, port.RetireAgent, port.Launch:
		return s.doAgent(cmd)
	case port.Post, port.Vote:
		return s.doBoard(cmd)
	case port.Decide:
		return s.decide(c)
	case port.Discuss:
		return s.discuss(c)
	case port.Answer, port.SendBack, port.Reopen, port.Delegate:
		return s.doBrief(cmd)
	case port.Provision, port.SetHost, port.SetBudget:
		return s.doFleet(cmd)
	case port.Connect, port.Disconnect, port.SetShare:
		return s.doCrew(cmd)
	default:
		return fmt.Errorf("the simulator can't do %T", cmd)
	}
	return nil
}

func (s *Sim) doAgent(cmd port.Command) error {
	switch c := cmd.(type) {
	case port.PauseAgent:
		a := s.w.Agent(c.ID)
		if a == nil {
			return errGone
		}
		if c.On {
			s.begin(a, swarm.Paused)
		} else {
			s.begin(a, swarm.Thinking)
		}
	case port.RetireAgent:
		if s.w.Agent(c.ID) == nil {
			return errGone
		}
		s.retire(c.ID)
	case port.Launch:
		if _, ok := stack.RepoByID(c.Repo); !ok {
			return errors.New("choose a repository")
		}
		for i := range min(max(c.Count, 1), 12) {
			s.after(time.Duration(i)*350*time.Millisecond, func() {
				a := s.hire("engineer", c.Repo, c.Tool, c.Host, c.Goal)
				a.Progress = 0
				s.emit(port.Event{Kind: port.Joined, From: a.ID, Repo: a.Repo})
				s.post(board.Message{Kind: board.Claim, Channel: "stack", From: string(a.ID), Body: "Reporting in. " + a.Task + "."})
			})
		}
	}
	return nil
}

func (s *Sim) message(id int) *board.Message {
	for _, m := range s.w.Messages {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (s *Sim) doBoard(cmd port.Command) error {
	switch c := cmd.(type) {
	case port.Post:
		body := strings.TrimSpace(c.Body)
		if body == "" {
			return errors.New("there is nothing to post")
		}
		ch := c.Channel
		if ch == "" || ch == board.Channels[0] {
			ch = "stack"
		}
		s.post(board.Message{Kind: board.Note, Channel: ch, From: board.You, To: c.To, Reply: c.Reply, Body: body})
		id := s.nextID
		s.after(s.between(1500, 3200), func() {
			from := c.To
			if s.w.Agent(swarm.AgentID(from)) == nil {
				from = string(s.someoneElse(nil))
			}
			s.post(board.Message{Kind: board.Note, Channel: ch, From: from, To: board.You, Reply: id, Body: pick(s, replies)})
		})
	case port.Vote:
		m := s.message(c.Message)
		if m == nil {
			return errors.New("that message is gone")
		}
		m.Voted = !m.Voted
		if m.Voted {
			m.Votes++
		} else {
			m.Votes--
		}
	}
	return nil
}

func (s *Sim) doFleet(cmd port.Command) error {
	switch c := cmd.(type) {
	case port.Provision:
		s.hostNo++
		h := &fleet.Host{
			Name: fmt.Sprintf("%s-new-%d", c.Place, s.hostNo), Place: c.Place, Region: c.Region, Kind: c.Kind, Status: fleet.Starting,
			Cores: make([]float64, 32), MemGB: 128, Slots: 10, Hourly: c.Hourly, Services: []fleet.Service{{Name: "agent-runner"}},
		}
		s.w.Hosts = append(s.w.Hosts, h)
		s.after(5*time.Second, func() { h.Status = fleet.Up })
	case port.SetHost:
		h := s.host(c.Name)
		if h == nil {
			return errors.New("that host is gone")
		}
		if c.To == fleet.Stopped && h.Agents > 0 {
			return fmt.Errorf("%d agents still work on %s: drain it first", h.Agents, h.Name)
		}
		h.Status = c.To
		switch c.To {
		case fleet.Starting:
			s.after(4*time.Second, func() { h.Status = fleet.Up })
		case fleet.Draining:
			s.drain(h)
		case fleet.Up, fleet.Stopped, fleet.Unreachable:
		}
	case port.SetBudget:
		if c.Monthly <= 0 {
			return errors.New("a budget must be more than zero")
		}
		s.w.Budget.Monthly = c.Monthly
	}
	return nil
}

// drain moves the agents of a host elsewhere, one at a time.
func (s *Sim) drain(h *fleet.Host) {
	if h.Status != fleet.Draining {
		return
	}
	for _, a := range s.w.Agents {
		if a.Host != h.Name {
			continue
		}
		if to := s.roomiest(); to != h && to.Status == fleet.Up {
			h.Agents--
			to.Agents++
			a.Host = to.Name
			s.log(a, "moved to "+to.Name)
		}
		s.after(900*time.Millisecond, func() { s.drain(h) })
		return
	}
}

func (s *Sim) doCrew(cmd port.Command) error {
	id := ""
	switch c := cmd.(type) {
	case port.Connect:
		id = c.Tool
	case port.Disconnect:
		id = c.Tool
	case port.SetShare:
		id = c.Tool
	}
	t := s.tool(id)
	if t == nil {
		return errors.New("there is no such tool")
	}
	switch c := cmd.(type) {
	case port.Connect:
		if !slices.Contains(t.Auth, c.Auth) {
			return fmt.Errorf("%s has no %s sign-in", t.Name, c.Auth)
		}
		t.Status = crew.Connecting
		s.after(2500*time.Millisecond, func() {
			t.Status, t.Using, t.Plan, t.Share = crew.Ready, c.Auth, "Connected", max(t.Share, 10)
		})
	case port.Disconnect:
		if t.Agents > 0 {
			return fmt.Errorf("%d agents run on %s: set its share to 0 and let them finish", t.Agents, t.Name)
		}
		t.Status, t.Plan, t.Share = crew.SignedOut, "", 0
	case port.SetShare:
		t.Share = min(max(c.Share, 0), 100)
	}
	return nil
}
