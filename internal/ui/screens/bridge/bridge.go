// Package bridge is the first screen: the whole stack at a glance.
package bridge

import (
	"fmt"
	"math"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/desk"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/briefs"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/ouro"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

// Screen is the bridge.
type Screen struct {
	hub   *hub.Hub
	desk  *desk.Desk
	snake *ouro.Ouro
	sheet sheet.Sheet
	list  kit.List
	burn  light.Field
	now   float64
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(h *hub.Hub, d *desk.Desk, a *stack.Atlas) *Screen {
	s := &Screen{hub: h, desk: d, snake: ouro.New(), sheet: sheet.Sheet{Atlas: a}, list: kit.List{ID: "bridge/stack"}}
	s.sheet.Open(a.Map(stack.RootMap))
	return s
}

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case frame.Heard:
		for _, e := range m.Events {
			if e.Kind == port.RolledOver {
				s.snake.Swallow(s.now)
			}
		}
	case frame.Opened, frame.Pulse:
		return s.want()
	case frame.Pointer:
		if m.Phase == frame.Wheel {
			s.list.Wheel(m.DY, len(stack.Repos))
		}
	case kit.Pick:
		if _, again := s.list.Update(m); again {
			return s.open()
		}
	case tea.KeyPressMsg:
		if k := m.String(); !s.list.Key(k, len(stack.Repos)) && k == "enter" {
			return s.open()
		} else if k == "m" {
			return frame.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Map: string(stack.Repos[s.list.Cursor].ID)}})
		}
	}
	return nil
}

func (s *Screen) want() tea.Cmd {
	cmds := []tea.Cmd{s.desk.Want()}
	for _, r := range stack.Repos {
		if ref := s.hub.StackRef(r.ID); !ref.IsZero() {
			cmds = append(cmds, s.hub.WantRepo(ref))
		}
	}
	return tea.Batch(cmds...)
}

func (s *Screen) open() tea.Cmd {
	return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: s.hub.StackRef(stack.Repos[s.list.Cursor].ID)}})
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return false }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	return []key.Binding{kit.Bind("↑↓", "repository"), kit.Bind("enter", "open on GitHub"), kit.Bind("m", "its map"), kit.Bind("L", "launch agents"), kit.Bind("t", "theme")}
}

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	s.now = f.Now
	r := f.Bounds()
	if f.W < 108 {
		s.narrow(f)
		return
	}
	low, high := r.CutBottom(min(17, r.H*2/5))
	_, high = high.CutBottom(1)
	left, rest := high.CutLeft(min(38, f.W*24/100))
	s.drawLoop(f.Sub(left))
	side, middle := rest.CutRight(min(46, f.W*28/100))
	_, middle = middle.CutRight(2)
	s.drawMap(f.Sub(middle))
	ask, feed := side.CutTop(side.H * 6 / 10)
	briefs.Panel(f.Sub(ask), "bridge/briefs")
	_, feed = feed.CutTop(1)
	if s.desk.Live() { // real work comes before simulated talk
		s.desk.Panel(f.Sub(feed), "bridge/work")
	} else {
		s.drawFeed(f.Sub(feed))
	}

	left, rest = low.CutLeft(f.W * 40 / 100)
	note := "commits, checks and agents"
	if !f.World.Simulated {
		note = "commits, checks and open work"
	}
	s.drawStack(kit.Panel{ID: "bridge/stack", Title: "THE STACK", Icon: icon.Stack, Right: note, Focus: true}.Draw(f, left))
	_, rest = rest.CutLeft(3)
	left, rest = rest.CutLeft(rest.W * 58 / 100)
	if !f.World.Simulated {
		s.realBench(kit.Panel{ID: "bridge/bench", Title: "SPEED", Icon: icon.Meter, Right: "measured by CI"}.Draw(f, left))
		_, rest = rest.CutLeft(3)
		s.drawMerged(kit.Panel{ID: "bridge/merged", Title: "MERGED", Icon: icon.PullMerged, Right: "14 days"}.Draw(f, rest))
		return
	}
	s.drawBench(kit.Panel{ID: "bridge/bench", Title: "SPEED", Icon: icon.Meter, Right: "against the last 8 runs"}.Draw(f, left))
	_, rest = rest.CutLeft(3)
	s.drawBurn(kit.Panel{ID: "bridge/burn", Title: "BURN", Icon: icon.Flame}.Draw(f, rest))
}

// drawMap draws how the stack is connected, and where agents are at work.
func (s *Screen) drawMap(f *frame.Frame) {
	at := map[string]int{}
	for _, a := range f.World.Agents {
		at[a.Station]++
	}
	s.sheet.Draw(f, sheet.Options{Labels: true, Agents: at, Open: kit.OpenIn(f.World.Agents), Pick: func(id string) tea.Msg {
		return frame.Go{To: frame.Schematic, Arg: frame.OnMap{Map: stack.RootMap, Station: id}}
	}})
}

