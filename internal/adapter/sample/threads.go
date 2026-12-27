package sample

import (
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// threads makes up what reviewers say about lines: one question that is open, and one that
// is settled.
func threads(files []diff.File, p forge.Pull) []diff.Thread {
	var out []diff.Thread
	for i := range files {
		added := 0
		for _, h := range files[i].Hunks {
			for _, l := range h.Lines {
				if l.Op != diff.Add {
					continue
				}
				added++
				switch {
				case len(out) == 0 && added == 9:
					out = append(out, diff.Thread{Path: files[i].Path, Line: l.New, Remarks: []diff.Remark{
						{Author: "novarupta", Body: "What happens here if the call is reverted halfway? I see no test for that.", At: p.UpdatedAt.Add(-5 * time.Hour)},
						{Author: p.Author, Body: "The journal undoes it, because nothing is written before `commit`. I'll add the case.", At: p.UpdatedAt.Add(-4 * time.Hour)},
					}})
				case len(out) == 1 && added == 3 && i > 0:
					return append(out, diff.Thread{Path: files[i].Path, Line: l.New, Resolved: true, Remarks: []diff.Remark{
						{Author: "kukaklek", Body: "Could this say why, not only what?", At: p.UpdatedAt.Add(-9 * time.Hour)},
						{Author: p.Author, Body: "Done.", At: p.UpdatedAt.Add(-8 * time.Hour)},
					}})
				}
			}
		}
	}
	return out
}
