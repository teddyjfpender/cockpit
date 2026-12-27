// Package sheet draws a map of the atlas: zones, lines, stations and their names. It pans
// and zooms on springs. Nothing else on it moves: the atlas knows which handoffs exist, not
// when one happens, so a map must not look as if it did.
//
// Contract: a Sheet only draws and answers where things are. What is selected, lit or
// counted comes in through Options, so that the schematic, the start-up screen and the
// pull request view can share it.
package sheet

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Options says what to show on the map.
type Options struct {
	Selected string
	Lit      map[string]float64 // strength of each station; nil lights all alike
	Badges   map[string]string  // a short note beside a station
	Agents   map[string]int     // how many agents work at a station
	Labels   bool
	Quiet    bool    // no hits: the map is only a picture
	Reveal   float64 // how much of every line is drawn, 0 to 1
	Pick     func(station string) tea.Msg
	Open     map[stack.RepoID]int       // how much is under way in a repository, written beside its zone's name
	Zone     func(z stack.Zone) tea.Msg // for a click on its name; nil if there is nothing to open
	Standing stack.Standing             // show only this standing; empty for all
}

// Sheet is a camera over one map.
type Sheet struct {
	Atlas *stack.Atlas
	Map   *stack.Map

	x, y, zoom motion.Spring // the centre on the sheet, and pixels per unit
	placed     bool
	fit        float64
	sx, sy     float64 // how far the map is stretched to fill the view
	w, h       int
	wired      []bool   // cells with a line in them
	taken      []bool   // cells with a mark or a name in them
	routes     []course // one for each section of the map
	found      map[*stack.Map][]course
	skipped    map[string]bool // stations that a line can run past
}

// Open shows a map from the start.
func (s *Sheet) Open(m *stack.Map) {
	if s.found == nil {
		s.found = map[*stack.Map][]course{}
	}
	if s.found[m] == nil && m != nil {
		s.found[m] = routes(m)
	}
	s.Map, s.placed, s.routes, s.skipped = m, false, s.found[m], map[string]bool{}
	if m == nil {
		return
	}
	for _, sec := range m.Sections {
		if past := express(m, sec); past != "" {
			s.skipped[past] = true
		}
	}
}

// Fit moves the camera back until the whole map is in view.
func (s *Sheet) Fit() {
	s.x.Target, s.y.Target, s.zoom.Target = s.Map.Size.X/2, s.Map.Size.Y/2, s.fit
}

// Zoom changes the magnification around the centre.
func (s *Sheet) Zoom(factor float64) {
	s.zoom.Target = min(max(s.zoom.Target*factor, s.fit*0.8), max(s.fit*6, 0.9))
}

// Pan moves the camera by a part of the view.
func (s *Sheet) Pan(dx, dy float64) {
	z := max(s.zoom.Target, 0.01)
	s.x.Target = min(max(s.x.Target+dx*float64(s.w)/z/s.sx, 0), s.Map.Size.X)
	s.y.Target = min(max(s.y.Target+dy*float64(s.h)/z/s.sy, 0), s.Map.Size.Y)
}

// Drag moves the map along with the pointer, by cells.
func (s *Sheet) Drag(dx, dy int) {
	z := max(s.zoom.Target, 0.01)
	s.x.Target -= float64(dx*2) / z / s.sx
	s.y.Target -= float64(dy*4) / z / s.sy
}

// Show brings a station into view, closer than the whole map if near is set.
func (s *Sheet) Show(station string, near bool) {
	st, ok := s.Map.Stop(station)
	if !ok {
		return
	}
	if near {
		s.zoom.Target = max(s.zoom.Target, s.fit*2)
	}
	if s.zoom.Target <= s.fit*1.05 {
		return // everything is in view already
	}
	s.x.Target, s.y.Target = st.At.X, st.At.Y
}

// Near finds the closest station in a direction: dx and dy are -1, 0 or 1.
func (s *Sheet) Near(from string, dx, dy int) string {
	at, ok := s.Map.Stop(from)
	if !ok {
		if len(s.Map.Stops) > 0 {
			return s.Map.Stops[0].Station
		}
		return ""
	}
	best, cost := from, math.Inf(1)
	for _, st := range s.Map.Stops {
		vx, vy := st.At.X-at.At.X, st.At.Y-at.At.Y
		ahead := vx*float64(dx) + vy*float64(dy)
		aside := math.Abs(vx*float64(dy)) + math.Abs(vy*float64(dx))
		if ahead < 1 || aside > ahead*2.2 {
			continue
		}
		if c := ahead + aside*2.4; c < cost {
			best, cost = st.Station, c
		}
	}
	return best
}

