package schematic

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	s.now = f.Now
	r := f.Bounds()
	head, r := r.CutTop(2)
	s.crumbs(f.Sub(head))
	var side canvas.Rect
	if f.W >= 112 {
		side, r = r.CutRight(40)
		_, r = r.CutRight(2)
	} else {
		side, r = r.CutBottom(min(9, r.H/3))
	}
	if s.lens == journeys {
		var band canvas.Rect
		band, r = r.CutBottom(4)
		s.drawJourney(f.Sub(band))
	}
	if f.H > 26 { // on a small screen the map needs the room
		var foot canvas.Rect
		foot, r = r.CutBottom(2)
		s.legend(f.Sub(foot))
	}
	s.sheet.Draw(f.Sub(r), s.options(f))
	s.inspect(f.Sub(side))
}

func (s *Screen) options(f *frame.Frame) sheet.Options {
	o := sheet.Options{
		Selected: s.selected, Labels: true, Standing: s.standing,
		Pick: func(id string) tea.Msg { return pickStation{id} },
		Zone: func(z stack.Zone) tea.Msg {
			if m := s.atlas.Of(z.Repo); m != nil && s.sheet.Map.ID == stack.RootMap {
				return pickMap{m.ID}
			}
			return nil
		},
		Badges: map[string]string{}, Agents: map[string]int{},
	}
	if s.pulls {
		for id, ps := range s.openPulls() {
			o.Badges[id] = fmt.Sprintf("⇅%d", len(ps))
		}
	}
	for _, a := range f.World.Agents {
		o.Agents[a.Station]++
	}
	m := s.sheet.Map
	switch s.lens {
	case blast:
		o.Lit = map[string]float64{}
		for id, d := range m.Downstream(s.selected) {
			o.Lit[id] = max(0.42, 1-0.14*float64(d)) // the further away, the fainter
		}
	case journeys:
		o.Lit = map[string]float64{}
		if js := s.here(); len(js) > 0 {
			for i, l := range js[s.journey].Legs {
				k := 0.5
				if i <= s.leg {
					k = 1
				}
				o.Lit[l.Station] = max(o.Lit[l.Station], k)
			}
		}
	case change:
		o.Lit = map[string]float64{}
		for id, n := range s.touched {
			if _, ok := m.Stop(id); !ok {
				continue
			}
			for d, far := range m.Downstream(id) {
				o.Lit[d] = max(o.Lit[d], max(0.3, 0.7-0.15*float64(far)))
			}
			o.Badges[id] = fmt.Sprintf("+%d", n)
		}
		for id := range o.Badges {
			o.Lit[id] = 1
		}
	case plain:
		if s.route != "" {
			o.Lit = map[string]float64{}
			for _, sec := range m.Sections {
				if sec.Line == s.route {
					o.Lit[sec.From], o.Lit[sec.To] = 1, 1
				}
			}
		}
	}
	return o
}

func (s *Screen) crumbs(f *frame.Frame) {
	th := f.Theme
	x := 0
	line := s.atlas.Lineage(s.sheet.Map.ID)
	for i, m := range line {
		last := i == len(line)-1
		id := "map/crumb/" + m.ID
		col, a := th.Dim, canvas.Attr(0)
		if last {
			col, a = th.Bright, canvas.Bold
		} else if f.Hot(id) {
			col = th.Accent
		}
		if i > 0 {
			x = f.Text(x, 0, " › ", th.Line)
		}
		from := x
		x = f.TextAttr(x, 0, m.Title, col, a)
		if !last {
			f.Hit(canvas.Rect{X: from, W: x - from, H: 1}, id, pickMap{m.ID})
		}
	}
	word := s.sheet.Caption()
	if s.standing != "" {
		word = "ONLY " + strings.ToUpper(string(s.standing)) + "  " + word
	}
	f.TextRight(f.W, 0, word, th.Dim)
	what := ""
	switch s.lens {
	case blast:
		what = fmt.Sprintf("  %d stations depend on this one", len(s.sheet.Map.Downstream(s.selected))-1)
	case change:
		what = "  touched by " + s.title
	case plain, journeys:
	}
	f.Text(x, 0, canvas.Trunc(what, f.W-x-canvas.Width(word)-2), th.Accent)
	if s.lens != change {
		f.Text(0, 1, canvas.Trunc(s.sheet.Map.Summary, f.W), th.Dim)
	}
}

// legend names the lines of this map, in their colours.
func (s *Screen) legend(f *frame.Frame) {
	th := f.Theme
	seen := map[string]bool{}
	x := f.TextAttr(0, 0, "○", th.Bright, canvas.Bold)
	x = f.TextAttr(x, 0, "3", th.Good, canvas.Bold)
	x = f.Text(x+1, 0, "agents there", th.Dim) + 3
	y := 0
	for _, sec := range s.sheet.Map.Sections {
		if seen[sec.Line] {
			continue
		}
		seen[sec.Line] = true
		l := s.atlas.Line(sec.Line)
		w := canvas.Width(l.Name) + 5
		if x+w > f.W {
			x, y = 0, y+1
			if y >= f.H {
				return
			}
		}
		id := "map/line/" + l.ID
		col := th.Dim
		if f.Hot(id) || s.route == l.ID {
			col = th.Bright
		}
		f.Text(x, y, "━━", th.Route(l.Color))
		f.Text(x+3, y, l.Name, col)
		f.Hit(canvas.Rect{X: x, Y: y, W: w - 1, H: 1}, id, pickLine{l.ID})
		x += w
	}
}

