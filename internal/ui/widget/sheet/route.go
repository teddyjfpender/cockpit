package sheet

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// The atlas draws some handoffs at an angle. A terminal can't: the pieces of a
// slanted line only touch at the corners, and it would look weaker than its neighbours. So every
// section is led along right angles instead, where all lines have the same weight.
//
// Contract: routes depend on the map alone, never on the window or the zoom, so that a
// line keeps its course while the camera moves.

// Distances on the sheet, in the atlas's units. A cell is about 17 by 26 of them when a
// whole map is in view.
const (
	clearOfStops = 34.0
	clearOfLines = 36.0
)

// What a course costs. Running through a station or along another line would say
// something untrue, so both weigh more than any detour.
const (
	costStop  = 4000.0
	costAlong = 12.0 // for each unit of length shared with another line
	costTouch = 4.0  // the same, if both leave or both reach one station there
	costTrunk = -0.7 // the same, for a line that joins one going to the same station
	costCross = 45.0
	costBend  = 30.0
	costStray = 0.8 // for each unit a bend lies away from the atlas's own drawing
)

type course = []stack.Point

// routes finds a course for every section of a map, in the order of the sections.
func routes(m *stack.Map) []course {
	out := make([]course, len(m.Sections))
	options := make([][]course, len(m.Sections))
	for i, sec := range m.Sections {
		options[i] = courses(m.Path(sec))
		if express(m, sec) != "" {
			p := m.Path(sec)
			options[i] = []course{{p[0], p[len(p)-1]}}
		}
		out[i] = options[i][0]
	}
	// Lines depend on each other, so look again until nobody wants to move.
	for range 6 {
		moved := false
		for i := range out {
			if len(options[i]) == 1 {
				continue
			}
			best, cost := out[i], price(m, out, i, out[i])
			for _, c := range options[i] {
				if p := price(m, out, i, c); p < cost-1e-6 {
					best, cost, moved = c, p, true
				}
			}
			out[i] = best
		}
		if !moved {
			break
		}
	}
	return out
}

// express is the station that a section runs straight past, or "". That is so if the same
// line also stops there, but doesn't have to. A second track around such a station would
// draw a box with nothing in it.
func express(m *stack.Map, sec stack.Section) string {
	a, _ := m.Stop(sec.From)
	b, _ := m.Stop(sec.To)
	if sec.Standing != stack.Current || a.At.X != b.At.X && a.At.Y != b.At.Y {
		return ""
	}
	for _, st := range m.Stops {
		in, ok1 := m.Section(sec.From, st.Station)
		out, ok2 := m.Section(st.Station, sec.To)
		if ok1 && ok2 && near(a.At, b.At, st.At) == 0 && in.Line == sec.Line && out.Line == sec.Line &&
			in.Standing != stack.Current && out.Standing != stack.Current {
			return st.Station
		}
	}
	return ""
}

// courses lists the ways to go from the first point to the last in right angles. A path
// that has only right angles already is kept as it is.
func courses(path course) []course {
	if square(path) {
		return []course{tidy(path)}
	}
	a, b := path[0], path[len(path)-1]
	out := []course{
		tidy(course{a, {X: b.X, Y: a.Y}, b}),
		tidy(course{a, {X: a.X, Y: b.Y}, b}),
	}
	xs, ys := []float64{}, []float64{}
	for _, t := range []float64{1.0 / 3, 0.5, 2.0 / 3} {
		xs, ys = append(xs, a.X+(b.X-a.X)*t), append(ys, a.Y+(b.Y-a.Y)*t)
	}
	for _, d := range []float64{-90, -45, 45, 90} {
		xs, ys = append(xs, a.X+d, b.X+d), append(ys, a.Y+d, b.Y+d)
	}
	for _, p := range path[1 : len(path)-1] {
		xs, ys = append(xs, p.X), append(ys, p.Y)
	}
	for _, x := range xs {
		out = append(out, tidy(course{a, {X: x, Y: a.Y}, {X: x, Y: b.Y}, b}))
	}
	for _, y := range ys {
		out = append(out, tidy(course{a, {X: a.X, Y: y}, {X: b.X, Y: y}, b}))
		for _, x := range xs {
			out = append(out,
				tidy(course{a, {X: a.X, Y: y}, {X: x, Y: y}, {X: x, Y: b.Y}, b}),
				tidy(course{a, {X: x, Y: a.Y}, {X: x, Y: y}, {X: b.X, Y: y}, b}))
		}
	}
	return out
}

