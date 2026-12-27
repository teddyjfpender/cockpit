// Package swarm is the screen for the agents: how far they are, what they do, and what
// they have done so far.
package swarm

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/fx"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

type view int

const (
	lanes view = iota
	roster
	views
)

// Screen is the swarm.
type Screen struct {
	atlas    *stack.Atlas
	view     view
	list     kit.List
	only     stack.RepoID
	selected swarm.AgentID
	agents   []*swarm.Agent // as last drawn, in the order of the stack
	lastLog  string
	logAt    float64
	real     bool // as last drawn
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(a *stack.Atlas) *Screen {
	return &Screen{atlas: a, list: kit.List{ID: "swarm/list"}}
}

type (
	pickView  struct{ to view }
	pickAgent struct{ id swarm.AgentID }
	press     struct{ key string }
)

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case frame.Opened:
		if a, ok := m.Arg.(frame.OnAgent); ok {
			s.only, s.selected = "", a.ID
		}
	case pickView:
		s.view = m.to
	case pickAgent:
		if s.selected == m.id {
			return s.key("enter")
		}
		s.selected = m.id
	case press:
		return s.key(m.key)
	case kit.Pick:
		if mine, again := s.list.Update(m); mine && m.Index < len(s.agents) {
			s.selected = s.agents[m.Index].ID
			if again {
				return s.key("enter")
			}
		}
	case frame.Pointer:
		s.pointer(m)
	case tea.KeyPressMsg:
		return s.key(m.String())
	}
	return nil
}

func (s *Screen) pointer(p frame.Pointer) {
	if p.Phase == frame.Wheel {
		s.list.Wheel(p.DY, len(s.agents))
		s.follow()
	}
}

func (s *Screen) follow() {
	if s.list.Cursor < len(s.agents) {
		s.selected = s.agents[s.list.Cursor].ID
	}
}

func (s *Screen) current() *swarm.Agent {
	for _, a := range s.agents {
		if a.ID == s.selected {
			return a
		}
	}
	return nil
}

func (s *Screen) key(k string) tea.Cmd {
	if s.list.Key(k, len(s.agents)) {
		s.follow()
		return nil
	}
	a := s.current()
	switch k {
	case "tab":
		s.view = (s.view + 1) % views
	case "shift+tab":
		s.view = (s.view + views - 1) % views
	case "esc":
		s.only = ""
	case "f":
		i := slices.IndexFunc(stack.Repos, func(r stack.Repo) bool { return r.ID == s.only }) + 1
		s.only = ""
		if i < len(stack.Repos) {
			s.only = stack.Repos[i].ID
		}
	}
	if a == nil {
		return nil
	}
	if s.real {
		return s.realKey(a, k)
	}
	switch k {
	case "p":
		on := a.Activity != swarm.Paused
		word := " goes on"
		if on {
			word = " pauses"
		}
		return frame.Send(frame.Do{Cmd: port.PauseAgent{ID: a.ID, On: on}, Say: string(a.ID) + word})
	case "x":
		return frame.Send(frame.Ask{
			Title: "Retire " + string(a.ID) + "?", Yes: "Retire", Danger: true,
			Body: "It stops now. Its branch " + a.Branch + " stays, and the work it had claimed goes back to the board.",
			Then: frame.Send(frame.Do{Cmd: port.RetireAgent{ID: a.ID}, Say: string(a.ID) + " has retired"}),
		})
	case "m":
		return frame.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Station: a.Station}})
	case "c":
		return frame.Send(frame.Go{To: frame.Board, Arg: frame.OnAgent{ID: a.ID}})
	}
	return nil
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return false }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	out := []key.Binding{kit.Bind("↑↓", "agent"), kit.Bind("tab", "view"), kit.Bind("f", "repository"), kit.Bind("p", "pause"), kit.Bind("c", "message"), kit.Bind("m", "in the schematic"), kit.Bind("x", "retire")}
	if s.real {
		out = []key.Binding{kit.Bind("↑↓", "work"), kit.Bind("enter", "open"), kit.Bind("a", "give it to an agent"), kit.Bind("tab", "view"), kit.Bind("f", "repository"), kit.Bind("m", "in the schematic"), kit.Bind("L", "new task")}
	}
	return out
}

