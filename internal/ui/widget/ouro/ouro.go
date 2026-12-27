// Package ouro draws the improvement loop as a snake that eats its tail: the emblem of
// cairo-vm-c, bent into the shape of the work.
package ouro

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Ouro is the snake's memory: when it last swallowed. It moves only when the loop does.
type Ouro struct {
	field light.Field
	bite  float64
}

// New makes a snake.
func New() *Ouro { return &Ouro{bite: -99} }

// Swallow plays the bite that marks a new generation.
func (o *Ouro) Swallow(now float64) { o.bite = now }

// gap is the part of the circle between the jaws and the tail.
const gap = 0.035

// Draw draws the snake around the middle of the frame. Its head is at the present stage.
func (o *Ouro) Draw(f *frame.Frame, l swarm.Loop) {
	th := f.Theme
	o.field.Size(f.W, f.H)
	o.field.Clear()
	w, h := float64(o.field.W), float64(o.field.H)
	cx, cy := w/2, h/2
	radius := min(w/2-4, h/2-3)
	if radius < 6 {
		return
	}
	thick := max(radius*0.17, 1.8)
	radius -= thick
	head := (float64(l.Stage) + motion.InOut(l.Progress)) / float64(swarm.Stages)
	bite := math.Exp(-(f.Now - o.bite) * 2.2)
	spot := func(t, off float64) (x, y float64) {
		s, c := math.Sincos(t * 2 * math.Pi)
		r := radius + off
		return cx + s*r, cy - c*r
	}
	n := int(radius * 14)
	for i := range n {
		u := float64(i) / float64(n) // 0 at the neck, 1 at the tip of the tail
		t := head - gap - u*(1-gap*1.4)
		body := thick * math.Pow(math.Sin(math.Pi*min(0.5+u*0.5, 1)), 0.62) * (0.82 + 0.18*math.Exp(-u*14))
		swallow := bite * math.Exp(-(u-(f.Now-o.bite)*0.7)*9*(u-(f.Now-o.bite)*0.7)*9) * thick * 0.7
		body += swallow
		for off := -body; off <= body; off++ {
			x, y := spot(t, off)
			// Scales: a lattice on the skin, which goes round with the head.
			a := (u*46 + head*20) * math.Pi
			b := off / thick * 2.4
			scale := math.Sin(a+b*2) * math.Sin(a-b*2)
			rim := math.Abs(off) / max(body, 0.1)
			glow := 0.34 + 0.5*motion.Clamp(scale) + 0.35*(1-rim)
			if rim > 0.86 {
				glow = 0.2
			}
			o.field.Dot(x, y, th.HeatAt(0.92-u*0.72), glow*(0.55+bite))
		}
	}
	o.head(f, spot, head-gap, thick, bite)
	for s := range int(swarm.Stages) {
		x, y := spot(float64(s)/float64(swarm.Stages), thick+2.6)
		on := swarm.Stage(s) == l.Stage
		a := 0.45
		if on {
			a = 1.2
		}
		o.field.Disc(x, y, 0.9, th.Bright, a)
	}
	o.field.Flush(f.Canvas, f.Look(0.22, 0.2))
}

func (o *Ouro) head(f *frame.Frame, spot func(t, off float64) (x, y float64), t, thick, bite float64) {
	th := f.Theme
	long := 0.055
	open := 0.45 + bite
	for i := range 40 {
		u := float64(i) / 40
		wide := thick * 1.35 * math.Sqrt(math.Max(0, 1-u*u*0.92))
		for off := -wide; off <= wide; off++ {
			if math.Abs(off) < open*thick*0.5*u { // the mouth
				continue
			}
			x, y := spot(t+u*long, off)
			o.field.Dot(x, y, th.HeatAt(0.95), 0.85)
		}
	}
	x, y := spot(t+long*0.35, thick*0.7)
	o.field.Punch(x, y, 1.1)
	o.field.Dot(x, y, th.Bright, 2)
}

// Center is the frame's middle, inside the snake, for the caller's own words.
func Center(f *frame.Frame) canvas.Rect {
	d := min(f.W, f.H*2)
	return f.Bounds().Center(d*6/10, d*6/20)
}
