package changes

import (
	"fmt"
	"hash/fnv"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// remark is one row of what reviewers say below a line.
type remark struct {
	first bool // of its thread
	head  *diff.Remark
	note  string
	text  string // styled
}

const widest = 100 // columns of what reviewers write

// Remarks sets what reviewers say. It may be called before every drawing.
func (p *View) Remarks(ts []diff.Thread) {
	h := fnv.New64a()
	for i := range ts {
		t := &ts[i]
		_, _ = fmt.Fprintf(h, "%s\x00%d %v %v %d\x00", t.Path, t.Line, t.Old, t.Resolved, t.More)
		for _, r := range t.Remarks {
			_, _ = fmt.Fprintf(h, "%s\x00%s\x00", r.Author, r.Body)
		}
	}
	p.threads, p.said = ts, h.Sum64()
}

// Count is how many threads a list has, and how many of them are open.
func Count(ts []diff.Thread) (all, open int) {
	for i := range ts {
		if !ts[i].Resolved {
			open++
		}
	}
	return len(ts), open
}

// below adds the threads that belong under a row.
func (p *View) below(file int, path string, about func(*diff.Thread) bool) {
	if p.th == nil {
		return
	}
	for i := range p.threads {
		t := &p.threads[i]
		if t.Path != path || len(t.Remarks) == 0 || !about(t) {
			continue
		}
		p.talks = append(p.talks, len(p.rows))
		add := func(r remark) { p.rows = append(p.rows, drow{kind: remarkRow, file: file, said: &r}) }
		one := &t.Remarks[0]
		if t.Resolved {
			add(remark{first: true, head: one, note: fmt.Sprintf("RESOLVED, %d said", len(t.Remarks)+t.More)})
			continue
		}
		for k := range t.Remarks {
			m := &t.Remarks[k]
			r := remark{first: k == 0, head: m}
			if k == 0 && t.File {
				r.note = "about the whole file"
			} else if k == 0 && t.Line == 0 {
				r.note = "about a line that has changed since"
			}
			add(r)
			for _, l := range p.md.Lines(p.th, m.Body, min(p.wide-12, widest)) {
				add(remark{text: l})
			}
		}
		if t.More > 0 {
			add(remark{text: fmt.Sprintf("and %d more", t.More)})
		}
	}
}

func (p *View) drawRemark(f *frame.Frame, r *remark) {
	th := f.Theme
	f.Fill(f.Bounds(), canvas.Mix(th.BG, th.Raise, 0.6))
	f.Put(5, 0, '▎', th.Accent)
	if r.head == nil {
		f.Styled(9, 0, r.text, th.Text)
		return
	}
	mark := '›'
	if r.first && f.Icons {
		mark = icon.Comment
	}
	f.Put(7, 0, mark, th.Accent)
	x := f.TextAttr(9, 0, r.head.Author, th.Bright, canvas.Bold) + 1
	x = f.Text(x, 0, kit.Ago(r.head.At, f.Wall)+" ago", th.Dim) + 2
	f.Text(x, 0, canvas.Trunc(r.note, f.W-x), th.Warn)
}

// anchor remembers the line at the top of the view, so that it can stay there while rows
// come and go around it, and when the same files are read again. Between two files it is
// the last line of the first.
func (p *View) anchor() func() bool {
	none := func() bool { return false }
	top := p.scroll.Top
	if top <= 0 || top >= len(p.rows) {
		return none
	}
	at := top
	for at < len(p.rows) && p.rows[at].kind != gapRow && p.rows[at].kind != lineRow {
		at++
	}
	if at == len(p.rows) || p.rows[at].kind != lineRow {
		for at = top; at >= 0 && p.rows[at].kind != lineRow; at-- {
		}
	}
	if at < 0 {
		return none
	}
	r := p.rows[at]
	key, l := p.keys[r.file], r.a
	if l == nil {
		l = r.b
	}
	return func() bool {
		same := func(x *diff.Line) bool { return x != nil && x.Op == l.Op && x.Old == l.Old && x.New == l.New }
		for k := range p.rows {
			if r := &p.rows[k]; r.kind == lineRow && (same(r.a) || same(r.b)) && p.keys[r.file] == key {
				p.scroll.Top = max(k+top-at, 0)
				return true
			}
		}
		return false
	}
}
