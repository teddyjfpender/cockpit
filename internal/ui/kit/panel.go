// Package kit is the set of parts every screen is built from.
//
// Contract: parts draw into a frame and report clicks through it. They hold no state of
// their own beyond the small models in this package, know no screen, and fetch nothing.
package kit

import (
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Panel is a headed area. Its heading is a stretch of transit line with one stop on it,
// which lights up along its whole length when the panel has the focus.
type Panel struct {
	ID    string // names its animations; unique on a screen
	Title string
	Right string     // a quiet note at the far end
	Icon  rune       // takes the place of the stop, if the terminal has icons
	Color canvas.RGB // of the stop; the zero value means the text colour
	Focus bool
}

// Draw draws the heading and returns the area below it.
func (p Panel) Draw(f *frame.Frame, r canvas.Rect) *frame.Frame {
	g := f.Sub(r)
	th := f.Theme
	col := p.Color
	if col == (canvas.RGB{}) {
		col = th.Text
	}
	lit := f.EaseFrom("panel/"+p.ID, 0, boolTo(p.Focus), &motion.Smooth)
	stop := '○'
	if p.Focus {
		stop = '◉'
	}
	if p.Icon != 0 && f.Icons {
		stop = p.Icon
	}
	g.Put(0, 0, stop, col)
	x := g.TextAttr(2, 0, p.Title, th.Bright, canvas.Bold) + 1
	end := g.W
	if w := canvas.Width(p.Right); p.Right != "" && x+w+4 < g.W {
		end = g.W - w - 1
		g.Text(end+1, 0, p.Right, th.Dim)
	}
	edge := float64(x) + float64(end-x)*lit
	for i := x; i < end; i++ {
		r, c := '─', th.Line
		if k := motion.Clamp(edge - float64(i)); k > 0 && lit > 0.01 {
			c = canvas.Mix(th.Line, th.Accent, k)
			r = '━'
		}
		g.Put(i, 0, r, c)
	}
	_, body := g.Bounds().CutTop(1)
	return g.Sub(body)
}

func boolTo(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Card is a raised box for things that lie over a screen. It returns its inside.
func Card(f *frame.Frame, r canvas.Rect, title string, edge canvas.RGB) *frame.Frame {
	th := f.Theme
	g := f.Sub(r)
	g.Clear(canvas.Mix(th.BG, th.Raise, 0.45))
	for x := 1; x < g.W-1; x++ {
		g.Put(x, 0, '━', edge)
		g.Put(x, g.H-1, '─', th.Line)
	}
	for y := 1; y < g.H-1; y++ {
		g.Put(0, y, '│', th.Line)
		g.Put(g.W-1, y, '│', th.Line)
	}
	g.Put(0, 0, '┍', edge)
	g.Put(g.W-1, 0, '┑', edge)
	g.Put(0, g.H-1, '╰', th.Line)
	g.Put(g.W-1, g.H-1, '╯', th.Line)
	if title != "" {
		g.TextAttr(2, 0, " "+title+" ", th.Bright, canvas.Bold)
	}
	return g.Sub(g.Bounds().Inset(2, 1))
}

// Bar draws a meter as a stretch of line, with a precision of half a cell.
func Bar(f *frame.Frame, x, y, w int, v float64, col canvas.RGB) {
	halves := int(motion.Clamp(v)*float64(w*2) + 0.5)
	for i := range w {
		r, c := '━', col
		switch n := halves - i*2; {
		case n <= 0:
			c = canvas.Mix(f.Theme.BG, f.Theme.Line, 0.55)
		case n == 1:
			r = '╸'
		}
		f.Put(x+i, y, r, c)
	}
}