func (s *Sheet) project(p stack.Point) (x, y float64) {
	return (p.X-s.x.Pos)*s.zoom.Pos*s.sx + float64(s.w)/2, (p.Y-s.y.Pos)*s.zoom.Pos*s.sy + float64(s.h)/2
}

// cell is the cell that a point falls in. Lines and stations both use it, so a line
// always runs through the middle of its stations.
func (s *Sheet) cell(p stack.Point) (x, y int) {
	px, py := s.project(p)
	return int(math.Floor(px / 2)), int(math.Floor(py / 4))
}

// Cell is where a station is drawn. ok is false if it is out of view.
func (s *Sheet) Cell(station string) (x, y int, ok bool) {
	st, ok := s.Map.Stop(station)
	if !ok {
		return 0, 0, false
	}
	x, y = s.cell(st.At)
	return x, y, x >= 0 && y >= 0 && x < s.w/2 && y < s.h/4
}

// margin is the empty edge around a map, in the map's own units.
const margin = 15

// hold keeps the camera over the map, so that no part of the view is wasted on what lies
// beyond its edge.
func (s *Sheet) hold() {
	keep := func(at, view, size float64) float64 {
		lo, hi := view/2-margin, size+margin-view/2
		if lo >= hi {
			return size / 2
		}
		return min(max(at, lo), hi)
	}
	z := max(s.zoom.Target, 0.01)
	s.x.Target = keep(s.x.Target, float64(s.w)/z/s.sx, s.Map.Size.X)
	s.y.Target = keep(s.y.Target, float64(s.h)/z/s.sy, s.Map.Size.Y)
}

func (s *Sheet) step(f *frame.Frame) {
	s.w, s.h = f.W*2, f.H*4
	// Distances on a transit map mean nothing, so it may stretch a little to fill the view.
	fx, fy := float64(s.w)/(s.Map.Size.X+2*margin), float64(s.h)/(s.Map.Size.Y+2*margin)
	fit := min(fx, fy)
	s.sx, s.sy = min(fx/fit, 1.8), min(fy/fit, 1.8)
	if !s.placed {
		s.fit, s.placed = fit, true
		s.Fit()
		s.x.Snap(s.x.Target)
		s.y.Snap(s.y.Target)
		s.zoom.Snap(fit)
	} else if fit != s.fit { // the window changed: keep the same relative zoom
		k := fit / s.fit
		s.fit = fit
		s.zoom.Pos, s.zoom.Target = s.zoom.Pos*k, s.zoom.Target*k
	}
	s.hold()
	if f.Motion == frame.Still {
		s.x.Snap(s.x.Target)
		s.y.Snap(s.y.Target)
		s.zoom.Snap(s.zoom.Target)
		return
	}
	s.x.Step(f.Dt)
	s.y.Step(f.Dt)
	s.zoom.Step(f.Dt)
}

// Close reports how far the view is zoomed in: 1 is the whole map.
func (s *Sheet) Close() float64 { return s.zoom.Pos / max(s.fit, 1e-9) }

// Draw draws the map over the whole frame.
func (s *Sheet) Draw(f *frame.Frame, o Options) {
	if s.Map == nil || f.W < 4 || f.H < 2 {
		return
	}
	fresh := !s.placed
	s.step(f)
	if fresh && f.H < 24 && o.Selected != "" { // too small to read whole: begin close by
		s.Show(o.Selected, true)
	}
	if o.Reveal == 0 {
		o.Reveal = 1
	}
	s.lines(f, o)
	s.taken = append(s.taken[:0], make([]bool, f.W*f.H)...)
	s.stops(f, o)
	if o.Labels && o.Reveal >= 1 {
		s.zones(f, o)
		s.labels(f, o)
	}
}

