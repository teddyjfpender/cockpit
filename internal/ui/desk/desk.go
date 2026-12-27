// Package desk is what really waits for the person: agents that ask, reviews, failing
// checks and issues, from every service the cockpit is connected to, in one list.
//
// Contract: nothing simulated gets in here. Samples do while GitHub is not connected, and
// then [Desk.Live] is false.
package desk

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// Desk gathers what waits.
type Desk struct {
	hub   *hub.Hub
	depot *depot.Depot
}

// New makes a desk.
func New(h *hub.Hub, d *depot.Depot) *Desk { return &Desk{h, d} }

// Live reports whether any of the services is connected.
func (d *Desk) Live() bool { return d.hub.Live() || d.depot.Live() }

// Item is one thing that waits.
type Item struct {
	Title string
	Where string
	Since time.Time // zero if unknown
	Open  tea.Msg
}

// Group is all that waits for the same reason. There can be a hundred reviews to do, but
// there are never more than seven groups.
type Group struct {
	Word  string // in capitals
	Icon  rune
	Color func(*theme.Theme) canvas.RGB
	Items []Item
	More  bool // there may be more than these
}

// Count is how many there are, in short.
func (g *Group) Count() string {
	n := strconv.Itoa(len(g.Items))
	if g.More {
		n += "+"
	}
	return n
}

func warn(th *theme.Theme) canvas.RGB   { return th.Warn }
func bad(th *theme.Theme) canvas.RGB    { return th.Bad }
func good(th *theme.Theme) canvas.RGB   { return th.Good }
func accent(th *theme.Theme) canvas.RGB { return th.Accent }

var kinds = map[forge.Need]struct {
	word  string
	icon  rune
	color func(*theme.Theme) canvas.RGB
}{
	forge.ToReview: {"REVIEWS ASKED OF YOU", icon.Review, accent},
	forge.ToFix:    {"YOUR CHECKS FAIL", icon.Failed, bad},
	forge.ToChange: {"CHANGES ASKED OF YOU", icon.Pencil, warn},
	forge.ToRebase: {"YOUR CONFLICTS", icon.Warning, warn},
	forge.ToMerge:  {"READY TO MERGE", icon.PullMerged, good},
	forge.ToDo:     {"ISSUES ASSIGNED TO YOU", icon.IssueOpen, accent},
}

// Groups lists what waits, the most pressing first: agents stand still until they have
// their answer.
func (d *Desk) Groups() []Group {
	var out []Group
	if d.depot.Live() {
		if as := d.depot.Asks(""); len(as) > 0 {
			g := Group{Word: "AGENTS ASK", Icon: icon.Agent, Color: warn}
			for _, a := range as {
				g.Items = append(g.Items, d.ask(a))
			}
			out = append(out, g)
		}
		if !d.hub.Live() { // real and made-up things don't share a list
			return out
		}
	}
	box := &d.hub.Inbox().Val
	items, _ := box.Items()
	for i, x := range items {
		if i == 0 || items[i-1].Need != x.Need {
			g := Group{Word: kinds[x.Need].word, Icon: kinds[x.Need].icon, Color: kinds[x.Need].color}
			switch x.Need {
			case forge.ToReview:
				g.More = len(box.Review) == forge.InboxMax
			case forge.ToDo:
				g.More = len(box.Issues) == forge.InboxMax
			default:
				g.More = len(box.Mine) == forge.InboxMax
			}
			out = append(out, g)
		}
		to := frame.OnGitHub{Ref: x.Ref, Pull: x.Number}
		if x.Need == forge.ToDo {
			to = frame.OnGitHub{Ref: x.Ref, Issue: x.Number}
		}
		g := &out[len(out)-1]
		g.Items = append(g.Items, Item{Title: x.Title, Where: fmt.Sprintf("%s #%d", x.Ref, x.Number), Since: x.Since, Open: frame.Go{To: frame.GitHub, Arg: to}})
	}
	return out
}

func (d *Desk) ask(a model.Ask) Item {
	x := Item{Title: a.Questions[0].Text, Where: a.Dir[strings.LastIndexByte(a.Dir, '/')+1:], Open: frame.Go{To: frame.Crew, Arg: frame.OnRun{ID: a.Run}}}
	if r := d.depot.Run(a.Run); r != nil {
		x.Title, x.Since = r.Title+": "+x.Title, r.Changed
	}
	return x
}

// Count is how many things wait in all.
func (d *Desk) Count() string {
	n, more := 0, false
	for _, g := range d.Groups() {
		n += len(g.Items)
		more = more || g.More
	}
	if more {
		return strconv.Itoa(n) + "+"
	}
	return strconv.Itoa(n)
}

// Known reports whether the list has been read.
func (d *Desk) Known() bool { return d.hub.Inbox().Known || d.depot.Live() && !d.hub.Live() }

// Err is why the list can't be read, if it can't.
func (d *Desk) Err() error { return d.hub.Inbox().Err }

// Want keeps the list fresh.
func (d *Desk) Want() tea.Cmd { return tea.Batch(d.hub.WantInbox(), d.depot.WantRuns()) }

// Pill says whether what is shown is real.
func (d *Desk) Pill(f *frame.Frame, x, y int) int {
	if d.Live() {
		return kit.Pill(f, x, y, "LIVE", f.Theme.Good)
	}
	return kit.Pill(f, x, y, "SAMPLE", f.Theme.Warn)
}

// Panel draws the groups with the newest item of each. A click opens a group on the board.
func (d *Desk) Panel(f *frame.Frame, id string) {
	th := f.Theme
	gs := d.Groups()
	g := kit.Panel{ID: id, Title: "YOUR WORK", Icon: icon.Tasks, Right: d.Count(), Color: th.Good}.Draw(f, f.Bounds())
	switch {
	case !d.Known() && d.Err() != nil:
		kit.Paragraph(g, 0, 0, g.W, d.Err().Error(), th.Dim)
		return
	case !d.Known():
		kit.Shimmer(g, 4)
		return
	case len(gs) == 0:
		kit.Empty(g, "Nothing waits for you", "No review, no failing check, no question.")
		return
	}
	tall := 1
	if g.H >= len(gs)*2 {
		tall = 2
	}
	for i := range min(len(gs), g.H/tall) {
		x := &gs[i]
		r := canvas.Rect{Y: i * tall, W: g.W, H: tall}
		hit := id + "/" + x.Word
		if g.Hot(hit) {
			g.Tint(r, th.Raise, 0.6)
		}
		for k := range tall {
			g.Put(0, r.Y+k, '▎', x.Color(th))
		}
		g.TextAttr(g.Icon(2, r.Y, x.Icon, x.Color(th)), r.Y, x.Word, x.Color(th), canvas.Bold)
		g.TextRight(g.W, r.Y, x.Count(), th.Bright)
		if tall == 2 {
			g.Text(2, r.Y+1, canvas.Trunc(x.Items[0].Title, g.W-3), th.Dim)
		}
		g.Hit(r, hit, frame.Go{To: frame.Board, Arg: frame.OnWork{Group: x.Word}})
	}
}
