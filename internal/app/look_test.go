package app

import (
	"fmt"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
)

// A schematic is there at once. It used to grow into place, and that felt slow.
func TestSchematicsOpenAtOnce(t *testing.T) {
	for _, r := range []frame.Route{frame.Schematic} {
		d := cockpit(t, 160, 48, start(frame.Bench))
		d.Key("space") // agents would move stations otherwise
		d.Run(1)
		d.Send(frame.Go{To: r})
		at := map[[2]int]rune{}
		d.Run(0.02)
		c := d.Shell.Canvas()
		for y := 4; y < c.H-1; y++ {
			for x := range c.W {
				at[[2]int{x, y}] = c.At(x, y).R
			}
		}
		d.Run(2)
		c = d.Shell.Canvas()
		moved := 0
		for p, was := range at {
			if c.At(p[0], p[1]).R != was {
				moved++
			}
		}
		if moved > 40 { // the glide of the selection and a spinner
			t.Errorf("%v: %d cells changed after it opened", r, moved)
		}
	}
}

// A chart is drawn from left to right, once: what is drawn stays where it is.
func TestChartsDrawFromTheLeft(t *testing.T) {
	d := cockpit(t, 160, 48, start(frame.Bridge))
	d.Key("space")
	d.Key("5")
	ink := func() (left, right int) {
		c := d.Shell.Canvas()
		for y := 6; y < 14; y++ {
			for x := 40; x < c.W; x++ {
				if r := c.At(x, y).R; r > 0x2500 && r != '─' {
					if x < 70 {
						left++
					} else if x > 130 {
						right++
					}
				}
			}
		}
		return left, right
	}
	d.Run(0.15)
	if l, r := ink(); l == 0 || r != 0 {
		t.Errorf("early on, %d cells on the left and %d on the right", l, r)
	}
	d.Run(0.6)
	l, r := ink()
	if l == 0 || r == 0 {
		t.Errorf("at the end, %d cells on the left and %d on the right", l, r)
	}
	d.Key("1", "5")
	d.Run(0.02)
	if l2, r2 := ink(); l2 != l || r2 != r {
		t.Error("it is drawn again when one comes back")
	}
}

// Icons that a font lacks show up as empty boxes. Unless they are on, none may be drawn.
func TestIconsOnlyWhereTheTerminalHasThem(t *testing.T) {
	for _, has := range []bool{false, true} {
		for _, r := range frame.Routes {
			d := cockpit(t, 160, 48, func(o *Options) { o.Start, o.Icons = r, has })
			d.Run(0.5)
			for _, k := range []string{"", "tab", "ctrl+k"} {
				if k != "" {
					d.Key(k)
					d.Run(0.3)
				}
				n := 0
				for _, c := range d.Text() {
					if icon.Is(c) {
						n++
					}
				}
				if has != (n > 0) {
					t.Errorf("%s %s: %d icons", r, fmt.Sprintf("%q, icons %v", k, has), n)
				}
			}
		}
	}
}
