// Package schematic is the map of the stack: every repository, every handoff between
// them, and the maps inside the maps.
package schematic

import (
	"fmt"
	"math"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

// lens is a question the map can answer by dimming everything else.
type lens int

const (
	plain    lens = iota
	blast         // what depends on the selected station
	journeys      // how one piece of work travels
	change        // what a pull request touches
)

// Screen is the schematic.
type Screen struct {
	hub   *hub.Hub
	atlas *stack.Atlas
	sheet sheet.Sheet
	info  kit.Scroll

	selected string
	came     []string // stations we went in through, to come back to
	lens     lens
	standing stack.Standing
	route    string // a line picked out in the legend

	journey int
	leg     int
	since   float64
	playing bool

	touched map[string]int
	title   string
	pulls   bool
	now     float64
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen, showing the whole stack.
func New(h *hub.Hub, a *stack.Atlas) *Screen {
	s := &Screen{hub: h, atlas: a, sheet: sheet.Sheet{Atlas: a}, info: kit.Scroll{ID: "map/info"}}
	s.open(a.Map(stack.RootMap), "")
	return s
}

func (s *Screen) open(m *stack.Map, station string) {
	if m == nil {
		return
	}
	s.sheet.Open(m)
	s.selected, s.lens, s.journey, s.leg, s.route = station, plain, 0, 0, ""
	if _, ok := m.Stop(station); !ok && len(m.Stops) > 0 {
		s.selected = m.Stops[0].Station
	}
	s.info.Top = 0
}

func (s *Screen) choose(id string) {
	if id != s.selected {
		s.selected, s.info.Top = id, 0
		s.sheet.Show(id, false)
	}
}

// into opens the map inside the selected station.
func (s *Screen) into() tea.Cmd {
	m := s.atlas.Inside(s.sheet.Map, s.selected)
	if m == nil {
		return frame.Say("There is no map inside this station")
	}
	s.came = append(s.came, s.selected)
	s.open(m, s.selected) // it stays selected where the inner map shows it too
	return nil
}

// out goes back to the map around this one.
func (s *Screen) out() {
	if s.lens != plain || s.route != "" || s.standing != "" {
		s.lens, s.route, s.standing = plain, "", ""
		return
	}
	up := s.atlas.Map(s.sheet.Map.Parent)
	if up == nil {
		s.sheet.Fit()
		return
	}
	back := ""
	if n := len(s.came); n > 0 {
		back, s.came = s.came[n-1], s.came[:n-1]
	}
	if back == "" {
		for _, st := range up.Stops {
			if s.atlas.Inside(up, st.Station) == s.sheet.Map {
				back = st.Station
				break
			}
		}
	}
	s.open(up, back)
}

// beside goes to the next map of the same level.
func (s *Screen) beside(d int) tea.Cmd {
	m := s.atlas.Beside(s.sheet.Map, d)
	if m == s.sheet.Map {
		return frame.Say("There is no other map beside this one")
	}
	if n := len(s.came); n > 0 {
		s.came[n-1] = "" // the way out leads to another station now
	}
	s.open(m, "")
	return nil
}

// here lists the journeys on the open map.
func (s *Screen) here() []*stack.Journey {
	var out []*stack.Journey
	for i := range s.atlas.Journeys {
		if s.atlas.Journeys[i].Map == s.sheet.Map.ID {
			out = append(out, &s.atlas.Journeys[i])
		}
	}
	return out
}

func (s *Screen) travel(d int) {
	js := s.here()
	if len(js) == 0 {
		return
	}
	if s.lens == journeys {
		s.journey = (s.journey + d + len(js)) % len(js)
	}
	s.lens, s.leg, s.since, s.playing = journeys, 0, s.now, false
	s.choose(js[s.journey].Legs[0].Station)
}

func (s *Screen) step(d int) {
	js := s.here()
	if len(js) == 0 {
		return
	}
	n := len(js[s.journey].Legs)
	s.leg, s.since = (s.leg+d+n)%n, s.now
	s.choose(js[s.journey].Legs[s.leg].Station)
}

type (
	pickStation struct{ id string }
	pickMap     struct{ id string }
	pickLine    struct{ id string }
	pickLens    struct{ to lens }
	nextJourney struct{}
	goIn        struct{}
)

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case frame.Opened:
		s.arrive(m.Arg)
	case frame.Pointer:
		s.pointer(m)
	case pickStation:
		if m.id == s.selected {
			if s.atlas.Inside(s.sheet.Map, m.id) != nil {
				return s.into()
			}
		}
		s.choose(m.id)
	case pickMap:
		s.came = nil
		s.open(s.atlas.Map(m.id), "")
	case pickLine:
		if s.route == m.id {
			m.id = ""
		}
		s.route = m.id
	case pickLens:
		s.toggle(m.to)
	case nextJourney:
		s.travel(1)
	case goIn:
		return s.into()
	case tea.KeyPressMsg:
		return s.key(m.String())
	}
	if s.pulls {
		return s.wantPulls()
	}
	return nil
}

