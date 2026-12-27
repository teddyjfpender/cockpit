package light

import "github.com/teddyjfpender/cockpit/internal/engine/canvas"

// Pixels is how a cell's 2 by 4 pixels are drawn.
type Pixels uint8

// Pixel styles.
const (
	Dots  Pixels = iota // braille: round dots, works everywhere
	Solid               // octants: gapless pixels, needs a Unicode 16 terminal such as kitty or Ghostty
)

// Look is how light becomes cells.
type Look struct {
	Pixels Pixels
	Hot    canvas.RGB // what overexposed light burns to
	Bloom  float64    // how much light spills into the background, 0 for none
	Dither float64    // 0 shows every lit pixel; 1 spreads faint light into sparse dots
	Floor  float64    // the least visible strength of a lit pixel
}

// bayer is a 4 by 4 ordered dither, from 0 to just under 1.
var bayer = [16]float32{
	0.5 / 16, 8.5 / 16, 2.5 / 16, 10.5 / 16,
	12.5 / 16, 4.5 / 16, 14.5 / 16, 6.5 / 16,
	3.5 / 16, 11.5 / 16, 1.5 / 16, 9.5 / 16,
	15.5 / 16, 7.5 / 16, 13.5 / 16, 5.5 / 16,
}

// dotBit is the braille bit of each pixel, in reading order.
var dotBit = [8]rune{0x01, 0x08, 0x02, 0x10, 0x04, 0x20, 0x40, 0x80}

// Glyph is the rune for a set of pixels: bit 0 is the top left, bit 1 the top right.
func Glyph(style Pixels, bits uint8) rune {
	if style == Solid {
		return octants[bits]
	}
	r := rune(0x2800)
	for i, b := range dotBit {
		if bits&(1<<i) != 0 {
			r |= b
		}
	}
	return r
}

// Flush draws the field onto a canvas, blending with the background that is there.
// Cells without light keep their text.
func (f *Field) Flush(c canvas.Canvas, look Look) {
	if look.Bloom > 0 {
		f.spread()
	}
	for cy := range min(f.ch, c.H) {
		for cx := range min(f.cw, c.W) {
			f.flushCell(c, cx, cy, look)
		}
	}
}

func (f *Field) flushCell(c canvas.Canvas, cx, cy int, look Look) {
	var sum px
	var bits uint8
	lit := 0
	for i := range 8 {
		x, y := cx*2+i&1, cy*4+i>>1
		p := f.px[y*f.W+x]
		cut := float32(0.04)
		if look.Dither > 0 {
			cut += bayer[(y&3)*4+x&3] * float32(look.Dither)
		}
		if p.a <= cut {
			continue
		}
		bits |= 1 << i
		lit++
		sum.r, sum.g, sum.b, sum.a = sum.r+p.r, sum.g+p.g, sum.b+p.b, sum.a+p.a
	}
	var glow px
	if look.Bloom > 0 {
		glow = f.bloom[cy*f.cw+cx]
	}
	if lit == 0 && glow.a < 0.004 {
		return
	}
	cell := c.At(cx, cy)
	if glow.a >= 0.004 {
		cell.Bg = canvas.Mix(cell.Bg, hue(glow), min(float64(glow.a)*look.Bloom, 0.55))
	}
	if lit > 0 {
		col, a := hue(sum), float64(sum.a)/float64(lit)
		if a > 1 {
			col = canvas.Mix(col, look.Hot, min((a-1)*0.45, 1))
		}
		cell.R, cell.Attr = Glyph(look.Pixels, bits), 0
		cell.Fg = canvas.Mix(cell.Bg, col, min(max(a, look.Floor), 1))
	}
	c.Set(cx, cy, cell)
}

func hue(p px) canvas.RGB {
	return canvas.RGB{R: byteOf(p.r / p.a), G: byteOf(p.g / p.a), B: byteOf(p.b / p.a)}
}

func byteOf(v float32) uint8 { return uint8(min(max(v, 0), 255)) }

// spread averages the light in each cell and blurs it over its neighbours, twice as far
// sideways as down because cells are twice as tall as they are wide.
func (f *Field) spread() {
	for cy := range f.ch {
		for cx := range f.cw {
			var s px
			for i := range 8 {
				p := f.px[(cy*4+i>>1)*f.W+cx*2+i&1]
				k := min(p.a, 3) / max(p.a, 1e-6)
				s.r, s.g, s.b, s.a = s.r+p.r*k, s.g+p.g*k, s.b+p.b*k, s.a+p.a*k
			}
			f.bloom[cy*f.cw+cx] = px{s.r / 8, s.g / 8, s.b / 8, s.a / 8}
		}
	}
	blur(f.bloom, f.tmp, f.cw, f.ch, 1, f.cw, 3)
	blur(f.tmp, f.bloom, f.ch, f.cw, f.cw, 1, 1)
}

// blur is a box blur along one axis: n cells per run, runs `across` apart.
func blur(src, dst []px, n, runs, step, across, radius int) {
	k := 1 / float32(2*radius+1)
	for r := range runs {
		base := r * across
		var s px
		for i := -radius; i < n; i++ {
			if j := i + radius; j < n {
				p := src[base+j*step]
				s.r, s.g, s.b, s.a = s.r+p.r, s.g+p.g, s.b+p.b, s.a+p.a
			}
			if j := i - radius - 1; j >= 0 {
				p := src[base+j*step]
				s.r, s.g, s.b, s.a = s.r-p.r, s.g-p.g, s.b-p.b, max(s.a-p.a, 0)
			}
			if i >= 0 {
				dst[base+i*step] = px{s.r * k, s.g * k, s.b * k, s.a * k}
			}
		}
	}
}

// Bits is the inverse of [Glyph] for both kinds of pixels.
func Bits(r rune) (bits uint8, ok bool) {
	if r >= 0x2800 && r <= 0x28ff {
		for i, b := range dotBit {
			if (r-0x2800)&b != 0 {
				bits |= 1 << i
			}
		}
		return bits, true
	}
	for i, o := range octants {
		if o == r {
			return uint8(i), true
		}
	}
	return 0, false
}
