package github

import (
	"fmt"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

func (s *Screen) drawPlanned(f *frame.Frame, id stack.RepoID) {
	r, _ := stack.RepoByID(id)
	th := f.Theme
	word, why := "PLANNED", fmt.Sprintf("No repository of this name is among your latest %d, so it is taken as planned. If it exists, put its owner and name under github.repos in the settings file, and its pull requests, issues and CI appear here.", forge.ReposMax)
	switch repos := s.hub.Repos(); {
	case repos.Known:
	case repos.Err != nil:
		word, why = "NOT READ", "Your repositories can't be read: "+repos.Err.Error()
	default:
		word, why = "READING", "Looking for it among your repositories."
	}
	x := f.TextAttr(0, 0, string(id), th.Repo(id), canvas.Bold) + 2
	kit.Pill(f, x, 0, word, th.Dim)
	y := kit.Paragraph(f, 0, 2, min(f.W, 76), r.Promise, th.Text)
	y = kit.Paragraph(f, 0, y+1, min(f.W, 76), why, th.Dim)
	s.drawMap(f.Sub(canvas.Rect{Y: y + 1, W: f.W, H: f.H - y - 1}), id, nil)
}

// drawMap shows a repository's map. lit picks out stations; nil lights them all.
func (s *Screen) drawMap(f *frame.Frame, id stack.RepoID, lit map[string]int) {
	m := s.mapOf(id)
	if lit != nil {
		for i := range s.atlas.Maps { // the map that shows most of the touched stations
			c := &s.atlas.Maps[i]
			if count(c, lit) > count(m, lit) {
				m = c
			}
		}
	}
	if s.map1.Map != m {
		s.map1.Open(m)
	}
	o := sheet.Options{Quiet: true, Labels: true}
	if lit != nil {
		o.Lit, o.Badges = glow(m, lit)
	}
	f.Hit(f.Bounds(), "gh/map", toSchematic{})
	s.map1.Draw(f, o)
}

type toSchematic struct{}

func count(m *stack.Map, lit map[string]int) (n int) {
	for _, st := range m.Stops {
		if lit[st.Station] > 0 {
			n++
		}
	}
	return n
}

// glow lights the touched stations fully and what lies downstream of them a little.
func glow(m *stack.Map, touched map[string]int) (lit map[string]float64, badges map[string]string) {
	lit, badges = map[string]float64{}, map[string]string{}
	for id, n := range touched {
		if _, ok := m.Stop(id); !ok {
			continue
		}
		for d, far := range m.Downstream(id) {
			lit[d] = max(lit[d], max(0.3, 0.75-0.18*float64(far)))
		}
		badges[id] = fmt.Sprintf("+%d", n)
	}
	for id := range badges {
		lit[id] = 1
	}
	return lit, badges
}

func (s *Screen) drawOverview(f *frame.Frame, e entry) {
	th := f.Theme
	r := f.Bounds()
	if f.W >= 104 {
		var right canvas.Rect
		right, r = r.CutRight(f.W * 42 / 100)
		_, r = r.CutRight(2)
		id := e.id
		if id != "" {
			info, _ := stack.RepoByID(id)
			g := kit.Panel{ID: "gh/onmap", Title: "ON THE MAP", Icon: icon.Map, Right: "m", Color: th.Repo(id)}.Draw(f, right)
			y := kit.Paragraph(g, 0, 0, g.W, info.Promise, th.Text)
			s.drawMap(g.Sub(canvas.Rect{Y: y + 1, W: g.W, H: g.H - y - 1}), id, nil)
		} else {
			s.drawIssuesShort(kit.Panel{ID: "gh/about", Title: "ABOUT", Icon: icon.Info}.Draw(f, right), e)
		}
	}
	repo := s.hub.Repo(e.ref)
	if repo.Known && repo.Val.Head.SHA != "" {
		h := repo.Val.Head
		x := f.Text(r.X, 0, h.Short()+" ", th.Accent)
		note := h.Author + ", " + kit.Ago(h.At, f.Wall) + " ago"
		f.Text(x, 0, canvas.Trunc(h.Subject, r.W-x-canvas.Width(note)-2), th.Text)
		f.TextRight(r.X+r.W, 0, note, th.Dim)
	}
	_, r = r.CutTop(2)
	var top canvas.Rect
	top, r = r.CutTop(min(9, r.H/3))
	s.drawHistory(kit.Panel{ID: "gh/history", Title: "CI RUNS", Icon: icon.Workflow, Right: "height is time taken"}.Draw(f, top), e.ref)
	_, r = r.CutTop(1)
	ps := s.hub.Pulls(e.ref, port.OnlyOpen)
	if need := max(len(ps.Val), 2)*2 + 2; ps.Known && r.H-need >= 6 {
		var low canvas.Rect
		low, r = r.CutBottom(r.H - need)
		s.drawNews(kit.Panel{ID: "gh/news", Title: "LATEST ISSUES", Icon: icon.IssueOpen}.Draw(f, low), e.ref)
	}
	g := kit.Panel{ID: "gh/open", Title: "OPEN PULL REQUESTS", Icon: icon.PullOpen, Focus: s.focus == onRepo}.Draw(f, r)
	switch {
	case trouble(g, ps.Err, ps.Known):
	case !ps.Known:
		kit.Shimmer(g, 8)
	case len(ps.Val) == 0:
		kit.Empty(g, "Nothing is open", "Every pull request has been merged or closed.")
	default:
		s.pullRows(g, &s.lists[overview], ps.Val)
	}
}

func (s *Screen) drawNews(f *frame.Frame, ref forge.Ref) {
	th := f.Theme
	is := s.hub.Issues(ref, port.OnlyOpen)
	switch {
	case trouble(f, is.Err, is.Known):
	case !is.Known:
		kit.Shimmer(f, 4)
	case len(is.Val) == 0:
		f.Text(2, 0, "None are open", th.Dim)
	}
	for y, x := range is.Val {
		f.Put(2, y, icon.IssueOpen, th.Good)
		at := f.Text(4, y, fmt.Sprintf("#%d ", x.Number), th.Dim)
		f.Text(at, y, canvas.Trunc(x.Title, f.W-at-7), th.Text)
		f.TextRight(f.W-1, y, kit.Ago(x.UpdatedAt, f.Wall), th.Dim)
	}
}

func (s *Screen) drawIssuesShort(f *frame.Frame, e entry) {
	th := f.Theme
	r := s.hub.Repo(e.ref).Val
	y := kit.Paragraph(f, 0, 0, f.W, r.Description, th.Text) + 1
	for _, p := range [][2]string{{"Language", r.Language}, {"Branch", r.DefaultBranch}, {"Last push", kit.Ago(r.PushedAt, f.Wall) + " ago"}} {
		f.Text(0, y, p[0], th.Dim)
		f.Text(12, y, p[1], th.Bright)
		y++
	}
}

// drawHistory draws a column for each run, oldest first: its height is the time it
// took, its colour the outcome.
func (s *Screen) drawHistory(f *frame.Frame, ref forge.Ref) {
	th := f.Theme
	runs := s.hub.Runs(ref)
	switch {
	case trouble(f, runs.Err, runs.Known):
		return
	case !runs.Known:
		kit.Shimmer(f, 3)
		return
	case len(runs.Val) == 0:
		kit.Empty(f, "No runs yet", "This repository has not run a workflow.")
		return
	}
	n := min(len(runs.Val), f.W/2)
	longest, passed, done := time.Second, 0, 0
	for _, r := range runs.Val[:n] {
		longest = max(longest, r.Took(f.Wall))
		if !r.State.Live() {
			done++
			if r.State == forge.Passed {
				passed++
			}
		}
	}
	chart := f.Sub(canvas.Rect{W: f.W, H: max(f.H-1, 1)})
	drawn := f.Sweep("gh/history/" + ref.String())
	for i, r := range runs.Val[:n] {
		if float64(n-1-i) > drawn*float64(n) {
			continue
		}
		_, col := kit.StateMark(th, r.State, f.Now)
		k := 0.12 + 0.88*float64(r.Took(f.Wall))/float64(longest)
		c := chart.Sub(canvas.Rect{X: (n - 1 - i) * 2, W: 1, H: chart.H})
		plot.Bars(c.Canvas, []float64{k}, 0, 1, func(float64) canvas.RGB { return col })
	}
	x := 0
	if done > 0 {
		x = f.TextAttr(0, f.H-1, fmt.Sprintf("%d%%", passed*100/done), th.Bright, canvas.Bold)
		x = f.Text(x, f.H-1, fmt.Sprintf(" passed of the last %d", done), th.Dim)
	}
	word := "longest " + kit.Took(longest)
	if x+len(word)+2 < f.W {
		f.TextRight(f.W, f.H-1, word, th.Dim)
	}
}

func (s *Screen) drawPulls(f *frame.Frame) {
	s.filterLine(f, len(s.pullList()), forge.PullsMax)
	_, r := f.Bounds().CutTop(2)
	g := f.Sub(r)
	ps := s.hub.Pulls(s.ref(), s.filter)
	switch {
	case trouble(g, ps.Err, ps.Known):
	case !ps.Known:
		kit.Shimmer(g, 16)
	case len(ps.Val) == 0:
		kit.Empty(g, "No pull requests", "Nothing matches this filter. Press f for another one.")
	default:
		s.pullRows(g, &s.lists[pulls], ps.Val)
	}
}

func (s *Screen) filterLine(f *frame.Frame, n, most int) {
	word := map[port.PullFilter]string{port.OnlyOpen: "OPEN", port.OnlyClosed: "CLOSED", port.AnyState: "ALL"}[s.filter]
	x := f.Text(0, 0, "Show ", f.Theme.Dim)
	x = kit.Pill(f, x, 0, word, f.Theme.Accent)
	at := f.Text(x, 0, "f", f.Theme.Dim)
	if n >= most {
		f.Text(at+3, 0, fmt.Sprintf("the latest %d", n), f.Theme.Dim)
	}
	f.Hit(canvas.Rect{W: x + 2, H: 1}, "gh/filter", pickFilter{})
}

// pullRows draws two rows for each pull request.
func (s *Screen) pullRows(f *frame.Frame, l *kit.List, ps []forge.Pull) {
	th := f.Theme
	l.Draw(f, len(ps), 2, s.focus == onRepo, func(g *frame.Frame, i int, on bool) {
		p := ps[i]
		mark, col := kit.StateMark(th, p.CI, g.Now)
		g.TextAttr(2, 0, string(mark), col, canvas.Bold)
		title := th.Text
		a := canvas.Attr(0)
		if on {
			title, a = th.Bright, canvas.Bold
		}
		num := fmt.Sprintf("#%d", p.Number)
		churn := fmt.Sprintf("+%s −%s", kit.Num(p.Additions), kit.Num(p.Deletions))
		x := g.Text(4, 0, num+" ", th.Dim)
		x = g.TextAttr(x, 0, canvas.Trunc(p.Title, g.W-x-len(churn)-12), title, a) + 1
		for _, b := range p.Labels {
			if x+canvas.Width(b.Name)+16+len(churn) > g.W {
				break
			}
			x = kit.Tag(g, x, 0, b)
		}
		s.churn(g, g.W-1, 0, p.Additions, p.Deletions)
		x = 4
		if p.State != forge.Open {
			x = g.Icon(x, 1, kit.PullIcon(p.State), kit.PullColor(th, p.State))
			x = g.TextAttr(x, 1, p.State.String(), kit.PullColor(th, p.State), canvas.Bold) + 2
		}
		if p.Review != forge.NoReview {
			x = g.Text(x, 1, p.Review.String(), kit.VerdictColor(th, p.Review)) + 2
		}
		if p.Conflicts {
			x = g.TextAttr(x, 1, "CONFLICTS", th.Bad, canvas.Bold) + 2
		}
		if on || p.CI == forge.Failed || p.CI.Live() {
			x = g.Text(x, 1, ciWord(p.CI), col) + 2
		}
		note := kit.Ago(p.UpdatedAt, g.Wall)
		g.TextRight(g.W-1, 1, note, th.Dim)
		g.Text(x, 1, canvas.Trunc(p.Author+"  "+p.Head, g.W-x-len(note)-3), th.Dim)
	})
}

// churn writes added and removed lines, ending at column right, with five blocks that
// show their ratio.
func (s *Screen) churn(f *frame.Frame, right, y, add, del int) {
	th := f.Theme
	total := add + del
	for i := range 5 {
		col := th.Line
		if total > 0 {
			col = th.Bad
			if float64(i) < float64(add)/float64(total)*5 {
				col = th.Good
			}
		}
		f.Put(right-5+i, y, '■', col)
	}
	d := "−" + kit.Num(del)
	f.TextRight(right-6, y, d, th.Bad)
	a := "+" + kit.Num(add)
	x := right - 7 - canvas.Width(d)
	f.TextRight(x, y, a, th.Good)
}

func (s *Screen) drawIssues(f *frame.Frame) {
	th := f.Theme
	s.filterLine(f, len(s.issueList()), forge.IssuesMax)
	_, r := f.Bounds().CutTop(2)
	g := f.Sub(r)
	is := s.hub.Issues(s.ref(), s.filter)
	switch {
	case trouble(g, is.Err, is.Known):
		return
	case !is.Known:
		kit.Shimmer(g, 16)
		return
	case len(is.Val) == 0:
		kit.Empty(g, "No issues", "Nothing matches this filter. Press f for another one.")
		return
	}
	s.lists[issues].Draw(g, len(is.Val), 2, s.focus == onRepo, func(g *frame.Frame, i int, on bool) {
		p := is.Val[i]
		mark, col, word := icon.IssueOpen, th.Good, "OPEN"
		if !p.Open {
			mark, col, word = icon.IssueClosed, th.Dim, "CLOSED"
		}
		g.Put(2, 0, mark, col)
		title, a := th.Text, canvas.Attr(0)
		if on {
			title, a = th.Bright, canvas.Bold
		}
		x := g.Text(4, 0, fmt.Sprintf("#%d ", p.Number), th.Dim)
		x = g.TextAttr(x, 0, canvas.Trunc(p.Title, g.W-x-8), title, a) + 1
		for _, b := range p.Labels {
			if x+canvas.Width(b.Name)+8 > g.W {
				break
			}
			x = kit.Tag(g, x, 0, b)
		}
		g.TextRight(g.W-1, 0, kit.Ago(p.UpdatedAt, g.Wall), th.Dim)
		x = g.Text(4, 1, word, col) + 2
		note := p.Author
		if p.Count > 0 {
			note += fmt.Sprintf("  %d comments", p.Count)
		}
		if len(p.Assignees) > 0 {
			note += "  with " + strings.Join(p.Assignees, ", ")
		}
		g.Text(x, 1, note, th.Dim)
	})
}

func (s *Screen) drawCI(f *frame.Frame) {
	runs := s.hub.Runs(s.ref())
	switch {
	case trouble(f, runs.Err, runs.Known):
		return
	case !runs.Known:
		kit.Shimmer(f, 16)
		return
	case len(runs.Val) == 0:
		kit.Empty(f, "No runs yet", "This repository has not run a workflow.")
		return
	}
	th := f.Theme
	var right canvas.Rect
	left := f.Bounds()
	if f.W >= 96 {
		right, left = left.CutRight(f.W * 46 / 100)
		_, left = left.CutRight(2)
	} else {
		right, left = left.CutBottom(f.H / 2)
	}
	g := kit.Panel{ID: "gh/runs", Title: "RUNS", Icon: icon.Workflow, Focus: s.focus == onRepo}.Draw(f, left)
	s.lists[ci].Draw(g, len(runs.Val), 2, s.focus == onRepo, func(g *frame.Frame, i int, on bool) {
		r := runs.Val[i]
		mark, col := kit.StateMark(th, r.State, g.Now)
		g.TextAttr(2, 0, string(mark), col, canvas.Bold)
		name, a := th.Text, canvas.Attr(0)
		if on {
			name, a = th.Bright, canvas.Bold
		}
		x := g.TextAttr(4, 0, canvas.Trunc(r.Workflow, 26), name, a) + 1
		g.TextRight(g.W-1, 0, kit.Took(r.Took(g.Wall)), th.Dim)
		g.Text(x, 0, canvas.Trunc(r.Title, g.W-x-9), th.Dim)
		x = g.Text(4, 1, r.State.String(), col) + 2
		g.TextRight(g.W-1, 1, kit.Ago(r.StartedAt, g.Wall), th.Dim)
		g.Text(x, 1, canvas.Trunc(r.Branch+"  "+r.Event, g.W-x-6), th.Dim)
	})
	run := runs.Val[min(s.lists[ci].Cursor, len(runs.Val)-1)]
	s.drawJobs(kit.Panel{ID: "gh/jobs", Title: "JOBS", Icon: icon.Tasks, Right: fmt.Sprintf("run %d", run.Number)}.Draw(f, right), run)
}

// drawJobs draws the steps of every job as bars on a common clock, so that it is plain
// to see which one held up the rest.
func (s *Screen) drawJobs(f *frame.Frame, run forge.Run) {
	th := f.Theme
	jobs := s.hub.Jobs(run.Ref, run.ID)
	switch {
	case trouble(f, jobs.Err, jobs.Known):
		return
	case !jobs.Known:
		kit.Shimmer(f, 10)
		return
	}
	end := run.StartedAt.Add(time.Second)
	for _, j := range jobs.Val {
		e := j.EndedAt
		if e.IsZero() && !j.StartedAt.IsZero() {
			e = f.Wall
		}
		if e.After(end) {
			end = e
		}
	}
	whole := end.Sub(run.StartedAt).Seconds()
	y := 0
	for _, j := range jobs.Val {
		if y >= f.H {
			break
		}
		mark, col := kit.StateMark(th, j.State, f.Now)
		f.TextAttr(0, y, string(mark), col, canvas.Bold)
		x := f.TextAttr(2, y, canvas.Trunc(j.Name, f.W-26), th.Bright, canvas.Bold)
		f.Text(x+2, y, j.State.String(), col)
		if !j.StartedAt.IsZero() {
			e := j.EndedAt
			if e.IsZero() {
				e = f.Wall
			}
			f.TextRight(f.W, y, kit.Took(e.Sub(j.StartedAt)), th.Dim)
		}
		y++
		names := min(24, f.W/3)
		track := f.W - names - 10
		show := len(j.Steps)
		if len(jobs.Val)*4 > f.H && j.State == forge.Passed { // room for the ones that matter
			show = 0
		}
		for _, st := range j.Steps[:show] {
			if y >= f.H {
				break
			}
			m, c := kit.StateMark(th, st.State, f.Now)
			f.Put(2, y, m, c)
			f.Text(4, y, canvas.Trunc(st.Name, names), th.Text)
			if track > 4 && !st.StartedAt.IsZero() {
				e := st.EndedAt
				if e.IsZero() {
					e = f.Wall
				}
				from := st.StartedAt.Sub(run.StartedAt).Seconds() / whole * float64(track)
				to := max(e.Sub(run.StartedAt).Seconds()/whole*float64(track), from+0.5)
				for k := range track {
					f.Put(names+5+k, y, '╌', canvas.Mix(th.BG, th.Line, 0.5))
					if float64(k)+1 > from && float64(k) < to {
						f.Put(names+5+k, y, '━', c)
					}
				}
				f.TextRight(f.W, y, kit.Took(e.Sub(st.StartedAt)), th.Dim)
			} else {
				f.TextRight(f.W, y, st.State.String(), th.Dim)
			}
			y++
		}
		y++
	}
}

func (s *Screen) issueKeys(k string) (cmd cmd) {
	switch {
	case s.read.Key(k):
	case k == "esc" || k == "left" || k == "h":
		s.back()
	case k == "w":
		return s.giveIssue()
	case k == "c":
		return s.comment(s.issue.ref, s.issue.number)
	case k == "o":
		return s.browse()
	}
	return nil
}

func (s *Screen) drawIssue(f *frame.Frame) {
	th := f.Theme
	is := s.hub.Issue(s.issue.ref, s.issue.number)
	if trouble(f, is.Err, is.Known) {
		return
	}
	if !is.Known {
		kit.Shimmer(f, 14)
		return
	}
	v := is.Val
	word, col := "OPEN", th.Good
	if !v.Open {
		word, col = "CLOSED", th.Dim
	}
	x := kit.Pill(f, 0, 0, word, col)
	x = f.Text(x, 0, fmt.Sprintf("#%d ", v.Number), th.Dim)
	f.TextAttr(x, 0, canvas.Trunc(v.Title, f.W-x), th.Bright, canvas.Bold)
	x = f.Text(0, 1, v.Author+" opened it "+kit.Ago(v.CreatedAt, f.Wall)+" ago", th.Dim) + 2
	for _, b := range v.Labels {
		x = kit.Tag(f, x, 1, b)
	}
	_, r := f.Bounds().CutTop(3)
	g := f.Sub(r)
	w := min(g.W-3, 96)
	page := s.md.Lines(th, orNone(v.Body), w)
	rows := make([]row, 0, len(page)+20)
	for _, l := range page {
		rows = append(rows, row{text: l})
	}
	if n := len(v.Comments); v.Count > n {
		rows = append(rows, row{}, row{head: atMost(n, v.Count, "comment"), col: th.Dim})
	}
	rows = s.talk(rows, th, v.Comments, w, f.Wall)
	s.pour(g, &s.read, rows)
}
