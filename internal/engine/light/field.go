// Package light is a sub-pixel drawing surface that behaves like phosphor: strokes add
// up, overlaps run hot, trails fade, and bright spots bloom into the cells around them.
//
// Contract: a Field has 2 by 4 square-ish pixels per terminal cell. Coordinates are in
// pixels, may be fractional, and may lie outside the field. Drawing never allocates.
// Nothing reaches the screen until [Field.Flush].
package light

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

// px is premultiplied colour and coverage. Coverage above 1 means overexposed.
type px struct{ r, g, b, a float32 }

// Field is a buffer of light. Reuse one between frames.
type Field struct {
	W, H   int // pixels
	cw, ch int // cells
	px     []px
	bloom  []px
	tmp    []px
}

// Size fits the field to a window of cells. It clears the field if the size changed.
func (f *Field) Size(cols, rows int) {
	cols, rows = max(cols, 0), max(rows, 0)
	if f.cw == cols && f.ch == rows {
		return
	}
	f.cw, f.ch, f.W, f.H = cols, rows, cols*2, rows*4
	f.px = make([]px, f.W*f.H)
	f.bloom = make([]px, cols*rows)
	f.tmp = make([]px, cols*rows)
}

// Clear puts out every light.
func (f *Field) Clear() { clear(f.px) }

// Cut puts out all light to the right of a part of the width, from 0 to 1.
func (f *Field) Cut(part float64) {
	from := int(math.Ceil(part * float64(f.W)))
	for y := 0; from < f.W && y < f.H; y++ {
		clear(f.px[y*f.W+max(from, 0) : (y+1)*f.W])
	}
}

// Fade multiplies all light by k. Calling it instead of Clear leaves trails.
func (f *Field) Fade(k float64) {
	m := float32(k)
	for i := range f.px {
		p := &f.px[i]
		if p.a < 0.02 {
			*p = px{}
			continue
		}
		p.r, p.g, p.b, p.a = p.r*m, p.g*m, p.b*m, p.a*m
	}
}

func (f *Field) add(x, y int, c canvas.RGB, a float32) {
	if x < 0 || y < 0 || x >= f.W || y >= f.H || a <= 0 {
		return
	}
	p := &f.px[y*f.W+x]
	p.r += float32(c.R) * a
	p.g += float32(c.G) * a
	p.b += float32(c.B) * a
	p.a += a
}

// Dot lights the pixel nearest to (x, y).
func (f *Field) Dot(x, y float64, c canvas.RGB, a float64) {
	f.add(int(math.Round(x)), int(math.Round(y)), c, float32(a))
}

// Glow is a soft round light, strongest in the middle.
func (f *Field) Glow(x, y, radius float64, c canvas.RGB, a float64) {
	r := int(math.Ceil(radius))
	cx, cy := int(math.Round(x)), int(math.Round(y))
	if cx+r < 0 || cy+r < 0 || cx-r >= f.W || cy-r >= f.H {
		return
	}
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			d := math.Hypot(float64(cx+dx)-x, float64(cy+dy)-y) / radius
			if d < 1 {
				k := 1 - d
				f.add(cx+dx, cy+dy, c, float32(a*k*k))
			}
		}
	}
}

// Disc is a filled circle with a hard edge.
func (f *Field) Disc(x, y, radius float64, c canvas.RGB, a float64) {
	r := int(math.Ceil(radius))
	cx, cy := int(math.Round(x)), int(math.Round(y))
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if math.Hypot(float64(cx+dx)-x, float64(cy+dy)-y) <= radius {
				f.add(cx+dx, cy+dy, c, float32(a))
			}
		}
	}
}

// Punch puts out the light in a circle, for the hole in a ringed station.
func (f *Field) Punch(x, y, radius float64) {
	r := int(math.Ceil(radius))
	cx, cy := int(math.Round(x)), int(math.Round(y))
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			px0, py0 := cx+dx, cy+dy
			if px0 >= 0 && py0 >= 0 && px0 < f.W && py0 < f.H &&
				math.Hypot(float64(px0)-x, float64(py0)-y) <= radius {
				f.px[py0*f.W+px0] = px{}
			}
		}
	}
}

