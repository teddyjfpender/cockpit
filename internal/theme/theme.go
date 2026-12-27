// Package theme holds the cockpit's colours as named roles, and blends between themes.
//
// Contract: no other package writes a colour literal for the interface. Everything is
// drawn in a role, so a theme can never leave something unreadable that a test here
// would not have caught.
package theme

import (
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

// Theme gives every role its colour.
type Theme struct {
	ID, Name, Blurb string
	Light           bool // dark text on a bright ground

	BG     canvas.RGB // the ground
	Raise  canvas.RGB // selected rows and raised surfaces
	Line   canvas.RGB // rules and tracks: decoration, never text
	Dim    canvas.RGB // labels
	Text   canvas.RGB // body text
	Bright canvas.RGB // values and headings
	Accent canvas.RGB // focus, and nothing else
	Ink    canvas.RGB // text on Accent
	Good   canvas.RGB
	Warn   canvas.RGB
	Bad    canvas.RGB

	Heat   [5]canvas.RGB           // a ramp from little to much
	Routes [len(routes)]canvas.RGB // the transit lines' colours, in the order of routes
}

// routes names the line colours that maps refer to.
var routes = [...]string{
	"central", "victoria", "northern", "district", "overground", "dlr", "piccadilly", "metropolitan",
	"bakerloo", "hammersmith", "jubilee", "elizabeth", "tramlink", "gold", "lioness", "waterloo", "windrush",
}

// Route is the colour of a transit line.
func (t *Theme) Route(name string) canvas.RGB {
	for i, r := range routes {
		if r == name {
			return t.Routes[i]
		}
	}
	return t.Dim
}

// Repo is the colour a repository has everywhere.
func (t *Theme) Repo(id stack.RepoID) canvas.RGB {
	switch id {
	case stack.Hairy:
		return t.Route("overground")
	case stack.Lean:
		return t.Route("waterloo")
	case stack.VM:
		return t.Route("central")
	case stack.Blockifier:
		return t.Route("hammersmith")
	case stack.SNOS:
		return t.Route("elizabeth")
	case stack.Persevere:
		return t.Route("district")
	case stack.Jezero:
		return t.Route("victoria")
	case stack.Improvement:
		return t.Route("lioness")
	}
	return t.Dim
}

// HeatAt samples the ramp at v, 0 to 1.
func (t *Theme) HeatAt(v float64) canvas.RGB { return canvas.Ramp(t.Heat[:], v) }

// Blend is the theme part of the way from a to b. Changing themes runs through it.
func Blend(a, b *Theme, k float64) *Theme {
	if k <= 0 {
		return a
	}
	if k >= 1 {
		return b
	}
	out := *b
	pa, pb, po := a.roles(), b.roles(), out.roles()
	for i := range po {
		*po[i] = canvas.Mix(*pa[i], *pb[i], k)
	}
	return &out
}

func (t *Theme) roles() []*canvas.RGB {
	out := make([]*canvas.RGB, 0, 11+len(t.Heat)+len(t.Routes))
	out = append(out, &t.BG, &t.Raise, &t.Line, &t.Dim, &t.Text, &t.Bright, &t.Accent, &t.Ink, &t.Good, &t.Warn, &t.Bad)
	for i := range t.Heat {
		out = append(out, &t.Heat[i])
	}
	for i := range t.Routes {
		out = append(out, &t.Routes[i])
	}
	return out
}

// ByID finds a theme, or returns the default.
func ByID(id string) *Theme {
	for _, t := range All {
		if t.ID == id {
			return t
		}
	}
	return All[0]
}

// Contrast is the WCAG contrast ratio of two colours, from 1 to 21.
func Contrast(a, b canvas.RGB) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}