func (s *Screen) narrow(f *frame.Frame) {
	r := f.Bounds()
	low, high := r.CutBottom(9)
	s.drawStack(kit.Panel{ID: "bridge/stack", Title: "THE STACK", Icon: icon.Stack, Focus: true}.Draw(f, low))
	_, high = high.CutBottom(1)
	left, right := high.CutLeft(f.W / 2)
	s.drawLoop(f.Sub(left))
	briefs.Panel(f.Sub(right), "bridge/briefs")
}

// drawLoop draws the snake with the numbers of the improvement loop inside it.
func (s *Screen) drawLoop(f *frame.Frame) {
	th := f.Theme
	l := f.World.Loop
	s.snake.Draw(f, l)
	if !f.World.Simulated {
		s.realLoop(f, l)
		return
	}
	mid := f.H / 2
	word := fmt.Sprintf("%.2f×", l.Speedup)
	center := func(y int, t string, col canvas.RGB, a canvas.Attr) {
		f.TextAttr((f.W-canvas.Width(t))/2, y, t, col, a)
	}
	if min(f.W, f.H*2) >= 34 {
		center(mid-4, fmt.Sprintf("GENERATION %d", l.Generation), th.Dim, 0)
		kit.Big(f, (f.W-kit.BigWidth(word))/2, mid-2, word, kit.UpDown(th, l.Speedup, 1))
		center(mid+2, "since the first", th.Dim, 0)
		center(mid+3, l.Stage.String(), th.Bright, canvas.Bold)
	} else {
		center(mid-1, fmt.Sprintf("GEN %d", l.Generation), th.Dim, 0)
		center(mid, word, kit.UpDown(th, l.Speedup, 1), canvas.Bold)
		center(mid+1, l.Stage.String(), th.Dim, 0)
	}
}

func (s *Screen) drawFeed(f *frame.Frame) {
	th := f.Theme
	g := kit.Panel{ID: "bridge/feed", Title: "TALK", Icon: icon.Discuss, Right: "6"}.Draw(f, f.Bounds())
	ms := f.World.Messages
	y := g.H
	for i := len(ms) - 1; i >= 0 && y > 1; i-- {
		m := ms[i]
		lines := canvas.Wrap(kit.Unmark(m.Body), g.W-2)
		if len(lines) > 2 {
			lines = append(lines[:1], canvas.Trunc(lines[1]+" "+lines[2], g.W-2))
		}
		top := y - len(lines) - 1
		slide := f.EaseFrom(fmt.Sprintf("feed/%d", m.ID), float64(g.H+3), float64(top), nil)
		at := int(math.Round(slide))
		col, name := th.Dim, th.Accent
		switch m.Kind {
		case board.Alert:
			col = th.Bad
		case board.Decision, board.Question:
			col = th.Warn
		case board.Merge, board.Finding:
			col = th.Good
		case board.Note, board.Claim, board.Handoff:
		}
		if a := f.World.Agent(swarm.AgentID(m.From)); a != nil {
			name = th.Repo(a.Repo)
		}
		x := g.TextAttr(0, at, m.From, name, canvas.Bold) + 1
		x = g.Text(x, at, m.Kind.String(), col) + 1
		if m.To != "" {
			g.Text(x, at, "to "+m.To, th.Dim)
		}
		g.TextRight(g.W, at, kit.Short(f.World.Clock-m.At), th.Dim)
		for k, l := range lines {
			g.Text(2, at+1+k, l, th.Text)
		}
		y = top - 1
		if g.H < 22 {
			y++
		}
	}
	f.Hit(f.Bounds(), "bridge/feed", frame.Go{To: frame.Board})
}

