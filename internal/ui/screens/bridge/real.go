package bridge

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// realLoop writes into the snake what is open, and where most of it waits.
func (s *Screen) realLoop(f *frame.Frame, l swarm.Loop) {
	th := f.Theme
	mid := f.H / 2
	center := func(y int, t string, col canvas.RGB, a canvas.Attr) {
		f.TextAttr((f.W-canvas.Width(t))/2, y, t, col, a)
	}
	word := strconv.Itoa(l.Open)
	if l.More {
		word += "+"
	}
	where := map[swarm.Stage]string{swarm.Patch: "not finished", swarm.Prove: "in checks", swarm.Judge: "want a review", swarm.Merge: "ready to merge"}
	most := ""
	if n := l.Counts[l.Stage]; n > 0 {
		most = fmt.Sprintf("%d %s", n, where[l.Stage])
	}
	if l.Open == 0 && len(f.World.Unread) > 0 {
		center(mid-1, "READING", th.Dim, 0)
		if f.World.Why != "" {
			f.TextAttr((f.W-10)/2, mid-1, " NO ANSWER", th.Bad, 0)
		}
		center(mid, "from GitHub", th.Dim, 0)
		return
	}
	if min(f.W, f.H*2) < 34 {
		center(mid-1, word+" OPEN", th.Bright, canvas.Bold)
		center(mid, most, th.Dim, 0)
		return
	}
	center(mid-4, "OPEN CHANGES", th.Dim, 0)
	kit.Big(f, (f.W-kit.BigWidth(word))/2, mid-2, word, th.Bright)
	center(mid+2, most, th.Text, 0)
	if l.Rust > 0 {
		center(mid+4, fmt.Sprintf("%.1f× Rust", l.Rust), kit.UpDown(th, l.Rust, 1), canvas.Bold)
	}
	f.Hit(canvas.Rect{X: f.W / 4, Y: mid - 4, W: f.W / 2, H: 9}, "bridge/loop", frame.Go{To: frame.Swarm})
}

// realHealth says how much is open in a repository, and how much of that is stuck.
func (s *Screen) realHealth(g *frame.Frame, x int, id stack.RepoID) {
	ref := s.hub.StackRef(id)
	slot := s.hub.Pulls(ref, port.OnlyOpen)
	if ref.IsZero() || !slot.Known {
		return
	}
	th := g.Theme
	n := len(slot.Val)
	col := th.Text
	if n == 0 {
		col = th.Dim
	}
	x = g.Text(x, 0, canvas.Trunc(kit.Many(n, n >= forge.PullsMax, "open PR"), g.W-x), col) + 2
	stuck := 0
	for _, p := range slot.Val {
		if p.Conflicts || p.CI == forge.Failed || p.Review == forge.ChangesRequested {
			stuck++
		}
	}
	if stuck > 0 && x+9 < g.W {
		g.Text(x, 0, fmt.Sprintf("%d stuck", stuck), th.Bad)
	}
}

// realBench shows the branch that matters first: open branches against main.
func (s *Screen) realBench(f *frame.Frame) {
	th := f.Theme
	var repos []stack.RepoID
	by := map[stack.RepoID][]*bench.Series{}
	for _, x := range f.World.Series {
		if by[x.Repo] == nil {
			repos = append(repos, x.Repo)
		}
		if len(by[x.Repo]) == 0 || by[x.Repo][0].Suite == x.Suite {
			by[x.Repo] = append(by[x.Repo], x)
		}
	}
	if len(repos) == 0 {
		kit.Empty(f, "No benchmarks yet", "docs/benchmarks.md shows how the cockpit finds yours.")
		return
	}
	y := 0
	for _, id := range repos {
		open := map[string]int{}
		list := bench.Standings(by[id])
		for _, p := range s.hub.Pulls(s.hub.StackRef(id), port.OnlyOpen).Val {
			for i := range list {
				if list[i].Of(&p) {
					open[p.Head] = p.Number
				}
			}
		}
		list = slices.DeleteFunc(list, func(b bench.Standing) bool { return open[b.Branch] == 0 })
		f.Put(0, y, '●', th.Repo(id))
		x := f.TextAttr(2, y, string(id), th.Bright, canvas.Bold) + 1
		f.Text(x, y, canvas.Trunc("open branches against main", f.W-x), th.Dim)
		f.Hit(canvas.Rect{Y: y, W: f.W, H: 1}, "bridge/bench/"+string(id), frame.Go{To: frame.Bench, Arg: frame.OnSeries{ID: by[id][0].ID}})
		y++
		if len(list) == 0 && y < f.H {
			f.Text(2, y, "No open branch has been measured", th.Dim)
			y++
		}
		for _, b := range list {
			if y >= f.H {
				return
			}
			hit := "bridge/branch/" + string(id) + b.Branch
			name := th.Text
			if f.Hot(hit) {
				name = th.Bright
			}
			col := th.Dim
			switch {
			case b.Mean > 0.001:
				col = th.Good
			case b.Mean < -0.001:
				col = th.Bad
			}
			num := fmt.Sprintf("#%d", open[b.Branch])
			f.Text(2, y, num, th.Dim)
			f.Text(7, y, canvas.Trunc(strings.TrimSpace(b.Branch), f.W-17), name)
			f.TextRight(f.W, y, kit.Percent(b.Mean), col)
			f.Hit(canvas.Rect{Y: y, W: f.W, H: 1}, hit, frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: s.hub.StackRef(id), Pull: open[b.Branch]}})
			y++
		}
		y++
	}
}

// drawMerged draws how much was merged on each day: the pace of the loop.
func (s *Screen) drawMerged(f *frame.Frame) {
	th := f.Theme
	l := f.World.Loop
	word := strconv.Itoa(l.Merged)
	if l.Unsure && l.Merged == 0 {
		kit.Empty(f, "Not known yet", "The merges are still being read.")
		return
	}
	if l.Unsure {
		word += "+"
	}
	end := kit.Big(f, 0, 0, word, th.Bright)
	f.Text(end, 2, "in 7 days", th.Dim)
	top, days := 1.0, l.Days[:]
	for _, n := range days {
		top = max(top, n)
	}
	cost, runs := 0.0, 0
	for _, a := range f.World.Agents {
		if a.Run != "" {
			cost, runs = cost+a.Cost, runs+1
		}
	}
	foot := f.H - 2
	each := max(1, min(f.W/len(days), 3))
	if h := foot - 6; h > 0 {
		for i, n := range days {
			if n == 0 {
				f.HLine(i*each, 4+h-1, max(1, each-1), '▁', th.Line)
				continue
			}
			for x := range max(1, each-1) {
				kit.Column(f, canvas.Rect{X: i*each + x, Y: 4, W: 1, H: h}, n/top, th.Accent)
			}
		}
		f.Text(0, 4+h, "14d ago", th.Dim)
		f.TextRight(each*len(days)-1, 4+h, "today", th.Dim)
	}
	word = "No agent runs here today"
	if runs > 0 {
		word = kit.Many(runs, false, "agent run") + " here: " + kit.Money(cost)
	}
	f.Text(0, foot+1, canvas.Trunc(word, f.W), th.Dim)
	f.Hit(canvas.Rect{Y: foot + 1, W: f.W, H: 1}, "bridge/runs", frame.Go{To: frame.Crew})
}
