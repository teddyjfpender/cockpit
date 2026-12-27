package kit

import (
	"fmt"
	"math"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// List is a cursor and a scroll position over rows that somebody else draws. The
// highlight glides from row to row, and the rows scroll smoothly under it.
type List struct {
	ID     string // names its animations and hits
	Cursor int
	top    int
	seen   int // rows visible at the last draw
}

// Pick is sent when a row is clicked.
type Pick struct {
	List  string
	Index int
}

// Key moves the cursor if the key is a movement. It reports whether it was.
func (l *List) Key(k string, n int) bool {
	page := max(l.seen-1, 1)
	switch k {
	case "up", "k":
		l.Cursor--
	case "down", "j":
		l.Cursor++
	case "pgup", "ctrl+u":
		l.Cursor -= page
	case "pgdown", "ctrl+d":
		l.Cursor += page
	case "home", "g":
		l.Cursor = 0
	case "end", "G":
		l.Cursor = n - 1
	default:
		return false
	}
	l.Clamp(n)
	return true
}

// Clamp keeps the cursor on a row.
func (l *List) Clamp(n int) { l.Cursor = max(0, min(l.Cursor, n-1)) }

// Wheel moves the cursor by wheel steps.
func (l *List) Wheel(steps, n int) {
	l.Cursor += steps
	l.Clamp(n)
}

// Update handles a click on one of its rows. It reports whether that row was the one
// already selected, which screens treat as opening it.
func (l *List) Update(msg tea.Msg) (mine, again bool) {
	p, ok := msg.(Pick)
	if !ok || p.List != l.ID {
		return false, false
	}
	again = p.Index == l.Cursor
	l.Cursor = p.Index
	return true, again
}

// Draw draws n rows of the given height. row draws one of them into its own frame; on is
// true for the selected one.
func (l *List) Draw(f *frame.Frame, n, height int, focus bool, row func(g *frame.Frame, i int, on bool)) {
	l.Clamp(n)
	l.seen = max(f.H/height, 1)
	margin := min(2, (l.seen-1)/2)
	l.top = min(l.top, l.Cursor-margin)
	l.top = max(l.top, l.Cursor+margin-l.seen+1)
	l.top = max(0, min(l.top, n-l.seen))

	top := f.Ease(l.ID+"/top", float64(l.top*height), &motion.Smooth)
	shift := int(math.Round(top))
	wide := f.W
	if n > l.seen {
		wide -= 2
	}
	if n > 0 {
		at := f.Ease(l.ID+"/cursor", float64(l.Cursor*height), &motion.Snappy)
		glide(f.Sub(canvas.Rect{W: wide, H: f.H}), at-top, float64(height), focus)
	}
	for i := max(0, shift/height); i < n && i*height-shift < f.H; i++ {
		r := canvas.Rect{Y: i*height - shift, W: wide, H: height}
		id := fmt.Sprintf("%s/%d", l.ID, i)
		if i != l.Cursor && f.Hot(id) {
			f.Tint(r, f.Theme.Raise, 0.5)
		}
		f.Hit(clip(r, f.H), id, Pick{l.ID, i})
		row(f.Sub(r), i, i == l.Cursor)
	}
	Scrollbar(f.Sub(canvas.Rect{X: f.W - 1, W: 1, H: f.H}), top/float64(height), float64(l.seen), float64(n))
}

// clip keeps a hit from reaching out of a list's own area.
func clip(r canvas.Rect, h int) canvas.Rect {
	if r.Y < 0 {
		r.H, r.Y = r.H+r.Y, 0
	}
	r.H = min(r.H, h-r.Y)
	return r
}

// glide draws the highlight at a fractional row: a cell half covered is half lit.
func glide(f *frame.Frame, y, h float64, focus bool) {
	th := f.Theme
	for row := range f.H {
		k := min(float64(row+1), y+h) - max(float64(row), y)
		if k <= 0 {
			continue
		}
		f.Tint(canvas.Rect{Y: row, W: f.W, H: 1}, th.Raise, min(k, 1))
		if focus {
			c := f.At(0, row)
			c.R, c.Fg = '▎', canvas.Mix(c.Bg, th.Accent, min(k, 1))
			f.Set(0, row, c)
		}
	}
}

// Scrollbar draws a thumb with a precision of an eighth of a cell. It draws nothing if
// everything fits.
func Scrollbar(f *frame.Frame, top, seen, n float64) {
	if n <= seen || f.H == 0 {
		return
	}
	th := f.Theme
	size := max(seen/n*float64(f.H), 1)
	at := motion.Clamp(top/(n-seen)) * (float64(f.H) - size)
	for y := range f.H {
		k := min(float64(y+1), at+size) - max(float64(y), at)
		f.Put(0, y, '│', canvas.Mix(th.Line, th.BG, 0.4))
		if k > 0.05 {
			f.Put(0, y, '┃', canvas.Mix(th.Line, th.Dim, min(k, 1)))
		}
	}
}

// Scroll is a scroll position over free-form content.
type Scroll struct {
	ID   string
	Top  int
	max  int
	seen int
}

// Key scrolls if the key is a movement. It reports whether it was.
func (s *Scroll) Key(k string) bool {
	switch k {
	case "up", "k":
		s.Top--
	case "down", "j":
		s.Top++
	case "pgup", "ctrl+u", "shift+space":
		s.Top -= max(s.seen-2, 1)
	case "pgdown", "ctrl+d":
		s.Top += max(s.seen-2, 1)
	case "home", "g":
		s.Top = 0
	case "end", "G":
		s.Top = s.max
	default:
		return false
	}
	s.Top = max(0, min(s.Top, s.max))
	return true
}

// Wheel scrolls by wheel steps.
func (s *Scroll) Wheel(steps int) { s.Top = max(0, min(s.Top+steps*3, s.max)) }

// View works out the first row to draw for content of n rows, and draws the scrollbar.
func (s *Scroll) View(f *frame.Frame, n int) (first int) {
	s.seen, s.max = f.H, max(0, n-f.H)
	s.Top = max(0, min(s.Top, s.max))
	at := f.Ease(s.ID+"/scroll", float64(s.Top), &motion.Smooth)
	Scrollbar(f.Sub(canvas.Rect{X: f.W - 1, W: 1, H: f.H}), at, float64(f.H), float64(n))
	return max(0, min(int(math.Round(at)), s.max)) // the eased value may be from a longer text
}

// Glide draws the highlight of a list that a screen lays out by itself.
func Glide(f *frame.Frame, y, h float64, focus bool) { glide(f, y, h, focus) }
