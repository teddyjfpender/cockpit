package github

import (
	"fmt"
	"strconv"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

func numbered(n int) string { return fmt.Sprintf(" #%d", n) }

func (s *Screen) color(th *theme.Theme, id stack.RepoID) canvas.RGB {
	if id == "" {
		return th.Bright
	}
	return th.Repo(id)
}

// drawRail draws the stack as one transit line with a stop for each repository, and
// the viewer's other repositories below it.
func (s *Screen) drawRail(f *frame.Frame) {
	th := f.Theme
	s.current()
	es := s.entries()
	n := len(stack.Repos)
	r := f.Bounds()
	if s.hub.Phase == hub.SignedIn {
		var who canvas.Rect
		who, r = r.CutTop(2)
		g := f.Sub(who)
		x := g.Text(0, 0, "● ", th.Good)
		g.TextAttr(x, 0, "@"+s.hub.Viewer.Login, th.Bright, canvas.Bold)
		if q := s.hub.Quota(); q.Limit > 0 {
			g.TextRight(g.W, 0, kit.Num(q.Left)+" reads left", th.Dim)
		}
		g.Hit(canvas.Rect{W: g.W, H: 1}, "gh/account", openDoor{})
	}
	tall := 2
	if r.H < 2*n+6 {
		tall = 1
	}
	top, rest := r.CutTop(n*tall + 2)
	g := kit.Panel{ID: "gh/stack", Title: "THE STACK", Icon: icon.Stack, Focus: s.focus == onRail && s.rail < n}.Draw(f, top)
	at := f.Ease("gh/rail", float64(min(s.rail, n-1)*tall), &motion.Snappy)
	if s.rail < n {
		kit.Glide(g, at, float64(tall), s.focus == onRail)
	}
	for i, e := range es[:n] {
		s.stackRow(g.Sub(canvas.Rect{Y: i * tall, W: g.W, H: tall}), e, i, i == n-1)
	}
	if !s.hub.Live() {
		return
	}
	_, rest = rest.CutTop(1)
	others := es[n:]
	title := "YOURS"
	note := strconv.Itoa(len(others))
	if len(s.hub.Repos().Val) >= forge.ReposMax {
		note = "from your latest " + strconv.Itoa(forge.ReposMax)
	}
	if s.hub.Repos().Loading {
		note = string(kit.Spin(f.Now)) + " reading"
	}
	g = kit.Panel{ID: "gh/yours", Title: title, Icon: icon.Repo, Right: note, Focus: s.focus == onRail && s.rail >= n}.Draw(f, rest)
	if s.find.Focused() || s.find.Value() != "" {
		kit.Dress(&s.find, th, g.W)
		g.Styled(0, 0, s.find.View(), th.Bright)
		_, b := g.Bounds().CutTop(1)
		g = g.Sub(b)
	}
	repos := s.hub.Repos()
	switch {
	case !repos.Known && repos.Loading:
		kit.Shimmer(g, 12)
		return
	case trouble(g, repos.Err, repos.Known):
		return
	case len(others) == 0:
		kit.Paragraph(g, 1, 0, g.W-1, "None of your latest matches. A full owner/name opens any other.", th.Dim)
		return
	}
	if s.rail >= n {
		s.mine.Cursor = s.rail - n
	}
	by := map[forge.Ref]forge.Repo{}
	for _, x := range repos.Val {
		by[x.Ref] = x
	}
	s.mine.Draw(g, len(others), 1, s.focus == onRail && s.rail >= n, func(g *frame.Frame, i int, on bool) {
		x, ok := by[others[i].ref]
		if !ok { // opened from elsewhere
			x = s.hub.Repo(others[i].ref).Val
			x.Ref = others[i].ref
		}
		col := th.Text
		if on && s.rail >= n {
			col = th.Bright
		}
		note := ""
		if !x.PushedAt.IsZero() {
			note = kit.Ago(x.PushedAt, f.Wall)
		}
		if x.OpenPulls > 0 {
			note = fmt.Sprintf("%d PR  %s", x.OpenPulls, note)
		}
		g.TextRight(g.W-1, 0, note, th.Dim)
		g.Text(2, 0, canvas.Trunc(x.Ref.Name, g.W-canvas.Width(note)-5), col)
	})
}

func (s *Screen) stackRow(g *frame.Frame, e entry, i int, last bool) {
	th := g.Theme
	id := "gh/rail/" + string(e.id)
	g.Hit(g.Bounds(), id, pickRail{i})
	on := s.rail == i
	if !on && g.Hot(id) {
		g.Tint(g.Bounds(), th.Raise, 0.5)
	}
	col := th.Repo(e.id)
	slot := s.hub.Repo(e.ref)
	planned := e.ref.IsZero()
	stop, track := '◉', '┃'
	if planned {
		stop, track = '○', '╎'
		col = canvas.Mix(th.BG, col, 0.62)
	}
	g.Put(2, 0, stop, col)
	if !last && g.H > 1 {
		g.Put(2, 1, track, col)
	}
	name := th.Text
	a := canvas.Attr(0)
	if on {
		name, a = th.Bright, canvas.Bold
	}
	if planned {
		name = th.Dim
	}
	g.TextAttr(4, 0, string(e.id), name, a)
	r := slot.Val
	switch {
	case planned && !s.hub.Repos().Known:
		g.TextRight(g.W-1, 0, "NOT READ", th.Dim)
	case planned:
		g.TextRight(g.W-1, 0, "PLANNED", th.Dim)
	case !slot.Known && slot.Err != nil:
		g.TextRight(g.W-1, 0, "NO ANSWER", th.Bad)
	case !slot.Known:
		g.TextRight(g.W-1, 0, string(kit.Spin(g.Now)), th.Dim)
	default:
		mark, c := kit.StateMark(th, r.CI, g.Now)
		if g.H > 1 {
			g.TextRight(g.W-1, 0, kit.Ago(r.PushedAt, g.Wall), th.Dim)
			x := g.Text(4, 1, string(mark)+" "+r.CI.String(), c)
			if r.OpenPulls > 0 {
				x = g.Text(x+2, 1, fmt.Sprintf("%d PR", r.OpenPulls), th.Dim)
			}
			if r.OpenIssues > 0 {
				g.Text(x+2, 1, fmt.Sprintf("%d issues", r.OpenIssues), th.Dim)
			}
		} else {
			g.TextRight(g.W-1, 0, string(mark), c)
		}
	}
}
