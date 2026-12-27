package kit

import (
	"strconv"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Doing says what somebody is at. Real work has more exact words than the simulation.
func Doing(a *swarm.Agent) string {
	if a.State != "" {
		return a.State
	}
	return a.Activity.String()
}

// Where is the message that opens real work where it is.
func Where(a *swarm.Agent, hand bool) frame.Go {
	if a.Run != "" {
		return frame.Go{To: frame.Crew, Arg: frame.OnRun{ID: a.Run}}
	}
	return frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: a.Ref, Pull: a.Pull, Hand: hand}}
}

// OpenIn counts the real work in each repository, for a map. The simulation has none.
func OpenIn(as []*swarm.Agent) map[stack.RepoID]int {
	out := map[stack.RepoID]int{}
	for _, a := range as {
		if a.Real() {
			out[a.Repo]++
		}
	}
	return out
}

// States draws how much real work is in which state, as a bar and in words below it.
func States(f *frame.Frame, y int, as []*swarm.Agent) {
	count, first := map[string]int{}, []*swarm.Agent{}
	for _, act := range swarm.Activities { // so that colours stand together
		for _, a := range as {
			if a.Activity == act {
				if count[Doing(a)] == 0 {
					first = append(first, a)
				}
				count[Doing(a)]++
			}
		}
	}
	at, x := 0.0, 0
	for _, a := range first {
		col := ActivityColor(f.Theme, a.Activity)
		n := float64(count[Doing(a)]) / float64(len(as)) * float64(f.W)
		for i := int(at + 0.5); i < int(at+n+0.5); i++ {
			f.Put(i, y, '▄', col)
		}
		at += n
		word := Doing(a)
		if x+len(word)+6 > f.W {
			continue
		}
		f.Put(x, y+1, '●', col)
		x = f.TextAttr(x+2, y+1, strconv.Itoa(count[word]), f.Theme.Bright, canvas.Bold) + 1
		x = f.Text(x, y+1, word, f.Theme.Dim) + 2
	}
}

// TeamColor is the colour of a team: that of its first repository.
func TeamColor(f *frame.Frame, id brief.TeamID) canvas.RGB {
	if t := f.World.Team(id); t != nil && len(t.Repos) > 0 {
		return f.Theme.Repo(t.Repos[0])
	}
	return f.Theme.Text
}

// Unread draws that not everything is known, if that is so. An empty screen must not look as
// if there were nothing to do.
func Unread(f *frame.Frame) bool {
	w := f.World
	if len(w.Unread) == 0 {
		return false
	}
	title, what := "Still reading", strings.Join(w.Unread, ", ")
	if w.Why != "" {
		title, what = "GitHub gives no answer", w.Why+": "+what
	}
	Empty(f, title, what)
	return true
}
