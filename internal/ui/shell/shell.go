// Package shell is the frame around the screens: the navigation line, the overlays, the
// clock that drives every animation, and the routing of keys and clicks.
//
// Contract: only the shell talks to the terminal and to the swarm. Screens ask it for
// things with the messages of package frame.
package shell

import (
	"image/color"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/overlay"
)

// The smallest terminal that everything fits in.
const (
	minW = 64
	minH = 20
)

// Options are the shell's parts.
type Options struct {
	Config  *config.Config
	Hub     *hub.Hub
	Depot   *depot.Depot
	Swarm   Swarm
	Atlas   *stack.Atlas
	Screens map[frame.Route]frame.Screen
	Open    func(url string) error // opens a page in the browser
	// Hand makes a command that gives the terminal to an AI tool. Nil if that is not
	// offered here.
	Hand   func(id string, act port.ToolAct, done func(error) tea.Msg) (tea.Cmd, error)
	Solid  bool // the terminal draws octants itself
	Icons  bool // the terminal brings icons along
	Splash bool
	Start  frame.Route
	Wall   func() time.Time // nil for the real time
}

// Swarm is what the cockpit watches. It may be real.
type Swarm interface {
	port.Swarm
	// Want reads what has got old. It is called once a second.
	Want() tea.Cmd
	// Act carries out a command that reaches out of the cockpit, if it is one. Then it asks
	// the user first.
	Act(cmd port.Command) (tea.Cmd, bool)
}

type toast struct {
	frame.Toast
	born float64
}

// Shell is the Bubble Tea model of the whole cockpit.
type Shell struct {
	Options
	route frame.Route
	over  overlay.Overlay
	bye   overlay.Overlay // the question whether to leave
	store *frame.Store
	world *port.World

	w, h     int
	screen   canvas.Canvas
	content  string
	dirty    bool
	now, dt  float64
	last     time.Time
	pulse    float64
	touched  float64 // when the user last did something
	blurred  bool
	mx, my   int
	drag     bool
	click    time.Time // of the last press, to tell double clicks
	cx, cy   int
	frames   int
	rate     float64
	rateFrom time.Time

	from, to   *theme.Theme
	fade       float64 // when the theme began to change
	toasts     []toast
	boot       *boot
	background canvas.RGB
}

type tick time.Time

// New makes the shell.
func New(o Options) *Shell {
	if o.Wall == nil {
		o.Wall = time.Now
	}
	if o.Start == "" {
		o.Start = frame.Bridge
	}
	t := theme.ByID(o.Config.Theme)
	s := &Shell{Options: o, route: o.Start, store: frame.NewStore(), from: t, to: t, fade: -9, mx: -1, my: -1, touched: -9}
	s.world, _ = s.Swarm.Advance(0)
	if o.Splash && o.Config.Motion == "full" {
		s.boot = newBoot(o.Atlas)
	}
	return s
}

// Init implements tea.Model.
func (s *Shell) Init() tea.Cmd {
	return tea.Batch(s.Hub.Start(), s.Depot.Start(), s.tock(), s.Screens[s.route].Update(frame.Opened{}))
}

// tock waits for the next frame: at 60 a second while something is on the move, at the
// configured rate while the swarm sends new values, and slowly in the background.
func (s *Shell) tock() tea.Cmd {
	fps := float64(s.Config.FPS)
	switch {
	case s.blurred:
		fps = 4
	case s.motion() == frame.Still && !s.lively():
		fps = 5
	case s.lively():
		fps = max(fps, 60)
	}
	return tea.Tick(time.Duration(float64(time.Second)/fps), func(t time.Time) tea.Msg { return tick(t) })
}

func (s *Shell) lively() bool {
	return s.boot != nil || s.store.Busy() || s.now-s.fade < 0.7 || s.now-s.touched < 0.4
}

func (s *Shell) motion() frame.Motion {
	switch s.Config.Motion {
	case "off":
		return frame.Still
	case "calm":
		return frame.Calm
	}
	return frame.Full
}

func (s *Shell) icons() bool { return s.Config.Icons == "on" || s.Config.Icons == "auto" && s.Icons }

func (s *Shell) pixels() light.Pixels {
	if s.Config.Pixels == "solid" || s.Config.Pixels == "auto" && s.Solid {
		return light.Solid
	}
	return light.Dots
}

