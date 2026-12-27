// Package stack describes how the seven repositories fit together, in the transit-map
// grammar of Perseverance's schematic explorer.
//
// Contract: a station is one invariant, not a file or a package. A section is one
// ordered handoff between two stations. A journey may only use sections that exist.
// [Atlas.Check] holds the model to that, and a test runs it on everything embedded here.
package stack

// RepoID names one of the stack's repositories.
type RepoID string

// The repositories, in the order work climbs through them.
const (
	Hairy       RepoID = "hairy-cairo"
	Lean        RepoID = "cairo-vm-lean"
	VM          RepoID = "cairo-vm-c"
	Blockifier  RepoID = "blockifier-c"
	SNOS        RepoID = "snos-c"
	Persevere   RepoID = "perseverance"
	Jezero      RepoID = "jezero"
	Improvement RepoID = "loop" // not a repository: the improvement loop around them
)

// Repo is what the cockpit knows about a repository before asking GitHub.
type Repo struct {
	ID       RepoID
	Short    string // at most 4 letters
	Language string
	Role     string
	Promise  string // the one thing the rest of the stack relies on it for
}

// Repos lists the stack from the compiler up to the client.
var Repos = []Repo{
	{Hairy, "HC", "Haskell · Rust · Lean", "Certifying compiler", "Every accepted program carries a certificate that ties its CASM to its Sierra."},
	{Lean, "LEAN", "Lean 4", "Reference semantics", "One machine-checked meaning of a Cairo step that every other engine answers to."},
	{VM, "VMC", "C89", "Contract engine", "One contract call in, one receipt out: result, gas, steps and events as on Starknet."},
	{Blockifier, "BFC", "C89", "Transaction executor", "One transaction in, one receipt out, with every price and text a block commits to."},
	{SNOS, "OS", "C · Cairo", "Block re-execution", "A block's transition is replayed under the frozen OS program and leaves a provable output."},
	{Persevere, "PV", "Rust", "Sequencer and node", "The head only moves to a block that was decided, applied durably and can be recovered."},
	{Jezero, "JZ", "Zig · TypeScript", "Client SDK", "Nothing read from a node is trusted until its proof is checked against a pinned genesis."},
}

// RepoByID finds a repository. ok is false for the loop and for unknown names.
func RepoByID(id RepoID) (r Repo, ok bool) {
	for _, r := range Repos {
		if r.ID == id {
			return r, true
		}
	}
	return Repo{}, false
}

// Point is a position on a map's sheet. The sheet's unit is arbitrary; y grows down.
type Point struct{ X, Y float64 }

// Standing says whether a section carries work today.
type Standing string

// Standings, as Perseverance's model defines them.
const (
	Current  Standing = "current"  // runs whenever work reaches it
	Optional Standing = "optional" // in source, but off until switched on
	Planned  Standing = "planned"  // not in source yet
)

// Handoff is how work crosses a section.
type Handoff string

// Handoff kinds.
const (
	Call        Handoff = "call"
	Async       Handoff = "async"
	Durable     Handoff = "durable"
	Conditional Handoff = "conditional"
	Retry       Handoff = "retry"
	Feedback    Handoff = "feedback"
)

// Line is one coloured route.
type Line struct {
	ID      string
	Name    string
	Color   string // a colour name of the theme's line palette
	Summary string
}

// Evidence is one reason to believe a station's invariant, or a note that there is none.
type Evidence struct{ Status, Title string }

// Station is an invariant boundary, or a port where a map meets the outside.
type Station struct {
	ID          string
	Name        string
	Port        bool       `json:",omitempty"`
	Repo        RepoID     `json:",omitempty"`
	Invariant   string     `json:",omitempty"`
	Today       string     `json:",omitempty"` // how the present system differs
	Guarantees  []string   `json:",omitempty"`
	Assumptions []string   `json:",omitempty"`
	Evidence    []Evidence `json:",omitempty"`
	Paths       []string   `json:",omitempty"` // source that establishes it, for placing changes
}

// Stop places a station on a map.
type Stop struct {
	Station string
	At      Point
	Label   string `json:",omitempty"` // compass side for the name: n, s, e, w, ne, nw, se, sw
	Map     string `json:",omitempty"` // the map inside this station
}

// Section is a stretch of line between two stops.
type Section struct {
	Line, From, To string
	Standing       Standing
	Kind           Handoff
	Note           string  `json:",omitempty"`
	Via            []Point `json:",omitempty"` // bends
}

// Zone is a shaded region of a map.
type Zone struct {
	Name    string
	Repo    RepoID `json:",omitempty"`
	Detail  string `json:",omitempty"`
	Outline []Point
	Label   Point
}

// Map is one sheet.
type Map struct {
	ID       string
	Title    string
	Repo     RepoID `json:",omitempty"`
	Summary  string `json:",omitempty"`
	Parent   string `json:",omitempty"` // the map this one opens from
	Size     Point
	Zones    []Zone `json:",omitempty"`
	Stops    []Stop
	Sections []Section
}

// Stop finds the placement of a station. ok is false if it is not on this map.
func (m *Map) Stop(station string) (s Stop, ok bool) {
	for _, s := range m.Stops {
		if s.Station == station {
			return s, true
		}
	}
	return Stop{}, false
}

// Path is the section's course, from stop to stop through its bends.
func (m *Map) Path(s Section) []Point {
	a, _ := m.Stop(s.From)
	b, _ := m.Stop(s.To)
	return append(append([]Point{a.At}, s.Via...), b.At)
}

// Leg is one step of a journey.
type Leg struct{ Station, Note string }

// Journey is a walk along one map.
type Journey struct {
	ID, Name, Group, Map string
	Legs                 []Leg
}