// Line is a one pixel stroke.
func (f *Field) Line(x0, y0, x1, y1 float64, c canvas.RGB, a float64) {
	f.LineFunc(x0, y0, x1, y1, func(float64) (canvas.RGB, float64) { return c, a })
}

// LineFunc is a one pixel stroke whose colour and strength change along it, from 0 to 1.
func (f *Field) LineFunc(x0, y0, x1, y1 float64, at func(t float64) (canvas.RGB, float64)) {
	x0, y0, x1, y1, from, to, ok := f.clipLine(x0, y0, x1, y1)
	if !ok {
		return
	}
	n := int(math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0))))
	for i := range n + 1 {
		k := 0.0
		if n > 0 {
			k = float64(i) / float64(n)
		}
		c, a := at(from + (to-from)*k)
		f.Dot(x0+(x1-x0)*k, y0+(y1-y0)*k, c, a)
	}
}

// Stroke is a line of the given width. Pixels are lit once, so it does not overexpose.
func (f *Field) Stroke(x0, y0, x1, y1, width float64, c canvas.RGB, a float64) {
	if width <= 1.2 {
		f.Line(x0, y0, x1, y1, c, a)
		return
	}
	half := width / 2
	lx, hx := int(math.Floor(min(x0, x1)-half)), int(math.Ceil(max(x0, x1)+half))
	ly, hy := int(math.Floor(min(y0, y1)-half)), int(math.Ceil(max(y0, y1)+half))
	lx, ly, hx, hy = max(lx, 0), max(ly, 0), min(hx, f.W-1), min(hy, f.H-1)
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	for y := ly; y <= hy; y++ {
		for x := lx; x <= hx; x++ {
			t := 0.0
			if l2 > 0 {
				t = min(max(((float64(x)-x0)*dx+(float64(y)-y0)*dy)/l2, 0), 1)
			}
			if math.Hypot(float64(x)-x0-t*dx, float64(y)-y0-t*dy) <= half {
				f.set(x, y, c, float32(a))
			}
		}
	}
}

// set lights a pixel to a level instead of adding to it.
func (f *Field) set(x, y int, c canvas.RGB, a float32) {
	f.px[y*f.W+x] = px{float32(c.R) * a, float32(c.G) * a, float32(c.B) * a, a}
}

// Ring is a circle outline.
func (f *Field) Ring(x, y, radius float64, c canvas.RGB, a float64) {
	n := max(8, int(radius*2*math.Pi))
	for i := range n {
		s, co := math.Sincos(float64(i) / float64(n) * 2 * math.Pi)
		f.Dot(x+co*radius, y+s*radius, c, a)
	}
}

// clipLine cuts a segment to the field (Liang-Barsky), and says which part of it is left.
func (f *Field) clipLine(x0, y0, x1, y1 float64) (a, b, c, d, from, to float64, ok bool) {
	dx, dy := x1-x0, y1-y0
	t0, t1 := 0.0, 1.0
	for _, e := range [4][2]float64{{-dx, x0 + 1}, {dx, float64(f.W) - x0}, {-dy, y0 + 1}, {dy, float64(f.H) - y0}} {
		switch p, q := e[0], e[1]; {
		case p == 0:
			if q < 0 {
				return 0, 0, 0, 0, 0, 0, false
			}
		case p < 0:
			t0 = max(t0, q/p)
		default:
			t1 = min(t1, q/p)
		}
	}
	if t0 > t1 {
		return 0, 0, 0, 0, 0, 0, false
	}
	return x0 + t0*dx, y0 + t0*dy, x0 + t1*dx, y0 + t1*dy, t0, t1, true
}

// Lit reports whether a cell holds any light worth keeping text away from.
func (f *Field) Lit(cx, cy int) bool {
	if cx < 0 || cy < 0 || cx >= f.cw || cy >= f.ch {
		return false
	}
	for i := range 8 {
		if f.px[(cy*4+i>>1)*f.W+cx*2+i&1].a > 0.12 {
			return true
		}
	}
	return false
}
