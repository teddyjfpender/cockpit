package bench

import (
	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
)

// branches draws one line for each branch. Commits of different branches are never joined:
// that would look like a trend that never was. A branch starts at the point of the main
// line before it, because that is what it changes.
func (s *Screen) branches(x *bench.Series, chosen string, lo, hi float64, th *theme.Theme, col canvas.RGB) {
	n := len(x.Points)
	at := func(i int) (px, py float64) {
		return float64(i) / float64(max(n-1, 1)) * float64(s.field.W-1), (1 - (x.Points[i].Value-lo)/(hi-lo)) * float64(s.field.H-1)
	}
	last := map[string]int{}
	type stroke struct {
		from, to int
		rank     int // the main line and the chosen branch lie on top
	}
	all := make([]stroke, 0, n)
	main := -1
	for i, p := range x.Points {
		key, rank := p.Branch, 0
		if p.Main {
			key = ""
		}
		switch {
		case p.Main:
			rank = 1
		case p.Branch == chosen:
			rank = 2
		}
		from, ok := last[key]
		if !ok {
			from = i
			if main >= 0 {
				from = main
			}
		}
		all = append(all, stroke{from, i, rank})
		last[key] = i
		if p.Main {
			main = i
		}
	}
	for rank := range 3 {
		tone, wide := [...]canvas.RGB{canvas.Mix(th.BG, th.Text, 0.35), col, th.Accent}[rank], [...]float64{1, 1.5, 1.5}[rank]
		for _, l := range all {
			if l.rank != rank {
				continue
			}
			x0, y0 := at(l.from)
			x1, y1 := at(l.to)
			s.field.Stroke(x0, y0, x1, y1, wide, tone, 1)
			s.field.Disc(x1, y1, wide, tone, 1)
		}
	}
}
