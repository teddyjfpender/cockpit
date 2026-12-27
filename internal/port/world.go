package port

import (
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
)

// World is everything the cockpit shows about the swarm at one moment. The UI must treat
// it as read-only: to change something, send a [Command]. It stays valid until the next
// call to [Swarm.Advance].
type World struct {
	Simulated bool // false only when every value comes from a real swarm
	Clock     time.Duration
	Running   bool
	Speed     float64
	Agents    []*swarm.Agent
	Loop      swarm.Loop
	Series    []*bench.Series
	Hosts     []*fleet.Host
	Budget    fleet.Budget
	Tools     []*crew.Tool
	Messages  []*board.Message // oldest first
	Teams     []*brief.Team
	Requests  []*brief.Request // oldest first
	Briefs    []*brief.Brief   // oldest first
	Health    map[stack.RepoID]Health
	Unread    []string  // of real work: repositories whose pull requests are not known (yet)
	Why       string    // the reason, if reading them failed
	Tokens    []float64 // recent tokens a second over the whole swarm, oldest first
}

// Health is a repository's condition as the swarm sees it.
type Health struct {
	Word   string
	Score  float64 // 0 to 1
	Agents int
	Pulse  []float64 // recent activity, oldest first
}

// Agent finds an agent, or returns nil.
func (w *World) Agent(id swarm.AgentID) *swarm.Agent {
	for _, a := range w.Agents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// Team finds a team, or returns nil.
func (w *World) Team(id brief.TeamID) *brief.Team {
	for _, t := range w.Teams {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Waiting lists the briefs that need the person, oldest first.
func (w *World) Waiting() []*brief.Brief {
	var out []*brief.Brief
	for _, b := range w.Briefs {
		if b.State == brief.Waiting {
			out = append(out, b)
		}
	}
	return out
}

// EventKind says what happened.
type EventKind uint8

// Events that somebody may want to hear of.
const (
	Posted     EventKind = iota // From posted on the board, perhaps to To
	Merged                      // From merged into Repo
	RolledOver                  // a new generation began
	Alarmed                     // something needs attention
	Joined                      // an agent appeared
	Left                        // an agent retired
	Asked                       // From, a lead, brought a brief to the person
)

// Event is something that happened since the last call to Advance.
type Event struct {
	Kind  EventKind
	From  swarm.AgentID
	To    swarm.AgentID
	Repo  stack.RepoID
	Text  string
	Brief int
}

// Swarm runs or watches a swarm. It is used from one goroutine, the UI's.
type Swarm interface {
	// Advance moves on by dt of real time and returns the state and what happened.
	Advance(dt time.Duration) (*World, []Event)
	// Do carries out a command. The error is written for the person who gave it.
	Do(cmd Command) error
}

// Command is something the person at the cockpit wants done.
type Command interface{ command() }

// Commands.
type (
	// SetRunning pauses or resumes the whole swarm.
	SetRunning struct{ On bool }
	// SetSpeed changes how fast simulated time passes.
	SetSpeed struct{ Factor float64 }
	// PauseAgent stops or restarts one agent.
	PauseAgent struct {
		ID swarm.AgentID
		On bool
	}
	// RetireAgent ends an agent and hands its work back.
	RetireAgent struct{ ID swarm.AgentID }
	// Launch starts agents on a goal.
	Launch struct {
		Goal  string
		Repo  stack.RepoID
		Tool  string
		Host  string
		Count int
	}
	// Post writes on the board. To may be empty.
	Post struct {
		Channel, Body string
		To            string
		Reply         int
	}
	// Vote adds or takes back your vote for a message.
	Vote struct{ Message int }
	// Decide answers one agent's request, past its lead.
	Decide struct {
		Request int
		Yes     bool
	}
	// Answer settles a brief, and with it every request it holds.
	Answer struct{ Brief, Option int }
	// SendBack asks the lead of a brief to find out more.
	SendBack struct {
		Brief int
		Note  string
	}
	// Discuss says something about a brief. Its lead answers, or the agent named with @.
	Discuss struct {
		Brief int
		Body  string
	}
	// Reopen takes back an answer that can be undone.
	Reopen struct{ Brief int }
	// Delegate sets the highest stakes a team settles by itself.
	Delegate struct {
		Team  brief.TeamID
		Alone brief.Stakes
	}
	// Provision orders a new host.
	Provision struct {
		Place        fleet.Place
		Kind, Region string
		Hourly       float64
	}
	// SetHost starts, drains or stops a host.
	SetHost struct {
		Name string
		To   fleet.Status
	}
	// SetBudget changes the monthly limit.
	SetBudget struct{ Monthly float64 }
	// Connect signs a tool in. No key passes through here: only the choice of method.
	Connect struct {
		Tool string
		Auth crew.Auth
	}
	// Disconnect signs a tool out.
	Disconnect struct{ Tool string }
	// SetShare changes how much new work a tool gets, in percent.
	SetShare struct {
		Tool  string
		Share int
	}
)

func (SetRunning) command()  {}
func (SetSpeed) command()    {}
func (PauseAgent) command()  {}
func (RetireAgent) command() {}
func (Launch) command()      {}
func (Post) command()        {}
func (Vote) command()        {}
func (Decide) command()      {}
func (Answer) command()      {}
func (SendBack) command()    {}
func (Discuss) command()     {}
func (Reopen) command()      {}
func (Delegate) command()    {}
func (Provision) command()   {}
func (SetHost) command()     {}
func (SetBudget) command()   {}
func (Connect) command()     {}
func (Disconnect) command()  {}
func (SetShare) command()    {}
