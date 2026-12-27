package kit

import (
	"html"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

type pageKey struct {
	theme string
	width int
	text  string
}

// Markdown renders Markdown in the theme's colours and remembers the result. The text
// may come from strangers: control characters are dropped, so it can't drive the terminal.
type Markdown struct {
	pages map[pageKey][]string
	old   map[pageKey][]string // those before them, dropped unless they are used again
	by    map[pageKey]*glamour.TermRenderer
}

// Lines is the rendered text, one styled string for each row.
func (m *Markdown) Lines(th *theme.Theme, text string, width int) []string {
	width = max(width, 10)
	k := pageKey{th.ID, width, text}
	if p, ok := m.pages[k]; ok {
		return p
	}
	if m.pages == nil || len(m.pages) > 1500 { // more than any page shows at once
		m.pages, m.old = map[pageKey][]string{}, m.pages
	}
	out, ok := m.old[k]
	if !ok {
		out = m.render(th, clean(text), width)
	}
	m.pages[k] = out
	return out
}

func (m *Markdown) render(th *theme.Theme, text string, width int) []string {
	k := pageKey{theme: th.ID, width: width}
	r, ok := m.by[k]
	if !ok {
		var err error
		r, err = glamour.NewTermRenderer(glamour.WithStyles(pageStyle(th)), glamour.WithWordWrap(width), glamour.WithEmoji(), glamour.WithInlineTableLinks(true))
		if err != nil {
			return canvas.Wrap(text, width)
		}
		if m.by == nil || len(m.by) > 12 {
			m.by = map[pageKey]*glamour.TermRenderer{}
		}
		m.by[k] = r
	}
	s, err := r.Render(text)
	if err != nil {
		return canvas.Wrap(text, width)
	}
	return strings.Split(strings.Trim(s, "\n"), "\n")
}

var entity = regexp.MustCompile(`&#[0-9xX][0-9a-fA-F]*;?`)

// clean drops control characters, also those written as entities, which the renderer
// would turn into real ones.
func clean(s string) string {
	s = entity.ReplaceAllStringFunc(s, func(e string) string {
		for _, r := range html.UnescapeString(e) {
			if canvas.Control(r) && r != '\n' && r != '\t' {
				return ""
			}
		}
		return e
	})
	return strings.Map(func(r rune) rune {
		if canvas.Control(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// Draw writes the text and returns the row after it.
func (m *Markdown) Draw(f *frame.Frame, x, y, w int, text string) int {
	for _, l := range m.Lines(f.Theme, text, w) {
		f.Styled(x, y, l, f.Theme.Text)
		y++
	}
	return y
}

func pageStyle(th *theme.Theme) ansi.StyleConfig {
	yes := true
	zero, two := uint(0), uint(2)
	bar := "┃ "
	ink := func(c canvas.RGB) ansi.StylePrimitive {
		s := c.String()
		return ansi.StylePrimitive{Color: &s}
	}
	bold := func(c canvas.RGB) ansi.StylePrimitive {
		p := ink(c)
		p.Bold = &yes
		return p
	}
	head := func(prefix string, c canvas.RGB) ansi.StyleBlock {
		p := bold(c)
		p.Prefix, p.BlockSuffix = prefix, "\n"
		return ansi.StyleBlock{StylePrimitive: p}
	}
	code := ink(th.Accent)
	link := ink(th.Accent)
	link.Underline = &yes
	return ansi.StyleConfig{
		Document:      ansi.StyleBlock{StylePrimitive: ink(th.Text), Margin: &zero},
		BlockQuote:    ansi.StyleBlock{StylePrimitive: ink(th.Dim), Indent: &two, IndentToken: &bar},
		List:          ansi.StyleList{LevelIndent: 2},
		Heading:       head("", th.Bright),
		H1:            head("━━ ", th.Bright),
		H2:            head("━ ", th.Bright),
		H3:            head("─ ", th.Bright),
		Strikethrough: ansi.StylePrimitive{CrossedOut: &yes},
		Emph:          ansi.StylePrimitive{Italic: &yes},
		Strong:        bold(th.Bright),
		HorizontalRule: ansi.StylePrimitive{
			Color: ink(th.Line).Color, Format: "\n────────\n",
		},
		Item:        ansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration: ansi.StylePrimitive{BlockPrefix: ". "},
		Task:        ansi.StyleTask{Ticked: "✓ ", Unticked: "○ "},
		Link:        link,
		LinkText:    ink(th.Accent),
		Image:       ink(th.Dim),
		ImageText:   ink(th.Dim),
		Code:        ansi.StyleBlock{StylePrimitive: code},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{StylePrimitive: ink(th.Text), Margin: &two},
			Chroma: &ansi.Chroma{
				Text: ink(th.Text), Comment: ink(Shade(th, Comment)), Keyword: ink(Shade(th, Keyword)), KeywordType: ink(Shade(th, Type)),
				LiteralString: ink(Shade(th, String)), LiteralNumber: ink(Shade(th, Number)), NameFunction: ink(Shade(th, Func)),
				GenericDeleted: ink(th.Bad), GenericInserted: ink(th.Good),
			},
		},
	}
}
