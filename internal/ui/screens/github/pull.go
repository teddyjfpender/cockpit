package github

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
)

type cmd = tea.Cmd

type page int

const (
	summary page = iota
	diffs
	talk
	pages
)

// row is one row of running text: rendered Markdown, or a heading.
type row struct {
	text string // styled
	head string
	note string
	col  canvas.RGB
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "*There is no description.*"
	}
	return s
}

// talk adds comments to running text.
func (s *Screen) talk(rows []row, th *theme.Theme, cs []forge.Comment, w int, now time.Time) []row {
	for _, c := range cs {
		rows = append(rows, row{}, row{head: c.Author, note: kit.Ago(c.At, now) + " ago", col: th.Accent})
		for _, l := range s.md.Lines(th, c.Body, w-2) {
			rows = append(rows, row{text: "  " + l})
		}
	}
	return rows
}

// pour draws running text with a scroll position.
func (s *Screen) pour(f *frame.Frame, sc *kit.Scroll, rows []row) {
	th := f.Theme
	first := sc.View(f, len(rows))
	for y := range f.H {
		if y+first >= len(rows) || y+first < 0 {
			continue
		}
		r := rows[y+first]
		if r.head == "" {
			f.Styled(0, y, r.text, th.Text)
			continue
		}
		x := f.Text(0, y, "● ", r.col)
		x = f.TextAttr(x, y, r.head, th.Bright, canvas.Bold) + 1
		f.Text(x, y, r.note, th.Dim)
	}
}

func (s *Screen) detail() forge.PullDetail { return s.hub.Pull(s.pull.ref, s.pull.number).Val }

func (s *Screen) pullKeys(k string) cmd {
	p := s.pull
	switch k {
	case "esc":
		s.back()
		return nil
	case "tab":
		p.page = (p.page + 1) % pages
		return nil
	case "shift+tab":
		p.page = (p.page + pages - 1) % pages
		return nil
	case "c":
		return s.comment(p.ref, p.number)
	case "a":
		return s.review(forge.Approved, "Approve", "Approved")
	case "x":
		return s.review(forge.ChangesRequested, "Ask for changes", "The changes are asked for")
	case "w":
		return s.givePull()
	case "f":
		return s.openCheck(-1)
	case "M":
		return s.merge()
	case "o":
		return s.browse()
	case "m":
		return s.toMap()
	}
	if p.page == diffs {
		p.diff.Key(k, s.hub.Files(p.ref, p.number).Val.List)
		return nil
	}
	if k == "enter" || k == "d" {
		p.page = diffs
		return nil
	}
	p.text.Key(k)
	return nil
}

// unseen says why a verdict has to wait: it is about one commit, the one that the page
// and the diff show.
func (s *Screen) unseen() string {
	d := s.hub.Pull(s.pull.ref, s.pull.number)
	files := s.hub.Files(s.pull.ref, s.pull.number)
	switch {
	case !d.Known && d.Err != nil:
		return "The pull request can't be read: " + d.Err.Error()
	case !d.Known || d.Val.HeadSHA == "":
		return "The pull request is still being read"
	case files.Known && files.Val.Head != "" && files.Val.Head != d.Val.HeadSHA:
		return "Somebody pushed. Look at the new changes first: they are being read"
	}
	return ""
}

func (s *Screen) review(v forge.Verdict, title, say string) cmd {
	if why := s.unseen(); why != "" {
		return frame.Say(why)
	}
	p, sha, body := s.pull, s.detail().HeadSHA, new(string)
	what := title + " " + p.ref.String() + numbered(p.number)
	return s.compose(what, fmt.Sprintf("At commit %.7s.\n\n", sha), title, v == forge.ChangesRequested, body,
		s.post(p.ref, what, body, say, func(ctx context.Context, w port.ForgeWriter) error {
			return w.Review(ctx, p.ref, p.number, v, sha, *body)
		}))
}

