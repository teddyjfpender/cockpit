// Package overlay holds everything that lies over a screen for a moment: help, search,
// the look of the cockpit, forms and questions.
//
// Contract: an overlay gets every key while it is open. Update says when it is done, and
// takes effect at once, so that a key typed right after it reaches the screen below. An
// overlay asks the shell for everything else with messages.
package overlay

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Overlay is one of them.
type Overlay interface {
	Update(msg tea.Msg) (cmd tea.Cmd, done bool)
	Draw(f *frame.Frame)
}

// Close is sent by a click beside an overlay.
type Close struct{}

// box makes room for an overlay in the middle, and lets it drop in on a spring.
func box(f *frame.Frame, id, title string, w, h int, edge canvas.RGB) *frame.Frame {
	r := f.Bounds().Center(min(w, f.W-2), min(h, f.H-1))
	r.Y += int(f.EaseFrom("overlay/"+id, -3, 0, &motion.Bouncy))
	f.Hit(f.Bounds(), "overlay/outside", Close{})
	f.Hit(r, "overlay/inside", nil)
	return kit.Card(f, r, title, edge)
}

// Help lists every key that works.
type Help struct {
	Title        string
	Here, Global []key.Binding
}

// Update implements Overlay.
func (h *Help) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	_, key := msg.(tea.KeyPressMsg)
	return nil, key
}

// Draw implements Overlay.
func (h *Help) Draw(f *frame.Frame) {
	th := f.Theme
	g := box(f, "help", "KEYS", 78, max(len(h.Here), len(h.Global))+7, th.Accent)
	column := func(x int, title string, ks []key.Binding) {
		g.TextAttr(x, 1, title, th.Dim, canvas.Bold)
		for i, k := range ks {
			g.TextRight(x+11, 3+i, k.Help().Key, th.Accent)
			g.Text(x+13, 3+i, canvas.Trunc(k.Help().Desc, g.W/2-15), th.Text)
		}
	}
	column(0, strings.ToUpper(h.Title), h.Here)
	column(g.W/2, "EVERYWHERE", h.Global)
	g.Text(0, g.H-1, "The mouse works too: click, drag maps, and scroll.", th.Dim)
}

// Question asks for a yes.
type Question struct {
	frame.Ask
	yes  bool
	page kit.Scroll
}

type answer struct{ yes bool }

// NewQuestion makes a question. The safe answer is selected.
func NewQuestion(a frame.Ask) *Question { return &Question{Ask: a, page: kit.Scroll{ID: "ask/body"}} }

// Update implements Overlay.
func (q *Question) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch m := msg.(type) {
	case answer:
		q.yes = m.yes
	case frame.Pointer:
		if m.Phase == frame.Wheel {
			q.page.Wheel(m.DY)
		}
		return nil, false
	case tea.KeyPressMsg:
		if q.page.Key(m.String()) {
			return nil, false
		}
		switch m.String() {
		case "left", "right", "h", "l", "tab", "shift+tab":
			q.yes = !q.yes
			return nil, false
		case "y":
			q.yes = true
		case "n", "esc":
			q.yes = false
		case "enter":
		default:
			return nil, false
		}
	default:
		return nil, false
	}
	if !q.yes {
		return nil, true
	}
	return q.Then, true
}

// Draw implements Overlay.
func (q *Question) Draw(f *frame.Frame) {
	th := f.Theme
	edge := th.Accent
	if q.Danger {
		edge = th.Bad
	}
	w := min(66, f.W-4)
	lines := canvas.Wrap(q.Body, w-4)
	// Nobody should agree to what they can't see, so a long text scrolls.
	tall := max(min(len(lines), f.H-10), 1)
	g := box(f, "ask", q.Title, w, tall+6, edge)
	body := g.Sub(canvas.Rect{Y: 1, W: g.W, H: tall})
	first := q.page.View(body, len(lines))
	for i, l := range lines[first:min(first+tall, len(lines))] {
		body.Text(0, i, l, th.Text)
	}
	if first+tall < len(lines) {
		g.Text(0, 1+tall, "↓ there is more", th.Warn)
	}
	y := g.H - 1
	x := g.W
	for _, b := range []struct {
		word string
		yes  bool
	}{{q.Yes, true}, {"Cancel", false}} {
		bw := canvas.Width(b.word) + 4
		x -= bw
		lit := f.Lamp("ask/"+b.word, q.yes == b.yes)
		bg := canvas.Mix(th.Raise, edge, lit)
		for i := range bw {
			g.Set(x+i, y, canvas.Cell{Bg: bg})
		}
		g.TextAttr(x+2, y, b.word, canvas.Mix(th.Text, legible(bg, th.Ink, th.Bright), lit), canvas.Bold)
		g.Hit(canvas.Rect{X: x, Y: y, W: bw, H: 1}, "ask/"+b.word, answer{b.yes})
		x--
	}
	g.Text(0, y, "y / n", th.Dim)
}

func legible(bg, a, b canvas.RGB) canvas.RGB {
	d := func(c canvas.RGB) float64 {
		if x := c.Luma() - bg.Luma(); x > 0 {
			return x
		}
		return bg.Luma() - c.Luma()
	}
	if d(a) > d(b) {
		return a
	}
	return b
}

// Form shows a huh form.
type Form struct {
	frame.Fill
}

// NewForm makes the overlay and starts the form.
func NewForm(fill frame.Fill, th *theme.Theme, h int) (*Form, tea.Cmd) {
	// A huh field keeps the first theme it is given, so it must come before Init.
	fill.Form = fill.Form.WithTheme(kit.FormTheme(th)).WithShowHelp(true).WithWidth(62)
	o := &Form{Fill: fill}
	cmd := o.Form.Init()
	o.Resize(h)
	return o, cmd
}

// Resize fits the form into a window of h rows. huh works out how many rows its fields
// need only when it hears about a window.
func (o *Form) Resize(h int) {
	if f, ok := first(o.Form.Update(tea.WindowSizeMsg{Width: 62, Height: max(h-6, 6)})).(*huh.Form); ok {
		o.Form = f
	}
}

func first(m huh.Model, _ tea.Cmd) huh.Model { return m }

// Update implements Overlay.
func (o *Form) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		return nil, true
	}
	m, cmd := o.Form.Update(msg)
	if f, ok := m.(*huh.Form); ok {
		o.Form = f
	}
	switch o.Form.State {
	case huh.StateCompleted:
		return o.Then(), true
	case huh.StateAborted:
		return nil, true
	case huh.StateNormal:
	}
	return cmd, false
}

// Draw implements Overlay.
func (o *Form) Draw(f *frame.Frame) {
	th := f.Theme
	lines := strings.Split(o.Form.View(), "\n")
	g := box(f, "form", o.Title, 68, len(lines)+4, th.Accent)
	for i, l := range lines {
		g.Styled(0, 1+i, l, th.Text)
	}
	g.TextRight(g.W, g.H-1, "esc to cancel", th.Dim)
}
