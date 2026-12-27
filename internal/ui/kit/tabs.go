package kit

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Tab is one tab: its name, a quiet note such as a count, and an icon.
type Tab struct {
	Name, Note string
	Icon       rune
}

// Tabs draws tabs in one row with a marker that slides under the current one in the row
// below, and returns the column after them. pick makes the message for a click.
func Tabs(f *frame.Frame, id string, x, y int, tabs []Tab, on int, pick func(int) tea.Msg) int {
	th := f.Theme
	var from, width int
	for i, t := range tabs {
		w, mark := canvas.Width(t.Name), t.Icon != 0 && f.Icons
		if mark {
			w += 2
		}
		if t.Note != "" {
			w += 1 + canvas.Width(t.Note)
		}
		key := fmt.Sprintf("%s/%d", id, i)
		lit := f.Lamp(key, i == on)
		col := canvas.Mix(th.Dim, th.Bright, lit)
		if f.Hot(key) {
			col = th.Bright
		}
		a := canvas.Attr(0)
		if i == on {
			a, from, width = canvas.Bold, x, w
		}
		at := x
		if mark {
			at = f.Icon(x, y, t.Icon, canvas.Mix(th.Dim, th.Accent, lit))
		}
		end := f.TextAttr(at, y, t.Name, col, a)
		if t.Note != "" {
			f.Text(end+1, y, t.Note, canvas.Mix(th.Dim, th.Accent, lit))
		}
		f.Hit(canvas.Rect{X: x - 1, Y: y, W: w + 2, H: 2}, key, pick(i))
		x += w + 3
	}
	left := f.Ease(id+"/x", float64(from), &motion.Snappy)
	size := f.Ease(id+"/w", float64(width), &motion.Snappy)
	for i := range f.W {
		k := min(float64(i+1), left+size) - max(float64(i), left)
		if k > 0.02 {
			f.Put(i, y+1, '━', canvas.Mix(th.BG, th.Accent, min(k, 1)))
		}
	}
	return x
}
