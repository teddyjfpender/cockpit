// Package crew is the screen for what agents run on: the providers of models, one's own
// among them, the real runs of agents, and the AI tools on this computer.
//
// Models and runs are real once opencode is connected, and samples before. The tools are
// real too, but how work is shared between them is simulated.
package crew

import (
	"strconv"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/ground"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
)

type view int

const (
	models view = iota
	runs
	tools
	views
)

// Screen is the crew.
type Screen struct {
	depot *depot.Depot
	view  view
	live  bool // what the selections below are about

	// Models.
	find      textinput.Model
	providers kit.List
	models    kit.List
	provider  string // the ID of the one selected
	added     string // the ID of one that is on its way into the list
	inside    bool   // the keys move among its models

	// Runs.
	list  kit.List
	run   string // the ID of the one selected
	log   log
	asker asker
	diff  *changes.View // open instead of the log, if not nil
	task  frame.OnTask  // waits for the connection

	plans plans
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(d *depot.Depot, g *ground.Ground) *Screen {
	return &Screen{
		depot: d, find: kit.Field("/ ", "provider or model"), providers: kit.List{ID: "crew/providers"}, models: kit.List{ID: "crew/models"},
		list: kit.List{ID: "crew/runs"}, log: log{scroll: kit.Scroll{ID: "crew/log"}, follow: true}, plans: plans{ground: g, list: kit.List{ID: "crew/list"}},
	}
}

type (
	pickView struct{ to view }
	press    struct{ key string }
)

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case frame.Opened:
		if t, ok := m.Arg.(frame.OnTask); ok {
			return s.hand(t)
		}
		if a, ok := m.Arg.(frame.OnModels); ok {
			cmd := s.want()
			s.view, s.inside = models, false
			s.find.SetValue("")
			if a.Provider != "" {
				s.provider = a.Provider
			}
			if a.Add {
				return tea.Batch(cmd, s.addOwn())
			}
			return cmd
		}
		if r, ok := m.Arg.(frame.OnRun); ok {
			s.want()
			s.view = runs
			s.openRun(r.ID)
			return s.want()
		}
		if len(s.depot.Asks("")) > 0 && s.depot.Live() {
			s.view, s.run = runs, s.depot.Asks("")[0].Run
		}
		return s.want()
	case frame.ToolLeft:
		return s.plans.ground.LookAgain()
	case frame.Pulse:
		return s.want()
	case pickView:
		s.view = m.to
		return s.want()
	case press:
		return s.key(m.key)
	case leave:
		return s.depot.Disconnect()
	case changes.Pick:
		if s.diff != nil {
			s.diff.Pick(m)
		}
	case pickChoice:
		if a := s.asking(); a == nil || a.ID != m.ask {
			return nil
		}
		s.asker.choice = m.to
		return s.answerWith(m.to)
	case kit.Pick:
		return s.pick(m)
	case frame.Pointer:
		if m.Phase == frame.Wheel {
			return s.wheel(m)
		}
	case tea.KeyPressMsg:
		if s.find.Focused() {
			return s.typed(m)
		}
		return s.key(m.String())
	case tea.PasteMsg:
		if s.find.Focused() {
			var cmd tea.Cmd
			s.find, cmd = s.find.Update(msg)
			return cmd
		}
	}
	return nil
}

func (s *Screen) want() tea.Cmd {
	if s.live != s.depot.Live() { // nothing selected among the samples exists any more
		s.live = s.depot.Live()
		s.provider, s.providers.Cursor, s.models.Cursor, s.inside = "", 0, 0, false
		s.list.Cursor = 0
		s.openRun("")
	}
	if s.view == tools {
		return s.plans.ground.WantTools()
	}
	cmds := []tea.Cmd{s.depot.WantProviders(), s.depot.WantRuns()}
	if s.view == runs && s.run != "" {
		cmds = append(cmds, s.depot.WantSteps(s.run))
		if s.diff != nil {
			cmds = append(cmds, s.depot.WantChanges(s.run))
		}
	}
	return tea.Batch(append(cmds, s.waiting())...)
}

