package canvas

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Styled draws text that already carries ANSI styles, such as the output of Lip Gloss,
// Glamour, Huh or a Bubble. Blank cells without a style leave what is under them alone.
// Unstyled runes take fg.
func (c Canvas) Styled(x, y int, s string, fg RGB) {
	st := uv.NewStyledString(s)
	scr := &screen{c: c.Sub(Rect{x, y, c.W - x, c.H - y}), fg: fg}
	st.Draw(scr, uv.Rect(0, 0, scr.c.W, scr.c.H))
}

// screen adapts a Canvas to Ultraviolet's Screen, which is what draws styled strings.
type screen struct {
	c  Canvas
	fg RGB
}

var _ uv.Screen = (*screen)(nil)

func (s *screen) Bounds() uv.Rectangle        { return uv.Rect(0, 0, s.c.W, s.c.H) }
func (s *screen) WidthMethod() uv.WidthMethod { return ansi.GraphemeWidth }

func (s *screen) CellAt(x, y int) *uv.Cell {
	r := s.c.At(x, y).R
	if r <= 0 {
		r = ' '
	}
	return &uv.Cell{Content: string(r), Width: 1}
}

func (s *screen) SetCell(x, y int, cell *uv.Cell) {
	if cell == nil || cell.Width == 0 || cell.Content == "" {
		return
	}
	p := s.c.at(x, y)
	if p == nil {
		return
	}
	if cell.Style.Bg != nil {
		p.Bg = From(cell.Style.Bg)
	}
	r := []rune(cell.Content)[0]
	if Control(r) {
		return // Ultraviolet leaves some sequences in front of a glyph
	}
	if r == ' ' && cell.Style.IsZero() {
		return
	}
	p.R, p.Fg, p.Attr = r, s.fg, attrOf(cell.Style)
	if cell.Style.Fg != nil {
		p.Fg = From(cell.Style.Fg)
	}
	if cell.Width == 2 {
		if q := s.c.at(x+1, y); q != nil {
			q.R, q.Bg = tail, p.Bg
		}
	}
}

// Control reports whether a rune can steer a terminal instead of showing something.
func Control(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }

func attrOf(s uv.Style) Attr {
	var a Attr
	for _, m := range [...]struct {
		from uint8
		to   Attr
	}{{uv.AttrBold, Bold}, {uv.AttrFaint, Faint}, {uv.AttrItalic, Italic}, {uv.AttrReverse, Reverse}, {uv.AttrStrikethrough, Strike}} {
		if s.Attrs&m.from != 0 {
			a |= m.to
		}
	}
	if s.Underline != ansi.UnderlineNone {
		a |= Underline
	}
	return a
}
