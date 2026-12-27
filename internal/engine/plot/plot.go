// Package plot draws small charts out of cells.
//
// Contract: a plot fills exactly the canvas it is given and adds no words. Scales and
// labels are the caller's business. NaN is a gap, never a zero.
package plot

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
)

var (
	rising = []rune(" ▁▂▃▄▅▆▇█")
	across = []rune(" ▏▎▍▌▋▊▉█")
)

// Tail is the last n values, padded with gaps on the left if there are fewer.
func Tail(vs []float64, n int) []float64 {
	if len(vs) >= n {
		return vs[len(vs)-n:]
	}
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	copy(out[n-len(vs):], vs)
	return out
}

// Span is the smallest and largest value, ignoring gaps, with a little room around them.
func Span(vs []float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range vs {
		if !math.IsNaN(v) {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if lo > hi {
		return 0, 1
	}
	if lo == hi {
		pad := math.Abs(lo)*0.1 + 1e-9
		return lo - pad, hi + pad
	}
	pad := (hi - lo) * 0.08
	return lo - pad, hi + pad
}

// Bars draws one column for each cell, newest at the right, with a precision of an
// eighth of a cell. color gets the column's height, 0 to 1.
func Bars(c canvas.Canvas, vs []float64, lo, hi float64, color func(v float64) canvas.RGB) {
	for x, v := range Tail(vs, c.W) {
		if math.IsNaN(v) || hi <= lo {
			continue
		}
		k := min(max((v-lo)/(hi-lo), 0), 1)
		eighths := max(1, int(math.Round(k*float64(c.H*8))))
		for y := range c.H {
			if n := min(8, eighths-y*8); n > 0 {
				c.Put(x, c.H-1-y, rising[n], color(k))
			}
		}
	}
}

// Meter draws a horizontal bar with a precision of an eighth of a cell on a track.
func Meter(c canvas.Canvas, x, y, w int, v float64, col, track canvas.RGB) {
	eighths := int(math.Round(min(max(v, 0), 1) * float64(w*8)))
	for i := range w {
		n := min(max(eighths-i*8, 0), 8)
		cell := c.At(x+i, y)
		cell.R, cell.Fg, cell.Bg, cell.Attr = across[n], col, track, 0
		c.Set(x+i, y, cell)
	}
}

// Trace draws a line through the values on a field, over its whole width, newest at the
// right. Points further apart than a pixel are joined.
func Trace(f *light.Field, vs []float64, lo, hi, width float64, color func(t float64) canvas.RGB, a float64) {
	n := len(vs)
	if n < 2 || hi <= lo {
		return
	}
	at := func(i int) (x, y float64) {
		return float64(i) / float64(n-1) * float64(f.W-1), (1 - (vs[i]-lo)/(hi-lo)) * float64(f.H-1)
	}
	for i := 1; i < n; i++ {
		if math.IsNaN(vs[i-1]) || math.IsNaN(vs[i]) {
			continue
		}
		x0, y0 := at(i - 1)
		x1, y1 := at(i)
		f.Stroke(x0, y0, x1, y1, width, color(float64(i)/float64(n-1)), a)
	}
}

// Fill lights the area under the values, fading towards the floor.
func Fill(f *light.Field, vs []float64, lo, hi float64, color func(t float64) canvas.RGB, a float64) {
	n := len(vs)
	if n < 2 || hi <= lo {
		return
	}
	for x := range f.W {
		p := float64(x) / float64(f.W-1) * float64(n-1)
		i := min(int(p), n-2)
		v := vs[i] + (vs[i+1]-vs[i])*(p-float64(i))
		if math.IsNaN(v) {
			continue
		}
		top := (1 - (v-lo)/(hi-lo)) * float64(f.H-1)
		for y := max(0, int(top)); y < f.H; y++ {
			k := 1 - (float64(y)-top)/(float64(f.H)-top+1)
			f.Dot(float64(x), float64(y), color(float64(x)/float64(f.W-1)), a*k*k)
		}
	}
}

// Band lights the area between two curves evenly, for a confidence interval.
func Band(f *light.Field, los, his []float64, lo, hi float64, col canvas.RGB, a float64) {
	n := min(len(los), len(his))
	if n < 2 || hi <= lo {
		return
	}
	for x := range f.W {
		p := float64(x) / float64(f.W-1) * float64(n-1)
		i := min(int(p), n-2)
		k := p - float64(i)
		top := (1 - (his[i]+(his[i+1]-his[i])*k-lo)/(hi-lo)) * float64(f.H-1)
		bottom := (1 - (los[i]+(los[i+1]-los[i])*k-lo)/(hi-lo)) * float64(f.H-1)
		for y := math.Ceil(top); y <= bottom; y++ {
			f.Dot(float64(x), y, col, a)
		}
	}
}
