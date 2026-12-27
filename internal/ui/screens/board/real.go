package board

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// With real work there are no leads. The cockpit groups what waits by its own rules, and
// says on which facts a recommendation rests. Answers do things on GitHub, or start real
// agents, and ask before that.

func (s *Screen) realKeys() []key.Binding {
	switch s.view {
	case requests:
		return []key.Binding{kit.Bind("↑↓", "pull request"), kit.Bind("enter", "open"), kit.Bind("b", "its decision"), kit.Bind("tab", "activity, decisions")}
	case talk:
		return []key.Binding{kit.Bind("↑↓", "event"), kit.Bind("enter", "open"), kit.Bind("tab", "decisions, your work")}
	case forYou, yours, views:
	}
	return []key.Binding{
		kit.Bind("↑↓", "decision"), kit.Bind("←→", "option"), kit.Bind("enter", "go with it"), kit.Bind("c", "discuss with an agent"),
		kit.Bind("u", "bring back"), kit.Bind("m", "on the map"), kit.Bind("tab", "your work, pull requests, activity"),
	}
}

// from names who stands behind a brief.
func (s *Screen) from(b *brief.Brief) string {
	if b.Lead != "" {
		return string(b.Lead)
	}
	return string(b.Team)
}

func things(b *brief.Brief) string {
	what := "workflow"
	if len(b.Requests) > 0 && b.Requests[0].Pull > 0 {
		what = "pull request"
	}
	return kit.Many(len(b.Requests), false, what)
}

func (s *Screen) realProps(f *frame.Frame, b *brief.Brief, y int) {
	th := f.Theme
	for _, p := range []struct {
		name string
		r    rune
		word string
	}{{"Where", icon.Stack, string(b.Team)}, {"About", icon.PullOpen, things(b)}, {"Changed", icon.Calendar, kit.Short(f.World.Clock-b.At) + " ago"}, {"On map", icon.Place, b.Station}} {
		if p.word != "" {
			f.Text(f.Icon(0, y, p.r, th.Dim), y, p.name, th.Dim)
			f.Text(11, y, canvas.Trunc(p.word, f.W-11), th.Text)
			y++
		}
	}
	y++
	for _, l := range canvas.Wrap("Written by the cockpit's rules from what GitHub reports. No model was asked. Nothing is merged or started without a last question.", f.W) {
		if y < f.H {
			f.Text(0, y, l, th.Dim)
			y++
		}
	}
}

// realKey handles the keys that mean something else for real work.
func (s *Screen) realKey(k string) (tea.Cmd, bool) {
	if s.view != requests || s.asks.Cursor >= len(s.single) {
		return nil, false
	}
	q := s.single[s.asks.Cursor]
	switch k {
	case "enter", "a":
		return openPull(q), true
	case "b":
		s.show(forYou)
		s.openBrief(q.Brief)
		return nil, true
	case "y", "n":
		return nil, true
	}
	return nil, false
}

func openPull(q *brief.Request) tea.Cmd {
	return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: q.Ref, Pull: q.Pull}})
}

func (s *Screen) drawPulls(f *frame.Frame) {
	th := f.Theme
	g := kit.Panel{ID: "board/requests", Title: "WAITS FOR SOMEBODY", Icon: icon.PullOpen, Focus: true}.Draw(f, f.Bounds())
	if len(s.single) == 0 && kit.Unread(g) {
		return
	}
	if len(s.single) == 0 {
		kit.Empty(g, "Nothing waits", "Pull requests that need a decision show up here.")
		return
	}
	s.asks.Draw(g, len(s.single), 1, true, func(g *frame.Frame, i int, on bool) {
		q := s.single[i]
		col, a := th.Text, canvas.Attr(0)
		if on {
			col, a = th.Bright, canvas.Bold
		}
		g.Text(2, 0, canvas.Trunc(string(q.Team)+" "+string(q.From), 22), kit.TeamColor(g, q.Team))
		g.TextAttr(26, 0, canvas.Trunc(q.Body, g.W-34), col, a)
		g.TextRight(g.W-1, 0, kit.Short(f.World.Clock-q.At), th.Dim)
	})
}

func (s *Screen) eventKey(k string) tea.Cmd {
	switch k {
	case "up", "k":
		s.move(-1)
	case "down", "j":
		s.move(1)
	case "pgup":
		s.move(-10)
	case "pgdown":
		s.move(10)
	case "end", "G", "esc":
		s.selected = 0
	case "enter":
		if m := s.message(); m != nil && m.Pull > 0 {
			return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: m.Ref, Pull: m.Pull}})
		} else if m != nil && m.Run != 0 {
			return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: m.Ref, Run: forge.Run{ID: m.Run, Ref: m.Ref}}})
		} else if m != nil {
			return frame.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: m.Ref}})
		}
	}
	return nil
}

var happened = map[board.Kind]string{board.Claim: "OPENED", board.Merge: "MERGED", board.Note: "CLOSED", board.Alert: "FAILED"}

// drawEvents draws what has happened in the stack, the newest at the foot.
func (s *Screen) drawEvents(f *frame.Frame) {
	th := f.Theme
	s.shown = append(s.shown[:0], f.World.Messages...)
	g := kit.Panel{ID: "board/feed", Icon: icon.Discuss, Title: "WHAT HAPPENED", Right: "from GitHub", Focus: true}.Draw(f, f.Bounds())
	if len(s.shown) == 0 {
		kit.Empty(g, "Nothing yet", "Pull requests and failed workflows of the stack show up here.")
		return
	}
	at := s.index()
	last := len(s.shown) - 1
	if s.selected != 0 {
		last = min(max(at+3, g.H-1), last)
	}
	for i, y := last, g.H-1; i >= 0 && y >= 0; i, y = i-1, y-1 {
		m := s.shown[i]
		id := fmt.Sprintf("board/event/%d", m.ID)
		r := canvas.Rect{Y: y, W: g.W, H: 1}
		col := th.Text
		if s.selected == m.ID {
			g.Tint(r, th.Raise, 1)
			col = th.Bright
		} else if g.Hot(id) {
			g.Tint(r, th.Raise, 0.5)
		}
		g.TextRight(6, y, kit.Short(f.World.Clock-m.At), th.Dim)
		g.Text(8, y, happened[m.Kind], kindColor(th, m.Kind))
		g.Text(16, y, canvas.Trunc(m.Channel, 15), kit.TeamColor(g, brief.TeamID(m.Channel)))
		x := g.Text(32, y, canvas.Trunc(m.From, 18), th.Dim)
		g.Text(max(x+1, 51), y, canvas.Trunc(strings.TrimSpace(m.Body), g.W-max(x+1, 51)), col)
		g.Hit(r, id, pickMessage{m.ID})
	}
}
