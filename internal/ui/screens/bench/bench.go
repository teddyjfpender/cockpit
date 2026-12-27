// Package bench is the screen for speed: every measured series of the stack, whether it
// moved, and which commit moved it.
package bench

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Screen is the benchmark screen.
type Screen struct {
	hub   *hub.Hub
	view  view
	list  kit.List
	only  stack.RepoID
	want  string // a series to select at the next draw
	at    int    // the point under the crosshair, counted from the newest
	shown []*bench.Series
	field light.Field
	gains light.Field
	plot  canvas.Rect // where the chart was drawn, in the screen's cells
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(h *hub.Hub) *Screen { return &Screen{hub: h, list: kit.List{ID: "bench/list"}} }

type pickRepo struct{ id stack.RepoID }

// view is one of the screen's tabs.
type view int

const (
	measured view = iota // the swarm's benchmarks
	ci                   // how long CI takes
	views
)

type pickView struct{ to view }

func (s *Screen) show(v view) tea.Cmd {
	if s.view != v {
		s.view, s.list.Cursor, s.at = v, 0, 0
	}
	return s.wants()
}

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case frame.Opened:
		if a, ok := m.Arg.(frame.OnSeries); ok {
			s.want, s.only, s.view = a.ID, "", measured
		}
		return s.wants()
	case frame.Pulse:
		return s.wants()
	case pickView:
		return s.show(m.to)
	case kit.Pick:
		s.list.Update(m)
		s.at = 0
	case pickRepo:
		if s.only == m.id {
			m.id = ""
		}
		s.only, s.list.Cursor, s.at = m.id, 0, 0
	case frame.Pointer:
		switch {
		case m.Phase == frame.Wheel && m.X >= s.plot.X:
			s.move(m.DY)
		case m.Phase == frame.Wheel:
			s.list.Wheel(m.DY, len(s.shown))
			s.at = 0
		case s.plot.Contains(m.X, m.Y): // the crosshair follows the mouse
			if x := s.current(); x != nil && s.plot.W > 1 && len(x.Points) > 0 {
				n := len(x.Points)
				s.at = min(max(n-1-int(math.Round(float64(m.X-s.plot.X)/float64(s.plot.W-1)*float64(n-1))), 0), n-1)
			}
		}
	case tea.KeyPressMsg:
		return s.key(m.String())
	}
	return nil
}

func (s *Screen) move(d int) {
	if x := s.current(); x != nil {
		s.at = max(min(s.at+d, len(x.Points)-1), 0)
	}
}

// place remembers which series and which commit are selected. What it returns selects them
// again, wherever they are after new data has come.
func (s *Screen) place() func() {
	x := s.current()
	if x == nil {
		return func() {}
	}
	id, sha, branch := x.ID, "", ""
	if s.at > 0 && s.at < len(x.Points) { // 0 is the latest, whichever that is
		p := x.Points[len(x.Points)-1-s.at]
		sha, branch = p.SHA, p.Branch
	}
	return func() {
		i := slices.IndexFunc(s.shown, func(x *bench.Series) bool { return x.ID == id })
		if i < 0 {
			return
		}
		s.list.Cursor = i
		if sha == "" {
			return
		}
		ps := s.shown[i].Points
		if k := slices.IndexFunc(ps, func(p bench.Point) bool { return p.SHA == sha && p.Branch == branch }); k >= 0 {
			s.at = len(ps) - 1 - k
		}
	}
}

func (s *Screen) current() *bench.Series {
	if s.list.Cursor < len(s.shown) {
		return s.shown[s.list.Cursor]
	}
	return nil
}