func (s *Screen) pick(m kit.Pick) tea.Cmd {
	switch m.List {
	case s.providers.ID:
		s.providers.Update(m)
		s.inside = false
		s.followProvider()
	case s.models.ID:
		s.inside = true
		if _, again := s.models.Update(m); again {
			return s.launch(frame.OnTask{})
		}
	case s.list.ID:
		s.list.Update(m)
		return s.followRun()
	default:
		s.plans.list.Update(m)
	}
	return nil
}

func (s *Screen) wheel(m frame.Pointer) tea.Cmd {
	switch {
	case s.view == runs && s.diff != nil:
		s.diff.Wheel(m)
	case s.view == tools:
		s.plans.list.Wheel(m.DY, len(s.plans.tools))
	case s.view == models && m.X < listW:
		s.providers.Wheel(m.DY, len(s.shown()))
		s.followProvider()
	case s.view == models:
		if p := s.current(); p != nil {
			s.models.Wheel(m.DY, len(p.Models))
		}
	case m.X < listW:
		s.list.Wheel(m.DY, len(s.depot.Runs().Val))
		return s.followRun()
	case s.asking() != nil && !s.asker.short:
		s.asker.page.Wheel(m.DY)
	default:
		s.log.wheel(m.DY)
	}
	return nil
}

func (s *Screen) key(k string) tea.Cmd {
	switch k {
	case "tab":
		s.view = (s.view + 1) % views
		return s.want()
	case "shift+tab":
		s.view = (s.view + views - 1) % views
		return s.want()
	}
	if s.view == tools {
		return s.plans.key(k)
	}
	switch k {
	case "c":
		return s.connect()
	case "i":
		if s.depot.Phase == depot.Missing {
			return frame.Send(frame.OpenURL{URL: "https://opencode.ai/docs/"})
		}
	case "a":
		return s.addOwn()
	case "n":
		if s.view != runs || s.diff == nil { // there it goes to the next hunk
			return s.launch(frame.OnTask{})
		}
	}
	if s.view == models {
		return s.modelKey(k)
	}
	return s.runKey(k)
}

// connect turns the connection to opencode on or off.
func (s *Screen) connect() tea.Cmd {
	switch s.depot.Phase {
	case depot.Off:
		return s.depot.Connect()
	case depot.Missing:
		return tea.Batch(s.depot.Start(), frame.Say("Looking for opencode again"))
	case depot.On:
		body := "This page goes back to samples. Your providers and keys stay in opencode."
		n := s.depot.Working()
		if n > 0 && s.depot.Ends() {
			body = stops(n) + "\n\n" + body
		}
		return frame.Send(frame.Ask{Title: "Disconnect opencode?", Body: body, Yes: "Disconnect", Danger: n > 0, Then: frame.Send(leave{})})
	case depot.Looking, depot.Connecting:
		return frame.Say("One moment")
	}
	return nil
}

