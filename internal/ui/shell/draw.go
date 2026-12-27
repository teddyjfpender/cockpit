package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/fx"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/overlay"
)

const (
	navH      = 3
	toastLife = 4.5
)

func title(r frame.Route) string {
	if r == frame.GitHub {
		return "GitHub"
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// plain writes marks that every font has in the place of icons.
func (s *Shell) plain() {
	for y := range s.screen.H {
		for x := range s.screen.W {
			c := s.screen.At(x, y)
			if r, ok := icon.Plain(c.R); ok {
				c.R = r
				s.screen.Set(x, y, c)
			}
		}
	}
}

// draw composes one frame.
func (s *Shell) draw() {
	th := s.theme()
	s.background = th.BG
	s.screen.Clear(th.BG)
	s.store.Begin(s.mx, s.my)
	if !s.icons() {
		defer s.plain()
	}
	f := frame.New(s.screen, th, s.world, s.store)
	f.Now, f.Dt, f.Wall, f.Pixels, f.Icons, f.Motion = s.now, s.dt, s.Wall(), s.pixels(), s.icons(), s.motion()
	s.dt = 0
	if s.w < minW || s.h < minH {
		kit.Empty(f, "A little more room, please", fmt.Sprintf("The cockpit needs %d × %d cells. This window has %d × %d.", minW, minH, s.w, s.h))
		return
	}
	if s.boot != nil {
		s.boot.draw(f, s.Hub)
		return
	}
	top, rest := f.Bounds().CutTop(navH)
	bottom, body := rest.CutBottom(2)
	s.Screens[s.route].Draw(f.Sub(body.Inset(1, 0)))
	s.nav(f.Sub(top))
	s.foot(f.Sub(bottom))
	if s.over != nil {
		s.store.Mute()
		if _, look := s.over.(*overlay.Look); !look { // that one is about what lies behind
			fx.Dim(s.screen, th.BG, 0.62*f.EaseFrom("dim", 0, 1, nil))
		}
		s.over.Draw(f)
	}
	s.drawToasts(f)
}

// marks are the screens' icons. They are the stops on the line.
var marks = map[frame.Route]rune{
	frame.Bridge: icon.Home, frame.Swarm: icon.Agent, frame.Schematic: icon.Map, frame.GitHub: icon.GitHub,
	frame.Bench: icon.Graph, frame.Board: icon.Inbox, frame.Fleet: icon.Server, frame.Crew: icon.Crew,
}

// nav draws the screens as stops on a line, and lights the present one.
func (s *Shell) nav(f *frame.Frame) {
	th := f.Theme
	f.TextAttr(1, 0, "COCKPIT", th.Bright, canvas.Bold)
	right := 27
	if f.W < 112 {
		right = 2
	}
	left := 12
	n := len(frame.Routes)
	span := float64(f.W-left-right) / float64(n)
	at := func(i float64) float64 { return float64(left) + span*(i+0.5) }
	here := f.Ease("nav/here", at(float64(index(s.route))), &motion.Snappy)
	loop := th.Line
	x0, x1 := int(at(0)), int(at(float64(n-1)))
	for x := x0; x <= x1; x++ {
		d := math.Abs(float64(x) - here)
		f.Put(x, 0, '━', canvas.Mix(loop, th.Accent, math.Exp(-d*d/18)))
	}
	form := s.form(span)
	for i, r := range frame.Routes {
		x := int(at(float64(i)))
		on := r == s.route
		id := "nav/" + string(r)
		lit := f.Lamp(id, on || f.Hot(id))
		stop := '○'
		if on {
			stop = '◉'
		}
		if f.Icons {
			stop = marks[r]
			for _, k := range []int{x - 1, x + 1} { // the line stops for it
				f.Put(k, 0, ' ', th.BG)
			}
		}
		f.TextAttr(x, 0, string(stop), canvas.Mix(th.Dim, th.Accent, lit), canvas.Bold)
		num, label := strconv.Itoa(i+1), form(i, r)
		lx := x - canvas.Width(label)/2
		a := canvas.Attr(0)
		if on {
			a = canvas.Bold
		}
		f.TextAttr(lx, 1, label, canvas.Mix(th.Dim, th.Bright, lit), a)
		if strings.HasPrefix(label, num+" ") {
			f.Text(lx, 1, num, canvas.Mix(th.Line, th.Accent, max(lit, 0.4)))
		}
		if note := s.note(r); note != "" && strings.HasSuffix(label, " "+note) {
			f.TextAttr(lx+canvas.Width(label)-canvas.Width(note), 1, note, th.Warn, canvas.Bold)
		}
		f.Hit(canvas.Rect{X: int(at(float64(i)) - span/2), W: int(span), H: 2}, id, frame.Go{To: r})
	}
	if right > 20 {
		l := s.world.Loop
		one, two := fmt.Sprintf("GENERATION %d", l.Generation), l.Stage.String()+"  "+kit.Took(s.world.Clock)
		if !s.world.Simulated {
			one, two = kit.Many(l.Open, l.More, "OPEN CHANGE"), kit.Many(l.Merged, l.Unsure, "MERGE")+" THIS WEEK"
			if l.Open == 0 && len(s.world.Unread) > 0 {
				one = "OPEN CHANGES NOT READ"
			}
			if l.Merged == 0 && l.Unsure {
				two = "MERGES NOT READ"
			}
		}
		f.TextRight(f.W-1, 0, one, th.Bright)
		f.TextRight(f.W-1, 1, two, th.Dim)
	}
	f.Hit(canvas.Rect{X: 0, W: 9, H: 1}, "nav/brand", openPalette{})
}

// form picks the longest way to name the stops that fits all of them, so that they always
// read alike.
func (s *Shell) form(span float64) func(i int, r frame.Route) string {
	short := func(r frame.Route) string {
		if r == frame.Schematic {
			return "Map"
		}
		return title(r)
	}
	forms := []func(i int, r frame.Route) string{
		func(i int, r frame.Route) string {
			return strings.TrimSpace(fmt.Sprintf("%d %s %s", i+1, title(r), s.note(r)))
		},
		func(_ int, r frame.Route) string { return strings.TrimSpace(short(r) + " " + s.note(r)) },
		func(i int, r frame.Route) string { return fmt.Sprintf("%d %s", i+1, title(r)) },
		func(i int, r frame.Route) string { return fmt.Sprintf("%d %s", i+1, short(r)) },
		func(_ int, r frame.Route) string { return short(r) },
	}
	for _, f := range forms {
		fits := true
		for i, r := range frame.Routes {
			fits = fits && float64(canvas.Width(f(i, r))+1) <= span
		}
		if fits {
			return f
		}
	}
	return func(i int, _ frame.Route) string { return strconv.Itoa(i + 1) }
}

// note is a count beside a stop, if something there waits for the user.
func (s *Shell) note(r frame.Route) string {
	n := 0
	switch r {
	case frame.Board:
		n = len(s.world.Waiting())
	case frame.Crew:
		if s.Depot.Live() {
			n = len(s.Depot.Asks(""))
		}
	case frame.Bridge, frame.Swarm, frame.Schematic, frame.GitHub, frame.Bench, frame.Fleet:
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// foot draws the keys that work here, and what is real.
func (s *Shell) foot(f *frame.Frame) {
	th := f.Theme
	y := f.H - 1
	x := f.W - 1
	item := func(word string, col canvas.RGB, id string, msg any) {
		w := canvas.Width(word)
		x -= w
		if id != "" && f.Hot(id) {
			col = th.Bright
		}
		f.Text(x, y, word, col)
		if id != "" {
			f.Hit(canvas.Rect{X: x, Y: y, W: w, H: 1}, id, msg)
		}
		x -= 3
	}
	if f.W >= 110 {
		item(fmt.Sprintf("%2.0f fps", s.rate), th.Line, "", nil)
	}
	switch {
	case s.Hub.Phase == hub.Resuming || s.Hub.Phase == hub.Working:
		item("GITHUB "+string(kit.Spin(s.now)), th.Dim, "", nil)
	case s.Hub.Live():
		item("GITHUB LIVE", th.Good, "foot/github", frame.Go{To: frame.GitHub})
	default:
		sample := "GITHUB SAMPLE"
		if f.W < 110 {
			sample = "SAMPLE"
		}
		item(sample, th.Warn, "foot/github", frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{SignIn: true}})
	}
	if s.Depot.Live() {
		word := "OPENCODE LIVE"
		if n := s.Depot.Working(); n > 0 {
			word = fmt.Sprintf("OPENCODE %d WORKING", n)
		}
		item(word, th.Good, "foot/opencode", frame.Go{To: frame.Crew})
	}
	word := "SIMULATED SWARM"
	if f.W < 110 {
		word = "SIMULATED"
	}
	switch {
	case !s.world.Simulated: // what is live says so above
	case s.world.Running:
		item(fmt.Sprintf("%s ▸ %g×", word, s.world.Speed), th.Warn, "foot/run", toggleRun{})
	default:
		item(word+" ‖ STOPPED", th.Bad, "foot/run", toggleRun{})
	}
	limit := x
	x = 1
	keys := s.Screens[s.route].Keys()
	keys = append(keys, kit.Bind("ctrl+k", "find"), kit.Bind("?", "keys"))
	for i, k := range keys {
		h := k.Help()
		w := canvas.Width(h.Key) + canvas.Width(h.Desc) + 3
		if x+w > limit {
			if i < len(keys) && x+3 < limit {
				f.Text(x, y, "…", th.Dim)
			}
			break
		}
		x = f.TextAttr(x, y, h.Key, th.Text, canvas.Bold) + 1
		x = f.Text(x, y, h.Desc, th.Dim) + 2
	}
}

func (s *Shell) drawToasts(f *frame.Frame) {
	th := f.Theme
	y := f.H - 3
	for _, t := range slices.Backward(s.toasts) {
		lines := canvas.Wrap(t.Text, 46)
		w := 0
		for _, l := range lines {
			w = max(w, canvas.Width(l))
		}
		w += 4
		age := s.now - t.born
		slide := f.EaseFrom(fmt.Sprintf("toast/%.3f", t.born), float64(w+4), map[bool]float64{true: 0, false: float64(w + 4)}[age < toastLife-0.4], &motion.Bouncy)
		col, mark := th.Accent, icon.Info
		if t.Bad {
			col, mark = th.Bad, icon.Failed
		}
		y -= len(lines)
		r := canvas.Rect{X: f.W - w - 2 + int(slide), Y: y, W: w + 1, H: len(lines)}
		g := f.Sub(r)
		g.Clear(canvas.Mix(th.BG, th.Raise, 0.9))
		for k, l := range lines {
			g.Put(0, k, '▌', col)
			g.Text(3, k, l, th.Bright)
		}
		g.Put(1, 0, mark, col)
		y--
	}
}
