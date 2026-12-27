package crew

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// An agent that asks for leave may be about to do something that can't be undone. So an
// answer is only ever about the question that the user has had in front of them, to its end.

// settle is how long, in seconds, a question has to be in view before a key can answer it.
// Without it, a key pressed twice answers a question that nobody has read.
const settle = 0.35

// asker is the question in view.
type asker struct {
	id      string
	choice  int // the answer selected, or -1
	page    kit.Scroll
	short   bool    // all of it fits
	read    bool    // its end has been in view
	since   float64 // when it came into view
	pressed float64 // when a key last tried to answer
	now     float64
}

// show makes an ask the one in view.
func (q *asker) show(id string, now float64) {
	if q.id != id {
		*q = asker{id: id, choice: -1, page: kit.Scroll{ID: "crew/ask/" + id}, since: now, pressed: q.pressed}
	}
	q.now = now
}

// early reports whether a key comes too soon to be an answer.
func (q *asker) early(id string) bool {
	soon := q.id != id || q.now-q.since < settle || q.now-q.pressed < settle
	q.pressed = q.now
	return soon
}

type pickChoice struct {
	ask string
	to  int
}

// asking is what the open run waits for, or nil.
func (s *Screen) asking() *model.Ask {
	if as := s.depot.Asks(s.run); len(as) > 0 {
		return &as[0]
	}
	return nil
}

// chosen is the answer selected. Until the user chooses, it is the last one: no.
func (s *Screen) chosen(a *model.Ask) int {
	n := len(a.Questions[0].Options)
	if s.asker.id != a.ID || s.asker.choice < 0 || s.asker.choice >= n {
		return n - 1
	}
	return s.asker.choice
}

// answer opens a form for a question, or gives the answer selected.
func (s *Screen) answer() tea.Cmd {
	a := s.asking()
	switch {
	case a == nil:
		return nil
	case a.Leave:
		return s.answerWith(s.chosen(a))
	case s.sampled():
		return frame.Complain(port.ErrSample)
	}
	return s.answerForm(*a)
}

// answerWith gives or refuses leave.
func (s *Screen) answerWith(choice int) tea.Cmd {
	a := s.asking()
	switch {
	case a == nil || !a.Leave || choice < 0 || choice >= len(a.Questions[0].Options):
		return nil
	case s.sampled():
		return frame.Complain(port.ErrSample)
	case s.asker.early(a.ID):
		return nil
	}
	v := a.Questions[0].Options[choice].Value
	if v != model.Reject && !s.asker.read {
		return frame.Say("Read it to the end first: pgdown shows more")
	}
	return s.depot.Answer(*a, [][]string{{v}})
}

// drawAsk draws what an agent waits for. If it is long, it scrolls.
func (s *Screen) drawAsk(f *frame.Frame, a *model.Ask, rows []func(f *frame.Frame, y int)) {
	th := f.Theme
	q := &s.asker
	q.show(a.ID, f.Now)
	f.Clear(canvas.Mix(th.BG, th.Warn, 0.07))
	for i := range f.H {
		f.Put(0, i, '▌', th.Warn)
	}
	body := f
	q.short = len(rows) <= f.H
	if !q.short && f.H > 1 {
		body = f.Sub(canvas.Rect{W: f.W, H: f.H - 1})
		f.Text(2, f.H-1, "pgdown shows more, pgup goes back", th.Bad) // on the left: notices come up on the right
	}
	first := q.page.View(body, len(rows))
	for i, row := range rows[first:min(first+body.H, len(rows))] {
		row(body, i)
	}
	q.read = q.read || first+body.H >= len(rows)
}

// seen makes characters visible that would hide something from the user.
func seen(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && (canvas.RuneWidth(r) == 0 || !unicode.IsPrint(r)) {
			return '�'
		}
		return r
	}, strings.ReplaceAll(s, "\t", "    "))
}

// askRows lays out what an agent waits for. What it wants to do is shown in full.
func (s *Screen) askRows(f *frame.Frame, a *model.Ask) []func(f *frame.Frame, y int) {
	th := f.Theme
	var rows []func(f *frame.Frame, y int)
	say := func(text string, col canvas.RGB, at canvas.Attr) {
		for para := range strings.SplitSeq(seen(text), "\n") {
			for _, l := range canvas.Wrap(para, f.W-4) {
				rows = append(rows, func(f *frame.Frame, y int) { f.TextAttr(2, y, l, col, at) })
			}
		}
	}
	for _, q := range a.Questions {
		say(q.Text, th.Bright, canvas.Bold)
		for _, d := range q.Detail {
			say(d, th.Warn, 0)
		}
		if a.Leave {
			for i, o := range q.Options {
				rows = append(rows, func(f *frame.Frame, y int) {
					id := fmt.Sprintf("crew/choice/%d", i)
					mark, col := '○', th.Text
					if s.chosen(a) == i {
						mark, col = '◉', th.Bright
					}
					if f.Hot(id) {
						col = th.Accent
					}
					f.Put(2, y, mark, th.Accent)
					x := f.Text(4, y, seen(o.Label), col) + 2
					f.Text(x, y, canvas.Trunc(seen(o.Hint), f.W-x), th.Dim)
					f.Hit(canvas.Rect{Y: y, W: f.W, H: 1}, id, pickChoice{a.ID, i})
				})
			}
			continue
		}
		for _, o := range q.Options {
			say("· "+o.Label, th.Text, 0)
		}
	}
	word := "←→ and enter answer, y allows it once, N refuses"
	if !a.Leave {
		word = "enter answers"
	}
	rows = append(rows, func(f *frame.Frame, y int) { f.Text(2, y, canvas.Trunc(word, f.W-3), th.Dim) })
	return rows
}
