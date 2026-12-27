// Package crew describes the AI command-line tools that agents run on: how each signs
// in, what it may use, and how much is left.
package crew

// Auth is a way of paying for a tool.
type Auth string

// Ways to sign in.
const (
	Subscription Auth = "subscription"
	APIKey       Auth = "api key"
)

// Status is whether a tool can be used.
type Status uint8

// Tool statuses.
const (
	NotInstalled Status = iota
	SignedOut
	Connecting
	Ready
	Limited
)

// String is the word shown for a status.
func (s Status) String() string {
	return [...]string{"NOT INSTALLED", "SIGNED OUT", "CONNECTING", "READY", "LIMIT REACHED"}[s]
}

// Window is a usage limit that refills.
type Window struct {
	Name   string
	Used   float64 // 0 to 1
	Resets string
}

// Tool is one AI command-line tool.
type Tool struct {
	ID      string
	Name    string
	Vendor  string
	Command string // the program it is started with
	Login   string // the command that signs it in
	Auth    []Auth
	Using   Auth // how it is signed in, if it is
	Plan    string
	Status  Status
	Models  []string
	Good    []string // work it is preferred for
	Agents  int
	Share   int // how much of new work it gets, in percent
	Windows []Window
	Spark   []float64 // recent tokens a second
	Color   uint32
}

// Login says whether a tool on this computer is signed in.
type Login uint8

// Logins.
const (
	Unasked Login = iota // the tool gives no way to ask
	In
	Out
)

// Found is what is known about a tool on this computer. None of it is simulated.
type Found struct {
	ID      string
	Path    string // empty if it is not installed
	Version string
	Login   Login
	How     string // how it is signed in, in a few words
}