func order(id stack.RepoID) int {
	return slices.IndexFunc(stack.Repos, func(r stack.Repo) bool { return r.ID == id })
}

// latest puts what changed last first. Simulated agents keep their place instead.
func (s *Screen) latest(a, b *swarm.Agent) int {
	if !s.real {
		return 0
	}
	return cmp.Compare(b.Since, a.Since)
}

func (s *Screen) gather(w *port.World) {
	s.agents = s.agents[:0]
	for _, a := range w.Agents {
		if s.only == "" || a.Repo == s.only {
			s.agents = append(s.agents, a)
		}
	}
	slices.SortStableFunc(s.agents, func(a, b *swarm.Agent) int {
		return cmp.Or(cmp.Compare(order(a.Repo), order(b.Repo)), s.latest(a, b), cmp.Compare(a.ID, b.ID))
	})
	for i, a := range s.agents {
		if a.ID == s.selected {
			s.list.Cursor = i
			return
		}
	}
	s.list.Clamp(len(s.agents))
	s.follow()
}

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	s.real = !f.World.Simulated
	s.gather(f.World)
	th := f.Theme
	r := f.Bounds()
	head, r := r.CutTop(3)
	g := f.Sub(head)
	second := "Lanes"
	if s.real {
		second = "Stages"
	}
	x := kit.Tabs(g, "swarm/views", 1, 0, []kit.Tab{{Name: second, Icon: icon.Graph}, {Name: "Roster", Icon: icon.People, Note: strconv.Itoa(len(s.agents))}}, int(s.view), func(i int) tea.Msg { return pickView{view(i)} })
	if s.only != "" {
		x = kit.Pill(g, x+2, 0, "ONLY "+string(s.only), th.Repo(s.only))
		g.Text(x, 0, "esc", th.Dim)
	}
	sum, cost := 0.0, 0.0
	for _, a := range s.agents {
		sum += a.Rate
		cost += a.Cost
	}
	word := fmt.Sprintf("%s tokens/s   %s so far", kit.Num(int(sum)), kit.Money(cost))
	if s.real {
		runs := 0
		for _, a := range s.agents {
			if a.Run != "" {
				runs++
			}
		}
		word = kit.Many(len(s.agents)-runs, f.World.Loop.More, "open pull request") + "   " + kit.Many(runs, false, "agent run") + " here"
	}
	if x+canvas.Width(word)+4 < g.W {
		g.TextRight(g.W, 0, word, th.Dim)
	}
	if f.W >= 112 {
		var side canvas.Rect
		side, r = r.CutRight(44)
		_, r = r.CutRight(2)
		s.inspect(f.Sub(side))
	} else if s.view != roster && r.H > 22 {
		var low canvas.Rect
		low, r = r.CutBottom(11)
		s.inspect(f.Sub(low))
	}
	foot, r := r.CutBottom(3)
	if s.real {
		kit.States(f.Sub(foot), 1, s.agents)
	} else {
		kit.Activities(f.Sub(foot), 1, s.agents)
	}
	g = f.Sub(r)
	switch {
	case s.real && s.view == lanes:
		s.drawStages(g)
	case s.real:
		s.realRoster(g)
	case s.view == lanes:
		s.drawLanes(g)
	default:
		s.drawRoster(g)
	}
}

