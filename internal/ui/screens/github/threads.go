package github

import (
	"fmt"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
)

// threadRows writes out what reviewers say about lines, also about those that the change
// no longer has.
func (s *Screen) threadRows(th *theme.Theme, d forge.PullDetail, w int, now time.Time) []row {
	if len(d.Threads) == 0 {
		return nil
	}
	all, open := changes.Count(d.Threads)
	word := fmt.Sprintf("%d open, %d resolved", open, all-open)
	if d.ThreadCount > all {
		word += fmt.Sprintf(", %d older ones not read", d.ThreadCount-all)
	}
	out := []row{{}, {head: "ON LINES OF THE DIFF", note: word, col: th.Bright}}
	for i := range d.Threads {
		t := &d.Threads[i]
		where, state, col := t.Path, "OPEN", th.Warn
		if t.Line > 0 {
			where = fmt.Sprintf("%s:%d", t.Path, t.Line)
		}
		if t.Resolved {
			state, col = "RESOLVED", th.Good
		}
		if t.File {
			state += ", about the whole file"
		} else if t.Line == 0 {
			state += ", the line has changed since"
		}
		out = append(out, row{}, row{head: where, note: state, col: col})
		cs := make([]forge.Comment, len(t.Remarks))
		for k, r := range t.Remarks {
			cs[k] = forge.Comment{Author: r.Author, Body: r.Body, At: r.At}
		}
		out = s.talk(out, th, cs, w, now)
		if t.More > 0 {
			out = append(out, row{head: fmt.Sprintf("and %d more on GitHub", t.More), col: th.Dim})
		}
	}
	return out
}
