package kit

import (
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
)

// Text from strangers can't steer the terminal, however it is written.
func TestMarkdownCannotDriveTheTerminal(t *testing.T) {
	var m Markdown
	for _, evil := range []string{
		"\x1bPtmux;HELLO\x1b\\ done", "&#27;Px&#27;\\APtmux;HELLO&#27;Px&#27;\\B\\ done", "&#x1b;]52;c;aGk=&#7; done", "&#x9b;31m done", "&#0027;_Ga=T&#0027;\\ done",
	} {
		c := canvas.New(60, 6)
		for y, l := range m.Lines(theme.All[0], evil, 58) {
			c.Styled(0, y, l, theme.All[0].Text)
		}
		for y := range c.H {
			for x := range c.W {
				if r := c.At(x, y).R; r > 0 && canvas.Control(r) {
					t.Errorf("%q leaves %U on the canvas", evil, r)
				}
			}
		}
		if out := strings.Join(m.Lines(theme.All[0], evil, 58), "\n"); !strings.Contains(out, "done") {
			t.Errorf("%q lost its text: %q", evil, out)
		}
	}
	if out := strings.Join(m.Lines(theme.All[0], "a &#38; b &#8594; c", 58), ""); !strings.Contains(out, "&") || !strings.Contains(out, "→") {
		t.Errorf("harmless entities are gone: %q", out)
	}
}
