package port

import (
	"context"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
)

// ToolAct is something to do with a tool that needs the whole terminal.
type ToolAct string

// Acts.
const (
	ToolOpen   ToolAct = "open"
	ToolSignIn ToolAct = "sign in"
)

// Toolbox knows the AI tools on this computer.
type Toolbox interface {
	// Tools looks for every known tool, and asks those that can tell whether they are
	// signed in. It reads no key and no login.
	Tools(ctx context.Context) ([]crew.Found, error)
}

// Machine is this computer.
type Machine interface {
	Vitals(ctx context.Context) (fleet.Vitals, error)
}

// Clouds reads the machines that the user has rented, with the clouds' own programs and
// their sign-ins. It changes nothing.
type Clouds interface {
	Servers(ctx context.Context, p fleet.Place) ([]fleet.Rented, error)
}

// Here is what the cockpit can find out about the computer it runs on.
type Here struct {
	Tools   Toolbox
	Machine Machine
	Clouds  Clouds
}
