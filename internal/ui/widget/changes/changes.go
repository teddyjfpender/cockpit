// Package changes shows what files a change touches, line by line: a tree of the files, the
// diff in one column or two, and a map of the whole.
//
// Contract: the owner passes the same files on every call until they change. Clicks come
// back as [Pick] messages, which the owner hands to [View.Pick].
package changes

import (
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// View is where the reader is in a change.
type View struct {
	Split bool // old and new side by side

	id     string
	scroll kit.Scroll
	side   int // columns scrolled to the right
	viewed map[string]bool

	built struct { // the rows are built once for each of these
		first  *diff.File
		files  int
		split  bool
		viewed int
		said   uint64
		wide   int
		th     *theme.Theme
	}
	threads []diff.Thread
	said    uint64 // tells one state of the threads from another
	wide    int
	th      *theme.Theme
	md      kit.Markdown
	talks   []int // rows where threads begin
	rows    []drow
	hunks   []int    // rows where hunks begin
	heads   []int    // rows where files begin
	keys    []string // names each file, also when a path comes twice
	inks    map[string]ink
	next    int // a file to go to as soon as its row is known, or -1
}

// ink is the colours of a file's source, and the lines that it was made for.
type ink struct {
	first *diff.Line
	runs  map[*diff.Line][]kit.Run
}

type kind uint8

const (
	gapRow kind = iota
	fileRow
	hunkRow
	noteRow
	lineRow
	remarkRow
)

// drow is one row of the diff. In a split view, a row holds an old and a new line.
type drow struct {
	kind kind
	file int
	hunk *diff.Hunk
	a, b *diff.Line // a unified row only has a
	note string
	said *remark
}

// Pick is a click on a file or a row.
type Pick struct {
	id        string
	file, row int // one of them is -1
}

// New makes a view. The ID tells it from others on the screen.
func New(id string) *View {
	return &View{id: id, scroll: kit.Scroll{ID: id + "/diff"}, viewed: map[string]bool{}, inks: map[string]ink{}, next: -1}
}

// ToFile is the click that opens a file.
func (p *View) ToFile(i int) Pick { return Pick{p.id, i, -1} }

// Pick carries out a click.
func (p *View) Pick(m Pick) {
	switch {
	case m.id != p.id:
	case m.file < 0:
		p.scroll.Top = m.row
	default:
		p.next = m.file
	}
}

// Wheel scrolls.
func (p *View) Wheel(e frame.Pointer) {
	if e.DX != 0 {
		p.side = max(0, p.side+e.DX*4)
		return
	}
	p.scroll.Wheel(e.DY)
}

func sum(f *diff.File) uint64 {
	h := fnv.New64a()
	for _, hk := range f.Hunks {
		for _, l := range hk.Lines {
			_, _ = h.Write([]byte{byte(l.Op)})
			_, _ = io.WriteString(h, l.Text)
			_, _ = h.Write([]byte{'\n'})
		}
	}
	return h.Sum64()
}

// done counts the files that have been viewed as they are now.
func (p *View) done() int {
	n := 0
	for _, k := range p.keys {
		if p.viewed[k] {
			n++
		}
	}
	return n
}

// build lays the files out in rows.
func (p *View) build(files []diff.File) {
	if len(files) == 0 {
		p.rows, p.hunks, p.heads, p.built.files = nil, nil, nil, 0
		return
	}
	if p.built.first == &files[0] && p.built.files == len(files) && p.built.split == p.Split && p.built.viewed == len(p.viewed) &&
		p.built.said == p.said && (len(p.threads) == 0 || p.built.wide == p.wide && p.built.th == p.th) {
		return
	}
	at, back := p.file(), p.anchor()
	p.built.said, p.built.wide, p.built.th = p.said, p.wide, p.th
	p.built.first, p.built.files, p.built.split, p.built.viewed = &files[0], len(files), p.Split, len(p.viewed)
	p.rows, p.hunks, p.heads, p.keys, p.talks = p.rows[:0], p.hunks[:0], p.heads[:0], p.keys[:0], p.talks[:0]
	seen := map[string]int{}
	for i := range files {
		// A file that changes again is another one to view, so its key follows its content.
		p.keys = append(p.keys, fmt.Sprintf("%s#%d#%x", files[i].Path, seen[files[i].Path], sum(&files[i])))
		seen[files[i].Path]++
	}
	for i := range files {
		f := &files[i]
		if i > 0 {
			p.rows = append(p.rows, drow{kind: gapRow, file: i})
		}
		p.heads = append(p.heads, len(p.rows))
		p.rows = append(p.rows, drow{kind: fileRow, file: i})
		if p.viewed[p.keys[i]] {
			continue
		}
		if f.Note != "" {
			p.rows = append(p.rows, drow{kind: noteRow, file: i, note: f.Note})
		}
		p.below(i, f.Path, func(t *diff.Thread) bool { return t.Line == 0 })
		for h := range f.Hunks {
			hk := &f.Hunks[h]
			p.hunks = append(p.hunks, len(p.rows))
			p.rows = append(p.rows, drow{kind: hunkRow, file: i, hunk: hk})
			for _, r := range p.lines(i, hk) {
				p.rows = append(p.rows, r)
				p.below(i, f.Path, func(t *diff.Thread) bool { return t.At(r.a) || r.b != r.a && t.At(r.b) })
			}
		}
		p.ink(p.keys[i], f)
	}
	if !back() && at >= 0 && at < len(p.heads) && p.scroll.Top > 0 {
		p.scroll.Top = p.heads[at]
	}
}

func (p *View) lines(file int, h *diff.Hunk) []drow {
	out := make([]drow, 0, len(h.Lines))
	if !p.Split {
		for i := range h.Lines {
			out = append(out, drow{kind: lineRow, file: file, a: &h.Lines[i]})
		}
		return out
	}
	for i := 0; i < len(h.Lines); {
		if h.Lines[i].Op == diff.Same {
			out = append(out, drow{kind: lineRow, file: file, a: &h.Lines[i], b: &h.Lines[i]})
			i++
			continue
		}
		var olds, news []*diff.Line // a block of removals and additions, side by side
		for ; i < len(h.Lines) && h.Lines[i].Op != diff.Same; i++ {
			if h.Lines[i].Op == diff.Del {
				olds = append(olds, &h.Lines[i])
			} else {
				news = append(news, &h.Lines[i])
			}
		}
		for k := range max(len(olds), len(news)) {
			r := drow{kind: lineRow, file: file}
			if k < len(olds) {
				r.a = olds[k]
			}
			if k < len(news) {
				r.b = news[k]
			}
			out = append(out, r)
		}
	}
	return out
}

// ink colours a file's source. Old and new lines are read as separate texts, so that a
// comment opened in one does not swallow the other.
func (p *View) ink(key string, f *diff.File) {
	if len(f.Hunks) == 0 || len(f.Hunks[0].Lines) == 0 || f.Additions+f.Deletions > 20000 {
		return
	}
	first := &f.Hunks[0].Lines[0]
	if p.inks[key].first == first {
		return
	}
	m := map[*diff.Line][]kit.Run{}
	p.inks[key] = ink{first, m}
	for _, skip := range []diff.Op{diff.Add, diff.Del} {
		var ls []*diff.Line
		var text []string
		for h := range f.Hunks {
			for i := range f.Hunks[h].Lines {
				if l := &f.Hunks[h].Lines[i]; l.Op != skip {
					ls, text = append(ls, l), append(text, l.Text)
				}
			}
		}
		for i, runs := range kit.Highlight(f.Path, text) {
			m[ls[i]] = runs
		}
	}
}

// file is the file at the top of the view.
func (p *View) file() int {
	at := -1
	for i, r := range p.heads {
		if r <= p.scroll.Top {
			at = i
		}
	}
	return at
}

// Key moves through the change.
func (p *View) Key(k string, files []diff.File) {
	p.build(files)
	step := func(rows []int, d int) {
		best := -1
		for _, r := range rows {
			if d > 0 && r > p.scroll.Top {
				best = r
				break
			}
			if d < 0 && r < p.scroll.Top {
				best = r
			}
		}
		if best >= 0 {
			p.scroll.Top = best
		}
	}
	switch k {
	case "n":
		step(p.hunks, 1)
	case "p", "N":
		step(p.hunks, -1)
	case ".", ",":
		rows := make([]int, len(p.talks))
		for i, r := range p.talks { // with the lines that it is about above it
			rows[i] = max(r-6, 0)
		}
		step(rows, map[string]int{".": 1, ",": -1}[k])
	case "]", "J":
		step(p.heads, 1)
	case "[", "K":
		step(p.heads, -1)
	case "s":
		p.Split = !p.Split
	case "right", "l":
		p.side += 8
	case "left", "h":
		p.side = max(0, p.side-8)
	case "v":
		if i := max(p.file(), 0); i < len(files) {
			name := p.keys[i]
			if p.viewed[name] {
				delete(p.viewed, name)
			} else {
				p.viewed[name] = true
			}
			p.build(files)
		}
	default:
		p.scroll.Key(k)
	}
}

// Draw draws the change.
func (p *View) Draw(f *frame.Frame, files []diff.File) {
	r := f.Bounds()
	var left, mini canvas.Rect
	if f.W >= 110 {
		left, r = r.CutLeft(34)
		_, r = r.CutLeft(1)
	}
	mini, r = r.CutRight(3)
	p.th, p.wide = f.Theme, r.W-1
	p.build(files)
	if p.next >= 0 && p.next < len(p.heads) {
		p.scroll.Top = p.heads[p.next]
	}
	p.next = -1
	if left.W > 0 {
		p.drawTree(f.Sub(left), files)
	}
	g := f.Sub(r)
	first := p.scroll.View(g, len(p.rows))
	g.W--
	for y := range g.H {
		if i := first + y; i >= 0 && i < len(p.rows) {
			p.drawRow(g.Sub(canvas.Rect{Y: y, W: g.W, H: 1}), p.rows[i], files)
		}
	}
	// The name of the file stays in sight while its lines go by.
	if i := p.file(); i >= 0 && first < len(p.rows) && first > p.heads[i] && p.rows[first].kind != gapRow {
		p.drawRow(g.Sub(canvas.Rect{W: g.W, H: 1}), drow{kind: fileRow, file: p.rows[first].file}, files)
	}
	p.drawMini(f.Sub(mini), first, g.H)
}

func (p *View) drawTree(f *frame.Frame, files []diff.File) {
	th := f.Theme
	g := kit.Panel{ID: p.id + "/tree", Title: "FILES", Icon: icon.Files, Right: fmt.Sprintf("%d of %d viewed", p.done(), len(files))}.Draw(f, f.Bounds())
	at := max(p.file(), 0)
	top := max(0, min(at-g.H/2, len(files)-g.H))
	kit.Glide(g, g.Ease(p.id+"/tree/at", float64(at-top), nil), 1, true)
	for y := range min(g.H, len(files)-top) {
		x := files[top+y]
		id := fmt.Sprintf("%s/tree/%d", p.id, top+y)
		g.Hit(canvas.Rect{Y: y, W: g.W, H: 1}, id, p.ToFile(top+y))
		mark, col := statusMark(f, x.Status)
		if p.viewed[p.keys[top+y]] {
			mark, col = icon.Passed, th.Dim
		}
		g.Put(1, y, mark, col)
		churn := fmt.Sprintf("+%s −%s", kit.Num(x.Additions), kit.Num(x.Deletions))
		name := th.Text
		switch {
		case p.viewed[p.keys[top+y]]:
			name = th.Dim
		case top+y == at || g.Hot(id):
			name = th.Bright
		}
		from := g.Icon(3, y, icon.File(x.Path), th.Dim)
		g.Text(from, y, Shorten(x.Path, g.W-len(churn)-from), name)
		g.TextRight(g.W, y, churn, th.Dim)
	}
}

func statusMark(f *frame.Frame, s diff.Status) (rune, canvas.RGB) {
	th := f.Theme
	switch s {
	case diff.Added:
		return icon.Added, th.Good
	case diff.Removed:
		return icon.Removed, th.Bad
	case diff.Renamed:
		return icon.Renamed, th.Accent
	case diff.Modified:
	}
	return icon.Modified, th.Warn
}

func (p *View) drawRow(f *frame.Frame, r drow, files []diff.File) {
	th := f.Theme
	switch r.kind {
	case fileRow:
		x := files[r.file]
		f.Fill(f.Bounds(), th.Raise)
		mark, col := statusMark(f, x.Status)
		f.TextAttr(1, 0, string(mark), col, canvas.Bold)
		name := x.Path
		if x.OldPath != "" && x.OldPath != x.Path {
			name = x.OldPath + " → " + x.Path
		}
		word := fmt.Sprintf("+%d −%d", x.Additions, x.Deletions)
		if p.viewed[p.keys[r.file]] {
			word = "VIEWED  " + word
		}
		f.TextAttr(3, 0, Shorten(name, f.W-canvas.Width(word)-6), th.Bright, canvas.Bold)
		f.TextRight(f.W-1, 0, word, th.Dim)
	case hunkRow:
		h := r.hunk
		x := f.Text(1, 0, fmt.Sprintf("┄┄ %d", h.NewStart), th.Accent) + 1
		x = f.Text(x, 0, canvas.Trunc(strings.TrimSpace(h.Section), f.W-x-4), th.Dim) + 1
		f.HLine(x, 0, f.W-x, '┄', th.Line)
	case noteRow:
		f.Text(3, 0, r.note, th.Dim)
	case lineRow:
		if !p.Split {
			p.drawLine(f, r.a, p.keys[r.file], true, true)
			return
		}
		half := f.W / 2
		p.drawLine(f.Sub(canvas.Rect{W: half, H: 1}), r.a, p.keys[r.file], true, false)
		p.drawLine(f.Sub(canvas.Rect{X: half, W: f.W - half, H: 1}), r.b, p.keys[r.file], false, true)
	case remarkRow:
		p.drawRemark(f, r.said)
	case gapRow:
	}
}

// drawLine draws a line of source with its numbers, its colours, and the words that
// changed on a stronger ground.
func (p *View) drawLine(f *frame.Frame, l *diff.Line, key string, old, now bool) {
	th := f.Theme
	if l == nil {
		f.Fill(f.Bounds(), canvas.Mix(th.BG, th.Raise, 0.35))
		return
	}
	bg, strong, sign, tone := th.BG, th.BG, ' ', th.Dim
	switch l.Op {
	case diff.Add:
		sign, tone = '+', th.Good
	case diff.Del:
		sign, tone = '−', th.Bad
	case diff.Same:
	}
	if l.Op != diff.Same {
		bg, strong = canvas.Mix(th.BG, tone, 0.13), canvas.Mix(th.BG, tone, 0.36)
		f.Fill(f.Bounds(), bg)
	}
	num := func(x, n int) {
		if n > 0 {
			f.TextRight(x, 0, strconv.Itoa(n), canvas.Mix(th.Line, th.Dim, 0.6))
		}
	}
	x := 5
	if old {
		num(x, l.Old)
		x += 5
	}
	if now {
		num(x, l.New)
		x += 5
	}
	x -= 4
	f.TextAttr(x, 0, string(sign), tone, canvas.Bold)
	x += 2
	runs := p.inks[key].runs[l]
	run, word, col := 0, 0, x-p.side
	for i, r := range l.Text {
		for run < len(runs) && i >= runs[run].End {
			run++
		}
		t := kit.Plain
		if run < len(runs) {
			t = runs[run].Token
		}
		for word < len(l.Words) && i >= l.Words[word].To {
			word++
		}
		ground := bg
		if word < len(l.Words) && i >= l.Words[word].From {
			ground = strong
		}
		w := canvas.RuneWidth(r)
		if r == '\t' {
			w = 4 - (col-x+p.side)%4
			r = ' '
			for k := 1; k < w; k++ {
				if col+k >= x && col+k < f.W {
					f.Set(col+k, 0, canvas.Cell{Bg: ground})
				}
			}
		}
		if col >= x && col+min(w, 2) <= f.W && w > 0 {
			f.Set(col, 0, canvas.Cell{Bg: ground})
			if w == 2 && r != ' ' {
				f.Set(col+1, 0, canvas.Cell{Bg: ground})
			}
			f.Text(col, 0, string(r), kit.Shade(th, t))
		}
		col += w
	}
	if col > f.W {
		f.Put(f.W-1, 0, '›', th.Dim)
	}
}

// drawMini draws the whole diff in one narrow column: where lines were added or removed,
// and which part is in view.
func (p *View) drawMini(f *frame.Frame, first, seen int) {
	th := f.Theme
	n := len(p.rows)
	if n == 0 || f.H == 0 {
		return
	}
	per := max(float64(n)/float64(f.H*2), 0.5)
	tone := func(half int) (canvas.RGB, bool) {
		add, del := 0, 0
		for i := int(float64(half) * per); i < int(math.Ceil(float64(half+1)*per)) && i < n; i++ {
			if p.rows[i].kind == remarkRow {
				return th.Accent, true
			}
			for _, l := range []*diff.Line{p.rows[i].a, p.rows[i].b} {
				if l != nil && l.Op == diff.Add {
					add++
				} else if l != nil && l.Op == diff.Del {
					del++
				}
			}
		}
		if add+del == 0 {
			return th.BG, float64(half)*per < float64(n)
		}
		return canvas.Mix(th.Bad, th.Good, float64(add)/float64(add+del)), true
	}
	for y := range f.H {
		up, ok := tone(y * 2)
		if !ok {
			break
		}
		down, _ := tone(y*2 + 1)
		at := float64(y*2) * per
		ground := canvas.Mix(th.BG, th.Raise, 0.3)
		if at+per*2 > float64(first) && at < float64(first+seen) {
			ground = canvas.Mix(th.BG, th.Raise, 1)
		}
		for x := 1; x < 3; x++ {
			u, d := up, down
			if u == th.BG {
				u = ground
			}
			if d == th.BG {
				d = ground
			}
			f.Set(x, y, canvas.Cell{R: '▀', Fg: u, Bg: d})
		}
		f.Hit(canvas.Rect{X: 0, Y: y, W: 3, H: 1}, fmt.Sprintf("%s/mini/%d", p.id, y), Pick{p.id, -1, max(0, int(at)-seen/2)})
	}
}

// Shorten cuts a path at the front, because the end tells files apart.
func Shorten(p string, w int) string {
	if canvas.Width(p) <= w {
		return p
	}
	r := []rune(p)
	return "…" + string(r[max(0, len(r)-max(w, 1)+1):])
}
