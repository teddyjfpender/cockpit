package sheet

import (
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Lines are box-drawing characters, not pixels: they run through the middle of a cell,
// where the station's own mark is. A cell has an even number of pixels each way, so a
// line of pixels would always pass beside the middle.

// Directions a line can leave a cell in.
const (
	north = 1 << iota
	east
	south
	west
)

// joints holds the heavy box-drawing character for every set of directions.
var joints = [16]rune{' ', '╹', '╺', '┗', '╻', '┃', '┏', '┣', '╸', '┛', '━', '┻', '┓', '┫', '┳', '╋'}

// lines draws every section. What runs today is drawn last, so it lies on top.
func (s *Sheet) lines(f *frame.Frame, o Options) {
	type knot struct {
		line string
		dirs int
	}
	s.wired = append(s.wired[:0], make([]bool, f.W*f.H)...)
	knots := map[[2]int]knot{}
	for pass := range 2 {
		for i, sec := range s.Map.Sections {
			line := s.Atlas.Line(sec.Line)
			if line == nil || (sec.Standing == stack.Current) != (pass == 1) || o.Standing != "" && sec.Standing != o.Standing {
				continue
			}
			a := 1.0
			if o.Lit != nil {
				a = max(0.12, min(o.Lit[sec.From], o.Lit[sec.To]))
			}
			if sec.Standing == stack.Planned {
				a *= 0.75
			}
			s.walk(s.routes[i], o.Reveal, func(x, y, dirs int, end bool) {
				if x < 0 || y < 0 || x >= f.W || y >= f.H {
					return
				}
				at := [2]int{x, y}
				if k := knots[at]; k.line == sec.Line { // branches of one line join, others pass over
					dirs |= k.dirs
				}
				knots[at] = knot{sec.Line, dirs}
				s.wired[y*f.W+x] = a > 0.12
				if r := dash(joints[dirs], sec.Standing, x, y, end); r != 0 {
					f.Put(x, y, r, canvas.Mix(f.Theme.BG, f.Theme.Route(line.Color), a))
				}
			})
		}
	}
}

// walk visits the cells of a course, and says in which directions the line leaves each,
// and whether the cell is a station or next to one.
func (s *Sheet) walk(c course, reveal float64, put func(x, y, dirs int, end bool)) {
	var cells [][2]int
	for k, p := range c {
		x1, y1 := s.cell(p)
		if k == 0 {
			cells = append(cells, [2]int{x1, y1})
			continue
		}
		for x, y := cells[len(cells)-1][0], cells[len(cells)-1][1]; x != x1 || y != y1; {
			x, y = x+sign(x1-x), y+sign(y1-y)
			cells = append(cells, [2]int{x, y})
		}
	}
	for i := range int(float64(len(cells))*reveal + 0.5) {
		dirs := 0
		for _, j := range []int{i - 1, i + 1} {
			if j < 0 || j >= len(cells) {
				continue
			}
			switch dx, dy := cells[j][0]-cells[i][0], cells[j][1]-cells[i][1]; {
			case dy < 0:
				dirs |= north
			case dx > 0:
				dirs |= east
			case dy > 0:
				dirs |= south
			case dx < 0:
				dirs |= west
			}
		}
		put(cells[i][0], cells[i][1], dirs, i < 2 || i > len(cells)-3)
	}
}

func sign(v int) int { return min(max(v, -1), 1) }

// dash is the character for a cell of a line that is not running today, or 0 for a gap.
// The dashes are whole cells and halves of cells, so they are as heavy as a line that
// runs, and equally long both ways. They follow the grid, so lines that share a stretch
// share their gaps. Bends stay whole, and so do the ends, which hold on to a station.
func dash(r rune, st stack.Standing, x, y int, end bool) rune {
	switch {
	case st == stack.Current || end:
		return r
	case r == '━' && (st == stack.Planned && x%2 != 0 || x%4 == 3):
		return 0
	case r == '┃' && (st == stack.Planned || y%2 != 0):
		return '╹'
	}
	return r
}
