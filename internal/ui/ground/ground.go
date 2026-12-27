// Package ground keeps what the cockpit has found out about the computer it runs on: its
// AI tools, how busy it is, and the machines that the user has rented at a cloud.
//
// Contract: as in package hub. Nothing is read before a screen wants it, and a cloud only
// after the user has asked for it once.
package ground

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
)

// longest is how many readings of the load are kept.
const longest = 240

// Ground is the cache.
type Ground struct {
	config *config.Config
	here   port.Here
	tools  hub.Slot[[]crew.Found]
	vitals hub.Slot[fleet.Vitals]
	loads  []float64
	clouds map[fleet.Place]*hub.Slot[[]fleet.Rented]
}

// New makes an empty cache.
func New(c *config.Config, h port.Here) *Ground {
	g := &Ground{config: c, here: h, clouds: map[fleet.Place]*hub.Slot[[]fleet.Rented]{}}
	for _, p := range fleet.Clouds {
		g.clouds[p] = &hub.Slot[[]fleet.Rented]{}
	}
	return g
}

// Tools is the AI tools on this computer.
func (g *Ground) Tools() *hub.Slot[[]crew.Found] { return &g.tools }

// Tool is one of them, and whether it has been looked for yet.
func (g *Ground) Tool(id string) (crew.Found, bool) {
	for _, t := range g.tools.Val {
		if t.ID == id {
			return t, true
		}
	}
	return crew.Found{}, false
}

// WantTools looks for the AI tools.
func (g *Ground) WantTools() tea.Cmd {
	return hub.Read(&g.tools, 2*time.Minute, g.here.Tools.Tools, nil)
}

// LookAgain looks for the tools at once, because something may have changed.
func (g *Ground) LookAgain() tea.Cmd {
	g.tools.At = time.Time{}
	return g.WantTools()
}

// Vitals is how this computer is doing.
func (g *Ground) Vitals() *hub.Slot[fleet.Vitals] { return &g.vitals }

// Loads is its load at the latest readings, the oldest first.
func (g *Ground) Loads() []float64 { return g.loads }

// WantVitals measures this computer.
func (g *Ground) WantVitals() tea.Cmd {
	return hub.Read(&g.vitals, 1800*time.Millisecond, g.here.Machine.Vitals, func(v fleet.Vitals) {
		g.loads = append(g.loads, v.Total())
		g.loads = g.loads[max(0, len(g.loads)-longest):]
	})
}

// Cloud is the user's machines at one place.
func (g *Ground) Cloud(p fleet.Place) *hub.Slot[[]fleet.Rented] { return g.clouds[p] }

// Watched reports whether the user has asked to see a cloud.
func (g *Ground) Watched(p fleet.Place) bool { return slices.Contains(g.config.Clouds, p) }

// WantClouds reads the clouds that the user has asked for.
func (g *Ground) WantClouds() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range fleet.Clouds {
		if g.Watched(p) {
			cmds = append(cmds, g.read(p, time.Minute))
		}
	}
	return tea.Batch(cmds...)
}

func (g *Ground) read(p fleet.Place, ttl time.Duration) tea.Cmd {
	return hub.Read(g.clouds[p], ttl, func(ctx context.Context) ([]fleet.Rented, error) { return g.here.Clouds.Servers(ctx, p) }, nil)
}

// Watch reads a cloud now, and from now on by itself.
func (g *Ground) Watch(p fleet.Place) tea.Cmd {
	now := g.read(p, 0)
	if g.Watched(p) {
		return now
	}
	g.config.Clouds = append(g.config.Clouds, p)
	return tea.Batch(now, g.save())
}

// Forget stops reading a cloud.
func (g *Ground) Forget(p fleet.Place) tea.Cmd {
	g.config.Clouds = slices.DeleteFunc(g.config.Clouds, func(x fleet.Place) bool { return x == p })
	g.clouds[p] = &hub.Slot[[]fleet.Rented]{}
	return g.save()
}

func (g *Ground) save() tea.Cmd {
	write := g.config.Save()
	return func() tea.Msg {
		if err := write(); err != nil {
			return frame.Toast{Text: err.Error(), Bad: true}
		}
		return nil
	}
}
