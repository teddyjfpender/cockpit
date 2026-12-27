package bench

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Measured benchmarks answer one question first: which branch makes the stack faster?

func (s *Screen) wantSeries() tea.Cmd {
	cmds := []tea.Cmd{s.hub.WantSeries()}
	for _, r := range stack.Repos {
		if ref := s.hub.StackRef(r.ID); !ref.IsZero() && s.hub.Live() && s.hub.Measures(r.ID) {
			cmds = append(cmds, s.hub.WantPulls(ref, port.OnlyOpen))
		}
	}
	return tea.Batch(cmds...)
}

// measured draws why there is nothing to see, if that is so.
func (s *Screen) measured(f *frame.Frame) bool {
	if len(s.shown) > 0 {
		return true
	}
	var err error
	none := true
	for _, r := range stack.Repos {
		ref := s.hub.StackRef(r.ID)
		if ref.IsZero() || !s.hub.Measures(r.ID) || s.only != "" && s.only != r.ID {
			continue
		}
		none = false
		x := s.hub.Bench(ref)
		if x.Err != nil {
			err = x.Err
		} else if !x.Known {
			kit.Shimmer(f, 8)
			return false
		}
	}
	switch {
	case err != nil:
		kit.Empty(f, "The benchmarks can't be read", err.Error())
	case none && s.only != "":
		kit.Empty(f, "No benchmarks known for "+string(s.only), `The settings can say where it keeps them, under "bench". docs/benchmarks.md shows how. Press f for other repositories.`)
	case none:
		kit.Empty(f, "No benchmarks known", `The settings can say where your repositories keep them, under "bench". docs/benchmarks.md shows how.`)
	default:
		kit.Empty(f, "Nothing measured yet", "The files are there, but hold no numbers.")
	}
	return false
}

// give hands the branch at the crosshair to a real agent, with what was measured. The user
// sees the text and the model first.
func (s *Screen) give() tea.Cmd {
	cur := s.current()
	if cur == nil || s.view == ci || len(cur.Points) == 0 {
		return nil
	}
	if !cur.Real {
		return frame.Say("These numbers are made up. Sign in to GitHub to read your own")
	}
	p := cur.Points[len(cur.Points)-1-min(s.at, len(cur.Points)-1)]
	main, ok := cur.Accepted()
	if p.Main || p.Branch == "" || !ok {
		return frame.Say("That commit is on the main line. Choose one of a branch with ← →")
	}
	var w strings.Builder
	fmt.Fprintf(&w, "Measured by CI at %.7s of the branch, against %s at %.7s (%s):\n", p.SHA, main.Branch, main.SHA, cur.Suite)
	for _, x := range s.hub.Series() {
		if x.Repo != cur.Repo || x.Suite != cur.Suite {
			continue
		}
		was, ok := x.Accepted()
		if at := slices.IndexFunc(x.Points, func(q bench.Point) bool { return q.SHA == p.SHA && !q.Main }); ok && at >= 0 {
			v, ch := x.Beats(x.Points[at], was)
			fmt.Fprintf(&w, "- %s: %s, was %s %s, %s %s\n", x.Name, kit.Val(x.Points[at].Value), kit.Val(was.Value), x.Unit, strings.ToLower(v.String()), kit.Percent(ch))
		}
	}
	name := s.hub.StackRef(cur.Repo).Name
	return frame.Send(frame.Go{To: frame.Crew, Arg: frame.OnTask{
		Repo: name, More: w.String(),
		Text: fmt.Sprintf("Look at branch %q of %s. Find what in its changes explains these benchmark results, and fix what got slower without losing what got faster. Measure before and after. Don't push.", p.Branch, name),
	}})
}

// drawBranches ranks the branches that were measured against the main line.
func (s *Screen) drawBranches(f *frame.Frame) {
	th := f.Theme
	cur := s.current()
	if cur == nil {
		return
	}
	var all []*bench.Series
	for _, x := range f.World.Series {
		if x.Repo == cur.Repo && x.Suite == cur.Suite {
			all = append(all, x)
		}
	}
	list := bench.Standings(all)
	ref := s.hub.StackRef(cur.Repo)
	pulls := map[string]forge.Pull{}
	for _, p := range s.hub.Pulls(ref, port.OnlyOpen).Val {
		for i := range list {
			if list[i].Of(&p) {
				pulls[p.Head] = p
			}
		}
	}
	note := fmt.Sprintf("%s, %d series of %s", cur.Repo, len(all), cur.Suite)
	g := kit.Panel{ID: "bench/branches", Title: "BRANCHES AGAINST MAIN", Icon: icon.Branch, Right: note, Color: th.Repo(cur.Repo)}.Draw(f, f.Bounds())
	if len(list) == 0 {
		kit.Empty(g, "No branch has been measured", "A branch shows up here once its CI stores a result.")
		return
	}
	// Open work comes first; what has been merged or left has nothing to decide.
	open := make([]bench.Standing, 0, len(list))
	rest := 0
	for _, b := range list {
		if _, ok := pulls[b.Branch]; ok {
			open = append(open, b)
		} else {
			rest++
		}
	}
	if len(open) == 0 {
		open, rest = list, 0
	}
	for i, b := range open {
		if i >= g.H-1 {
			rest += len(open) - i
			break
		}
		p, has := pulls[b.Branch]
		id := "bench/branch/" + b.Branch
		name := th.Text
		if g.Hot(id) {
			name = th.Bright
		}
		col := th.Dim
		if b.Mean > 0.001 {
			col = th.Good
		} else if b.Mean < -0.001 {
			col = th.Bad
		}
		g.TextRight(8, i, kit.Percent(b.Mean), col)
		x := g.TextAttr(10, i, canvas.Trunc(b.Branch, 34), name, canvas.Bold)
		if has {
			g.Text(x+1, i, canvas.Trunc(fmt.Sprintf("#%d %s", p.Number, p.Title), max(0, min(g.W-44, 90)-x)), th.Dim)
			g.Hit(canvas.Rect{Y: i, W: g.W, H: 1}, id, frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref, Pull: p.Number}})
		}
		word := fmt.Sprintf("%d better  %d worse  %d same", b.Faster, b.Slower, b.Same)
		if g.W > 110 {
			g.TextRight(g.W-10, i, word, th.Text)
		}
		g.TextRight(g.W, i, kit.Ago(b.At, f.Wall)+" ago", th.Dim)
	}
	word := "The average change of all series, at the newest commit measured."
	if rest > 0 {
		word += fmt.Sprintf(" %d more branches have no open pull request.", rest)
	}
	g.Text(0, g.H-1, canvas.Trunc(word, g.W), th.Dim)
}