func (s *Screen) merge() cmd {
	if why := s.unseen(); why != "" {
		return frame.Say(why)
	}
	p, d := s.pull, s.detail()
	switch {
	case d.State != forge.Open:
		return frame.Say("Only an open pull request can be merged: this one is " + strings.ToLower(d.State.String()))
	case d.Conflicts:
		return frame.Say("It conflicts with " + d.Base + " and can't be merged yet")
	}
	body := fmt.Sprintf("%s goes from %s into %s, at commit %.7s. If somebody pushes before this arrives, GitHub refuses the merge.", d.Title, d.Head, d.Base, d.HeadSHA)
	if d.CI != forge.Passed {
		body += "\n\nBeware: " + ciWord(d.CI) + "."
	}
	return frame.Send(frame.Ask{
		Title: "Merge " + p.ref.String() + numbered(p.number) + "?", Body: body, Yes: "Merge", Danger: d.CI != forge.Passed,
		Then: s.write(p.ref, "Merged into "+d.Base, func(ctx context.Context, w port.ForgeWriter) error {
			return w.Merge(ctx, p.ref, p.number, d.HeadSHA)
		}),
	})
}

// touched places the changed files on the map of the stack.
func (s *Screen) touched() frame.OnMap {
	id := s.hub.StackID(s.pull.ref)
	fs := s.hub.Files(s.pull.ref, s.pull.number).Val.List
	paths := make([]string, len(fs))
	for i, f := range fs {
		paths[i] = f.Path
	}
	lit := s.atlas.Touched(id, paths)
	m := s.mapOf(id)
	for i := range s.atlas.Maps {
		if c := &s.atlas.Maps[i]; count(c, lit) > count(m, lit) {
			m = c
		}
	}
	return frame.OnMap{Map: m.ID, Lit: lit, Title: string(id) + numbered(s.pull.number)}
}

func (p *pullView) keys() []key.Binding {
	out := []key.Binding{kit.Bind("tab", "next page")}
	if p.page == diffs {
		out = append(out, kit.Bind("↑↓", "scroll"), kit.Bind("n/p", "hunk"), kit.Bind("]/[", "file"), kit.Bind("s", "split"), kit.Bind("v", "viewed"), kit.Bind(",/.", "review comment"), kit.Bind("←→", "sideways"))
	} else {
		out = append(out, kit.Bind("d", "diff"))
	}
	return append(out, kit.Bind("f", "why checks fail"), kit.Bind("w", "give to an agent"), kit.Bind("c", "comment"), kit.Bind("a", "approve"), kit.Bind("x", "ask changes"), kit.Bind("M", "merge"), kit.Bind("m", "on the map"), kit.Bind("esc", "back"))
}

func (s *Screen) drawPull(f *frame.Frame) {
	th := f.Theme
	p := s.pull
	slot := s.hub.Pull(p.ref, p.number)
	d := slot.Val
	if !slot.Known { // show what the list already knew
		for _, x := range slices.Concat(s.pullList(), s.hub.Pulls(p.ref, port.OnlyOpen).Val) {
			if x.Number == p.number {
				d.Pull = x
			}
		}
	}
	x := f.Text(0, 0, "‹ ", th.Accent)
	x = f.Text(x, 0, p.ref.String()+" ", th.Dim)
	f.Hit(canvas.Rect{W: x, H: 1}, "gh/back", goBack{})
	x = f.Icon(x, 0, kit.PullIcon(d.State), kit.PullColor(th, d.State))
	x = kit.Pill(f, x, 0, d.State.String(), kit.PullColor(th, d.State))
	if d.Conflicts {
		x = kit.Pill(f, x, 0, "CONFLICTS", th.Bad)
	}
	mark, col := kit.StateMark(th, d.CI, f.Now)
	x = f.TextAttr(x, 0, string(mark)+" "+ciWord(d.CI), col, canvas.Bold) + 2
	if d.Review != forge.NoReview {
		x = f.TextAttr(x, 0, d.Review.String(), kit.VerdictColor(th, d.Review), canvas.Bold) + 2
	}
	if x+22 < f.W {
		s.churn(f, f.W, 0, d.Additions, d.Deletions)
	}
	x = f.TextAttr(0, 1, "#"+strconv.Itoa(p.number)+" ", th.Dim, canvas.Bold)
	f.TextAttr(x, 1, canvas.Trunc(d.Title, f.W-x), th.Bright, canvas.Bold)
	x = f.Text(0, 2, d.Author+" ", th.Accent)
	x = f.Text(x, 2, "wants ", th.Dim)
	x = f.Icon(x, 2, icon.Branch, th.Dim)
	x = f.Text(x, 2, canvas.Trunc(d.Head, f.W/2), th.Text)
	x = f.Text(x, 2, " in ", th.Dim)
	x = f.Text(x, 2, d.Base, th.Text) + 2
	for _, l := range d.Labels {
		x = kit.Tag(f, x, 2, l)
	}
	files := s.hub.Files(p.ref, p.number)
	kit.Tabs(f, "gh/pages", 1, 4, []kit.Tab{
		{Name: "Summary", Icon: icon.Book}, {Name: "Changes", Icon: icon.Files, Note: kit.Num(d.ChangedFiles)}, {Name: "Conversation", Icon: icon.Discuss, Note: kit.Num(len(d.Comments) + len(d.Reviews))},
	}, int(p.page), func(i int) tea.Msg { return pickPage{page(i)} })
	if slot.Loading || files.Loading {
		f.TextRight(f.W, 4, string(kit.Spin(f.Now))+" reading", th.Dim)
	}
	_, r := f.Bounds().CutTop(6)
	g := f.Sub(r)
	if trouble(g, slot.Err, slot.Known) {
		return
	}
	switch p.page {
	case summary:
		s.drawSummary(g, d, slot.Known)
	case diffs:
		s.drawChanges(g)
	case talk, pages:
		s.drawTalk(g, d, slot.Known)
	}
}

