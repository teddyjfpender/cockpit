package board

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/desk"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// What really waits for the person, from GitHub and from their own agents: the reasons on
// the left, and what waits for one of them on the right.

// openGroup is the group selected, or nil if nothing waits.
func (s *Screen) openGroup(gs []desk.Group) *desk.Group {
	if len(gs) == 0 {
		return nil
	}
	i := max(slices.IndexFunc(gs, func(g desk.Group) bool { return g.Word == s.group }), 0)
	if gs[i].Word != s.group {
		s.group, s.work.Cursor = gs[i].Word, 0
	}
	s.groups.Cursor = i
	return &gs[i]
}

func (s *Screen) followGroup() {
	if gs := s.desk.Groups(); s.groups.Cursor < len(gs) && gs[s.groups.Cursor].Word != s.group {
		s.group, s.work.Cursor = gs[s.groups.Cursor].Word, 0
	}
}

func (s *Screen) workKey(k string) tea.Cmd {
	gs := s.desk.Groups()
	g := s.openGroup(gs)
	if g == nil || s.work.Key(k, len(g.Items)) {
		return nil
	}
	switch k {
	case "left", "h":
		s.groups.Key("up", len(gs))
		s.followGroup()
	case "right", "l":
		s.groups.Key("down", len(gs))
		s.followGroup()
	case "enter":
		return frame.Send(g.Items[min(s.work.Cursor, len(g.Items)-1)].Open)
	}
	return nil
}

func (s *Screen) wheelWork(p frame.Pointer) {
	gs := s.desk.Groups()
	g := s.openGroup(gs)
	switch {
	case g == nil:
	case p.X < groupW:
		s.groups.Wheel(p.DY, len(gs))
		s.followGroup()
	default:
		s.work.Wheel(p.DY, len(g.Items))
	}
}

// groupW is the width of the list of groups.
const groupW = 34

func (s *Screen) drawWork(f *frame.Frame) {
	th := f.Theme
	x := s.desk.Pill(f, 0, 0)
	word := "Reviews, checks and issues from GitHub, and what your agents ask"
	if !s.desk.Live() {
		word = "Sign in to GitHub or connect opencode, and your own work is here"
	}
	f.Text(x, 0, canvas.Trunc(word, f.W-x), th.Dim)
	_, r := f.Bounds().CutTop(2)
	gs := s.desk.Groups()
	open := s.openGroup(gs)
	switch {
	case !s.desk.Known() && s.desk.Err() != nil:
		kit.Empty(f.Sub(r), "It can't be read", s.desk.Err().Error())
		return
	case !s.desk.Known():
		kit.Shimmer(f.Sub(r), 8)
		return
	case open == nil:
		kit.Empty(f.Sub(r), "Nothing waits for you", "No review, no failing check, no question.")
		return
	}
	tall := 2
	left, right := r.CutLeft(groupW)
	if f.W < 90 {
		tall = 1
		left, right = r.CutTop(len(gs) + 1)
		_, right = right.CutTop(1)
	} else {
		_, right = right.CutLeft(3)
	}
	g := kit.Panel{ID: "board/groups", Title: "YOUR WORK", Icon: icon.Tasks, Right: s.desk.Count(), Color: th.Good}.Draw(f, left)
	s.groups.Draw(g, len(gs), tall, true, func(g *frame.Frame, i int, on bool) {
		a := canvas.Attr(0)
		if on {
			a = canvas.Bold
		}
		g.TextAttr(g.Icon(2, 0, gs[i].Icon, gs[i].Color(th)), 0, gs[i].Word, gs[i].Color(th), a)
		g.TextRight(g.W-1, 0, gs[i].Count(), th.Bright)
	})
	g = kit.Panel{ID: "board/work", Title: open.Word, Icon: open.Icon, Right: "newest first", Color: open.Color(th), Focus: true}.Draw(f, right)
	s.work.Draw(g, len(open.Items), 3, true, func(g *frame.Frame, i int, on bool) {
		x := &open.Items[i]
		col, a := th.Text, canvas.Attr(0)
		if on {
			col, a = th.Bright, canvas.Bold
		}
		g.TextAttr(2, 0, canvas.Trunc(x.Title, g.W-3), col, a)
		g.Text(2, 1, canvas.Trunc(x.Where, g.W-10), th.Dim)
		if !x.Since.IsZero() {
			g.TextRight(g.W-1, 1, kit.Ago(x.Since, g.Wall), th.Dim)
		}
	})
}
