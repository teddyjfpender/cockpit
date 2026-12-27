package crew

import (
	"fmt"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// log is what happened in a run, as rows that scroll. It stays at the end while new rows
// arrive, unless the user has scrolled up.
type log struct {
	scroll kit.Scroll
	follow bool
	rows   []func(f *frame.Frame, y int)
	of     string // what the rows were made from
	marks  map[string]*kit.Markdown
	height int
}

func (l *log) reset() {
	l.follow, l.of, l.rows, l.marks = true, "", nil, map[string]*kit.Markdown{}
}

func (l *log) key(k string) {
	l.scroll.Key(k)
	l.follow = l.scroll.Top >= len(l.rows)-l.height
}

func (l *log) wheel(steps int) {
	l.scroll.Wheel(steps)
	l.follow = l.scroll.Top >= len(l.rows)-l.height
}

func (s *Screen) drawLog(f *frame.Frame, r *model.Run) {
	slot := s.depot.Steps(r.ID)
	if !slot.Known {
		if slot.Err != nil {
			kit.Paragraph(f, 0, 0, f.W, slot.Err.Error(), f.Theme.Bad)
			return
		}
		kit.Shimmer(f, 4)
		return
	}
	l := &s.log
	size := 0
	for i := range slot.Val {
		size += len(slot.Val[i].Text) + len(slot.Val[i].State)
	}
	if of := fmt.Sprint(r.ID, len(slot.Val), size, f.W, f.Theme.ID); of != l.of {
		l.of = of
		l.lay(f, slot.Val)
	}
	l.height = f.H
	if l.follow {
		l.scroll.Top = max(len(l.rows)-f.H, 0)
	}
	top := l.scroll.View(f, len(l.rows))
	for y := range min(f.H, len(l.rows)-top) {
		l.rows[top+y](f, y)
	}
}

// lay turns steps into rows.
func (l *log) lay(f *frame.Frame, steps []model.Step) {
	th := f.Theme
	l.rows = l.rows[:0]
	w := min(f.W-6, 110)
	add := func(row func(f *frame.Frame, y int)) { l.rows = append(l.rows, row) }
	text := func(s string, mark rune, col, ink canvas.RGB) {
		for i, line := range canvas.Wrap(s, w) {
			add(func(f *frame.Frame, y int) {
				if i == 0 {
					f.Put(0, y, mark, col)
				}
				f.Text(2, y, line, ink)
			})
		}
	}
	gap := func() {
		if len(l.rows) > 0 {
			add(func(*frame.Frame, int) {})
		}
	}
	for i := range steps {
		x := &steps[i]
		if x.Kind != model.Used && strings.TrimSpace(x.Text) == "" {
			continue
		}
		if x.Kind != model.Used || i > 0 && steps[i-1].Kind != model.Used {
			gap()
		}
		switch x.Kind {
		case model.Said:
			text(x.Text, icon.Person, th.Accent, th.Bright)
		case model.Thought:
			text(x.Text, icon.Idea, th.Dim, th.Dim)
		case model.Broke:
			text(x.Text, icon.Failed, th.Bad, th.Bad)
		case model.Spoke:
			m := l.marks[x.ID]
			if m == nil {
				m = &kit.Markdown{}
				l.marks[x.ID] = m
			}
			for i, line := range m.Lines(th, strings.TrimSpace(x.Text), w) {
				add(func(f *frame.Frame, y int) {
					if i == 0 {
						f.Put(0, y, icon.Agent, th.Good)
					}
					f.Styled(2, y, line, th.Text)
				})
			}
		case model.Used:
			col := map[string]canvas.RGB{"completed": th.Good, "error": th.Bad, "running": th.Warn}[x.State]
			mark, ok := map[string]rune{"completed": icon.Tools, "error": icon.Failed}[x.State]
			if col == (canvas.RGB{}) {
				col = th.Dim
			}
			first, _, _ := strings.Cut(x.Text, "\n")
			add(func(f *frame.Frame, y int) {
				m := mark
				if !ok {
					m = icon.Off
				}
				if x.State == "running" {
					m = kit.Spin(f.Now)
				}
				f.Put(0, y, m, col)
				at := f.TextAttr(2, y, x.Tool, th.Text, canvas.Bold) + 1
				f.Text(at, y, canvas.Trunc(first, w+2-at), th.Dim)
			})
		}
	}
}
