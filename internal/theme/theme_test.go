package theme

import (
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

// TestEveryThemeIsReadable is the gate that lets themes be bold: text keeps WCAG AA on
// the ground and on a selected row, and lines can be told from the ground.
func TestEveryThemeIsReadable(t *testing.T) {
	for _, th := range All {
		type pair struct {
			what   string
			fg, bg canvas.RGB
			least  float64
		}
		ps := []pair{
			{"bright", th.Bright, th.BG, 12},
			{"text", th.Text, th.BG, 7},
			{"dim", th.Dim, th.BG, 4.5},
			{"line", th.Line, th.BG, 1.9},
			{"accent", th.Accent, th.BG, 4.5},
			{"ink on accent", th.Ink, th.Accent, 4.5},
			{"good", th.Good, th.BG, 4.5},
			{"warn", th.Warn, th.BG, 4.5},
			{"bad", th.Bad, th.BG, 4.5},
			{"text on raise", th.Text, th.Raise, 7},
			{"dim on raise", th.Dim, th.Raise, 3},
		}
		for i, c := range th.Routes {
			ps = append(ps, pair{"line " + routes[i], c, th.BG, 3})
		}
		for _, p := range ps {
			if got := Contrast(p.fg, p.bg); got < p.least {
				t.Errorf("%s: %s has contrast %.1f, needs %.1f", th.ID, p.what, got, p.least)
			}
		}
	}
}

func TestEveryAtlasLineHasAColour(t *testing.T) {
	a, err := stack.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range a.Lines {
		if All[0].Route(l.Color) == All[0].Dim {
			t.Errorf("line %s uses the unknown colour %q", l.ID, l.Color)
		}
	}
}

func TestBlendEndsExactly(t *testing.T) {
	a, b := All[0], All[1]
	if Blend(a, b, 0) != a || Blend(a, b, 1) != b {
		t.Error("a blend must start and end at the themes themselves")
	}
	if m := Blend(a, b, 0.5); m.BG == a.BG || m.Accent == a.Accent {
		t.Error("nothing moved half way")
	}
	if All[0].BG != hex(0x0E0A09) {
		t.Error("blending changed the original")
	}
}
