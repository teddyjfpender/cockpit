package canvas

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestSubClips(t *testing.T) {
	c := New(10, 4)
	c.Clear(RGB{})
	s := c.Sub(Rect{X: 7, Y: 2, W: 50, H: 50})
	s.Text(-2, 0, "abcdefgh", RGB{255, 255, 255})
	s.Set(99, 99, Cell{R: 'x'})
	s.Set(-1, -1, Cell{R: 'x'})
	for y := range c.H {
		for x := range c.W {
			if r := c.At(x, y).R; r != 0 && r != ' ' && (y != 2 || x < 7) {
				t.Errorf("%c drawn at %d,%d, outside", r, x, y)
			}
		}
	}
}

func TestEncodedLinesHaveTheCanvasWidth(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	runes := []rune("a é漢字😀━█▀ ·")
	for range 200 {
		c := New(1+rng.IntN(40), 1+rng.IntN(6))
		c.Clear(RGB{1, 2, 3})
		for range 30 {
			c.Put(rng.IntN(c.W), rng.IntN(c.H), runes[rng.IntN(len(runes))], RGB{200, 100, 50})
		}
		lines := strings.Split(c.Encode(RGB{1, 2, 3}), "\n")
		if len(lines) != c.H {
			t.Fatalf("%d lines, not %d", len(lines), c.H)
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > c.W {
				t.Fatalf("%q is %d wide, not %d", ansi.Strip(l), w, c.W)
			}
		}
	}
}

func FuzzTruncAndWrap(f *testing.F) {
	f.Add("hello, world", 5)
	f.Add("漢字かな", 3)
	f.Add("\x1b[31mred", 2)
	f.Fuzz(func(t *testing.T, s string, w int) {
		if w < 1 || w > 200 || len(s) > 2000 {
			return
		}
		if got := Trunc(s, w); Width(got) > w {
			t.Errorf("Trunc(%q, %d) is %d wide", s, w, Width(got))
		}
		for _, l := range Wrap(s, w) {
			if w > 1 && Width(l) > w {
				t.Errorf("Wrap(%q, %d) has a line %d wide", s, w, Width(l))
			}
		}
	})
}
