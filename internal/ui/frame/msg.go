package frame

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// Route names a screen.
type Route string

// Routes, in the order of the navigation line.
const (
	Bridge    Route = "bridge"
	Swarm     Route = "swarm"
	Schematic Route = "schematic"
	GitHub    Route = "github"
	Bench     Route = "bench"
	Board     Route = "board"
	Fleet     Route = "fleet"
	Crew      Route = "crew"
)

// Routes lists every route in order.
var Routes = []Route{Bridge, Swarm, Schematic, GitHub, Bench, Board, Fleet, Crew}

// Messages that screens send and the shell carries out.
type (
	// Go opens a route. Arg is for the screen: an agent, a station, a repository.
	Go struct {
		To  Route
		Arg any
	}
	// Opened tells a screen that it has just been shown, with the Arg of Go.
	Opened struct{ Arg any }
	// Do gives the swarm a command. Say is shown if it works.
	Do struct {
		Cmd port.Command
		Say string
	}
	// Toast shows a short message for a moment.
	Toast struct {
		Text   string
		Bad    bool
		Notify bool // also tell the desktop if the user looks elsewhere
	}
	// OpenURL opens an address in the browser.
	OpenURL struct{ URL string }
	// Copy puts text on the clipboard.
	Copy struct{ Text, Say string }
	// Ask wants a yes before Then happens. Everything that changes something outside the
	// cockpit goes through it.
	Ask struct {
		Title, Body, Yes string
		Danger           bool
		Then             tea.Cmd
	}
	// Fill shows a form. Then runs when it has been completed.
	Fill struct {
		Title string
		Form  *huh.Form
		Then  func() tea.Cmd
	}
	// Pulse comes about once a second, for screens that keep something fresh.
	Pulse struct{}
	// Tool hands the terminal to an AI tool until the user leaves it. The screen then
	// gets ToolLeft.
	Tool struct {
		ID, Name string
		Act      port.ToolAct
	}
	// ToolLeft says that the user is back from a tool.
	ToolLeft struct{}
	// Launch opens the form for starting agents.
	Launch struct{}
	// Heard passes on what happened in the swarm.
	Heard struct{ Events []port.Event }
)

// Arguments of Go that cross from one screen to another.
type (
	// OnMap opens the schematic at a map, a station, or the stations a change touches.
	OnMap struct {
		Map, Station string
		Lit          map[string]int // station to number of files
		Title        string
	}
	// OnGitHub opens a repository, a pull request, an issue, or the sign-in page.
	OnGitHub struct {
		Ref    forge.Ref
		Pull   int
		Issue  int
		Run    forge.Run // of CI
		Hand   bool      // give what is opened to an agent, once it has been read
		SignIn bool
	}
	// OnAgent opens the swarm at an agent.
	OnAgent struct{ ID swarm.AgentID }
	// OnModels opens the providers of models: one of them, or the form for adding one.
	OnModels struct {
		Provider string
		Add      bool
	}
	// OnTask opens the form for a new run of a real agent, filled in.
	OnTask struct {
		Text string
		More string // goes along with it: what somebody else wrote, for example
		Repo string // its name, to find the directory by
	}
	// OnRun opens a run of a real agent.
	OnRun struct{ ID string }
	// OnWork opens the board at what really waits for the user.
	OnWork struct{ Group string }
	// OnBrief opens the board at a brief.
	OnBrief struct{ ID int }
	// OnSeries opens the benchmarks at a series.
	OnSeries struct{ ID string }
)

// Send wraps a message as a command.
func Send(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

// Say shows a toast.
func Say(text string) tea.Cmd { return Send(Toast{Text: text}) }

// Complain shows a toast for an error.
func Complain(err error) tea.Cmd { return Send(Toast{Text: err.Error(), Bad: true}) }

// Phase of a pointer event.
type Phase uint8

// Phases.
const (
	Press Phase = iota
	Drag
	Release
	Hover
	Wheel
)

// Pointer is a mouse event inside a screen, in the screen's own cells.
type Pointer struct {
	Phase  Phase
	X, Y   int
	DX, DY int  // movement since the last event while dragging; wheel steps for Wheel
	Taken  bool // something clickable was pressed, and gets its own message
	Double bool
}

// DoubleClick is the longest time between the presses of a double click.
const DoubleClick = 350 * time.Millisecond
