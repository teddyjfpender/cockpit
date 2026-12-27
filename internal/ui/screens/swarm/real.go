package swarm

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Real work is open pull requests and the runs of agents on this computer. What nobody
// can know of them, such as how far they are, is left out instead of drawn as zero.

// realKey is key for real work.
func (s *Screen) realKey(a *swarm.Agent, k string) tea.Cmd {
	switch k {
	case "enter":
		return frame.Send(kit.Where(a, false))
	case "a":
		if a.Run != "" {
			return frame.Say("An agent is on that already")
		}
		return frame.Send(kit.Where(a, true))
	case "m":
		if a.Station == "" {
			return frame.Say("Its files belong to no station that the maps know")
		}
		return frame.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Station: a.Station}})
	}
	return nil
}

func author(a *swarm.Agent) string {
	if a.Run != "" {
		return a.Model
	}
	return a.Role
}

func (s *Screen) realRoster(f *frame.Frame) {
	th := f.Theme
	if len(s.agents) == 0 {
		nobody(f)
		return
	}
	wide := f.W >= 100
	by, end := 0, f.W-7
	if wide {
		by = f.W - 26
		end = by - 2
	}
	f.Text(3, 0, "WORK", th.Dim)
	f.Text(24, 0, "STATE", th.Dim)
	f.Text(39, 0, "WHAT", th.Dim)
	if wide {
		f.Text(by, 0, "BY", th.Dim)
	}
	f.TextRight(f.W-2, 0, "CHANGED", th.Dim)
	_, r := f.Bounds().CutTop(1)
	s.list.Draw(f.Sub(r), len(s.agents), 1, true, func(g *frame.Frame, i int, on bool) {
		a := s.agents[i]
		name, attr := th.Text, canvas.Attr(0)
		if on {
			name, attr = th.Bright, canvas.Bold
		}
		g.Put(1, 0, '●', th.Repo(a.Repo))
		g.TextAttr(3, 0, canvas.Trunc(string(a.ID), 20), name, attr)
		g.Text(24, 0, kit.Doing(a), kit.ActivityColor(th, a.Activity))
		g.Text(39, 0, canvas.Trunc(a.Task, max(0, end-39)), name)
		if wide {
			g.Text(by, 0, canvas.Trunc(author(a), 17), th.Dim)
		}
		g.TextRight(g.W-2, 0, kit.Short(f.World.Clock-a.Since), th.Dim)
	})
}

func nobody(f *frame.Frame) {
	if kit.Unread(f) {
		return
	}
	kit.Empty(f, "No work under way", "Open pull requests and the runs of your agents show up here. Press L to give an agent a task.")
}

// columns are the stages that a change goes through, from the first line to the merge.
var columns = []struct {
	stage      swarm.Stage
	name, note string
}{
	{swarm.Patch, "WRITE", "drafts, conflicts, agents at work"},
	{swarm.Prove, "PROVE", "checks that run or fail"},
	{swarm.Judge, "JUDGE", "waits for a review"},
	{swarm.Merge, "MERGE", "ready"},
}

// drawStages draws the work as columns, by what has to happen next.
func (s *Screen) drawStages(f *frame.Frame) {
	th := f.Theme
	if len(s.agents) == 0 {
		nobody(f)
		return
	}
	w := (f.W + 2) / len(columns)
	for c, col := range columns {
		g := f.Sub(canvas.Rect{X: c * w, W: w - 2, H: f.H})
		var in []int
		for i, a := range s.agents {
			if a.Stage == col.stage {
				in = append(in, i)
			}
		}
		x := g.TextAttr(0, 0, col.name, th.Bright, canvas.Bold) + 1
		g.Text(x, 0, strconv.Itoa(len(in)), th.Dim)
		g.Text(0, 1, canvas.Trunc(col.note, g.W), th.Dim)
		g.HLine(0, 2, g.W, '─', th.Line)
		const tall = 4
		fit, from := max(1, (g.H-3)/tall), 0
		for k, i := range in {
			if i == s.list.Cursor && k >= fit { // the selected one is always in view
				from = k - fit + 1
			}
		}
		for k, i := range in[from:] {
			y := 3 + k*tall
			if k >= fit {
				g.Text(0, min(y, g.H-1), fmt.Sprintf("and %d more", len(in)-from-k), th.Dim)
				break
			}
			a := s.agents[i]
			id := "swarm/card/" + string(a.ID)
			r := canvas.Rect{Y: y, W: g.W, H: tall - 1}
			name, attr := th.Text, canvas.Attr(0)
			switch {
			case i == s.list.Cursor:
				g.Tint(r, th.Raise, 1)
				name, attr = th.Bright, canvas.Bold
			case g.Hot(id):
				g.Tint(r, th.Raise, 0.5)
			}
			for d := range tall - 1 {
				g.Put(0, y+d, '▎', th.Repo(a.Repo))
			}
			ref := string(a.ID)
			if canvas.Width(ref) > g.W-8 && a.Pull > 0 { // the colour says which repository
				ref = "#" + strconv.Itoa(a.Pull)
			}
			g.Text(2, y, canvas.Trunc(ref, g.W-8), th.Dim)
			g.TextRight(g.W-1, y, kit.Short(f.World.Clock-a.Since), th.Dim)
			g.TextAttr(2, y+1, canvas.Trunc(a.Task, g.W-3), name, attr)
			g.Text(2, y+2, canvas.Trunc(kit.Doing(a), g.W-3), kit.ActivityColor(th, a.Activity))
			g.Hit(r, id, pickAgent{a.ID})
		}
	}
}

func (s *Screen) realInspect(f *frame.Frame, a *swarm.Agent) {
	th := f.Theme
	g := kit.Panel{ID: "swarm/agent", Icon: icon.PullOpen, Title: strings.ToUpper(string(a.ID)), Color: th.Repo(a.Repo)}.Draw(f, f.Bounds())
	x := kit.Pill(g, 0, 0, kit.Doing(a), kit.ActivityColor(th, a.Activity))
	g.Text(x, 0, "changed "+kit.Short(f.World.Clock-a.Since)+" ago", th.Dim)
	y := 2
	for i, l := range canvas.Wrap(a.Task, g.W) {
		if i < 4 {
			g.TextAttr(0, y, l, th.Bright, canvas.Bold)
			y++
		}
	}
	y++
	where := ""
	if st := s.atlas.Station(a.Station); st != nil {
		where = st.Name
	}
	rows := [][2]string{{"by", author(a)}, {"where", a.Host}, {"branch", a.Branch}, {"part", where}}
	if a.Run != "" {
		rows = [][2]string{{"model", a.Model}, {"where", a.Host}, {"folder", a.Branch}, {"tokens", kit.Num(a.Tokens)}, {"cost", kit.Money(a.Cost)}}
	}
	for _, p := range rows {
		if p[1] != "" && y < g.H-2 {
			g.Text(0, y, p[0], th.Dim)
			g.Text(9, y, canvas.Trunc(p[1], g.W-9), th.Text)
			y++
		}
	}
	foot := g.H - 1
	x = kit.Button(g, 0, foot, "Open", "enter", "swarm/open", press{"enter"})
	if a.Run == "" {
		x = kit.Button(g, x, foot, "Give to an agent", "a", "swarm/hand", press{"a"})
	}
	if a.Station != "" {
		kit.Button(g, x, foot, "Schematic", "m", "swarm/map", press{"m"})
	}
}
