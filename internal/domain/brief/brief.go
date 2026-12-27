// Package brief is how questions reach the person at the cockpit. Agents ask the lead of
// their team. The lead puts questions about one matter together, settles what it may, and
// brings the rest as one brief: a question, a recommendation, and what speaks against it.
package brief

import (
	"slices"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
)

// Stakes is what it takes to go back on a decision.
type Stakes uint8

// Stakes, from low to high.
const (
	Nothing Stakes = iota // no decision: as a limit, it lets a lead settle nothing
	Easy                  // undone in minutes
	Costly                // can be undone, with work
	Final                 // can't be undone
)

// String is the word shown for stakes.
func (s Stakes) String() string {
	return [...]string{"NOTHING", "EASY TO UNDO", "COSTLY TO UNDO", "CAN'T BE UNDONE"}[s]
}

// Limits are what a team may be allowed to settle alone. Final is not one of them: what
// can't be undone always comes to the person.
var Limits = []Stakes{Nothing, Easy, Costly}

// TeamID names a team.
type TeamID string

// Team is a group of agents with one of them as lead.
type Team struct {
	ID      TeamID
	Key     string // starts the numbers of its briefs
	Name    string
	Repos   []stack.RepoID
	Lead    swarm.AgentID // empty if nobody is left to lead
	Agents  int
	Alone   Stakes // the highest stakes it settles by itself
	Settled int    // briefs it has settled by itself
	Brought int    // briefs it has brought to the person
}

// Has reports whether a repository is the team's.
func (t *Team) Has(id stack.RepoID) bool {
	return slices.Contains(t.Repos, id)
}

// Request is one agent's question to its lead. It is also a message on the board, with
// the same ID.
type Request struct {
	ID     int
	From   swarm.AgentID
	Team   TeamID
	Body   string // Markdown
	At     time.Duration
	Ref    forge.Ref // the real pull request that it is about, if any
	Pull   int
	Brief  int    // the brief that holds it, or 0 while the lead collects
	Answer string // empty while it is open
	By     string // who answered: an agent, or board.You
}

// Open reports whether it still waits for an answer.
func (r *Request) Open() bool { return r.Answer == "" }

// Option is one possible answer to a brief.
type Option struct {
	Name string // what to do, as an order
	Then string // what follows from it
	Do   Act    // what the cockpit does itself, for a brief about real work
}

// Deed is a kind of thing that the cockpit can do on GitHub or with an agent.
type Deed uint8

// Deeds.
const (
	Tell  Deed = iota // only pass on the answer
	Open              // show the first of what it is about
	Merge             // merge all of the pull requests
	Hand              // give the first one to a real agent
	Rerun             // run the failed jobs again
	Later             // hide it until something about it changes
)

// Act is a deed and what it is done to. What it names is fixed when the brief is written:
// a pull request is only merged at the commit that the person was told about.
type Act struct {
	Deed  Deed
	Pulls []forge.Pull
	Run   forge.Run
}

// State is where a brief stands.
type State uint8

// States.
const (
	Waiting  State = iota // for the person
	SentBack              // the lead is finding out more
	Settled
)

// Brief is a team's question, ready to be answered.
type Brief struct {
	ID       int
	Team     TeamID
	Lead     swarm.AgentID // empty if the cockpit wrote it itself, by its rules
	Question string
	Why      string // for the recommendation
	Against  string // the best argument for something else
	More     string // what the lead added after it was sent back
	Options  []Option
	Advice   int // the option the lead recommends
	For, Of  int // how many of the agents who were asked agree with the advice
	Stakes   Stakes
	Station  string // where on the map it matters most
	Requests []*Request
	State    State
	Thread   []Remark
	Writing  swarm.AgentID // who is about to answer in the thread, or empty
	At       time.Duration
	Answer   int    // the option taken, once settled; -1 if each request got its own answer
	By       string // who settled it: an agent, or board.You
}

// Remark is one message in the discussion of a brief.
type Remark struct {
	From string // an agent, or board.You
	Body string // Markdown
	At   time.Duration
}

// Agents counts who asked.
func (b *Brief) Agents() int {
	seen := map[swarm.AgentID]bool{}
	for _, r := range b.Requests {
		seen[r.From] = true
	}
	return len(seen)
}

// Taken is the answer in words, once settled.
func (b *Brief) Taken() string {
	if b.Answer < 0 || b.Answer >= len(b.Options) {
		return "Answered one by one"
	}
	return b.Options[b.Answer].Name
}
