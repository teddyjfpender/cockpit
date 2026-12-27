package shell

import (
	"fmt"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/fx"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

// boot is the start-up picture: the stack draws itself, line by line.
type boot struct {
	sheet sheet.Sheet
	atlas *stack.Atlas
}

const bootLife = 3.4

func newBoot(a *stack.Atlas) *boot {
	b := &boot{atlas: a, sheet: sheet.Sheet{Atlas: a}}
	b.sheet.Open(a.Map(stack.RootMap))
	return b
}

func (b *boot) done(now float64) bool { return now > bootLife }

func (b *boot) draw(f *frame.Frame, h *hub.Hub) {
	th := f.Theme
	draw := motion.InOut(motion.Phase(f.Now, 0.35, 2))
	b.sheet.Draw(f, sheet.Options{Quiet: true, Reveal: max(draw, 0.001)})
	fx.Dim(f.Canvas, th.BG, 0.5)
	word := "COCKPIT"
	w := kit.BigWidth(word)
	x, y := (f.W-w)/2, f.H/2-3
	f.Fill(canvas.Rect{X: x - 4, Y: y - 1, W: w + 8, H: 9}, th.BG)
	shown := motion.Phase(f.Now, 0.5, 0.9)
	kit.Big(f.Sub(canvas.Rect{X: x, Y: y, W: int(shown*float64(w) + 0.5), H: kit.BigH}), 0, 0, word, th.Bright)
	line := func(row int, at float64, s string, col canvas.RGB) {
		k := motion.Phase(f.Now, at, 0.5)
		s = fx.Decode(s, k, f.Now)
		f.Text((f.W-canvas.Width(s))/2, y+row, s, col)
	}
	line(4, 0.9, fmt.Sprintf("%d repositories  %d stations  %d lines", len(stack.Repos), len(b.atlas.Stations), len(b.atlas.Lines)), th.Text)
	if f.World.Simulated {
		line(5, 1.3, fmt.Sprintf("%d agents at work, simulated", len(f.World.Agents)), th.Dim)
	}
	who := "GitHub: samples until you sign in"
	switch h.Phase {
	case hub.SignedIn:
		who = "GitHub: signed in as @" + h.Viewer.Login
	case hub.Resuming:
		who = "GitHub: looking for your sign-in"
	case hub.SignedOut, hub.Working, hub.AwaitingCode:
	}
	line(6, 1.7, who, th.Dim)
	f.TextRight(f.W-2, f.H-1, "any key", canvas.Mix(th.BG, th.Dim, motion.Phase(f.Now, 1, 1)))
	if f.Now < 0.5 {
		fx.PowerOn(f.Canvas, th.BG, th.Bright, f.Now/0.5)
	}
	if out := motion.Phase(f.Now, bootLife-0.35, 0.35); out > 0 {
		fx.Dim(f.Canvas, th.BG, out)
	}
}
