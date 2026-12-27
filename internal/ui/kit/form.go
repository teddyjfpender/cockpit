package kit

import (
	"charm.land/bubbles/v2/textinput"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
)

// FormTheme dresses huh forms in a theme.
func FormTheme(th *theme.Theme) huh.Theme {
	return huh.ThemeFunc(func(dark bool) *huh.Styles {
		s := huh.ThemeBase(dark)
		ink := func(c canvas.RGB) lipgloss.Style { return lipgloss.NewStyle().Foreground(c.Color()) }
		dress := func(f *huh.FieldStyles, edge canvas.RGB) {
			f.Base = lipgloss.NewStyle().PaddingLeft(1).BorderStyle(lipgloss.ThickBorder()).BorderLeft(true).BorderForeground(edge.Color())
			f.Title = ink(th.Bright).Bold(true)
			f.Description = ink(th.Dim)
			f.ErrorIndicator = ink(th.Bad).SetString(" ✗")
			f.ErrorMessage = ink(th.Bad)
			f.SelectSelector = ink(th.Accent).SetString("◉ ")
			f.Option = ink(th.Text)
			f.NextIndicator, f.PrevIndicator = ink(th.Accent).MarginLeft(1).SetString("›"), ink(th.Accent).MarginRight(1).SetString("‹")
			f.MultiSelectSelector = ink(th.Accent).SetString("▸ ")
			f.SelectedOption, f.UnselectedOption = ink(th.Bright), ink(th.Text)
			f.SelectedPrefix, f.UnselectedPrefix = ink(th.Good).SetString("✓ "), ink(th.Dim).SetString("○ ")
			f.FocusedButton = lipgloss.NewStyle().Padding(0, 2).MarginRight(1).Foreground(th.Ink.Color()).Background(th.Accent.Color()).Bold(true)
			f.BlurredButton = lipgloss.NewStyle().Padding(0, 2).MarginRight(1).Foreground(th.Dim.Color()).Background(th.Raise.Color())
			f.TextInput.Cursor = ink(th.Accent)
			f.TextInput.Prompt = ink(th.Accent)
			f.TextInput.Placeholder = ink(th.Dim)
			f.TextInput.Text = ink(th.Bright)
			f.Card, f.NoteTitle = f.Base, f.Title
			f.Next = f.FocusedButton
		}
		dress(&s.Focused, th.Accent)
		dress(&s.Blurred, th.Line)
		s.FieldSeparator = lipgloss.NewStyle().SetString("\n\n")
		s.Group.Title, s.Group.Description = ink(th.Bright).Bold(true), ink(th.Dim)
		return s
	})
}

// Field is a one-line text input in the theme's colours.
func Field(prompt, hint string) textinput.Model {
	m := textinput.New()
	m.Prompt, m.Placeholder = prompt, hint
	return m
}

// Dress gives a text input the theme's colours. Call it before drawing, because the
// theme may have changed.
func Dress(m *textinput.Model, th *theme.Theme, w int) {
	ink := func(c canvas.RGB) lipgloss.Style { return lipgloss.NewStyle().Foreground(c.Color()) }
	st := textinput.StyleState{Text: ink(th.Bright), Placeholder: ink(th.Dim), Suggestion: ink(th.Dim), Prompt: ink(th.Accent)}
	s := m.Styles()
	s.Focused, s.Blurred = st, st
	s.Cursor.Color = th.Accent.Color()
	m.SetStyles(s)
	m.SetWidth(max(w-canvas.Width(m.Prompt)-1, 4))
}