func (s *Screen) key(k string) tea.Cmd {
	switch k {
	case "tab":
		return s.show((s.view + 1) % views)
	case "shift+tab":
		return s.show((s.view + views - 1) % views)
	case "left", "h":
		s.move(1)
	case "right", "l":
		s.move(-1)
	case "f":
		i := slices.IndexFunc(stack.Repos, func(r stack.Repo) bool { return r.ID == s.only }) + 1
		s.only = ""
		if i < len(stack.Repos) {
			s.only = stack.Repos[i].ID
		}
		s.list.Cursor, s.at = 0, 0
	case "esc":
		s.only = ""
	case "a":
		return s.give()
	case "g", "enter":
		if x := s.current(); x != nil {
			return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: s.hub.StackRef(x.Repo)}})
		}
	default:
		if s.list.Key(k, len(s.shown)) {
			s.at = 0
		}
	}
	return nil
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return false }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	return []key.Binding{kit.Bind("↑↓", "series"), kit.Bind("←→", "commit"), kit.Bind("tab", "benchmarks, CI time"), kit.Bind("f", "filter"), kit.Bind("a", "give the branch to an agent"), kit.Bind("g", "repository on GitHub")}
}

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	head, r := f.Bounds().CutTop(3)
	s.drawTabs(f.Sub(head))
	keep := s.place()
	if s.view == ci {
		s.collect()
		keep()
		if !s.known(f.Sub(r)) {
			return
		}
		s.drawBoth(f, r)
		return
	}
	s.shown = s.shown[:0]
	want := -1
	for _, r := range stack.Repos {
		for _, x := range f.World.Series {
			if x.Repo == r.ID && (s.only == "" || s.only == r.ID) {
				if x.ID == s.want {
					want = len(s.shown)
				}
				s.shown = append(s.shown, x)
			}
		}
	}
	keep()
	if want >= 0 {
		s.list.Cursor, s.at, s.want = want, 0, ""
	}
	s.list.Clamp(len(s.shown))
	if s.hub.Live() && !s.measured(f.Sub(r)) {
		return
	}
	if r.H > 34 {
		var top canvas.Rect
		top, r = r.CutTop(9)
		if s.hub.Live() {
			s.drawBranches(f.Sub(top))
		} else {
			s.drawGains(f.Sub(top))
		}
		_, r = r.CutTop(1)
	}
	s.drawBoth(f, r)
}

// drawBoth draws the list of series, and the one selected.
func (s *Screen) drawBoth(f *frame.Frame, r canvas.Rect) {
	left, right := r.CutLeft(min(60, f.W*42/100))
	if f.W < 100 {
		right, left = r.CutBottom(r.H * 55 / 100)
	} else {
		_, right = right.CutLeft(3)
	}
	s.drawList(f.Sub(left))
	if x := s.current(); x != nil {
		s.drawSeries(f, right, x)
	}
}

// drawGains draws how much faster the whole stack got with each generation.
func (s *Screen) drawGains(f *frame.Frame) {
	th := f.Theme
	l := f.World.Loop
	n := len(l.Gains)
	g := kit.Panel{ID: "bench/gains", Title: "THE WHOLE STACK", Icon: icon.Loop, Right: fmt.Sprintf("generation %d to %d", max(1, l.Generation-n+1), l.Generation), Color: th.Repo(stack.Improvement)}.Draw(f, f.Bounds())
	word := fmt.Sprintf("%.2f×", f.Ease("bench/speedup", l.Speedup, nil))
	kit.Big(g, 0, 1, word, kit.UpDown(th, l.Speedup, 1))
	g.Text(0, 5, "faster than generation 1", th.Dim)
	verdicts := map[bench.Verdict]int{}
	for _, x := range f.World.Series {
		v, _ := x.Judge()
		verdicts[v]++
	}
	x := 0
	for _, v := range []bench.Verdict{bench.Improved, bench.Steady, bench.Regressed} {
		x = g.TextAttr(x, 6, strconv.Itoa(verdicts[v]), kit.JudgeColor(th, v), canvas.Bold) + 1
		x = g.Text(x, 6, strings.ToLower(v.String()), th.Dim) + 2
	}
	if r := (canvas.Rect{X: 36, W: g.W - 36, H: g.H}); r.W > 10 && n > 1 {
		_, hi := plot.Span(l.Gains)
		kit.Area(g, "bench/gains", &s.gains, r, l.Gains, 0.9, hi, kit.UpDown(th, l.Speedup, 1))
	}
}