func (s *Screen) drawStack(f *frame.Frame) {
	th := f.Theme
	tall := 1
	if f.H >= 2*len(stack.Repos) {
		tall = 2
	}
	s.list.Draw(f, len(stack.Repos), tall, true, func(g *frame.Frame, i int, on bool) {
		r := stack.Repos[i]
		h := f.World.Health[r.ID]
		col := th.Repo(r.ID)
		ref := s.hub.StackRef(r.ID)
		slot := s.hub.Repo(ref)
		mark := '◉'
		if ref.IsZero() {
			mark = '○'
		}
		g.Put(2, 0, mark, col)
		if tall == 2 && i < len(stack.Repos)-1 {
			g.Put(2, 1, '┃', col)
		}
		name, a := th.Text, canvas.Attr(0)
		if on {
			name, a = th.Bright, canvas.Bold
		}
		g.TextAttr(4, 0, string(r.ID), name, a)
		x := 19
		switch {
		case ref.IsZero():
			g.Text(x, 0, "PLANNED", th.Dim)
		case slot.Known:
			m, c := kit.StateMark(th, slot.Val.CI, f.Now)
			g.Text(x, 0, string(m)+" "+slot.Val.CI.String(), c)
		case slot.Err != nil:
			g.Text(x, 0, "NO ANSWER", th.Bad)
		default:
			g.Text(x, 0, string(kit.Spin(f.Now)), th.Dim)
		}
		x = 32
		if !f.World.Simulated {
			s.realHealth(g, x, r.ID)
		} else {
			g.Text(x, 0, fmt.Sprintf("%2d agents", h.Agents), th.Dim)
			x += 11
			if w := g.W - x - 1; w > 4 {
				kit.Spark(g, canvas.Rect{X: x, W: w, H: tall}, h.Pulse, 0, 1.15, canvas.Mix(th.BG, col, 0.6))
			}
		}
		if tall == 2 {
			g.Text(4, 1, canvas.Trunc(r.Role, 14), th.Dim)
			if slot.Known {
				room := x - 20
				if !f.World.Simulated { // no chart is in the way
					room = g.W - 20
				}
				g.Text(19, 1, canvas.Trunc(slot.Val.Head.Short()+" "+slot.Val.Head.Subject, room), th.Dim)
			}
		}
	})
}

func (s *Screen) drawBench(f *frame.Frame) {
	th := f.Theme
	y := 0
	for _, r := range stack.Repos { // one headline for each repository
		var x *bench.Series
		for _, c := range f.World.Series {
			if c.Repo == r.ID {
				x = c
				break
			}
		}
		if x == nil || y+1 >= f.H {
			continue
		}
		v, ch := x.Judge()
		last, _ := x.Last()
		col := kit.JudgeColor(th, v)
		id := "bridge/bench/" + x.ID
		name := th.Text
		if f.Hot(id) {
			name = th.Bright
		}
		f.Hit(canvas.Rect{Y: y, W: f.W, H: 2}, id, frame.Go{To: frame.Bench, Arg: frame.OnSeries{ID: x.ID}})
		f.Put(0, y, '●', th.Repo(r.ID))
		f.Text(2, y, canvas.Trunc(x.Name, f.W-14), name)
		f.TextRight(f.W, y, kit.Val(last.Value)+" "+x.Unit, th.Bright)
		word := v.String()
		if v == bench.Improved || v == bench.Regressed {
			word += " " + kit.Percent(ch)
		}
		f.TextRight(f.W, y+1, word, col)
		vs := kit.Values(x)
		w := max(4, f.W-len("REGRESSED -10.0%")-3)
		vs = plot.Tail(vs, min(w, len(vs)))
		lo, hi := plot.Span(vs)
		for i, v := range vs {
			k := 1 + (v-lo)/(hi-lo)*7
			f.Put(2+i, y+1, []rune(" ▁▂▃▄▅▆▇█")[int(k+0.5)], canvas.Mix(th.Repo(r.ID), th.BG, 0.35*(1-float64(i)/float64(len(vs)))))
		}
		y += 2
	}
}

func (s *Screen) drawBurn(f *frame.Frame) {
	th := f.Theme
	w := f.World
	now := 0.0
	if n := len(w.Tokens); n > 0 {
		now = w.Tokens[n-1]
	}
	word := kit.Num(int(f.Ease("bridge/rate", now, nil)))
	end := kit.Big(f, 0, 0, word, th.Bright)
	f.Text(end, 2, "tokens/s", th.Dim)
	h := f.H - 8
	if h >= 2 {
		vs := plot.Tail(w.Tokens, min(len(w.Tokens), f.W*2))
		_, hi := plot.Span(vs)
		kit.Area(f, "bridge/burn", &s.burn, canvas.Rect{Y: 4, W: f.W, H: h}, vs, 0, hi, th.Accent)
	}
	y := f.H - 3
	b := w.Budget
	spent, fore := b.Spent(), b.Forecast()
	if f.W >= 30 {
		f.Text(0, y, "This month", th.Dim)
	}
	f.TextRight(f.W, y, kit.Money(spent)+" of "+kit.Money(b.Monthly), th.Bright)
	col := th.Good
	say := "Under budget at this rate"
	if fore > b.Monthly {
		col, say = th.Bad, "Over budget at this rate"
	}
	kit.Bar(f, 0, y+1, f.W, spent/max(b.Monthly, 1), col)
	if x := int(fore / max(b.Monthly, 1) * float64(f.W)); x < f.W {
		c := f.At(x, y+1)
		c.R, c.Fg = '▏', th.Bright
		f.Set(x, y+1, c)
	}
	f.Text(0, y+2, canvas.Trunc(say+": "+kit.Money(fore), f.W), col)
	f.Hit(canvas.Rect{Y: y, W: f.W, H: 3}, "bridge/burn", frame.Go{To: frame.Fleet})
}
