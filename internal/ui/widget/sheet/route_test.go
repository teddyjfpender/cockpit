package sheet

import (
	"slices"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

func pages(t *testing.T) []*stack.Map {
	t.Helper()
	a, err := stack.Load()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]*stack.Map, len(a.Maps))
	for i := range a.Maps {
		out[i] = &a.Maps[i]
	}
	return out
}

func TestLinesRunInRightAnglesFromStopToStop(t *testing.T) {
	for _, m := range pages(t) {
		for i, c := range routes(m) {
			sec := m.Sections[i]
			path := m.Path(sec)
			if !square(c) {
				t.Errorf("%s: %s to %s runs at an angle: %v", m.ID, sec.From, sec.To, c)
			}
			if c[0] != path[0] || c[len(c)-1] != path[len(path)-1] {
				t.Errorf("%s: %s to %s misses its stations: %v", m.ID, sec.From, sec.To, c)
			}
		}
	}
}

// A line through a station, or on top of another line, would claim a handoff that does
// not exist.
func TestLinesKeepClearOfWhatIsNotTheirs(t *testing.T) {
	for _, m := range pages(t) {
		rs := routes(m)
		for i, c := range rs {
			sec := m.Sections[i]
			for k := 1; k < len(c); k++ {
				for _, st := range m.Stops {
					if st.Station != sec.From && st.Station != sec.To && st.Station != express(m, sec) && near(c[k-1], c[k], st.At) < clearOfStops {
						t.Errorf("%s: %s to %s runs through %s", m.ID, sec.From, sec.To, st.Station)
					}
				}
				for j := range i {
					if k == 1 && slices.Equal(c, rs[j]) || k == 1 && backwards(c, rs[j]) {
						t.Errorf("%s: %s to %s hides behind %s to %s", m.ID, sec.From, sec.To, m.Sections[j].From, m.Sections[j].To)
					}
					if meet(sec, m.Sections[j]) {
						continue
					}
					for l := 1; l < len(rs[j]); l++ {
						if d := along(c[k-1], c[k], rs[j][l-1], rs[j][l]); d > 0 {
							t.Errorf("%s: %s to %s runs along %s to %s for %.0f", m.ID, sec.From, sec.To, m.Sections[j].From, m.Sections[j].To, d)
						}
					}
				}
			}
		}
	}
}

func backwards(a, b course) bool {
	b = slices.Clone(b)
	slices.Reverse(b)
	return slices.Equal(a, b)
}

func BenchmarkRoutes(b *testing.B) {
	a, err := stack.Load()
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		for i := range a.Maps {
			routes(&a.Maps[i])
		}
	}
}

// Lines are box-drawing characters, and each must join the next.
func TestBoxesJoinAlongEveryCourse(t *testing.T) {
	opposite := map[int]int{north: south, south: north, east: west, west: east}
	step := map[int][2]int{north: {0, -1}, south: {0, 1}, east: {1, 0}, west: {-1, 0}}
	for _, m := range pages(t) {
		s := Sheet{Map: m, w: 320, h: 180, sx: 1, sy: 1}
		s.x.Pos, s.y.Pos, s.zoom.Pos = m.Size.X/2, m.Size.Y/2, 0.2
		for i, c := range routes(m) {
			cells := map[[2]int]int{}
			s.walk(c, 1, func(x, y, dirs int, _ bool) { cells[[2]int{x, y}] |= dirs })
			for at, dirs := range cells {
				for d, by := range step {
					if dirs&d != 0 && cells[[2]int{at[0] + by[0], at[1] + by[1]}]&opposite[d] == 0 {
						t.Errorf("%s: section %d breaks at %v", m.ID, i, at)
					}
				}
			}
		}
	}
}

// Lines and stations must share the middle of their cells, at every size and zoom.
func TestLinesEndInTheirStations(t *testing.T) {
	for _, m := range pages(t) {
		for _, zoom := range []float64{0.11, 0.2, 0.37, 0.9} {
			s := Sheet{Map: m, w: 317, h: 181, sx: 1.3, sy: 1}
			s.x.Pos, s.y.Pos, s.zoom.Pos = m.Size.X/2+0.3, m.Size.Y/2, zoom
			for i, c := range routes(m) {
				var cells [][2]int
				s.walk(c, 1, func(x, y, _ int, _ bool) { cells = append(cells, [2]int{x, y}) })
				for id, at := range map[string][2]int{m.Sections[i].From: cells[0], m.Sections[i].To: cells[len(cells)-1]} {
					if x, y, _ := s.Cell(id); at != [2]int{x, y} {
						t.Errorf("%s at %.2f: a line ends at %v, but %s is at %d,%d", m.ID, zoom, at, id, x, y)
					}
				}
			}
		}
	}
}
