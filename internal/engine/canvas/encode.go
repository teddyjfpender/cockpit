package canvas

import (
	"strconv"
	"strings"
)

// Encode turns the window into styled text for Bubble Tea. Cells whose background is
// base are left to the terminal's own background, which keeps the output small.
func (c Canvas) Encode(base RGB) string {
	var b strings.Builder
	b.Grow(c.W * c.H * 8)
	num := make([]byte, 0, 4)
	for y := range c.H {
		if y > 0 {
			b.WriteByte('\n')
		}
		p := pen{b: &b, num: num, base: base, bg: base}
		for x := 0; x < c.W; x++ {
			cell := c.At(x, y)
			wide := cell.R > 0xff && RuneWidth(cell.R) == 2
			if cell.R == tail || Control(cell.R) || wide && (x+1 >= c.W || c.At(x+1, y).R != tail) {
				cell.R, wide = ' ', false
			}
			p.write(cell)
			if wide {
				x++
			}
		}
		if p.styled {
			b.WriteString("\x1b[m")
		}
	}
	return b.String()
}

// pen tracks the style in force, so that only changes are written.
type pen struct {
	b       *strings.Builder
	num     []byte
	base    RGB
	fg, bg  RGB
	attr    Attr
	styled  bool
	fgKnown bool
}

// mirrors are the pixel patterns that Unicode keeps outside its block of octants. kitty
// draws that block by itself but not these, so with most fonts they are empty boxes. Each
// has a counterpart that is everywhere: the pattern of its dark pixels, in swapped colours.
var mirrors = map[rune]rune{
	0x1cea8: 0x1cde5, // top left pixel: all but that one
	0x1ceab: 0x1cde4, // top right
	0x1fb82: 0x2586,  // top quarter
	0x1fbe6: 0x1cdd6, // the two in the middle on the left
	0x1fbe7: 0x1cdc2, // the two in the middle on the right
	0x1fb85: 0x2582,  // top three quarters
	0x1cea3: 0x1cdab, // bottom left
	0x1cea0: 0x1cd70, // bottom right
}

func (p *pen) write(c Cell) {
	if c.R >= 0x1cea0 {
		if m, ok := mirrors[c.R]; ok {
			c.R, c.Fg, c.Bg = m, c.Bg, c.Fg
		}
	}
	if c.Attr != p.attr {
		p.b.WriteString("\x1b[m")
		p.attr, p.bg, p.fgKnown, p.styled = c.Attr, p.base, false, false
		p.attrs(c.Attr)
	}
	// A blank shows no foreground unless an attribute draws over it.
	if (c.R != ' ' || c.Attr != 0) && (!p.fgKnown || c.Fg != p.fg) {
		p.color("\x1b[38;2;", c.Fg)
		p.fg, p.fgKnown, p.styled = c.Fg, true, true
	}
	if c.Bg != p.bg {
		if c.Bg == p.base {
			p.b.WriteString("\x1b[49m")
		} else {
			p.color("\x1b[48;2;", c.Bg)
			p.styled = true
		}
		p.bg = c.Bg
	}
	p.b.WriteRune(c.R)
}

func (p *pen) attrs(a Attr) {
	for i, code := range [...]string{"\x1b[1m", "\x1b[2m", "\x1b[3m", "\x1b[4m", "\x1b[7m", "\x1b[9m"} {
		if a&(1<<i) != 0 {
			p.b.WriteString(code)
			p.styled = true
		}
	}
}

func (p *pen) color(prefix string, c RGB) {
	p.b.WriteString(prefix)
	for i, v := range [3]uint8{c.R, c.G, c.B} {
		if i > 0 {
			p.b.WriteByte(';')
		}
		p.num = strconv.AppendUint(p.num[:0], uint64(v), 10)
		p.b.Write(p.num)
	}
	p.b.WriteByte('m')
}
