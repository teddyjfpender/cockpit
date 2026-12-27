package github

import (
	"fmt"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

const mostResults = 5

// drawBench shows what an open pull request does to the benchmarks, if its CI has measured
// it, and returns the room that is left.
func (s *Screen) drawBench(f *frame.Frame, r canvas.Rect, d *forge.PullDetail) canvas.Rect {
	if r.H < 24 || d.State != forge.Open && d.State != forge.Draft {
		return r
	}
	b, rs, ok := bench.Results(s.hub.Bench(s.pull.ref).Val, &d.Pull)
	if !ok {
		return r
	}
	th := f.Theme
	n := min(len(rs), mostResults)
	top, rest := r.CutTop(n + 2)
	note := "against main, " + kit.Ago(b.At, f.Wall) + " ago"
	if b.SHA != d.HeadSHA {
		note = fmt.Sprintf("at an older commit, %.7s", b.SHA)
	}
	g := kit.Panel{ID: "gh/bench", Title: "BENCHMARKS " + kit.Percent(b.Mean), Icon: icon.Graph, Right: note}.Draw(f, top)
	for y, x := range rs[:n] {
		id := "gh/bench/" + x.Series.ID
		name, col := th.Text, th.Dim
		if g.Hot(id) {
			name = th.Bright
		}
		switch x.Verdict {
		case bench.Improved:
			col = th.Good
		case bench.Regressed:
			col = th.Bad
		case bench.Steady, bench.TooFew:
		}
		g.TextRight(7, y, kit.Percent(x.Change), col)
		g.Text(9, y, canvas.Trunc(x.Series.Name, g.W-30), name)
		g.TextRight(g.W, y, kit.Val(x.Value)+" "+x.Series.Unit, th.Dim)
		g.Hit(canvas.Rect{Y: y, W: g.W, H: 1}, id, frame.Go{To: frame.Bench, Arg: frame.OnSeries{ID: x.Series.ID}})
	}
	if len(rs) > 0 {
		g.Text(0, n, canvas.Trunc(fmt.Sprintf("%d better, %d worse, %d same", b.Faster, b.Slower, b.Same), g.W), th.Dim)
	}
	_, rest = rest.CutTop(1)
	return rest
}