type leave struct{}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return s.find.Focused() }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	switch s.view {
	case tools:
		return []key.Binding{kit.Bind("↑↓", "tool"), kit.Bind("enter", "open it"), kit.Bind("s", "sign in"), kit.Bind("r", "look again"), kit.Bind("←→", "share of new work"), kit.Bind("x", "take out of the swarm"), kit.Bind("tab", "models, runs")}
	case runs:
		if s.diff != nil {
			return []key.Binding{
				kit.Bind("esc", "back to the run"), kit.Bind("↑↓", "scroll"), kit.Bind("n/p", "hunk"), kit.Bind("]/[", "file"), kit.Bind("s", "split"),
				kit.Bind("v", "viewed"), kit.Bind("←→", "sideways"),
			}
		}
		return []key.Binding{
			kit.Bind("↑↓", "run"), kit.Bind("n", "new run"), kit.Bind("r", "reply"), kit.Bind("d", "what it changed"), kit.Bind("y/N", "allow or refuse"), kit.Bind("←→", "choose an answer"),
			kit.Bind("x", "stop it"), kit.Bind("pgup/pgdown", "scroll"), kit.Bind("c", "connect opencode"), kit.Bind("tab", "models, tools"),
		}
	case models, views:
	}
	return []key.Binding{
		kit.Bind("↑↓", "provider"), kit.Bind("enter", "sign in"), kit.Bind("a", "add your own"), kit.Bind("n", "new run"), kit.Bind("/", "find"),
		kit.Bind("→", "its models"), kit.Bind("x", "sign out"), kit.Bind("c", "connect opencode"), kit.Bind("tab", "runs, tools"),
	}
}

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	s.plans.tools = f.World.Tools
	ready := 0
	for _, p := range s.depot.Providers().Val {
		if p.Ready {
			ready++
		}
	}
	note := ""
	if n := len(s.depot.Asks("")); n > 0 {
		note = strconv.Itoa(n) + " ask"
		if n == 1 {
			note = "1 asks"
		}
	}
	kit.Tabs(f, "crew", 1, 0, []kit.Tab{{Name: "Models", Icon: icon.Model, Note: strconv.Itoa(ready)}, {Name: "Runs", Icon: icon.Play, Note: note}, {Name: "Tools", Icon: icon.Terminal}}, int(s.view), func(i int) tea.Msg { return pickView{view(i)} })
	_, r := f.Bounds().CutTop(3)
	if s.view == tools {
		s.plans.draw(f.Sub(r))
		return
	}
	top, r := r.CutTop(2)
	s.banner(f.Sub(top))
	if s.view == models {
		s.drawModels(f.Sub(r))
	} else {
		s.drawRuns(f.Sub(r))
	}
}

// banner says whether what is below is real, and how to make it so.
func (s *Screen) banner(f *frame.Frame) {
	th := f.Theme
	d := s.depot
	name := "opencode"
	if d.Program.Version != "" {
		name += " " + d.Program.Version
	}
	if d.Live() {
		x := kit.Pill(f, 0, 0, "LIVE", th.Good)
		x = f.Text(x, 0, name, th.Text) + 2
		if d.Err != nil {
			f.Text(x, 0, canvas.Trunc(d.Err.Error()+", trying again", f.W-x), th.Bad)
			return
		}
		n := 0
		for _, p := range d.Providers().Val {
			if p.Ready {
				n += len(p.Models)
			}
		}
		f.Text(x, 0, canvas.Trunc(count(n, "model")+" ready to use", f.W-x), th.Dim)
		return
	}
	x := kit.Pill(f, 0, 0, "SAMPLE", th.Warn)
	word, label, k := "", "", ""
	switch d.Phase {
	case depot.Looking:
		word = string(kit.Spin(f.Now)) + " Looking for opencode"
	case depot.Connecting:
		word = string(kit.Spin(f.Now)) + " Starting opencode"
	case depot.Missing:
		word, label, k = "opencode is not on this computer. It runs agents on any model, your own too.", "How to install it", "i"
		if d.Err != nil {
			word, label, k = d.Err.Error(), "Look again", "c"
		}
	case depot.Off, depot.On:
		word, label, k = name+" is on this computer. Connect it to see your own models and runs.", "Connect", "c"
		if d.Program.Server != "" {
			word = "Connect to the opencode at " + d.Program.Server + " to see its models and runs."
		}
		if d.Err != nil {
			word = d.Err.Error()
		}
	}
	room := f.W - x
	if label != "" {
		room -= canvas.Width(label) + 8
	}
	x = f.Text(x, 0, canvas.Trunc(word, room), th.Text) + 2
	if label != "" {
		kit.Button(f, x, 0, label, k, "crew/connect", press{k})
	}
}

// count writes a number of things.
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

// stops warns that a step ends the runs that are going on.
func stops(n int) string {
	if n == 1 {
		return "1 run is going on, and stops. Its work so far is kept."
	}
	return strconv.Itoa(n) + " runs are going on, and stop. Their work so far is kept."
}
