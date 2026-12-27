package app

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/ui/driver"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

func briefsOn(t *testing.T) *driver.Driver {
	t.Helper()
	d := cockpit(t, 160, 60, start(frame.Board))
	see(t, d, "● Needs you", "recommended")
	d.Key("space") // so that nothing new arrives during the test
	return d
}

// waiting reads how many briefs wait, from the head of the list.
func waiting(t *testing.T, d *driver.Driver) int {
	t.Helper()
	d.Run(0.3)
	for l := range strings.SplitSeq(d.Text(), "\n") {
		if _, rest, ok := strings.Cut(l, "● Needs you "); ok {
			n := 0
			if _, err := fmt.Sscan(rest, &n); err == nil {
				return n
			}
		}
	}
	return 0 // the head goes with the last of them
}

// openWith opens the first waiting brief with these stakes.
func openWith(t *testing.T, d *driver.Driver, stakes string) {
	t.Helper()
	for range waiting(t, d) {
		for l := range strings.SplitSeq(d.Text(), "\n") {
			if strings.Contains(l, "Stakes") && strings.Contains(l, stakes) {
				return
			}
		}
		d.Key("down")
		d.Run(0.2)
	}
	t.Fatalf("no brief is %s:\n%s", stakes, d.Text())
}

func TestAnswerAndTakeBack(t *testing.T) {
	d := briefsOn(t)
	n := waiting(t, d)
	openWith(t, d, "costly to undo")
	d.Key("enter")
	see(t, d, "Settled: ", "Settled by you")
	if got := waiting(t, d); got != n-1 {
		t.Errorf("%d wait, not %d", got, n-1)
	}
	d.Key("u")
	see(t, d, "Taken back")
	if got := waiting(t, d); got != n {
		t.Errorf("%d wait, not %d", got, n)
	}
}

func TestWhatCantBeUndoneAsksFirst(t *testing.T) {
	d := briefsOn(t)
	n := waiting(t, d)
	openWith(t, d, "can't be undone")
	d.Key("enter")
	see(t, d, "This can't be undone.", "Settle it")
	d.Key("enter") // the safe answer is selected
	if got := waiting(t, d); got != n {
		t.Fatal("enter twice settled what can't be undone")
	}
	d.Key("enter", "y")
	if got := waiting(t, d); got != n-1 {
		t.Errorf("%d wait, not %d", got, n-1)
	}
	d.Key("u")
	see(t, d, "That can't be undone")
}

func TestAcceptAllLeavesWhatCantBeUndone(t *testing.T) {
	d := briefsOn(t)
	d.Key("A")
	see(t, d, "Go with what the leads recommend?", "Not included:")
	d.Key("y")
	if waiting(t, d) == 0 {
		t.Fatal("it settled what can't be undone")
	}
	openWith(t, d, "can't be undone")
	d.Key("A")
	see(t, d, "Nothing here can be accepted together")
}

func TestSendBackAndDelegate(t *testing.T) {
	d := briefsOn(t)
	n := waiting(t, d)
	d.Key("s")
	see(t, d, "What do you want to know first?")
	d.Type("Who would this break?")
	d.Key("enter")
	see(t, d, "The lead looks into it", "is looking into your question")
	if got := waiting(t, d); got != n-1 {
		t.Errorf("%d wait, not %d", got, n-1)
	}
	d.Key("d")
	see(t, d, "settle without you?", "always comes to you")
	if strings.Contains(d.Text(), "What can't be undone too") {
		t.Error("a team may be given what can't be undone")
	}
	d.Key("down", "enter")
	see(t, d, " settles: ")
}

// The question and the line to write in stay in view, however small the window is.
func TestDiscussionInASmallWindow(t *testing.T) {
	for _, size := range [][2]int{{64, 20}, {100, 34}, {120, 28}, {200, 60}} {
		d := cockpit(t, size[0], size[1], start(frame.Board))
		d.Run(0.3)
		d.Key("space", "c")
		d.Type("What if we wait?")
		d.Run(0.3)
		see(t, d, "What if we wait?", "Release the compiler")
	}
}

// What was typed about one decision never goes to the lead of another.
func TestADraftStaysWithItsBrief(t *testing.T) {
	d := cockpit(t, 170, 50, start(frame.Board))
	d.Run(0.3)
	d.Key("c")
	d.Type("Only for this one")
	d.Key("esc", "down", "c")
	if strings.Contains(d.Text(), "Only for this one") {
		t.Fatal("the draft went along to the next brief")
	}
	d.Key("up")
	see(t, d, "› Can we undo it?")
	d.Key("up")
	see(t, d, "› What if we wait?")
	d.Key("esc", "up", "c")
	see(t, d, "Only for this one")
}

// In a small window the list stands above the brief, and the wheel does what is under it.
func TestTheWheelMovesWhatItIsOver(t *testing.T) {
	d := cockpit(t, 100, 40, start(frame.Board))
	d.Run(0.3)
	see(t, d, "Release the compiler before the last axiom is gone?")
	d.Send(tea.MouseWheelMsg{X: 10, Y: 30, Button: tea.MouseWheelDown})
	d.Run(0.3)
	see(t, d, "Ask montdenier")
	d.Send(tea.MouseWheelMsg{X: 60, Y: 9, Button: tea.MouseWheelDown})
	d.Run(0.3)
	see(t, d, "Ask hazeltop")
}
