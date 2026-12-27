// Package briefs draws what the leads bring to the person, in short: the question and what
// the lead recommends. A click opens the whole brief on the board.
package briefs

import (
	"fmt"
	"strconv"

	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Color is the colour of a decision's stakes.
func Color(th *theme.Theme, s brief.Stakes) canvas.RGB {
	switch s {
	case brief.Final:
		return th.Bad
	case brief.Costly:
		return th.Warn
	case brief.Easy, brief.Nothing:
	}
	return th.Good
}

// TeamColor is the colour of a team: that of its first repository.
func TeamColor(th *theme.Theme, t *brief.Team) canvas.RGB {
	if t == nil || len(t.Repos) == 0 {
		return th.Text
	}
	return th.Repo(t.Repos[0])
}

// Panel draws the waiting briefs, oldest first, as many as fit.
func Panel(f *frame.Frame, id string) {
	th := f.Theme
	w := f.World.Waiting()
	count := strconv.Itoa(len(w))
	if len(w) == 0 && len(f.World.Unread) > 0 {
		count = "" // not a zero: nobody knows yet
	}
	g := kit.Panel{ID: id, Title: "NEEDS YOU", Icon: icon.Bell, Right: count, Color: th.Warn}.Draw(f, f.Bounds())
	if len(w) == 0 {
		say := "The leads settle what they may, and bring you the rest."
		if kit.Unread(g) {
			return
		}
		if !f.World.Simulated {
			say = "Nothing is ready to merge, stuck, or failing."
		}
		kit.Empty(g, "Nothing needs you", say)
		return
	}
	y := 0
	for i, b := range w {
		question := canvas.Wrap(b.Question, g.W-2)
		h := len(question) + 2
		if y+h > g.H || i < len(w)-1 && y+h+1 > g.H {
			g.Text(2, min(y, g.H-1), fmt.Sprintf("and %d more", len(w)-i), th.Dim)
			return
		}
		hit := fmt.Sprintf("%s/%d", id, b.ID)
		r := canvas.Rect{Y: y, W: g.W, H: h}
		if g.Hot(hit) {
			g.Tint(r, th.Raise, 0.6)
		}
		team := f.World.Team(b.Team)
		for k := range h {
			g.Put(0, y+k, '▎', TeamColor(th, team))
		}
		name := string(b.Lead)
		if name == "" {
			name = string(b.Team)
		}
		x := g.TextAttr(2, y, name, TeamColor(th, team), canvas.Bold) + 1
		if who := fmt.Sprintf("for %d agents", b.Agents()); b.Lead != "" && x+len(who)+len(b.Stakes.String()) < g.W {
			g.Text(x, y, who, th.Dim)
		}
		g.TextRight(g.W, y, b.Stakes.String(), Color(th, b.Stakes))
		for k, l := range question {
			g.TextAttr(2, y+1+k, l, th.Bright, canvas.Bold)
		}
		x = g.Text(2, y+h-1, "→ ", th.Accent)
		g.Text(x, y+h-1, canvas.Trunc(b.Options[b.Advice].Name, g.W-x), th.Text)
		g.Hit(r, hit, frame.Go{To: frame.Board, Arg: frame.OnBrief{ID: b.ID}})
		y += h + 1
	}
}
