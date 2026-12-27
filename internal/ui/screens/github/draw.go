package github

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	if s.door.open || s.busyDoor() {
		s.drawDoor(f)
		return
	}
	r := f.Bounds()
	if !s.hub.Live() {
		var top canvas.Rect
		top, r = r.CutTop(2)
		s.banner(f.Sub(top))
	}
	if f.W < 100 { // one level at a time
		if s.focus == onRail {
			s.drawRail(f.Sub(r))
			return
		}
		s.drawContent(f.Sub(r))
		return
	}
	left, rest := r.CutLeft(railW)
	if s.focus == onRun && f.W < 190 || s.focus == onPull && (f.W < 150 || s.pull.page == diffs && f.W < 190) { // the diff needs the width
		s.drawContent(f.Sub(r))
		return
	}
	s.drawRail(f.Sub(left))
	_, rest = rest.CutLeft(2)
	s.drawContent(f.Sub(rest))
}

func (s *Screen) banner(f *frame.Frame) {
	th := f.Theme
	x := kit.Pill(f, 0, 0, "SAMPLE DATA", th.Warn)
	word := "Nothing here is real until you sign in."
	if s.hub.Phase == hub.Resuming {
		word = string(kit.Spin(f.Now)) + " Looking for your last sign-in"
	}
	x = f.Text(x+1, 0, word, th.Dim) + 2
	kit.Button(f, x, 0, "Sign in to GitHub", "i", "gh/door", openDoor{})
}

func (s *Screen) drawContent(f *frame.Frame) {
	e := s.current()
	if e.ref.IsZero() {
		s.drawPlanned(f, e.id)
		return
	}
	if s.run != nil {
		s.drawRun(f)
		return
	}
	if s.pull != nil {
		s.drawPull(f)
		return
	}
	head, body := f.Bounds().CutTop(4)
	s.drawHead(f.Sub(head), e)
	g := f.Sub(body)
	if s.issue != nil {
		s.drawIssue(g)
		return
	}
	switch s.tab {
	case overview:
		s.drawOverview(g, e)
	case pulls:
		s.drawPulls(g)
	case issues:
		s.drawIssues(g)
	case ci, tabs:
		s.drawCI(g)
	}
}

func (s *Screen) drawHead(f *frame.Frame, e entry) {
	th := f.Theme
	repo := s.hub.Repo(e.ref)
	x := 0
	if f.W < 98 {
		x = f.Text(0, 0, "‹ ", th.Accent)
		f.Hit(canvas.Rect{W: 24, H: 1}, "gh/back", goBack{})
	}
	x = f.Icon(x, 0, icon.Repo, th.Dim)
	x = f.Text(x, 0, e.ref.Owner+"/", th.Dim)
	x = f.TextAttr(x, 0, e.ref.Name, s.color(th, e.id), canvas.Bold) + 2
	if repo.Known {
		r := repo.Val
		if r.Private {
			x = kit.Pill(f, x, 0, "PRIVATE", th.Dim)
		}
		if r.Archived {
			x = kit.Pill(f, x, 0, "ARCHIVED", th.Warn)
		}
		mark, col := kit.StateMark(th, r.CI, f.Now)
		x = f.TextAttr(x, 0, string(mark)+" "+r.CI.String(), col, canvas.Bold) + 2
		stars := kit.Num(r.Stars) + " stars"
		f.TextRight(f.W, 0, stars, th.Dim)
		if f.Icons {
			f.Put(f.W-len(stars)-2, 0, icon.Star, th.Dim)
		}
		f.Text(x, 0, canvas.Trunc(r.Description, max(0, f.W-x-14)), th.Dim)
	}
	note := func(n int, known bool) string {
		if !known {
			return ""
		}
		return kit.Num(n)
	}
	kit.Tabs(f, "gh/tabs", 1, 2, []kit.Tab{
		{Name: "Overview", Icon: icon.Book},
		{Name: "Pull requests", Icon: icon.PullOpen, Note: note(repo.Val.OpenPulls, repo.Known)},
		{Name: "Issues", Icon: icon.IssueOpen, Note: note(repo.Val.OpenIssues, repo.Known)},
		{Name: "CI", Icon: icon.Workflow},
	}, int(s.tab), func(i int) tea.Msg { return pickTab{tab(i)} })
	if repo.Loading || s.loading() {
		f.TextRight(f.W, 2, string(kit.Spin(f.Now))+" reading", th.Dim)
	}
}

func (s *Screen) loading() bool {
	r := s.ref()
	switch s.tab {
	case overview:
		return s.hub.Pulls(r, port.OnlyOpen).Loading || s.hub.Runs(r).Loading
	case pulls:
		return s.hub.Pulls(r, s.filter).Loading
	case issues:
		return s.hub.Issues(r, s.filter).Loading
	case ci, tabs:
	}
	return s.hub.Runs(r).Loading
}

// trouble explains a failed read. It reports whether it drew something.
func trouble(f *frame.Frame, err error, known bool) bool {
	if err == nil {
		return false
	}
	if known {
		f.Text(0, f.H-1, canvas.Trunc("✗ This is the last answer: "+err.Error(), f.W), f.Theme.Bad)
		return false
	}
	kit.Empty(f, "GitHub did not answer that", strings.ToUpper(err.Error()[:1])+err.Error()[1:]+". Press r to try again.")
	return true
}