// drawLanes draws what every agent did in the last minutes, on one clock.
func (s *Screen) drawLanes(f *frame.Frame) {
	th := f.Theme
	const names = 17
	wide := f.W - names - 3
	if wide < 10 {
		return
	}
	span := min(max(f.World.Clock.Seconds(), 60), 300) // seconds in view
	clock := f.World.Clock.Seconds()
	for i := range 5 {
		x := names + wide*i/4
		word := "now"
		if i < 4 {
			word = fmt.Sprintf("−%.0fm", span/60*float64(4-i)/4)
		}
		f.TextRight(min(x+canvas.Width(word)/2+1, f.W-2), 0, word, th.Dim)
	}
	_, r := f.Bounds().CutTop(1)
	g := f.Sub(r)
	s.list.Draw(g, len(s.agents), 1, true, func(g *frame.Frame, i int, on bool) {
		a := s.agents[i]
		name, at := th.Text, canvas.Attr(0)
		if on {
			name, at = th.Bright, canvas.Bold
		}
		first := i == 0 || s.agents[i-1].Repo != a.Repo
		mark := '┃'
		if first {
			mark = '◉'
		}
		g.Put(1, 0, mark, th.Repo(a.Repo))
		g.TextAttr(3, 0, canvas.Trunc(string(a.ID), names-4), name, at)
		spans := append(slices.Clone(a.History), swarm.Span{Activity: a.Activity, From: a.Since, To: f.World.Clock})
		for _, sp := range spans {
			x0 := (sp.From.Seconds() - clock + span) / span * float64(wide)
			x1 := (sp.To.Seconds() - clock + span) / span * float64(wide)
			col := kit.ActivityColor(th, sp.Activity)
			if !sp.Activity.Busy() {
				col = canvas.Mix(th.BG, col, 0.5)
			}
			for x := max(0, int(x0)); x < wide && float64(x) < x1; x++ {
				k := min(float64(x+1), x1) - max(float64(x), x0)
				g.Put(names+x, 0, '▆', canvas.Mix(g.At(names+x, 0).Bg, col, motion.Clamp(k)))
			}
		}
		if a.Activity.Busy() {
			g.Put(names+wide-1, 0, '●', th.Bright)
		}
	})
}

func (s *Screen) drawRoster(f *frame.Frame) {
	th := f.Theme
	type column struct {
		title string
		w     int
	}
	cols := []column{{"AGENT", 15}, {"ACTIVITY", 12}, {"TASK", 0}, {"PROGRESS", 12}, {"CONTEXT", 9}, {"TOKENS", 8}, {"COST", 8}}
	if f.W < 100 {
		cols = []column{{"AGENT", 15}, {"ACTIVITY", 12}, {"TASK", 0}, {"PROGRESS", 12}}
	}
	fixed := 4
	for _, c := range cols {
		fixed += c.w + 1
	}
	at := make([]int, len(cols))
	x := 3
	for i, c := range cols {
		if c.w == 0 {
			cols[i].w = max(10, f.W-fixed-2)
		}
		at[i] = x
		f.Text(x, 0, c.title, th.Dim)
		x += cols[i].w + 1
	}
	_, r := f.Bounds().CutTop(1)
	s.list.Draw(f.Sub(r), len(s.agents), 1, true, func(g *frame.Frame, i int, on bool) {
		a := s.agents[i]
		col := kit.ActivityColor(th, a.Activity)
		name, attr := th.Text, canvas.Attr(0)
		if on {
			name, attr = th.Bright, canvas.Bold
		}
		g.Put(1, 0, '●', th.Repo(a.Repo))
		g.TextAttr(at[0], 0, canvas.Trunc(string(a.ID), cols[0].w), name, attr)
		g.Text(g.Icon(at[1], 0, kit.ActivityIcon(a.Activity), col), 0, a.Activity.String(), col)
		g.Text(at[2], 0, canvas.Trunc(a.Task, cols[2].w), name)
		kit.Bar(g, at[3], 0, cols[3].w-1, a.Progress, col)
		if len(cols) > 4 {
			kit.Bar(g, at[4], 0, cols[4].w-1, a.Context, kit.LoadColor(th, a.Context))
			g.TextRight(at[5]+6, 0, kit.Num(a.Tokens), th.Text)
			g.TextRight(at[6]+7, 0, kit.Money(a.Cost), th.Text)
		}
	})
}