func (s *Screen) drawSummary(f *frame.Frame, d forge.PullDetail, known bool) {
	th := f.Theme
	r := f.Bounds()
	if f.W >= 100 {
		var right canvas.Rect
		right, r = r.CutRight(f.W * 48 / 100)
		_, r = r.CutRight(3)
		s.drawSide(f.Sub(right), d)
	}
	g := f.Sub(r)
	if !known {
		kit.Shimmer(g, 14)
		return
	}
	w := min(g.W-2, 92)
	rows := make([]row, 0, 40)
	for _, l := range s.md.Lines(th, orNone(d.Body), w) {
		rows = append(rows, row{text: l})
	}
	rows = append(rows, row{}, row{head: atMost(len(d.Commits), d.CommitCount, "commit"), col: th.Dim})
	for _, c := range d.Commits {
		rows = append(rows, row{head: c.Short(), note: canvas.Trunc(c.Subject, w-22) + "  " + kit.Ago(c.At, f.Wall), col: th.Accent})
	}
	s.pour(g, &s.pull.text, rows)
}

func (s *Screen) drawSide(f *frame.Frame, d forge.PullDetail) {
	th := f.Theme
	r := f.Bounds()
	var top canvas.Rect
	if n := len(d.Checks); n > 0 {
		top, r = r.CutTop(min(n+1, max(4, r.H/4)))
		g := kit.Panel{ID: "gh/checks", Title: "CHECKS", Icon: icon.Checks, Right: tally(d.Checks, d.CheckCount)}.Draw(f, top)
		cs := make([]int, n)
		for i := range cs {
			cs[i] = i
		}
		slices.SortStableFunc(cs, func(a, b int) int { return urgent(d.Checks[b].State) - urgent(d.Checks[a].State) })
		for y, i := range cs {
			c, id := d.Checks[i], fmt.Sprintf("gh/check/%d", i)
			if y == g.H-1 && len(cs) > g.H {
				g.Text(2, y, fmt.Sprintf("and %d more", len(cs)-y), th.Dim)
				break
			}
			mark, col := kit.StateMark(th, c.State, f.Now)
			g.TextAttr(0, y, string(mark), col, canvas.Bold)
			word := c.State.String()
			if c.State == forge.Passed && c.Took > 0 {
				word = kit.Took(c.Took)
			}
			g.TextRight(g.W, y, word, col)
			name := th.Text
			if g.Hot(id) {
				name = th.Bright
			}
			g.Hit(canvas.Rect{Y: y, W: g.W, H: 1}, id, pickCheck{i})
			x := g.Text(2, y, canvas.Trunc(c.Name, g.W-len(word)-5), name)
			if x+len(c.Workflow)+len(word)+3 < g.W {
				g.Text(x+1, y, c.Workflow, th.Dim)
			}
		}
		_, r = r.CutTop(1)
	}
	r = s.drawBench(f, r, &d)
	files := s.hub.Files(s.pull.ref, s.pull.number)
	n := len(files.Val.List)
	top, r = r.CutTop(min(max(n, 3)+1, max(5, r.H*2/5)))
	g := kit.Panel{ID: "gh/files", Title: "FILES", Icon: icon.Files, Right: "enter for the diff"}.Draw(f, top)
	if !trouble(g, files.Err, files.Known) && !files.Known {
		kit.Shimmer(g, 4)
	}
	most := 1
	for _, x := range files.Val.List {
		most = max(most, x.Additions+x.Deletions)
	}
	for y, x := range files.Val.List {
		if y == g.H-1 && n > g.H {
			g.Text(0, y, fmt.Sprintf("and %d more", n-y), th.Dim)
			break
		}
		id := fmt.Sprintf("gh/file/%d", y)
		col := th.Text
		if g.Hot(id) {
			col = th.Bright
		}
		g.Hit(canvas.Rect{Y: y, W: g.W, H: 1}, id, s.pull.diff.ToFile(y))
		bar := g.W / 4
		from := g.Icon(0, y, icon.File(x.Path), th.Dim)
		g.Text(from, y, changes.Shorten(x.Path, g.W-bar-13-from), col)
		// The bar's length is the size of the change against the largest one.
		k := float64(x.Additions+x.Deletions) / float64(most) * float64(bar)
		for i := range bar {
			if float64(i) < max(k, 1) {
				c := th.Bad
				if float64(i) < k*float64(x.Additions)/float64(max(x.Additions+x.Deletions, 1)) {
					c = th.Good
				}
				g.Put(g.W-bar+i, y, '▆', c)
			}
		}
		g.TextRight(g.W-bar-1, y, fmt.Sprintf("+%s −%s", kit.Num(x.Additions), kit.Num(x.Deletions)), th.Dim)
	}
	_, r = r.CutTop(1)
	id := s.hub.StackID(s.pull.ref)
	if id == "" || r.H < 5 || !files.Known {
		return
	}
	t := s.touched()
	if len(t.Lit) == 0 { // a map without a mark on it says nothing
		return
	}
	g = kit.Panel{ID: "gh/touched", Title: "STATIONS TOUCHED", Icon: icon.Map, Right: "m", Color: th.Repo(id)}.Draw(f, r)
	s.drawMap(g, id, t.Lit)
}

