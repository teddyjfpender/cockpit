package changes

import (
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/theme"
)

func change() []diff.File {
	return []diff.File{
		{Path: "a.c", Additions: 1, Deletions: 1, Hunks: diff.ParseHunks("@@ -1,4 +1,4 @@\n one\n-two\n+TWO\n three\n four")},
		{Path: "b.c", Additions: 1, Hunks: diff.ParseHunks("@@ -1,2 +1,3 @@\n x\n+y\n z")},
	}
}

func thread(path string, line int, old, done bool) diff.Thread {
	return diff.Thread{Path: path, Line: line, Old: old, Resolved: done, Remarks: []diff.Remark{{Author: "ann", Body: "why?"}}}
}

func text(l *diff.Line) string {
	if l == nil {
		return ""
	}
	return l.Text
}

func TestRemarksStandBelowTheirLines(t *testing.T) {
	files := change()
	for _, split := range []bool{false, true} {
		p := New("t")
		p.Split, p.th, p.wide = split, theme.All[0], 80
		p.Remarks([]diff.Thread{thread("a.c", 2, true, false), thread("a.c", 3, false, false), thread("b.c", 0, false, false), thread("b.c", 2, false, true), thread("c.c", 1, false, false)})
		p.build(files)
		var above []string
		for _, i := range p.talks {
			r := p.rows[i-1]
			if r.kind == fileRow {
				above = append(above, files[r.file].Path)
				continue
			}
			above = append(above, text(r.a)+"/"+text(r.b))
		}
		want := "two/ three/ b.c y/"
		if split {
			want = "two/TWO three/three b.c /y"
		}
		if got := strings.Join(above, " "); got != want {
			t.Errorf("split %v: remarks stand below %q, not %q", split, got, want)
		}
	}
}

// A remark that arrives while one reads must not move the text away.
func TestTheLineInViewStays(t *testing.T) {
	files := change()
	p := New("t")
	p.th, p.wide = theme.All[0], 80
	p.build(files)
	at := 0
	for i, r := range p.rows {
		if text(r.a) == "three" {
			at = i
		}
	}
	p.scroll.Top = at
	p.Remarks([]diff.Thread{thread("a.c", 1, false, false), thread("a.c", 2, false, false)})
	p.build(files)
	if p.scroll.Top == at || text(p.rows[p.scroll.Top].a) != "three" {
		t.Errorf("the view went from row %d to %d", at, p.scroll.Top)
	}
}

// Reading the same files again makes new lines of them. The reader stays where they were,
// also between two files.
func TestTheLineInViewStaysWhenReadAgain(t *testing.T) {
	for _, on := range []string{"three", "four", "gap"} {
		p := New("t")
		p.th, p.wide = theme.All[0], 80
		p.build(change())
		for i, r := range p.rows {
			if text(r.a) == on || on == "gap" && r.kind == gapRow {
				p.scroll.Top = i
				break
			}
		}
		was := p.scroll.Top
		p.build(change())
		if p.scroll.Top != was {
			t.Errorf("%s: from row %d to %d", on, was, p.scroll.Top)
		}
	}
}