func square(c course) bool {
	for i := 1; i < len(c); i++ {
		if c[i].X != c[i-1].X && c[i].Y != c[i-1].Y {
			return false
		}
	}
	return true
}

// tidy drops points that are not bends.
func tidy(c course) course {
	out := course{c[0]}
	for _, p := range c[1:] {
		if p == out[len(out)-1] {
			continue
		}
		if n := len(out); n > 1 && (out[n-2].X == out[n-1].X && out[n-1].X == p.X || out[n-2].Y == out[n-1].Y && out[n-1].Y == p.Y) {
			out = out[:n-1]
		}
		out = append(out, p)
	}
	return out
}

// price is what section i costs if it takes a course and all others stay.
func price(m *stack.Map, all []course, i int, c course) float64 {
	sec := m.Sections[i]
	total := costBend * float64(len(c)-2)
	drawn := m.Path(sec)
	total += costStray * (stray(c, drawn) + stray(drawn, c))
	for k := 1; k < len(c); k++ {
		a, b := c[k-1], c[k]
		total += math.Abs(b.X-a.X) + math.Abs(b.Y-a.Y)
		for _, st := range m.Stops {
			if st.Station != sec.From && st.Station != sec.To && near(a, b, st.At) < clearOfStops {
				total += costStop
			}
		}
	}
	for j, other := range all {
		if j == i {
			continue
		}
		o := m.Sections[j]
		side := costAlong
		if meet(sec, o) {
			side = costTouch
		}
		joins := sec.Line == o.Line && sec.Standing == o.Standing && (sec.From == o.From || sec.To == o.To)
		for k := 1; k < len(c); k++ {
			for l := 1; l < len(other); l++ {
				shared := along(c[k-1], c[k], other[l-1], other[l])
				if joins && level(c[k-1], c[k], other[l-1], other[l]) {
					total += costTrunk * shared
				} else {
					total += side * shared
				}
				if crosses(c[k-1], c[k], other[l-1], other[l]) {
					total += costCross
				}
			}
		}
	}
	return total
}

// meet reports whether two sections may share a stretch without claiming anything untrue:
// both leave the same station, both reach it, or one is the way back of the other. If they
// also leave or reach together, on one line and with one standing, they should share it
// and form a trunk. A dashed line must not hide on a solid one.
func meet(a, b stack.Section) bool {
	return a.From == b.From || a.To == b.To || a.From == b.To && a.To == b.From
}

// level reports whether two legs that run side by side are really on top of each other.
func level(a, b, c, d stack.Point) bool {
	return a.Y == b.Y && c.Y == d.Y && a.Y == c.Y || a.X == b.X && c.X == d.X && a.X == c.X
}

// stray is how far the bends of one course lie from another course, added up.
func stray(c, from course) (total float64) {
	for _, p := range c[1 : len(c)-1] {
		off := math.Inf(1)
		for k := 1; k < len(from); k++ {
			off = min(off, apart(from[k-1], from[k], p))
		}
		total += off
	}
	return total
}

// apart is the distance from a point to a leg at any angle.
func apart(a, b, p stack.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = min(max(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l, 0), 1)
	}
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy)
}

// near is the distance from a point to a leg that runs along an axis.
func near(a, b, p stack.Point) float64 {
	dx := max(min(a.X, b.X)-p.X, p.X-max(a.X, b.X), 0)
	dy := max(min(a.Y, b.Y)-p.Y, p.Y-max(a.Y, b.Y), 0)
	return math.Hypot(dx, dy)
}

// along is the length for which two legs run side by side, too close to tell apart.
func along(a, b, c, d stack.Point) float64 {
	shared := func(a0, a1, b0, b1 float64) float64 {
		return max(min(max(a0, a1), max(b0, b1))-max(min(a0, a1), min(b0, b1)), 0)
	}
	switch {
	case a.Y == b.Y && c.Y == d.Y && math.Abs(a.Y-c.Y) < clearOfLines:
		return shared(a.X, b.X, c.X, d.X)
	case a.X == b.X && c.X == d.X && math.Abs(a.X-c.X) < clearOfLines:
		return shared(a.Y, b.Y, c.Y, d.Y)
	}
	return 0
}

// crosses reports whether two legs at right angles meet away from their ends.
func crosses(a, b, c, d stack.Point) bool {
	if a.X == b.X {
		a, b, c, d = c, d, a, b
	}
	if a.Y != b.Y || c.X != d.X {
		return false
	}
	inside := func(v, p, q float64) bool { return v > min(p, q) && v < max(p, q) }
	return inside(c.X, a.X, b.X) && inside(a.Y, c.Y, d.Y)
}
