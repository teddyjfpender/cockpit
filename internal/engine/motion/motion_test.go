package motion

import (
	"math"
	"testing"
)

func TestSpringsArriveAtAnyFrameRate(t *testing.T) {
	for _, feel := range []*Feel{&Snappy, &Smooth, &Bouncy} {
		for _, dt := range []float64{1.0 / 240, 1.0 / 60, 1.0 / 15, 0.9} {
			s := At(0, feel)
			s.Target = 10
			for range int(4/dt) + 20 {
				if s.Step(dt); math.IsNaN(s.Pos) || s.Pos > 20 {
					t.Fatalf("at %g seconds a frame it went to %g", dt, s.Pos)
				}
			}
			if s.Pos != 10 || !s.Resting() {
				t.Errorf("at %g seconds a frame it stopped at %g", dt, s.Pos)
			}
		}
	}
}

func TestTheSameTimeGivesTheSamePlace(t *testing.T) {
	a, b := At(0, &Smooth), At(0, &Smooth)
	a.Target, b.Target = 1, 1
	for range 60 {
		a.Step(1.0 / 60)
	}
	for range 20 {
		b.Step(1.0 / 20)
	}
	if math.Abs(a.Pos-b.Pos) > 0.02 {
		t.Errorf("60 frames a second: %g, 20 frames a second: %g", a.Pos, b.Pos)
	}
}