// zones writes the zones' names along their upper edges, where no line runs, and shades
// what each covers. A zone whose name finds no room is left out: a box that doesn't say
// what it is only raises questions.
func (s *Sheet) zones(f *frame.Frame, o Options) {
	th := f.Theme
	for i, z := range s.Map.Zones {
		x0, y0 := s.project(z.Label)
		right := f.W
		for _, p := range z.Outline {
			if x, _ := s.project(p); int(x/2) > int(x0/2) && int(x/2) < right {
				right = int(x / 2)
			}
		}
		title, count := z.Name, ""
		if n := o.Open[z.Repo]; n > 0 && z.Repo != "" {
			count = " " + strconv.Itoa(n)
		}
		w := canvas.Width(title + count)
		best, cost := canvas.Rect{}, math.Inf(1)
		for dy := range 2 {
			for x := max(int(x0/2), 0); x+w <= right; x++ {
				r := canvas.Rect{X: x, Y: max(int(y0/4), 0) + dy, W: w, H: 1}
				c, free := s.crowd(f, r)
				if c = c*20 + float64(dy*6+x-int(x0/2)); free && c < cost {
					best, cost = r, c
				}
			}
		}
		if best.W == 0 || cost > 70 {
			continue
		}
		name, col, k := th.Dim, th.Raise, 0.3
		if z.Repo != "" {
			name, col, k = canvas.Mix(th.Dim, th.Repo(z.Repo), 0.75), canvas.Mix(th.Raise, th.Repo(z.Repo), 0.16), 0.32
		} else if i%2 == 1 {
			k = 0.14
		}
		s.shade(f, z.Outline, col, k)
		attr := canvas.Bold
		if o.Zone != nil {
			if msg := o.Zone(z); msg != nil {
				id := "map/zone/" + z.Name
				if f.Hot(id) {
					name, attr = th.Bright, attr|canvas.Underline
				}
				f.Hit(best, id, msg)
			}
		}
		x := f.TextAttr(best.X, best.Y, title, name, attr)
		f.TextAttr(x, best.Y, count, th.Bright, canvas.Bold)
		s.take(f, best)
	}
}

// shade tints the cells whose middle lies inside an outline.
func (s *Sheet) shade(f *frame.Frame, outline []stack.Point, col canvas.RGB, k float64) {
	for y := range f.H {
		at := float64(y*4 + 2)
		for x := range f.W {
			in := false
			for i, p := range outline {
				q := outline[(i+1)%len(outline)]
				px, py := s.project(p)
				qx, qy := s.project(q)
				if (py > at) != (qy > at) && float64(x*2+1) < px+(at-py)/(qy-py)*(qx-px) {
					in = !in
				}
			}
			if in {
				f.Tint(canvas.Rect{X: x, Y: y, W: 1, H: 1}, col, k)
			}
		}
	}
}

func (s *Sheet) take(f *frame.Frame, r canvas.Rect) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X - 2; x <= r.X+r.W+1; x++ { // two cells, or neighbours read as one name
			if x >= 0 && x < f.W && y >= 0 && y < f.H {
				s.taken[y*f.W+x] = true
			}
		}
	}
}

func (s *Sheet) stops(f *frame.Frame, o Options) {
	th := f.Theme
	lines := map[string]map[string]bool{}
	for _, sec := range s.Map.Sections {
		for _, id := range []string{sec.From, sec.To} {
			if lines[id] == nil {
				lines[id] = map[string]bool{}
			}
			lines[id][sec.Line] = true
		}
	}
	for i, st := range s.Map.Stops {
		x, y, ok := s.Cell(st.Station)
		if !ok || o.Reveal < 1 && motion.Hash(i, 5) > o.Reveal*1.2 {
			continue
		}
		info := s.Atlas.Station(st.Station)
		mark := '○'
		switch {
		case info != nil && info.Port:
			mark = '◇'
		case st.Map != "":
			mark = '◎' // there is a map inside
		case len(lines[st.Station]) > 1:
			mark = '◉'
		}
		col, attr := th.Bright, canvas.Bold
		if o.Lit != nil && st.Station != o.Selected {
			col, attr = canvas.Mix(th.Line, th.Bright, o.Lit[st.Station]), 0
		}
		if st.Station == o.Selected {
			mark, col = '●', th.Accent
		}
		f.TextAttr(x, y, string(mark), col, attr)
		s.taken[y*f.W+x] = true
		b, bcol := badge(o, st.Station), th.Accent
		if o.Badges[st.Station] == "" {
			bcol = canvas.Mix(th.Line, th.Good, max(litOf(o, st.Station), 0.4))
		}
		if b != "" && x+1 < f.W {
			end := f.TextAttr(x+1, y, b, bcol, canvas.Bold)
			for k := x; k < min(end, f.W); k++ {
				s.taken[y*f.W+k] = true
			}
		}
		if !o.Quiet && o.Pick != nil {
			f.Hit(canvas.Rect{X: x - 1, Y: y, W: 3, H: 1}, "stop/"+st.Station, o.Pick(st.Station))
		}
	}
}

// badge is what is written right beside a station: a note, or how many agents are there.
func badge(o Options, station string) string {
	if b := o.Badges[station]; b != "" {
		return b
	}
	if n := o.Agents[station]; n > 0 {
		return strconv.Itoa(n)
	}
	return ""
}