// Update implements tea.Model.
func (s *Shell) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tick:
		t := time.Time(m)
		dt := 0.0
		if !s.last.IsZero() {
			dt = min(t.Sub(s.last).Seconds(), 0.25)
		}
		s.last = t
		cmd := s.Step(dt)
		return s, tea.Batch(cmd, s.tock())
	case tea.WindowSizeMsg:
		s.w, s.h = m.Width, m.Height
		s.screen = canvas.New(m.Width, m.Height)
		s.dirty = true
		if f, ok := s.over.(*overlay.Form); ok {
			f.Resize(m.Height)
		}
		return s, nil
	case tea.FocusMsg:
		s.blurred, s.dirty = false, true
		return s, nil
	case tea.BlurMsg:
		s.blurred = true
		return s, nil
	}
	if _, ok := msg.(tea.MouseMotionMsg); !ok { // motion waits for the next frame
		s.dirty = true
	}
	return s, s.handle(msg)
}

// Step moves time on by dt seconds. The clock calls it; so do tests and screenshots.
func (s *Shell) Step(dt float64) tea.Cmd {
	s.now += dt
	s.dt += dt
	s.dirty = true
	var evs []port.Event
	s.world, evs = s.Swarm.Advance(time.Duration(dt * float64(time.Second)))
	var cmds []tea.Cmd
	if len(evs) > 0 {
		for _, r := range frame.Routes {
			cmds = append(cmds, s.Screens[r].Update(frame.Heard{Events: evs}))
		}
		for _, e := range evs {
			cmds = append(cmds, s.hear(e))
		}
	}
	if s.now-s.pulse >= 1 {
		s.pulse = s.now
		cmds = append(cmds, s.Swarm.Want(), s.Screens[s.route].Update(frame.Pulse{}))
	}
	for len(s.toasts) > 0 && s.now-s.toasts[0].born > toastLife {
		s.toasts = s.toasts[1:]
	}
	if s.boot != nil && s.boot.done(s.now) {
		s.boot = nil
	}
	return tea.Batch(cmds...)
}

func (s *Shell) hear(e port.Event) tea.Cmd {
	from := "" // it may appear over live data, so it says where it comes from
	if s.world.Simulated {
		from = "Simulated: "
	}
	switch e.Kind {
	case port.RolledOver:
		s.say(frame.Toast{Text: from + e.Text})
	case port.Alarmed:
		return s.tell(frame.Toast{Text: from + e.Text, Bad: true, Notify: true})
	case port.Asked: // the count beside the Board stays until it is answered
		if e.From != "" {
			e.Text = string(e.From) + " needs an answer: " + e.Text
		}
		return s.tell(frame.Toast{Text: from + e.Text, Notify: true})
	case port.Posted, port.Merged, port.Joined, port.Left:
	}
	return nil
}

// tell shows a toast, and also tells the desktop if nobody looks here.
func (s *Shell) tell(t frame.Toast) tea.Cmd {
	s.say(t)
	if !t.Notify || !s.blurred {
		return nil
	}
	return tea.SendNotification(tea.Notification{Title: "Cockpit", Body: t.Text})
}

func (s *Shell) say(t frame.Toast) {
	s.toasts = append(s.toasts, toast{t, s.now})
	if len(s.toasts) > 3 {
		s.toasts = s.toasts[1:]
	}
}

// handle deals with everything but the clock and the window.
func (s *Shell) handle(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		return s.key(m)
	case tea.PasteMsg:
		return s.toFront(m)
	case tea.MouseMsg:
		return s.mouse(m)
	case hub.Msg:
		cmd := s.Hub.Update(m)
		return tea.Batch(cmd, s.Screens[s.route].Update(frame.Pulse{}))
	case depot.Msg:
		cmd := s.Depot.Update(m)
		return tea.Batch(cmd, s.Screens[s.route].Update(frame.Pulse{}))
	case nil:
		return nil
	}
	return s.serve(msg)
}

// serve carries out what screens and overlays ask for.
func (s *Shell) serve(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case overlay.Close:
		s.over = nil
	case frame.Go:
		return s.goTo(m)
	case frame.Do:
		if cmd, ok := s.Swarm.Act(m.Cmd); ok {
			return cmd
		}
		if err := s.Swarm.Do(m.Cmd); err != nil {
			s.say(frame.Toast{Text: err.Error(), Bad: true})
		} else if m.Say != "" {
			s.say(frame.Toast{Text: m.Say})
		}
	case frame.Toast:
		return s.tell(m)
	case frame.OpenURL:
		return s.browse(m.URL)
	case frame.Tool:
		return s.hand(m)
	case toolLeft:
		if m.err != nil {
			s.say(frame.Toast{Text: m.name + " ended with: " + m.err.Error(), Bad: true})
		}
		return s.toFront(frame.ToolLeft{})
	case frame.Copy:
		s.say(frame.Toast{Text: m.Say})
		return tea.SetClipboard(m.Text)
	case frame.Ask:
		s.over = overlay.NewQuestion(m)
	case frame.Fill:
		var cmd tea.Cmd
		s.over, cmd = overlay.NewForm(m, s.theme(), s.h)
		return cmd
	case frame.Launch:
		if !s.world.Simulated {
			return s.goTo(frame.Go{To: frame.Crew, Arg: frame.OnTask{}})
		}
		return frame.Send(overlay.Launch(s.world))
	case overlay.Style:
		return s.restyle(m)
	case openLook:
		s.over = overlay.NewLook(overlay.Style{Theme: s.Config.Theme, Pixels: s.Config.Pixels, Icons: s.Config.Icons, Motion: s.Config.Motion})
	case openPalette:
		return s.openPalette()
	case openHelp:
		s.over = &overlay.Help{Title: string(s.route), Here: s.Screens[s.route].Keys(), Global: global()}
	case toggleRun:
		if !s.world.Simulated {
			return frame.Say("This is real work, so it has no pause. Runs can be stopped on the Crew screen")
		}
		return s.serve(frame.Do{Cmd: port.SetRunning{On: !s.world.Running}})
	default:
		return s.toFront(msg)
	}
	return nil
}