// inspect draws everything about the selected agent.
func (s *Screen) inspect(f *frame.Frame) {
	th := f.Theme
	a := s.current()
	if a == nil {
		if s.real {
			nobody(f)
			return
		}
		kit.Empty(f, "Nobody here", "No agent works on this repository. Press L to launch some.")
		return
	}
	if a.Real() {
		s.realInspect(f, a)
		return
	}
	col := kit.ActivityColor(th, a.Activity)
	g := kit.Panel{ID: "swarm/agent", Icon: icon.Agent, Title: strings.ToUpper(string(a.ID)), Right: a.Role, Color: th.Repo(a.Repo)}.Draw(f, f.Bounds())
	x := kit.Pill(g, 0, 0, a.Activity.String(), col)
	x = g.Text(x, 0, kit.Short(f.World.Clock-a.Since), th.Dim) + 2
	g.Text(x, 0, string(a.Repo), th.Repo(a.Repo))
	y := 1
	for i, l := range canvas.Wrap(a.Task, g.W) {
		if i < 2 {
			g.TextAttr(0, 1+i, l, th.Bright, canvas.Bold)
			y = 2 + i
		}
	}
	kit.Bar(g, 0, y, g.W-6, f.Ease("agent/progress", a.Progress, nil), col)
	g.TextRight(g.W, y, fmt.Sprintf("%.0f%%", a.Progress*100), th.Text)
	y++
	if g.H > 14 { // the six stages of the loop, and where this agent is
		y++
		gap := (g.W - 1) / (int(swarm.Stages) - 1)
		at := f.Ease("agent/stage", float64(int(a.Stage)*gap), &motion.Snappy)
		for i := range (int(swarm.Stages)-1)*gap + 1 {
			c, m := th.Line, '━'
			if float64(i) <= at {
				c = col
			}
			if i%gap == 0 {
				m = '○'
				if float64(i) <= at+0.5 {
					m = '◉'
				}
			}
			g.Put(i, y, m, c)
		}
		word := a.Stage.String()
		wx := min(max(int(at)-len(word)/2, 0), g.W-len(word))
		g.TextAttr(wx, y+1, word, th.Bright, canvas.Bold)
		y += 3
		for _, p := range [][2]string{{"model", a.Model}, {"machine", a.Host}, {"branch", a.Branch}} {
			g.Text(0, y, p[0], th.Dim)
			g.Text(9, y, canvas.Trunc(p[1], g.W-9), th.Text)
			y++
		}
		g.Text(0, y, "context", th.Dim)
		kit.Bar(g, 9, y, g.W-15, f.Ease("agent/context", a.Context, nil), kit.LoadColor(th, a.Context))
		g.TextRight(g.W, y, fmt.Sprintf("%.0f%%", a.Context*100), th.Text)
		y++
		x = kit.Pair(g, 0, y, "tokens", kit.Num(a.Tokens))
		x = kit.Pair(g, x, y, "cost", kit.Money(a.Cost))
		kit.Pair(g, x, y, "merged", strconv.Itoa(a.Merged))
		y += 2
	}
	foot := g.H - 1
	room := foot - y - 1
	if n := len(a.Log); n > 0 && room > 0 {
		last := string(a.ID) + a.Log[n-1]
		if last != s.lastLog {
			s.lastLog, s.logAt = last, f.Now
		}
		from := max(0, n-room)
		for i, l := range a.Log[from:] {
			c := canvas.Mix(th.Line, th.Text, 0.35+0.65*float64(i+1)/float64(n-from))
			l = canvas.Trunc(l, g.W-2)
			if from+i == n-1 { // the newest line is typed out
				l = fx.Decode(l, motion.Phase(f.Now, s.logAt, 0.6), f.Now)
				c = th.Bright
			}
			g.Put(0, y+i, '›', col)
			g.Text(2, y+i, l, c)
		}
	}
	word := "Pause"
	if a.Activity == swarm.Paused {
		word = "Go on"
	}
	x = kit.Button(g, 0, foot, word, "p", "swarm/pause", press{"p"})
	x = kit.Button(g, x, foot, "Message", "c", "swarm/message", press{"c"})
	x = kit.Button(g, x, foot, "Schematic", "m", "swarm/map", press{"m"})
	kit.Button(g, x, foot, "Retire", "x", "swarm/retire", press{"x"})
}