func (s *Screen) drawJourney(f *frame.Frame) {
	th := f.Theme
	js := s.here()
	if len(js) == 0 {
		return
	}
	j := js[s.journey]
	if s.playing && f.Now-s.since > 2.8 {
		s.step(1)
	}
	g := kit.Panel{ID: "map/journey", Icon: icon.Map, Title: strings.ToUpper(j.Name), Right: fmt.Sprintf("%s  %d of %d", j.Group, s.journey+1, len(js)), Focus: true}.Draw(f, f.Bounds())
	n := len(j.Legs)
	gap := max(1, min(8, (g.W-2)/max(n-1, 1)))
	at := f.Ease("map/leg", float64(s.leg*gap), &motion.Snappy)
	for x := 0; x <= (n-1)*gap && x < g.W; x++ {
		col := th.Line
		if float64(x) <= at {
			col = th.Accent
		}
		mark := '━'
		if x%gap == 0 {
			mark = '○'
			if float64(x) <= at+0.5 {
				mark = '◉'
			}
		}
		g.Put(x, 0, mark, col)
	}
	leg := j.Legs[s.leg]
	name := leg.Station
	if st := s.atlas.Station(leg.Station); st != nil {
		name = st.Name
	}
	x := g.TextAttr(0, 1, name, th.Bright, canvas.Bold) + 2
	for i, l := range canvas.Wrap(leg.Note, max(g.W-x, 20)) {
		if i < 2 {
			g.Text(x, 1+i, l, th.Text)
		}
	}
}

// inspect says everything the atlas knows about the selected station.
func (s *Screen) inspect(f *frame.Frame) {
	th := f.Theme
	st := s.atlas.Station(s.selected)
	if st == nil {
		return
	}
	col := th.Bright
	if st.Repo != "" {
		col = th.Repo(st.Repo)
	}
	g := kit.Panel{ID: "map/station", Icon: icon.Place, Title: strings.ToUpper(st.Name), Color: col}.Draw(f, f.Bounds())
	type line struct {
		mark string
		s    string
		col  canvas.RGB
		mc   canvas.RGB
	}
	w := g.W - 3
	var out []line
	say := func(mark, text string, c, mc canvas.RGB) {
		for i, l := range canvas.Wrap(text, w-canvas.Width(mark)) {
			m := mark
			if i > 0 {
				m = strings.Repeat(" ", canvas.Width(mark))
			}
			out = append(out, line{m, l, c, mc})
		}
	}
	head := func(t string) {
		out = append(out, line{}, line{s: t, col: th.Dim})
	}
	if st.Repo != "" {
		say("", string(st.Repo), col, col)
	}
	what := st.Invariant
	if what == "" {
		what = "Work enters or leaves the map here."
	}
	say("", what, th.Text, th.Text)
	if st.Today != "" {
		head("TODAY")
		say("", st.Today, th.Text, th.Text)
	}
	if ps := s.openPulls()[st.ID]; s.pulls && len(ps) > 0 {
		head("OPEN PULL REQUESTS")
		for _, p := range ps {
			say("⇅ ", p, th.Text, th.Accent)
		}
	}
	var busy []string
	for _, a := range f.World.Agents {
		if a.Station == st.ID {
			busy = append(busy, string(a.ID)+" "+strings.ToLower(kit.Doing(a)))
		}
	}
	if len(busy) > 0 {
		head("AT WORK HERE")
		say("● ", strings.Join(busy, ", "), th.Text, th.Accent)
	}
	if len(st.Guarantees) > 0 {
		head("GUARANTEES")
		for _, x := range st.Guarantees {
			say("✓ ", x, th.Text, th.Good)
		}
	}
	if len(st.Assumptions) > 0 {
		head("ASSUMES")
		for _, x := range st.Assumptions {
			say("· ", x, th.Text, th.Dim)
		}
	}
	if len(st.Evidence) > 0 {
		head("EVIDENCE")
		for _, x := range st.Evidence {
			say("▪ ", strings.ToUpper(x.Status)+"  "+x.Title, th.Text, th.Accent)
		}
	}
	hands := func(title, mark string, other func(stack.Section) string) {
		var next []string
		for _, sec := range s.sheet.Map.Sections {
			if to := s.atlas.Station(other(sec)); to != nil {
				next = append(next, to.Name+" ("+string(sec.Kind)+", "+string(sec.Standing)+")")
			}
		}
		slices.Sort(next)
		if next = slices.Compact(next); len(next) > 0 {
			head(title)
			for _, x := range next {
				say(mark, x, th.Text, th.Accent)
			}
		}
	}
	hands("GETS WORK FROM", "← ", func(sec stack.Section) string {
		if sec.To == st.ID {
			return sec.From
		}
		return ""
	})
	hands("HANDS OVER TO", "→ ", func(sec stack.Section) string {
		if sec.From == st.ID {
			return sec.To
		}
		return ""
	})
	if inner := s.atlas.Inside(s.sheet.Map, st.ID); inner != nil {
		kit.Button(g, 0, g.H-1, "Open "+canvas.Trunc(inner.Title, g.W-14), "enter", "map/in", goIn{})
		g = g.Sub(canvas.Rect{W: g.W, H: g.H - 2})
	}
	first := s.info.View(g, len(out))
	for y := range g.H {
		if i := y + first; i < len(out) {
			x := g.TextAttr(0, y, out[i].mark, out[i].mc, canvas.Bold)
			g.Text(x, y, out[i].s, out[i].col)
		}
	}
}
