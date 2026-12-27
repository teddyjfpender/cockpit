package crew

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

const listW = 46

// shown lists the providers that match what was typed.
func (s *Screen) shown() []model.Provider {
	return depot.Find(s.depot.Providers().Val, s.find.Value())
}

func (s *Screen) current() *model.Provider {
	ps := s.shown()
	if s.added != "" && slices.ContainsFunc(ps, func(p model.Provider) bool { return p.ID == s.added && p.Ready }) {
		s.provider, s.added, s.models.Cursor = s.added, "", 0
	}
	i := slices.IndexFunc(ps, func(p model.Provider) bool { return p.ID == s.provider })
	if i < 0 {
		if len(ps) == 0 {
			return nil
		}
		i = min(s.providers.Cursor, len(ps)-1)
		s.provider = ps[i].ID
	}
	s.providers.Cursor = i
	return &ps[i]
}

func (s *Screen) followProvider() {
	if ps := s.shown(); s.providers.Cursor < len(ps) && ps[s.providers.Cursor].ID != s.provider {
		s.provider = ps[s.providers.Cursor].ID
		s.models.Cursor = 0
	}
}

// typed handles a key while the user searches.
func (s *Screen) typed(m tea.KeyPressMsg) tea.Cmd {
	switch m.String() {
	case "esc":
		s.find.SetValue("")
		s.find.Blur()
		return nil
	case "enter", "down", "tab":
		s.find.Blur()
		return nil
	}
	var cmd tea.Cmd
	s.find, cmd = s.find.Update(m)
	s.provider, s.providers.Cursor, s.models.Cursor = "", 0, 0
	return cmd
}

func (s *Screen) modelKey(k string) tea.Cmd {
	p := s.current()
	switch k {
	case "/":
		s.inside = false
		return s.find.Focus()
	case "esc":
		if s.inside {
			s.inside = false
			return nil
		}
		s.find.SetValue("")
		return nil
	case "right", "l":
		s.inside = p != nil && len(p.Models) > 0
		return nil
	case "left", "h":
		s.inside = false
		return nil
	}
	if p == nil {
		return nil
	}
	if s.inside {
		if k == "enter" {
			return s.launch(frame.OnTask{})
		}
		s.models.Key(k, len(p.Models))
		return nil
	}
	switch k {
	case "enter":
		if p.Ready {
			s.inside = len(p.Models) > 0
			return nil
		}
		return s.signIn(*p)
	case "s":
		return s.signIn(*p)
	case "x":
		return s.signOut(*p)
	}
	if s.providers.Key(k, len(s.shown())) {
		s.followProvider()
	}
	return nil
}

func (s *Screen) drawModels(f *frame.Frame) {
	slot := s.depot.Providers()
	if !slot.Known {
		if slot.Err != nil {
			kit.Empty(f, "The providers can't be read", slot.Err.Error())
			return
		}
		kit.Shimmer(f, 8)
		return
	}
	p := s.current()
	left, right := f.Bounds().CutLeft(min(listW, f.W*2/5))
	if f.W < 90 {
		left, right = f.Bounds().CutTop(f.H * 2 / 5)
		_, right = right.CutTop(1)
	} else {
		_, right = right.CutLeft(3)
	}
	s.drawProviders(f.Sub(left))
	if p != nil {
		s.drawProvider(f.Sub(right), p)
	}
}

func (s *Screen) drawProviders(f *frame.Frame) {
	th := f.Theme
	ps := s.shown()
	g := kit.Panel{ID: "crew/providers", Title: "PROVIDERS", Icon: icon.Model, Right: strconv.Itoa(len(ps)), Focus: !s.inside}.Draw(f, f.Bounds())
	if s.find.Focused() || s.find.Value() != "" {
		kit.Dress(&s.find, th, g.W)
		g.Styled(0, 0, s.find.View(), th.Bright)
		_, r := g.Bounds().CutTop(1)
		g = g.Sub(r)
	}
	if len(ps) == 0 {
		g.Text(2, 0, "Nothing matches. a adds a provider of your own.", th.Dim)
		return
	}
	s.providers.Draw(g, len(ps), 2, !s.inside, func(g *frame.Frame, i int, on bool) {
		p := &ps[i]
		stop, col, name, a := '○', th.Line, th.Text, canvas.Attr(0)
		if p.Ready {
			stop, col = '◉', th.Good
		}
		if on {
			name, a = th.Bright, canvas.Bold
		}
		if p.Ready && g.Icons {
			stop = icon.Passed
		}
		g.Put(1, 0, stop, col)
		word, wcol := standing(p)
		g.TextAttr(3, 0, canvas.Trunc(p.Name, g.W-canvas.Width(word)-5), name, a)
		if wcol {
			g.TextRight(g.W-1, 0, word, th.Good)
		} else {
			g.TextRight(g.W-1, 0, word, th.Dim)
		}
		note := count(len(p.Models), "model")
		if p.Custom {
			note += ", your own"
		}
		g.Text(3, 1, canvas.Trunc(note, g.W-4), th.Dim)
	})
}

// standing says whether a provider can be used.
func standing(p *model.Provider) (word string, ready bool) {
	if p.Ready {
		return "READY", true
	}
	return "NOT SIGNED IN", false
}