func litOf(o Options, station string) float64 {
	if o.Lit == nil {
		return 1
	}
	return min(o.Lit[station], 1)
}

func (s *Sheet) labels(f *frame.Frame, o Options) {
	first := func(id string) bool { return id == o.Selected || f.Hot("stop/"+id) }
	for pass := range 2 {
		for _, st := range s.Map.Stops {
			if first(st.Station) == (pass == 0) {
				s.label(f, o, st, pass == 0)
			}
		}
	}
}

// label finds the place for a name that covers the fewest lines and no other name. A
// name that fits nowhere is left out: zooming in makes room for it.
func (s *Sheet) label(f *frame.Frame, o Options, st stack.Stop, strong bool) {
	info := s.Atlas.Station(st.Station)
	x, y, ok := s.Cell(st.Station)
	if !ok || info == nil {
		return
	}
	th := f.Theme
	col, attr := th.Text, canvas.Attr(0)
	if o.Lit != nil {
		col = canvas.Mix(th.Line, th.Text, o.Lit[st.Station])
	}
	if strong {
		col, attr = th.Bright, canvas.Bold
	}
	type spot struct {
		lines []string
		r     canvas.Rect
	}
	var best spot
	cost := math.Inf(1)
	name, long := info.Name, 0
	if s.skipped[st.Station] {
		name += " (optional)"
	}
	for word := range strings.FieldsSeq(name) {
		long = max(long, canvas.Width(word))
	}
	for k, wide := range []int{12, 18, 28} {
		ls := canvas.Wrap(name, max(wide, long)) // never break a word
		w := 0
		for _, l := range ls {
			w = max(w, canvas.Width(l))
		}
		for _, at := range sides(x, y, w, len(ls), canvas.Width(badge(o, st.Station))) {
			r := canvas.Rect{X: at.x, Y: at.y, W: w, H: len(ls)}
			c, free := s.crowd(f, r)
			if !free && !strong {
				continue
			}
			if !free {
				c += 200
			}
			if at.name != st.Label {
				c += 2.2
			}
			if c += float64(k) * 0.6; c < cost {
				best, cost = spot{ls, r}, c
			}
		}
	}
	if best.lines == nil || cost > 26 && !strong {
		return
	}
	for i, l := range best.lines {
		lx := best.r.X
		switch {
		case lx+best.r.W <= x: // to the left: end at the station
			lx += best.r.W - canvas.Width(l)
		case lx <= x: // above or below: centre
			lx += (best.r.W - canvas.Width(l)) / 2
		}
		for k := range canvas.Width(l) { // clear what the name covers
			f.Set(lx+k, best.r.Y+i, canvas.Cell{Bg: f.At(lx+k, best.r.Y+i).Bg})
		}
		if st.Station == o.Selected {
			for k := range canvas.Width(l) {
				f.Set(lx+k, best.r.Y+i, canvas.Cell{Bg: th.Accent})
			}
			col = th.Ink
		}
		f.TextAttr(lx, best.r.Y+i, l, col, attr)
	}
	s.take(f, best.r)
	if !o.Quiet && o.Pick != nil {
		f.Hit(best.r, "stop/"+st.Station, o.Pick(st.Station))
	}
}

// side is one place for a name.
type side struct {
	name string
	x, y int
}

// sides lists where a w by h name can go around the station at (x, y), which has a badge
// gap cells wide. The order is
// fixed, so that a tie is always settled the same way and names don't flicker.
func sides(x, y, w, h, gap int) [8]side {
	mid := x - w/2
	return [8]side{
		{"n", mid, y - h},
		{"s", mid, y + 1},
		{"e", x + 2 + gap, y - h/2},
		{"w", x - w - 1, y - h/2},
		{"ne", x + 1, y - h},
		{"nw", x - w, y - h},
		{"se", x + 1, y + 1},
		{"sw", x - w, y + 1},
	}
}

// crowd counts the lines a name would cover. free is false if it hits another name.
func (s *Sheet) crowd(f *frame.Frame, r canvas.Rect) (cost float64, free bool) {
	if r.X < 0 || r.Y < 0 || r.X+r.W > f.W || r.Y+r.H > f.H {
		return 0, false
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if s.taken[y*f.W+x] {
				return 0, false
			}
			if s.wired[y*f.W+x] {
				cost++
			}
		}
	}
	return cost, true
}

// Caption describes the view for a panel's heading.
func (s *Sheet) Caption() string {
	return fmt.Sprintf("%d STATIONS  %.1f×", len(s.Map.Stops), s.Close())
}
