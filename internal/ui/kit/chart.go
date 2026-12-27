package kit

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Bind describes a key for the help line. Several keys are separated by spaces.
func Bind(keys, help string) key.Binding {
	return key.NewBinding(key.WithKeys(strings.Fields(keys)...), key.WithHelp(keys, help))
}

// Spark draws the latest values as a small column chart, h rows high.
func Spark(f *frame.Frame, r canvas.Rect, vs []float64, lo, hi float64, col canvas.RGB) {
	low := canvas.Mix(f.Theme.BG, col, 0.45)
	plot.Bars(f.Canvas.Sub(r), vs, lo, hi, func(v float64) canvas.RGB { return canvas.Mix(low, col, v) })
}

// Values are the medians of a series, oldest first.
func Values(s *bench.Series) []float64 {
	out := make([]float64, len(s.Points))
	for i, p := range s.Points {
		out[i] = p.Value
	}
	return out
}

// JudgeColor is the colour of a benchmark's verdict.
func JudgeColor(th *theme.Theme, v bench.Verdict) canvas.RGB {
	switch v {
	case bench.Improved:
		return th.Good
	case bench.Regressed:
		return th.Bad
	case bench.TooFew:
		return th.Warn
	case bench.Steady:
	}
	return th.Dim
}

// LoadColor is the colour of how full something is: fine, getting full, or too full.
func LoadColor(th *theme.Theme, v float64) canvas.RGB {
	switch {
	case v >= 0.9:
		return th.Bad
	case v >= 0.75:
		return th.Warn
	}
	return th.Good
}

// Area draws a glowing curve with light under it. The first time, it draws it from left to
// right.
func Area(f *frame.Frame, id string, fl *light.Field, r canvas.Rect, vs []float64, lo, hi float64, ink canvas.RGB) {
	g := f.Sub(r)
	col := func(float64) canvas.RGB { return ink }
	fl.Size(g.W, g.H)
	fl.Clear()
	plot.Fill(fl, vs, lo, hi, col, 0.5)
	plot.Trace(fl, vs, lo, hi, 1.4, col, 1.1)
	fl.Cut(f.Sweep(id))
	fl.Flush(g.Canvas, f.Look(0.5, 0.15))
}

// Button draws something to press, with its key, and returns the column after it.
func Button(f *frame.Frame, x, y int, label, k, id string, msg tea.Msg) int {
	th := f.Theme
	lit := f.Lamp("button/"+id, f.Hot(id))
	bg := canvas.Mix(th.Raise, th.Accent, 0.22+0.78*lit)
	fg := canvas.Mix(th.Bright, th.Ink, lit)
	w := canvas.Width(label) + 2
	if k != "" {
		w += canvas.Width(k) + 1
	}
	for i := range w {
		f.Set(x+i, y, canvas.Cell{Bg: bg})
	}
	e := f.TextAttr(x+1, y, label, fg, canvas.Bold)
	if k != "" {
		f.Text(e+1, y, k, canvas.Mix(th.Accent, th.Ink, lit))
	}
	f.Hit(canvas.Rect{X: x, Y: y, W: w, H: 1}, id, msg)
	return x + w + 1
}

// Activities draws what a group of agents does as one bar, with a legend that names each and counts it.
func Activities(f *frame.Frame, y int, as []*swarm.Agent) {
	th := f.Theme
	count := map[swarm.Activity]int{}
	for _, a := range as {
		count[a.Activity]++
	}
	at := 0.0
	for _, a := range swarm.Activities {
		n := f.Ease("activity/"+a.String(), float64(count[a]), nil) / float64(max(len(as), 1)) * float64(f.W)
		for x := int(at + 0.5); x < int(at+n+0.5); x++ {
			f.Put(x, y, '▄', ActivityColor(th, a))
		}
		at += n
	}
	x := 0
	for _, a := range swarm.Activities {
		if count[a] == 0 {
			continue
		}
		word := strings.ToLower(a.String())
		if x+len(word)+6 > f.W {
			break
		}
		mark := '●'
		if f.Icons {
			mark = ActivityIcon(a)
		}
		f.Put(x, y+1, mark, ActivityColor(th, a))
		x += 2
		x = f.TextAttr(x, y+1, strconv.Itoa(count[a]), th.Bright, canvas.Bold) + 1
		x = f.Text(x, y+1, word, th.Dim) + 2
	}
}

// Column draws one bar of a chart from the floor up, with a precision of an eighth of a
// cell. v is 0 to 1.
func Column(f *frame.Frame, r canvas.Rect, v float64, col canvas.RGB) {
	plot.Bars(f.Canvas.Sub(r), []float64{v}, 0, 1, func(float64) canvas.RGB { return col })
}