// source says how a provider was set up.
func source(p *model.Provider) string {
	switch p.Source {
	case "env":
		return "a key in the environment (" + strings.Join(p.Env, " or ") + ")"
	case "config":
		return "your opencode settings"
	case "api":
		return "a key or login that opencode keeps"
	case "custom":
		return "opencode itself"
	}
	return "nothing yet"
}

func (s *Screen) drawProvider(f *frame.Frame, p *model.Provider) {
	th := f.Theme
	g := kit.Panel{ID: "crew/provider", Icon: icon.Key, Title: strings.ToUpper(p.Name), Right: p.ID, Focus: s.inside, Color: th.Accent}.Draw(f, f.Bounds())
	word, ready := standing(p)
	col := th.Warn
	if ready {
		col = th.Good
	}
	x := kit.Pill(g, 0, 0, word, col)
	how := "through " + source(p)
	if !ready {
		how = "with an API key"
		if len(p.Ways) > 0 {
			names := make([]string, len(p.Ways))
			for i, w := range p.Ways {
				names[i] = w.Label
			}
			how = "with: " + strings.Join(names, ", ")
		}
		how = "Sign in " + how
	}
	g.Text(x, 0, canvas.Trunc(how, g.W-x), th.Text)
	y := 1
	if p.URL != "" {
		x = g.Text(0, y, "address  ", th.Dim)
		g.Text(x, y, canvas.Trunc(p.URL, g.W-x), th.Text)
		y++
	}
	if w := s.depot.Signing; w != nil && w.Provider == p.ID {
		g.TextAttr(0, y, string(kit.Spin(f.Now))+" Say yes in your browser", th.Warn, canvas.Bold)
		y = kit.Paragraph(g, 0, y+1, min(g.W, 90), w.Page.Text, th.Text)
		y = kit.Paragraph(g, 0, y, min(g.W, 90), w.Page.URL, th.Dim)
	}
	y++
	x = 0
	if ready {
		x = kit.Button(g, x, y, "New run", "n", "crew/new", press{"n"}) + 1
		if p.Source != "env" && p.Source != "custom" {
			x = kit.Button(g, x, y, "Sign out", "x", "crew/out", press{"x"}) + 1
		}
	} else {
		x = kit.Button(g, x, y, "Sign in", "s", "crew/in", press{"s"}) + 1
	}
	kit.Button(g, x, y, "Add your own provider", "a", "crew/own", press{"a"})
	_, r := g.Bounds().CutTop(y + 2)
	s.drawTable(g.Sub(r), p)
}

// drawTable lists a provider's models with what decides between them.
func (s *Screen) drawTable(f *frame.Frame, p *model.Provider) {
	th := f.Theme
	if f.H < 2 {
		return
	}
	if len(p.Models) == 0 {
		kit.Paragraph(f, 0, 0, f.W, "It offers no models yet.", th.Dim)
		return
	}
	type column struct {
		title string
		w     int
		text  func(m *model.Model) string
	}
	price := func(v float64, m *model.Model) string {
		if !m.Priced {
			return "–"
		}
		return "$" + strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
	}
	tokens := func(n int) string {
		if n == 0 {
			return "–"
		}
		return kit.Num(n)
	}
	cols := []column{
		{"READS", 8, func(m *model.Model) string { return tokens(m.Context) }},
		{"WRITES", 8, func(m *model.Model) string { return tokens(m.Output) }},
		{"$ IN", 9, func(m *model.Model) string { return price(m.In, m) }},
		{"$ OUT", 9, func(m *model.Model) string { return price(m.Out, m) }},
	}
	can := f.W >= 96
	name := f.W - 3 // the scrollbar must not cover a digit
	for _, c := range cols {
		name -= c.w
	}
	if can {
		name -= 22
	}
	if name < 20 { // no room: the limits go first
		name += cols[0].w + cols[1].w
		cols = cols[2:]
	}
	head := func(f *frame.Frame, y int, first string, col canvas.RGB, text func(c column) string) int {
		f.Text(1, y, canvas.Trunc(first, name-2), col)
		x := name
		for _, c := range cols {
			x += c.w
			f.TextRight(x, y, text(c), col)
		}
		return x + 3
	}
	if x := head(f, 0, "MODEL", th.Dim, func(c column) string { return c.title }); can {
		f.Text(x, 0, "CAN", th.Dim)
	}
	_, r := f.Bounds().CutTop(1)
	low, r := r.CutBottom(1)
	f.Text(1, low.Y, canvas.Trunc("Prices are for a million tokens.", f.W-2), th.Dim)
	s.models.Draw(f.Sub(r), len(p.Models), 1, s.inside, func(g *frame.Frame, i int, on bool) {
		m := &p.Models[i]
		col := th.Text
		if on && s.inside {
			col = th.Bright
		}
		title := m.Name
		if title == "" {
			title = m.ID
		}
		if m.Status != "" && m.Status != "active" {
			title += " (" + m.Status + ")"
			col = th.Dim
		}
		x := head(g, 0, title, col, func(c column) string { return c.text(m) })
		if !can {
			return
		}
		for _, w := range []struct {
			word string
			on   bool
		}{{"think", m.Thinks}, {"tools", m.Tools}, {"see", m.Sees}} {
			if w.on {
				g.Text(x, 0, w.word, th.Good)
			}
			x += 6
		}
	})
}
