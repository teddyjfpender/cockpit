package light

import (
	"math"
	"math/bits"
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

func TestEveryPatternHasItsOwnGlyph(t *testing.T) {
	for _, style := range []Pixels{Solid, Dots} {
		seen := map[rune]int{}
		for b := range 256 {
			r := Glyph(style, uint8(b))
			if was, dup := seen[r]; dup {
				t.Errorf("style %v: patterns %08b and %08b are both %c", style, was, b, r)
			}
			seen[r] = b
			if got, ok := Bits(r); ok && int(got) != b {
				t.Errorf("%c reads back as %08b, not %08b", r, got, b)
			}
		}
	}
	if n := bits.OnesCount8(255); n != 8 {
		t.Fatal(n)
	}
}

// Geometry comes from animations, so it can be anywhere, or nowhere at all.
func TestWildGeometryIsHarmless(_ *testing.T) {
	var f Field
	f.Size(20, 10)
	c := canvas.New(20, 10)
	col := canvas.RGB{R: 255, G: 128}
	wild := []float64{0, -1e9, 1e9, 1e300, math.Inf(1), math.Inf(-1), math.NaN(), 5.5}
	for _, a := range wild {
		for _, b := range wild {
			f.Dot(a, b, col, 1)
			f.Glow(a, b, 4, col, 1)
			f.Disc(a, b, 3, col, 1)
			f.Punch(a, b, 2)
			f.Line(a, b, 5, 5, col, 1)
			f.Line(3, 3, a, b, col, 1)
			f.Stroke(a, b, b, a, 2, col, 1)
			f.Ring(a, b, 6, col, 1)
		}
	}
	f.Flush(c, Look{Bloom: 1})
}

// kitty draws the block of octants by itself, whatever the font holds. Any other rune of
// that kind may show up as an empty box.
func TestNoPatternNeedsASpecialFont(t *testing.T) {
	fg, bg := canvas.RGB{R: 200}, canvas.RGB{B: 50}
	for bits := 1; bits < 256; bits++ {
		c := canvas.New(1, 1)
		c.Set(0, 0, canvas.Cell{R: octants[bits], Fg: fg, Bg: bg})
		s := c.Encode(canvas.RGB{})
		var got rune
		for _, r := range s {
			if r > 0x2000 {
				got = r
			}
		}
		if ok := got >= 0x1cd00 && got <= 0x1cde5 || got >= 0x2580 && got <= 0x259f; !ok {
			t.Fatalf("pattern %08b is written as %U", bits, got)
		}
		if got == octants[bits] {
			continue
		}
		if got != octants[255-bits] || !strings.Contains(s, "38;2;0;0;50") || !strings.Contains(s, "48;2;200;0;0") {
			t.Errorf("pattern %08b is written as %q", bits, s)
		}
	}
}