func (s *Screen) drawList(f *frame.Frame) {
	th := f.Theme
	note := "all repositories"
	if s.only != "" {
		note = "only " + string(s.only)
	}
	g := kit.Panel{ID: "bench/list", Title: "SERIES", Icon: icon.Graph, Right: note, Focus: true}.Draw(f, f.Bounds())
	s.list.Draw(g, len(s.shown), 2, true, func(g *frame.Frame, i int, on bool) {
		x := s.shown[i]
		col := th.Repo(x.Repo)
		mark := '┃'
		if i == 0 || s.shown[i-1].Repo != x.Repo {
			mark = '◉'
		}
		g.Put(1, 0, mark, col)
		if i < len(s.shown)-1 && s.shown[i+1].Repo == x.Repo {
			g.Put(1, 1, '┃', col)
		}
		name, a := th.Text, canvas.Attr(0)
		if on {
			name, a = th.Bright, canvas.Bold
		}
		last, _ := x.Last()
		v, ch := x.Judge()
		val := kit.Val(last.Value) + " " + x.Unit
		g.TextAttr(3, 0, canvas.Trunc(x.Name, g.W-len(val)-6), name, a)
		g.TextRight(g.W-1, 0, val, th.Bright)
		word := v.String()
		if v == bench.Improved || v == bench.Regressed {
			word += " " + kit.Percent(ch)
		}
		g.TextRight(g.W-1, 1, word, kit.JudgeColor(th, v))
		w := g.W - len("REGRESSED -10.0%") - 5
		vs := plot.Tail(kit.Values(x), max(min(w, len(x.Points)), 1))
		lo, hi := plot.Span(vs)
		plot.Bars(g.Canvas.Sub(canvas.Rect{X: 3, Y: 1, W: len(vs), H: 1}), vs, lo, hi, func(float64) canvas.RGB { return canvas.Mix(th.BG, col, 0.65) })
	})
}