func (s *Screen) arrive(arg any) {
	a, ok := arg.(frame.OnMap)
	if !ok {
		return
	}
	m := s.atlas.Map(a.Map)
	if a.Station != "" {
		if ms := s.atlas.MapsOf(a.Station); m == nil && len(ms) > 0 {
			m = ms[0]
		}
	}
	s.came = nil
	s.open(m, a.Station)
	if len(a.Lit) > 0 {
		s.lens, s.touched, s.title = change, a.Lit, a.Title
		for _, st := range s.sheet.Map.Stops {
			if a.Lit[st.Station] > 0 {
				s.selected = st.Station
				break
			}
		}
	}
}

func (s *Screen) toggle(l lens) {
	if s.lens == l {
		l = plain
	}
	s.lens = l
}

func (s *Screen) pointer(p frame.Pointer) {
	switch p.Phase {
	case frame.Drag:
		s.sheet.Drag(p.DX, p.DY)
	case frame.Wheel:
		s.sheet.Zoom(math.Pow(1.18, float64(-p.DY)))
	case frame.Press, frame.Release, frame.Hover:
	}
}

func (s *Screen) key(k string) tea.Cmd {
	move := map[string][2]int{"up": {0, -1}, "k": {0, -1}, "down": {0, 1}, "j": {0, 1}, "left": {-1, 0}, "h": {-1, 0}, "right": {1, 0}, "l": {1, 0}}
	if d, ok := move[k]; ok {
		if s.lens == journeys && d[1] == 0 {
			s.playing = false
			s.step(d[0])
			return nil
		}
		s.choose(s.sheet.Near(s.selected, d[0], d[1]))
		return nil
	}
	switch k {
	case "enter":
		return s.into()
	case "esc", "backspace":
		s.out()
	case "]":
		return s.beside(1)
	case "[":
		return s.beside(-1)
	case "+", "=":
		s.sheet.Zoom(1.35)
		s.sheet.Show(s.selected, true)
	case "-":
		s.sheet.Zoom(1 / 1.35)
	case "0":
		s.sheet.Fit()
	case "tab":
		s.travel(1)
	case "shift+tab":
		s.travel(-1)
	case "p":
		if s.lens == journeys {
			s.playing = !s.playing
			s.since = s.now
		}
	case "b":
		s.toggle(blast)
	case "f":
		s.standing = map[stack.Standing]stack.Standing{"": stack.Current, stack.Current: stack.Optional, stack.Optional: stack.Planned, stack.Planned: ""}[s.standing]
	case "P":
		s.pulls = !s.pulls
		if s.pulls {
			return tea.Batch(frame.Say("Reading which stations the open pull requests touch"), s.wantPulls())
		}
	case "pgdown", "pgup":
		s.info.Key(k)
	case "g":
		if st := s.atlas.Station(s.selected); st != nil && st.Repo != "" {
			return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: s.hub.StackRef(st.Repo)}})
		}
	}
	return nil
}

// most is how many pull requests of one repository are looked at.
const most = 6

func (s *Screen) wantPulls() tea.Cmd {
	var cmds []tea.Cmd
	for _, r := range stack.Repos {
		ref := s.hub.StackRef(r.ID)
		if ref.IsZero() {
			continue
		}
		cmds = append(cmds, s.hub.WantPulls(ref, port.OnlyOpen))
		for i, p := range s.hub.Pulls(ref, port.OnlyOpen).Val {
			if i < most {
				cmds = append(cmds, s.hub.WantFiles(ref, p.Number, p.HeadSHA))
			}
		}
	}
	return tea.Batch(cmds...)
}

// open pull requests by station.
func (s *Screen) openPulls() map[string][]string {
	out := map[string][]string{}
	for _, r := range stack.Repos {
		ref := s.hub.StackRef(r.ID)
		for i, p := range s.hub.Pulls(ref, port.OnlyOpen).Val {
			if i >= most {
				break
			}
			files := s.hub.Files(ref, p.Number).Val.List
			paths := make([]string, 0, len(files))
			for _, f := range files {
				paths = append(paths, f.Path)
			}
			for st := range s.atlas.Touched(r.ID, paths) {
				out[st] = append(out[st], fmt.Sprintf("#%d %s", p.Number, p.Title))
			}
		}
	}
	return out
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return false }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	if s.lens == journeys {
		return []key.Binding{kit.Bind("←→", "step"), kit.Bind("p", "step by itself"), kit.Bind("tab", "next journey"), kit.Bind("esc", "leave the journey")}
	}
	return []key.Binding{
		kit.Bind("←↑↓→", "station"), kit.Bind("enter", "go inside"), kit.Bind("esc", "go out"), kit.Bind("[/]", "next map"), kit.Bind("tab", "journey"), kit.Bind("b", "what depends on it"),
		kit.Bind("+/-", "zoom"), kit.Bind("f", "standing"), kit.Bind("P", "open pull requests"), kit.Bind("g", "repository"), kit.Bind("0", "whole map"),
	}
}