// toFront gives a message to whatever is on top.
func (s *Shell) toFront(msg tea.Msg) tea.Cmd {
	if s.over == nil {
		return s.Screens[s.route].Update(msg)
	}
	cmd, done := s.over.Update(msg)
	if done {
		s.over = nil
	}
	return cmd
}

type toolLeft struct {
	name string
	err  error
}

func (s *Shell) hand(m frame.Tool) tea.Cmd {
	if s.Hand == nil {
		s.say(frame.Toast{Text: "Tools can only be opened on your own computer", Bad: true})
		return nil
	}
	cmd, err := s.Hand(m.ID, m.Act, func(err error) tea.Msg { return toolLeft{m.Name, err} })
	if err != nil {
		s.say(frame.Toast{Text: m.Name + ": " + err.Error(), Bad: true})
		return nil
	}
	return cmd
}

func (s *Shell) browse(url string) tea.Cmd {
	return func() tea.Msg {
		if err := s.Open(url); err != nil {
			return frame.Toast{Text: err.Error(), Bad: true}
		}
		return frame.Toast{Text: "Opened in the browser"}
	}
}

func (s *Shell) goTo(m frame.Go) tea.Cmd {
	s.over = nil
	if m.To != s.route {
		s.route = m.To
	}
	return s.Screens[s.route].Update(frame.Opened{Arg: m.Arg})
}

func index(r frame.Route) int {
	for i, x := range frame.Routes {
		if x == r {
			return i
		}
	}
	return 0
}

func (s *Shell) restyle(m overlay.Style) tea.Cmd {
	if t := theme.ByID(m.Theme); t != s.to {
		s.from, s.to, s.fade = s.theme(), t, s.now
	}
	s.Config.Theme, s.Config.Pixels, s.Config.Icons, s.Config.Motion = m.Theme, m.Pixels, m.Icons, m.Motion
	if !m.Keep {
		return nil
	}
	write := s.Config.Save()
	return func() tea.Msg {
		if err := write(); err != nil {
			return frame.Toast{Text: err.Error(), Bad: true}
		}
		return frame.Toast{Text: "This look is kept"}
	}
}

func (s *Shell) theme() *theme.Theme {
	k := (s.now - s.fade) / 0.6
	if k >= 1 || s.motion() == frame.Still {
		return s.to
	}
	return theme.Blend(s.from, s.to, motion.InOut(k))
}

// View implements tea.Model.
func (s *Shell) View() tea.View {
	if s.dirty && s.w > 0 {
		s.dirty = false
		s.draw()
		s.content = s.screen.Encode(s.background)
		s.count()
	}
	v := tea.NewView(s.content)
	v.AltScreen, v.ReportFocus = true, true
	v.MouseMode = tea.MouseModeAllMotion
	v.WindowTitle = "cockpit: " + string(s.route)
	v.BackgroundColor = s.ground()
	return v
}

func (s *Shell) ground() color.Color { return s.background.Color() }

func (s *Shell) count() {
	s.frames++
	if t := time.Since(s.rateFrom); t > time.Second {
		s.rate, s.frames, s.rateFrom = float64(s.frames)/t.Seconds(), 0, time.Now()
	}
}

// Canvas draws the present moment and returns it, for tests and screenshots.
func (s *Shell) Canvas() canvas.Canvas {
	s.draw()
	return s.screen
}

// Ground is the background of the whole window at the moment.
func (s *Shell) Ground() canvas.RGB { return s.background }

func global() []key.Binding {
	return []key.Binding{
		kit.Bind("1…8", "go to a screen"), kit.Bind("ctrl+k", "find anything"), kit.Bind("L", "launch agents"), kit.Bind("space", "stop or start the swarm"),
		kit.Bind("< >", "slower or faster"), kit.Bind("t", "theme, icons, motion"), kit.Bind("?", "this list"), kit.Bind("q", "quit"),
	}
}
