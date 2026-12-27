package overlay

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Style is the look of the cockpit. Sending it applies it; Keep also saves it.
type Style struct {
	Theme, Pixels, Icons, Motion string
	Keep                         bool
}

// Look chooses a theme, how pixels are drawn, and how much moves. Everything can be seen
// at once behind it.
type Look struct {
	was, now Style
	list     kit.List
}

// NewLook makes the chooser.
func NewLook(s Style) *Look {
	l := &Look{was: s, now: s, list: kit.List{ID: "look"}}
	for i, t := range theme.All {
		if t.ID == s.Theme {
			l.list.Cursor = i
		}
	}
	return l
}

type setPixels struct{ to string }

type setIcons struct{ to string }

type setMotion struct{ to string }

func next(vs []string, v string) string {
	for i, x := range vs {
		if x == v {
			return vs[(i+1)%len(vs)]
		}
	}
	return vs[0]
}

var (
	pixels  = []string{"auto", "solid", "dots"}
	icons   = []string{"auto", "on", "off"}
	motions = []string{"full", "calm", "off"}
)

// Update implements Overlay.
func (l *Look) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch m := msg.(type) {
	case kit.Pick:
		l.list.Update(m)
	case setPixels:
		l.now.Pixels = m.to
	case setIcons:
		l.now.Icons = m.to
	case setMotion:
		l.now.Motion = m.to
	case frame.Pointer:
		if m.Phase != frame.Wheel {
			return nil, false
		}
		l.list.Wheel(m.DY, len(theme.All))
	case tea.KeyPressMsg:
		switch k := m.String(); k {
		case "esc":
			return frame.Send(l.was), true
		case "enter", "t":
			keep := l.now
			keep.Keep = true
			return frame.Send(keep), true
		case "p":
			l.now.Pixels = next(pixels, l.now.Pixels)
		case "i":
			l.now.Icons = next(icons, l.now.Icons)
		case "m":
			l.now.Motion = next(motions, l.now.Motion)
		default:
			l.list.Key(k, len(theme.All))
		}
	default:
		return nil, false
	}
	l.now.Theme = theme.All[l.list.Cursor].ID
	return frame.Send(l.now), false
}

// Draw implements Overlay. It sits at the right, so that the screen stays in view.
func (l *Look) Draw(f *frame.Frame) {
	th := f.Theme
	w, h := min(54, f.W-2), min(len(theme.All)*2+11, f.H-1)
	r := canvas.Rect{X: f.W - w - 1, Y: (f.H - h) / 2, W: w, H: h}
	r.X += int(f.EaseFrom("overlay/look", 12, 0, nil))
	f.Hit(r, "overlay/inside", nil)
	g := kit.Card(f, r, "LOOK", th.Accent)
	l.list.Draw(g.Sub(canvas.Rect{Y: 1, W: g.W, H: g.H - 9}), len(theme.All), 2, true, func(g *frame.Frame, i int, on bool) {
		t := theme.All[i]
		a := canvas.Attr(0)
		if on {
			a = canvas.Bold
		}
		g.TextAttr(2, 0, t.Name, th.Bright, a)
		g.Text(2, 1, canvas.Trunc(t.Blurb, g.W-3), th.Dim)
		x := g.W - 11
		for k, r := range stack.Repos { // the theme's own colours, on its own ground
			g.Set(x+k, 0, canvas.Cell{R: '●', Fg: t.Repo(r.ID), Bg: t.BG})
		}
		g.Set(x+8, 0, canvas.Cell{R: '█', Fg: t.Accent, Bg: t.BG})
		g.Set(x+9, 0, canvas.Cell{R: '█', Fg: t.HeatAt(0.6), Bg: t.BG})
	})
	y := g.H - 7
	choice := func(label, key string, vs []string, at string, msg func(string) tea.Msg) {
		x := g.Text(0, y, fmt.Sprintf("%-8s", label), th.Dim)
		for _, v := range vs {
			from := x
			if v == at {
				x = kit.Pill(g, x, y, v, th.Accent)
			} else {
				x = g.Text(x+1, y, v, th.Text) + 2
			}
			g.Hit(canvas.Rect{X: from, Y: y, W: x - from, H: 1}, "look/"+label+v, msg(v))
		}
		g.TextRight(g.W, y, key, th.Accent)
		y++
	}
	choice("Pixels", "p", pixels, l.now.Pixels, func(v string) tea.Msg { return setPixels{v} })
	choice("Icons", "i", icons, l.now.Icons, func(v string) tea.Msg { return setIcons{v} })
	choice("Motion", "m", motions, l.now.Motion, func(v string) tea.Msg { return setMotion{v} })
	if g.Icons {
		x := g.Text(0, g.H-3, "If these are empty boxes, turn icons off:", th.Dim) + 1
		for _, r := range []rune{icon.GitHub, icon.PullOpen, icon.Agent, icon.Map, icon.Server} {
			x = g.Icon(x, g.H-3, r, th.Bright)
		}
	}
	g.Text(0, g.H-2, "Both need kitty, Ghostty or a Nerd Font.", th.Dim)
	g.Text(0, g.H-1, "enter to keep, esc to go back", th.Dim)
}