func (s *Screen) drawSeries(f *frame.Frame, r canvas.Rect, x *bench.Series) {
	th := f.Theme
	col := th.Repo(x.Repo)
	g := kit.Panel{ID: "bench/chart", Title: strings.ToUpper(x.Name), Right: string(x.Repo) + " / " + x.Suite, Color: col}.Draw(f, r)
	if len(x.Points) == 0 {
		kit.Empty(g, "Not measured yet", "This series has no runs.")
		return
	}
	n := len(x.Points)
	i := n - 1 - min(s.at, n-1)
	p := x.Points[i]
	v, ch := x.Judge()
	end := kit.Big(g, 0, 0, kit.Val(p.Value), th.Bright)
	g.Text(end, 2, x.Unit, th.Dim)
	if p.Spread > 0 {
		g.Text(end, 1, "± "+kit.Val(p.Spread), th.Dim)
	}
	info := end + 12
	if s.at == 0 {
		word := v.String()
		if v == bench.Improved || v == bench.Regressed {
			word += " " + kit.Percent(ch)
		}
		g.TextAttr(info, 0, word, kit.JudgeColor(th, v), canvas.Bold)
	} else {
		last, _ := x.Last()
		g.Text(info, 0, kit.Percent(x.Change(p.Value, last.Value))+" since then", th.Accent)
	}
	when := fmt.Sprintf("commit %.7s, %s ago", p.SHA, kit.Ago(p.At, f.Wall))
	if p.Branch != "" {
		when = p.Branch + ", " + when
	}
	g.Text(info, 1, canvas.Trunc(when, g.W-info), th.Text)
	better := "lower is better"
	if x.Better == bench.Higher {
		better = "higher is better"
	}
	g.Text(info, 2, better, th.Dim)

	lo, hi := x.Range()
	if lo == hi { // a single run, or all alike
		lo, hi = lo*0.9, hi*1.1
	}
	// A target far from everything measured would press the line flat, so it is only named.
	near := x.Target > 0 && x.Target > lo-2*(hi-lo) && x.Target < hi+2*(hi-lo)
	if near {
		lo, hi = min(lo, x.Target), max(hi, x.Target)
	}
	main, split := x.Accepted()
	if split {
		lo, hi = min(lo, main.Value), max(hi, main.Value)
	}
	pad := (hi - lo) * 0.06
	lo, hi = lo-pad, hi+pad
	const axis = 8
	area := canvas.Rect{X: axis, Y: 4, W: g.W - axis - 1, H: max(g.H-8, 3)}
	gx, gy := g.Origin()
	fx, fy := f.Origin()
	s.plot = canvas.Rect{X: gx - fx + area.X, Y: gy - fy + area.Y, W: area.W, H: area.H}
	c := g.Sub(area)
	for k, tick := range kit.Ticks(lo, hi, 5) {
		y := area.Y + k*(area.H-1)/4
		g.TextRight(axis-1, y, tick, th.Dim)
		g.HLine(axis, y, area.W, '┈', canvas.Mix(th.BG, th.Line, 0.5))
	}
	s.field.Size(c.W, c.H)
	s.field.Clear()
	if split {
		s.branches(x, p.Branch, lo, hi, th, col)
	} else {
		vals, los, his := kit.Values(x), make([]float64, n), make([]float64, n)
		for k, q := range x.Points {
			los[k], his[k] = q.Value-q.Spread, q.Value+q.Spread
		}
		plot.Band(&s.field, los, his, lo, hi, col, 0.3)
		plot.Trace(&s.field, vals, lo, hi, 1.5, func(float64) canvas.RGB { return col }, 1)
	}
	s.field.Cut(f.Sweep("bench/" + x.ID))
	px := float64(i) / float64(max(n-1, 1)) * float64(s.field.W-1)
	py := (1 - (p.Value-lo)/(hi-lo)) * float64(s.field.H-1)
	s.field.Disc(px, py, 2.2, th.Bright, 1)
	s.field.Flush(c.Canvas, f.Look(0.3, 0))
	cx := int(px / 2)
	for y := range c.H {
		if cell := c.At(cx, y); cell.R == 0 || cell.R == '┈' {
			c.Put(cx, y, '┊', th.Accent)
		}
	}
	dashes := func(v float64, col canvas.RGB) {
		y := int((1 - (v-lo)/(hi-lo)) * float64(c.H-1))
		for k := 0; k < c.W; k += 2 {
			if cell := c.At(k, y); cell.R == 0 || cell.R == '┈' {
				c.Put(k, y, '╌', col)
			}
		}
	}
	if near {
		dashes(x.Target, th.Warn)
	}
	if split {
		dashes(main.Value, col)
		word := "╌╌ " + main.Branch + " " + kit.Val(main.Value)
		end := g.Text(area.X, area.Y-1, word, col) + 2
		if p.Branch != "" && !p.Main {
			g.Text(end, area.Y-1, canvas.Trunc("━━ "+p.Branch, area.W/2-end), th.Accent)
		}
	}
	if x.Target > 0 { // outside the plot, where it hides no measurement
		word := x.Baseline + " " + kit.Val(x.Target)
		if near {
			word = "╌╌ " + word
		} else if last, _ := x.Last(); last.Value > 0 {
			word += fmt.Sprintf(", %.1f times as much", x.Target/last.Value)
		}
		g.TextRight(area.X+area.W, area.Y-1, word, th.Warn)
	}
	y := area.Y + area.H
	g.Text(axis, y, kit.Ago(x.Points[0].At, f.Wall)+" ago", th.Dim)
	g.TextRight(axis+area.W, y, "latest", th.Dim)
	g.Text(0, y+2, canvas.Trunc(summary(x)+s.about(x), g.W), th.Dim)
	word, tone := s.source(x, p, th)
	g.Text(0, y+3, canvas.Trunc(word, g.W), tone)
}

// summary says in a sentence what a series has come to.
func summary(x *bench.Series) string {
	n := len(x.Points)
	if n < 2 {
		return "One run so far. "
	}
	if main, ok := x.Accepted(); ok { // runs of many branches in one row: the first means nothing
		return fmt.Sprintf("%d commits measured. %s has %s. ", n, main.Branch, kit.Val(main.Value))
	}
	last, _ := x.Last()
	word, by := "better", x.Change(x.Points[0].Value, last.Value)
	if by < 0 {
		word, by = "worse", -by
	}
	much := fmt.Sprintf("%.1f%%", by*100)
	if by >= 1 {
		much = fmt.Sprintf("%.1f times", 1+by)
	}
	return fmt.Sprintf("%d runs. The last is %s %s than the first. ", n, much, word)
}
