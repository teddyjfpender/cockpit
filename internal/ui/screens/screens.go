// Package screens lists the cockpit's screens.
package screens

import (
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/desk"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/ground"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/bench"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/board"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/bridge"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/crew"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/fleet"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/github"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/schematic"
	"github.com/teddyjfpender/cockpit/internal/ui/screens/swarm"
)

// All makes every screen.
func All(h *hub.Hub, d *depot.Depot, g *ground.Ground, a *stack.Atlas) map[frame.Route]frame.Screen {
	work := desk.New(h, d)
	return map[frame.Route]frame.Screen{
		frame.Bridge:    bridge.New(h, work, a),
		frame.Swarm:     swarm.New(a),
		frame.Schematic: schematic.New(h, a),
		frame.GitHub:    github.New(h, a),
		frame.Bench:     bench.New(h),
		frame.Board:     board.New(work, d),
		frame.Fleet:     fleet.New(g),
		frame.Crew:      crew.New(d, g),
	}
}
