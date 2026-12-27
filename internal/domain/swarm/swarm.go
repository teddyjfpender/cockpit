// Package swarm is the vocabulary for agents and what they are doing.
package swarm

import (
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// AgentID names one agent for as long as it lives.
type AgentID string

// Activity is what an agent is doing right now.
type Activity uint8

// Activities.
const (
	Thinking Activity = iota
	Reading
	Editing
	Testing
	Proving
	Timing
	Reviewing
	Waiting
	Blocked
	Paused
)

// Activities lists them all, in order.
var Activities = []Activity{Thinking, Reading, Editing, Testing, Proving, Timing, Reviewing, Waiting, Blocked, Paused}

// String is the word shown for an activity.
func (a Activity) String() string {
	return [...]string{"THINKING", "READING", "EDITING", "TESTING", "PROVING", "TIMING", "REVIEWING", "WAITING", "BLOCKED", "PAUSED"}[a]
}

// Busy reports whether the agent is using tokens or a processor.
func (a Activity) Busy() bool { return a < Waiting }

// Stage is a step of the improvement loop. Its stations on the map are called lp.*.
type Stage uint8

// Stages, in the order work goes through them.
const (
	Measure Stage = iota
	Hypothesis
	Patch
	Prove
	Judge
	Merge
	Stages // how many there are
)

// String is the word shown for a stage.
func (s Stage) String() string {
	return [...]string{"MEASURE", "HYPOTHESIS", "PATCH", "PROVE", "JUDGE", "MERGE"}[s]
}

// Station is the stage's stop on the stack map.
func (s Stage) Station() string {
	return [...]string{"lp.measure", "lp.hypothesis", "lp.patch", "lp.prove", "lp.judge", "lp.merge"}[s]
}

// Span is a stretch of time spent on one activity.
type Span struct {
	Activity Activity
	From, To time.Duration // since the swarm started
}

// Agent is one worker.
type Agent struct {
	ID       AgentID
	Role     string
	Repo     stack.RepoID
	Provider string // the crew provider it runs on
	Model    string
	Host     string
	Station  string // where on the map it is working
	Activity Activity
	Since    time.Duration // when the activity began, since the swarm started
	Stage    Stage
	Task     string
	Branch   string
	Progress float64 // of the task, 0 to 1
	Tokens   int
	Context  float64 // how full the context window is, 0 to 1
	Cost     float64 // US dollars
	Rate     float64 // tokens a second, right now
	Merged   int
	Log      []string // latest last
	History  []Span

	// Of real work: where it is. A pull request has no model, cost or progress that the
	// cockpit could know, so those stay empty and must not be shown as zero.
	Ref   forge.Ref
	Pull  int
	Run   string
	State string // in words
}

// Real reports whether this is real work, and not an agent of the simulation.
func (a *Agent) Real() bool { return a.Pull > 0 || a.Run != "" }

// Loop is the improvement loop's state.
type Loop struct {
	Generation int
	Stage      Stage
	Progress   float64 // of the stage, 0 to 1
	Speedup    float64 // of the whole stack against generation 1
	Gains      []float64

	Counts [Stages]int // of real work: how much is at each stage
	Open   int         // pull requests
	More   bool        // there are more than were read
	Merged int         // in the last 7 days
	Days   [14]float64 // merged on each of the last days, today last
	Unsure bool        // the merges of some repository are not known (yet)
	Rust   float64     // how many times faster than Rust, over all that is measured; 0 if unknown
}
