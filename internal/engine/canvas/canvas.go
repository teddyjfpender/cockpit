// Package canvas is the cell buffer every pixel of the cockpit goes through.
//
// Contract: a Canvas is a clipped window onto a shared buffer. Drawing outside the
// window is silently ignored, so no caller ever has to check bounds, and no component
// can paint over its neighbour. Coordinates are always local to the window.
package canvas

import (
	"github.com/mattn/go-runewidth"
)

// Attr is a set of text attributes.
type Attr uint8

// Text attributes.
const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Underline
	Reverse
	Strike
)

// tail marks the second cell of a double-width rune.
const tail rune = -1

// Cell is one terminal cell. The zero rune draws as a space.
type Cell struct {
	R      rune
	Fg, Bg RGB
	Attr   Attr
}

type buffer struct {
	w, h  int
	cells []Cell
}

// Canvas is a clipped window onto a cell buffer. Copy it freely: it is a small value.
type Canvas struct {
	buf            *buffer
	ox, oy         int
	W, H           int
	x0, y0, x1, y1 int
}

// New makes a blank canvas with its own buffer.
func New(w, h int) Canvas {
	w, h = max(w, 0), max(h, 0)
	return Canvas{
		buf: &buffer{w: w, h: h, cells: make([]Cell, w*h)},
		W:   w, H: h, x1: w, y1: h,
	}
}

// Bounds is the window as a rectangle at the origin.
func (c Canvas) Bounds() Rect { return Rect{0, 0, c.W, c.H} }

// Origin is where the window sits on the whole screen.
func (c Canvas) Origin() (x, y int) { return c.ox, c.oy }

// Sub is a smaller window, clipped to this one.
func (c Canvas) Sub(r Rect) Canvas {
	s := Canvas{buf: c.buf, ox: c.ox + r.X, oy: c.oy + r.Y, W: max(r.W, 0), H: max(r.H, 0)}
	s.x0, s.y0 = max(c.x0, s.ox), max(c.y0, s.oy)
	s.x1, s.y1 = min(c.x1, s.ox+s.W), min(c.y1, s.oy+s.H)
	return s
}

func (c Canvas) at(x, y int) *Cell {
	x, y = x+c.ox, y+c.oy
	if x < c.x0 || y < c.y0 || x >= c.x1 || y >= c.y1 {
		return nil
	}
	return &c.buf.cells[y*c.buf.w+x]
}

// At reads a cell. Outside the window it is the zero cell.
func (c Canvas) At(x, y int) Cell {
	if p := c.at(x, y); p != nil {
		return *p
	}
	return Cell{}
}

// Set writes a whole cell.
func (c Canvas) Set(x, y int, cell Cell) {
	if p := c.at(x, y); p != nil {
		*p = cell
	}
}

// Put writes a rune and its colour, and keeps the background that is there.
func (c Canvas) Put(x, y int, r rune, fg RGB) {
	if p := c.at(x, y); p != nil {
		p.R, p.Fg, p.Attr = r, fg, 0
	}
}

// Clear resets every cell in the window to a blank on bg.
func (c Canvas) Clear(bg RGB) {
	for y := range c.H {
		for x := range c.W {
			c.Set(x, y, Cell{Bg: bg})
		}
	}
}

// Fill paints the background of a rectangle and blanks its text.
func (c Canvas) Fill(r Rect, bg RGB) { c.Sub(r).Clear(bg) }

// Tint moves the background of a rectangle towards a colour, keeping its text.
func (c Canvas) Tint(r Rect, col RGB, a float64) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if p := c.at(x, y); p != nil {
				p.Bg = Mix(p.Bg, col, a)
			}
		}
	}
}

// Text writes a line at (x, y) and returns the column after it.
func (c Canvas) Text(x, y int, s string, fg RGB) int { return c.TextAttr(x, y, s, fg, 0) }

// TextAttr is Text with attributes.
func (c Canvas) TextAttr(x, y int, s string, fg RGB, a Attr) int {
	for _, r := range s {
		w := RuneWidth(r)
		if w == 0 {
			continue
		}
		if w == 2 && x == c.W-1 {
			break // half a wide rune can't be shown
		}
		if p := c.at(x, y); p != nil {
			p.R, p.Fg, p.Attr = r, fg, a
		}
		if w == 2 {
			if p := c.at(x+1, y); p != nil {
				p.R, p.Fg, p.Attr = tail, fg, a
			}
		}
		x += w
	}
	return x
}

// TextRight writes a line so that it ends just before column x.
func (c Canvas) TextRight(x, y int, s string, fg RGB) { c.Text(x-Width(s), y, s, fg) }

// TextCenter writes a line centred on the window.
func (c Canvas) TextCenter(y int, s string, fg RGB) { c.Text((c.W-Width(s))/2, y, s, fg) }

// HLine repeats a rune along a row.
func (c Canvas) HLine(x, y, n int, r rune, fg RGB) {
	for i := range n {
		c.Put(x+i, y, r, fg)
	}
}

// VLine repeats a rune down a column.
func (c Canvas) VLine(x, y, n int, r rune, fg RGB) {
	for i := range n {
		c.Put(x, y+i, r, fg)
	}
}

// Map rewrites every cell in the window.
func (c Canvas) Map(f func(x, y int, cell Cell) Cell) {
	for y := range c.H {
		for x := range c.W {
			if p := c.at(x, y); p != nil {
				*p = f(x, y, *p)
			}
		}
	}
}

// Clone copies the window into a buffer of its own.
func (c Canvas) Clone() Canvas {
	d := New(c.W, c.H)
	d.Copy(c)
	return d
}

// Copy draws another canvas over this one, cell for cell from the top left.
func (c Canvas) Copy(src Canvas) {
	for y := range min(c.H, src.H) {
		for x := range min(c.W, src.W) {
			c.Set(x, y, src.At(x, y))
		}
	}
}

// narrow counts a cell for marks such as → and for icons, as terminals do, whatever the
// language of the computer is.
var narrow = &runewidth.Condition{StrictEmojiNeutral: true}

// RuneWidth is how many cells a rune takes: 0, 1 or 2. Control characters take none.
func RuneWidth(r rune) int {
	switch {
	case r < 0x20 || r == 0x7f:
		return 0
	case r < 0x7f, r >= 0x2500 && r < 0x2600, r >= 0x2800 && r < 0x2900, r >= 0x1cd00 && r < 0x1cf00, r >= 0x1fb00 && r < 0x1fc00:
		return 1 // ASCII, box drawing and blocks, braille, octants
	}
	return min(narrow.RuneWidth(r), 2)
}

// Width is how many cells a string takes.
func Width(s string) int {
	n := 0
	for _, r := range s {
		n += RuneWidth(r)
	}
	return n
}

// Trunc shortens a string to w cells, ending in an ellipsis if it was cut.
func Trunc(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if Width(s) <= w {
		return s
	}
	n := 0
	for i, r := range s {
		rw := RuneWidth(r)
		if n+rw > w-1 {
			return s[:i] + "…"
		}
		n += rw
	}
	return s
}

// Pad fits a string to exactly w cells, cutting or adding spaces.
func Pad(s string, w int) string {
	s = Trunc(s, w)
	for n := w - Width(s); n > 0; n-- {
		s += " "
	}
	return s
}