func urgent(s forge.State) int {
	switch s {
	case forge.Failed:
		return 3
	case forge.Running, forge.Queued:
		return 2
	case forge.Cancelled:
		return 1
	case forge.NoChecks, forge.Unread, forge.Passed, forge.Skipped:
	}
	return 0
}

// atMost counts things of which only the latest have been read.
func atMost(n, all int, what string) string {
	if all > n {
		return fmt.Sprintf("the latest %d of %d %ss", n, all, what)
	}
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func tally(cs []forge.Check, all int) string {
	n := 0
	for _, c := range cs {
		if c.State == forge.Passed || c.State == forge.Skipped {
			n++
		}
	}
	if all > len(cs) {
		return fmt.Sprintf("%d of %d, and %d not read", n, len(cs), all-len(cs))
	}
	return fmt.Sprintf("%d of %d", n, len(cs))
}

func (s *Screen) drawTalk(f *frame.Frame, d forge.PullDetail, known bool) {
	if !known {
		kit.Shimmer(f, 12)
		return
	}
	th := f.Theme
	w := min(f.W-3, 96)
	var rows []row
	type said struct {
		at   time.Time
		rows []row
	}
	var all []said
	for _, r := range d.Reviews {
		x := []row{{}, {head: r.Author, note: r.Verdict.String() + ", " + kit.Ago(r.At, f.Wall) + " ago", col: kit.VerdictColor(th, r.Verdict)}}
		if r.Inline > 0 {
			x = append(x, row{text: "  " + atMost(r.Inline, 0, "comment") + " on lines of the diff, shown there and below"})
		}
		if r.Body != "" {
			for _, l := range s.md.Lines(th, r.Body, w-2) {
				x = append(x, row{text: "  " + l})
			}
		}
		all = append(all, said{r.At, x})
	}
	for _, c := range d.Comments {
		all = append(all, said{c.At, s.talk(nil, th, []forge.Comment{c}, w, f.Wall)})
	}
	slices.SortStableFunc(all, func(a, b said) int { return a.at.Compare(b.at) })
	for _, a := range all {
		rows = append(rows, a.rows...)
	}
	rows = append(rows, s.threadRows(th, d, w, f.Wall)...)
	if len(rows) == 0 {
		kit.Empty(f, "Nobody has said anything", "Press c to be the first.")
		return
	}
	if n := len(d.Comments); d.Pull.Comments > n {
		rows = append([]row{{}, {head: atMost(n, d.Pull.Comments, "comment"), col: th.Dim}}, rows...)
	}
	s.pour(f, &s.pull.text, rows[1:])
}

func ciWord(s forge.State) string {
	if s == forge.NoChecks {
		return s.String()
	}
	return "CI " + s.String()
}
