package app

import (
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

func TestYourWorkOpensWhereItIs(t *testing.T) {
	d := cockpit(t, 150, 44, start(frame.Board))
	d.Key("tab")
	see(t, d, "SAMPLE", "YOUR WORK", "REVIEWS ASKED OF YOU", "ISSUES ASSIGNED TO YOU")
	d.Key("right", "right", "right", "right", "enter")
	see(t, d, "OPEN", "opened it")
	d.Key("6", "left", "left", "left", "left", "enter")
	see(t, d, "Summary", "Conversation")
}

func TestAnAgentsQuestionComesFirst(t *testing.T) {
	y := newYard()
	y.runs = []model.Run{{ID: "r1", Title: "Count sheep", Dir: "/w/fold", State: model.Working}}
	d := crewWith(t, y)
	d.Key("c")
	d.Run(0.2)
	y.events <- port.RunEvent{ID: "r1", Ask: &model.Ask{ID: "a", Run: "r1", Dir: "/w/fold", Leave: true, Questions: []model.Question{{Text: "May I?", Options: []model.Choice{{Value: model.Reject, Label: "No"}}}}}}
	d.Run(0.2)
	d.Key("1")
	see(t, d, "YOUR WORK", "AGENTS ASK", "Count sheep: May I?")
	d.Key("6", "tab")
	see(t, d, "LIVE", "AGENTS ASK")
	if strings.Contains(d.Text(), "REVIEWS ASKED") {
		t.Error("samples stand among real work")
	}
	d.Key("enter")
	see(t, d, "RUNS", "Count sheep", "ASKS YOU")
}

func TestWhatARunChanged(t *testing.T) {
	y := newYard()
	y.runs = []model.Run{{ID: "r1", Title: "Count sheep", Dir: "/w/fold"}}
	d := crewWith(t, y)
	d.Key("c", "tab", "d")
	see(t, d, "Count sheep", "sheep.txt", "tow", "two", "0 of 1 viewed")
	d.Key("v")
	see(t, d, "1 of 1 viewed")
	d.Key("n") // the next hunk, and not a new run
	see(t, d, "sheep.txt")
	if strings.Contains(d.Text(), "What should it do?") {
		t.Error("n opened a form")
	}
	d.Key("esc")
	see(t, d, "Please do it")
}

// Handing work over must end in a form that the user can read and change, and nothing may
// start before they say so.
func TestGiveAPullRequestToAnAgent(t *testing.T) {
	y := newYard()
	y.runs = []model.Run{{ID: "r0", Title: "Earlier", Dir: "/w/hairy-cairo"}, {ID: "r9", Title: "Else", Dir: "/w/else"}}
	d := cockpit(t, 150, 44, func(o *Options) { o.Start, o.Runners = frame.GitHub, y })
	d.Run(0.3)
	d.Key("enter", "enter")
	see(t, d, "Summary")
	d.Key("w")
	see(t, d, "Connect opencode with c")
	d.Key("c")
	d.Run(0.5)
	see(t, d, "NEW RUN", "pull request #", "/w/hairy-cairo")
	d.Key("tab", "enter", "enter", "enter")
	see(t, d, "Start this run?")
	d.Key("enter")
	d.Run(0.2)
	if y.told("start") != "" {
		t.Error("it started without a yes")
	}
}

func TestHowLongCITakes(t *testing.T) {
	d := cockpit(t, 160, 45, nil)
	d.Key("5", "tab")
	d.Run(1)
	see(t, d, "CI time", "conformance", "Only runs that passed", "SAMPLE")
	d.Key("tab")
	d.Run(0.5)
	see(t, d, "THE WHOLE STACK", "SIMULATED")
}
