package overlay

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Item is something the palette can find.
type Item struct {
	Group, Name, Note string
	Color             canvas.RGB
	Msg               tea.Msg
}

// Palette finds anything in the cockpit by a few letters of its name.
type Palette struct {
	items []Item
	found []match
	list  kit.List
	input textinput.Model
}

type match struct {
	Item
	at    []int // which runes matched
	score int
}

// NewPalette makes a palette.
func NewPalette(items []Item) (*Palette, tea.Cmd) {
	p := &Palette{items: items, input: kit.Field("› ", "a screen, agent, station, pull request, theme or action"), list: kit.List{ID: "palette"}}
	p.search()
	return p, p.input.Focus()
}

func (p *Palette) search() {
	q := p.input.Value()
	p.found = p.found[:0]
	for _, it := range p.items {
		if at, score, ok := fuzzy(q, it.Name+" "+it.Group); ok {
			p.found = append(p.found, match{it, at, score})
		}
	}
	slices.SortStableFunc(p.found, func(a, b match) int { return cmp.Compare(b.score, a.score) })
	p.list.Cursor = 0
}

// fuzzy finds the letters of q in s in order. Runs of letters and beginnings of words
// score higher, and short names win ties.
func fuzzy(q, s string) (at []int, score int, ok bool) {
	want := []rune(strings.ToLower(strings.ReplaceAll(q, " ", "")))
	have := []rune(strings.ToLower(s))
	if len(want) == 0 {
		return nil, 0, true
	}
	if i := strings.Index(string(have), string(want)); i >= 0 {
		start := len([]rune(string(have)[:i]))
		for k := range want {
			at = append(at, start+k)
		}
		score = 100 + 8*len(want) - start
		if start == 0 || !unicode.IsLetter(have[start-1]) {
			score += 40
		}
		return at, score - len(have)/4, true
	}
	k, last := 0, -2
	for i, r := range have {
		if k == len(want) {
			break
		}
		if r != want[k] {
			continue
		}
		score++
		if i == last+1 {
			score += 5
		}
		if i == 0 || !unicode.IsLetter(have[i-1]) {
			score += 8
		}
		at = append(at, i)
		last = i
		k++
	}
	return at, score - len(have)/4, k == len(want)
}

// Update implements Overlay.
func (p *Palette) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch m := msg.(type) {
	case kit.Pick:
		p.list.Update(m)
		return p.choose()
	case tea.KeyPressMsg:
		switch k := m.String(); k {
		case "esc", "ctrl+k":
			return nil, true
		case "enter":
			return p.choose()
		case "up", "down", "pgup", "pgdown":
			p.list.Key(k, len(p.found))
			return nil, false
		}
	case frame.Pointer:
		if m.Phase == frame.Wheel {
			p.list.Wheel(m.DY, len(p.found))
		}
		return nil, false
	}
	was := p.input.Value()
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() != was {
		p.search()
	}
	return cmd, false
}

func (p *Palette) choose() (cmd tea.Cmd, done bool) {
	if p.list.Cursor >= len(p.found) {
		return nil, false
	}
	return frame.Send(p.found[p.list.Cursor].Msg), true
}

// Draw implements Overlay.
func (p *Palette) Draw(f *frame.Frame) {
	th := f.Theme
	g := box(f, "palette", "GO TO", 76, 22, th.Accent)
	kit.Dress(&p.input, th, g.W)
	g.Styled(0, 1, p.input.View(), th.Bright)
	g.HLine(0, 2, g.W, '─', th.Line)
	_, r := g.Bounds().CutTop(3)
	l := g.Sub(r)
	if len(p.found) == 0 {
		kit.Empty(l, "Nothing by that name", "Try fewer letters.")
		return
	}
	p.list.Draw(l, len(p.found), 1, true, func(g *frame.Frame, i int, on bool) {
		m := p.found[i]
		col := m.Color
		if col == (canvas.RGB{}) {
			col = th.Dim
		}
		mark := '●'
		if r := groups[m.Group]; r != 0 && g.Icons {
			mark = r
		}
		g.Put(2, 0, mark, col)
		name, a := th.Text, canvas.Attr(0)
		if on {
			name, a = th.Bright, canvas.Bold
		}
		end := g.TextAttr(4, 0, canvas.Trunc(m.Name, g.W-18), name, a)
		for _, k := range m.at {
			if c := g.At(4+k, 0); 4+k < end {
				c.Fg, c.Attr = th.Accent, canvas.Bold|canvas.Underline
				g.Set(4+k, 0, c)
			}
		}
		g.Text(end+2, 0, canvas.Trunc(m.Note, g.W-end-canvas.Width(m.Group)-5), th.Dim)
		g.TextRight(g.W-1, 0, m.Group, th.Dim)
	})
}

// groups are the icons of what can be found.
var groups = map[string]rune{
	"SCREEN": icon.Home, "ACTION": icon.Rocket, "REPOSITORY": icon.Repo, "PULL REQUEST": icon.PullOpen, "RUN": icon.Play,
	"PROVIDER": icon.Key, "NEEDS YOU": icon.Bell, "AGENT": icon.Agent, "BENCHMARK": icon.Graph, "STATION": icon.Place, "THEME": icon.Brush,
}
