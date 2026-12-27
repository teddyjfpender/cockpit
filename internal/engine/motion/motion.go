// Package motion is everything that decides where a moving thing is right now: springs,
// easings and repeatable noise. It knows nothing about drawing.
package motion

import (
	"math"

	"github.com/charmbracelet/harmonica"
)

// step is the fixed time step springs are solved at, whatever the frame rate.
const step = 1.0 / 120

// Feel is a spring's character.
type Feel struct{ spring harmonica.Spring }

// NewFeel makes a character from an angular frequency and a damping ratio.
func NewFeel(frequency, damping float64) Feel {
	return Feel{harmonica.NewSpring(step, frequency, damping)}
}

// The cockpit's three characters. Use these, so that everything moves alike.
var (
	Snappy = NewFeel(18, 0.9)  // selections and small indicators
	Smooth = NewFeel(9, 1)     // cameras and panels
	Bouncy = NewFeel(14, 0.55) // things that arrive
)

// Spring follows a target. The zero value rests at 0 and moves like Smooth.
type Spring struct {
	Pos, Vel, Target float64
	Feel             *Feel
	debt             float64
}

// At makes a spring that rests at v.
func At(v float64, feel *Feel) Spring { return Spring{Pos: v, Target: v, Feel: feel} }

// Snap jumps to a value without moving.
func (s *Spring) Snap(v float64) { s.Pos, s.Target, s.Vel = v, v, 0 }

// Step advances by dt seconds and returns the position.
func (s *Spring) Step(dt float64) float64 {
	feel := s.Feel
	if feel == nil {
		feel = &Smooth
	}
	s.debt = min(s.debt+dt, 0.25)
	for s.debt >= step {
		s.Pos, s.Vel = feel.spring.Update(s.Pos, s.Vel, s.Target)
		s.debt -= step
	}
	if s.Resting() {
		s.Pos, s.Vel = s.Target, 0
	}
	return s.Pos
}

// Resting reports whether the spring has arrived.
func (s *Spring) Resting() bool {
	return math.Abs(s.Target-s.Pos) < 1e-3 && math.Abs(s.Vel) < 1e-2
}

// Clamp limits v to 0..1.
func Clamp(v float64) float64 { return min(max(v, 0), 1) }

// Phase is how far t is through a window that starts at `from` and lasts `length`.
func Phase(t, from, length float64) float64 { return Clamp((t - from) / length) }

// OutCubic starts fast and settles.
func OutCubic(t float64) float64 { t = 1 - Clamp(t); return 1 - t*t*t }

// OutExpo starts very fast and settles for a long time.
func OutExpo(t float64) float64 {
	if t >= 1 {
		return 1
	}
	return 1 - math.Exp2(-10*Clamp(t))
}

// InOut eases at both ends.
func InOut(t float64) float64 { t = Clamp(t); return t * t * (3 - 2*t) }

// Wave swings between 0 and 1, once per period.
func Wave(t, period float64) float64 { return 0.5 - 0.5*math.Cos(2*math.Pi*t/period) }

// Hash is repeatable noise from 0 to 1 for whole-numbered coordinates.
func Hash(x, y int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263
	h = (h ^ h>>13) * 1274126177
	return float64((h^h>>16)&0xffff) / 65536
}

// Noise is smooth repeatable noise along a line, from 0 to 1.
func Noise(seed int, t float64) float64 {
	i := math.Floor(t)
	k := InOut(t - i)
	return Hash(seed, int(i))*(1-k) + Hash(seed, int(i)+1)*k
}
