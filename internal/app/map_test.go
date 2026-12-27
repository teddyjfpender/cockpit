package app

import (
	"testing"

	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// The way down passes the same maps as the way up.
func TestNoLevelIsLeftOut(t *testing.T) {
	d := cockpit(t, 170, 50, start(frame.Schematic))
	d.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Map: "stack", Station: "durable-application"}})
	d.Run(0.5)
	const whole, node, part, deep = "Seven repositories, one network", "The stack › Perseverance", "Perseverance › Inside durable application", "› Inside the application journal"
	see(t, d, whole, "Open Perseverance")
	d.Key("enter")
	see(t, d, node, "Open Inside durable application")
	d.Key("enter")
	see(t, d, part)
	d.Key("esc")
	see(t, d, node, "Open Inside durable application")
	d.Key("esc")
	see(t, d, whole, "Open Perseverance")

	// Every repository has a map to go into, and the next one is a key away.
	d.Key("enter", "]")
	d.Run(0.3)
	see(t, d, "The stack › hairy-cairo")
	d.Key("[", "esc")
	see(t, d, whole)
	d.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Map: "application-journal"}})
	see(t, d, deep)
	for _, want := range []string{part, node, whole} {
		d.Key("esc")
		see(t, d, want)
	}
}
