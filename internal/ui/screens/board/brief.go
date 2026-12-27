package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// gather puts the briefs in order: what waits, oldest first, then what the leads look
// into, then what is settled, newest first.
func (s *Screen) gather(w *port.World) {
	s.teams = w.Teams
	s.briefs = append(s.briefs[:0], w.Briefs...)
	slices.SortStableFunc(s.briefs, func(a, b *brief.Brief) int {
		if a.State != b.State {
			return cmp.Compare(a.State, b.State)
		}
		if a.State == brief.Settled {
			return cmp.Compare(b.ID, a.ID)
		}
		return cmp.Compare(a.ID, b.ID)
	})
	at := slices.IndexFunc(s.briefs, func(b *brief.Brief) bool { return b.ID == s.brief })
	if at >= 0 {
		s.list.Cursor = at
	} else {
		s.list.Cursor = 0
		s.follow()
	}
	s.single = append(s.single[:0], w.Requests...)
	slices.SortStableFunc(s.single, func(a, b *brief.Request) int {
		if a.Open() != b.Open() {
			if a.Open() {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	at = slices.IndexFunc(s.single, func(r *brief.Request) bool { return r.ID == s.request })
	if at >= 0 {
		s.asks.Cursor = at
	} else {
		s.asks.Cursor = 0
		s.followRequest()
	}
}

func (s *Screen) follow() {
	if s.list.Cursor < len(s.briefs) && s.briefs[s.list.Cursor].ID != s.brief {
		s.openBrief(s.briefs[s.list.Cursor].ID)
	}
}

func (s *Screen) openBrief(id int) {
	s.brief, s.option, s.page.Top, s.toEnd = id, 0, 0, false
	if b := s.current(); b != nil {
		s.option = b.Advice
	}
}

func (s *Screen) current() *brief.Brief {
	for _, b := range s.briefs {
		if b.ID == s.brief {
			return b
		}
	}
	return nil
}

func (s *Screen) briefKey(k string) tea.Cmd {
	switch k {
	case "pgup", "pgdown":
		s.toEnd = false
		s.page.Key(k)
		return nil
	case "A":
		return s.acceptAll()
	}
	if s.list.Key(k, len(s.briefs)) {
		s.follow()
		return nil
	}
	b := s.current()
	if b == nil {
		return nil
	}
	n := len(b.Options)
	switch k {
	case "left", "h":
		s.option = (s.option + n - 1) % n
	case "right", "l":
		s.option = (s.option + 1) % n
	case "enter":
		return s.settle(b)
	case "s":
		if s.real {
			return s.discuss()
		}
		return sendBack(b)
	case "c":
		return s.discuss()
	case "d":
		if s.real {
			return nil
		}
		return s.delegate(b.Team)
	case "m":
		if b.Station == "" {
			return frame.Say("It is about no single place on the map")
		}
		return frame.Send(frame.Go{To: frame.Schematic, Arg: frame.OnMap{Station: b.Station}})
	case "u":
		switch {
		case b.State != brief.Settled:
			return frame.Say("There is no answer to take back yet")
		case b.Stakes == brief.Final:
			return frame.Say("That can't be undone")
		}
		return frame.Send(frame.Do{Cmd: port.Reopen{Brief: b.ID}, Say: "Taken back. It waits for you again"})
	}
	return nil
}

// settle takes the chosen option. What can't be undone asks once more.
func (s *Screen) settle(b *brief.Brief) tea.Cmd {
	if b.State == brief.Settled {
		return frame.Say("That is settled. Press u to take it back")
	}
	o := b.Options[min(s.option, len(b.Options)-1)]
	do := frame.Send(frame.Do{Cmd: port.Answer{Brief: b.ID, Option: min(s.option, len(b.Options)-1)}, Say: "Settled: " + o.Name})
	if b.Stakes != brief.Final {
		return do
	}
	return frame.Send(frame.Ask{Title: b.Question, Body: o.Name + ".\n" + o.Then + "\n\nThis can't be undone.", Yes: "Settle it", Danger: true, Then: do})
}

// acceptAll goes with every recommendation, except where that can't be undone.
func (s *Screen) acceptAll() tea.Cmd {
	var cmds []tea.Cmd
	var say []string
	left, next := 0, 0
	if s.real {
		return frame.Say("Each of these opens something of its own: answer them one by one")
	}
	for _, b := range s.briefs {
		switch {
		case b.State != brief.Waiting:
		case b.Stakes == brief.Final:
			left++
			if next == 0 {
				next = b.ID
			}
		default:
			cmds = append(cmds, frame.Send(frame.Do{Cmd: port.Answer{Brief: b.ID, Option: b.Advice}}))
			say = append(say, b.Question+"\n→ "+b.Options[b.Advice].Name+"\n")
		}
	}
	if len(cmds) == 0 {
		return frame.Say("Nothing here can be accepted together")
	}
	done := len(cmds)
	if left > 0 {
		say = append(say, fmt.Sprintf("Not included: %d that can't be undone.", left))
		cmds = append(cmds, frame.Send(pickBrief{next})) // what still needs an answer
	}
	cmds = append(cmds, frame.Say(fmt.Sprintf("Accepted %d recommendations", done)))
	return frame.Send(frame.Ask{Title: "Go with what the leads recommend?", Body: strings.Join(say, "\n"), Yes: "Accept all", Then: tea.Batch(cmds...)})
}

func sendBack(b *brief.Brief) tea.Cmd {
	if b.State != brief.Waiting {
		return frame.Say("That brief is not waiting for you")
	}
	note := new(string)
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("What do you want to know first?").Placeholder("Who would this break?").Value(note).Validate(huh.ValidateNotEmpty())))
	id, lead := b.ID, string(b.Lead)
	return frame.Send(frame.Fill{Title: "SEND BACK TO " + strings.ToUpper(lead), Form: form, Then: func() tea.Cmd {
		return frame.Send(frame.Do{Cmd: port.SendBack{Brief: id, Note: *note}, Say: lead + " looks into it"})
	}})
}

// limits says in words what a team may settle.
var limits = map[brief.Stakes]string{
	brief.Nothing: "Nothing: bring me everything",
	brief.Easy:    "What is easy to undo",
	brief.Costly:  "Also what is costly to undo",
}

func (s *Screen) delegate(id brief.TeamID) tea.Cmd {
	for _, t := range s.teams {
		if t.ID != id {
			continue
		}
		to := new(brief.Stakes)
		*to = t.Alone
		opts := make([]huh.Option[brief.Stakes], 0, len(brief.Limits))
		for _, l := range brief.Limits {
			opts = append(opts, huh.NewOption(limits[l], l))
		}
		form := huh.NewForm(huh.NewGroup(huh.NewSelect[brief.Stakes]().Title("What may " + string(t.Lead) + " settle without you?").
			Description("This holds from the next question on. What can't be undone always comes to you.").Options(opts...).Value(to)))
		return frame.Send(frame.Fill{Title: strings.ToUpper(t.Name), Form: form, Then: func() tea.Cmd {
			return frame.Send(frame.Do{Cmd: port.Delegate{Team: id, Alone: *to}, Say: t.Name + " settles: " + strings.ToLower(limits[*to][:1]) + limits[*to][1:]})
		}})
	}
	return nil
}

func (s *Screen) followRequest() {
	if s.asks.Cursor < len(s.single) {
		s.request = s.single[s.asks.Cursor].ID
	}
}

func (s *Screen) requestKey(k string) tea.Cmd {
	if s.asks.Key(k, len(s.single)) {
		s.followRequest()
		return nil
	}
	if s.asks.Cursor >= len(s.single) {
		return nil
	}
	q := s.single[s.asks.Cursor]
	switch k {
	case "y", "n":
		if !q.Open() {
			return frame.Say("That is already decided")
		}
		return decide(q.ID, k == "y")
	case "enter":
		if q.Brief == 0 {
			return frame.Say("The lead is still collecting questions about this")
		}
		s.show(forYou)
		s.openBrief(q.Brief)
	case "a":
		return frame.Send(frame.Go{To: frame.Swarm, Arg: frame.OnAgent{ID: q.From}})
	}
	return nil
}

func (s *Screen) drawRequests(f *frame.Frame) {
	if s.real {
		s.drawPulls(f)
		return
	}
	th := f.Theme
	g := kit.Panel{ID: "board/requests", Title: "REQUESTS", Icon: icon.Bell, Right: "y or n answers one yourself, past its lead", Focus: true}.Draw(f, f.Bounds())
	if len(s.single) == 0 {
		kit.Empty(g, "Nobody has asked anything", "Every question an agent puts to its lead shows up here.")
		return
	}
	s.asks.Draw(g, len(s.single), 2, true, func(g *frame.Frame, i int, on bool) {
		q := s.single[i]
		col, a := th.Text, canvas.Attr(0)
		if on {
			col, a = th.Bright, canvas.Bold
		}
		if !q.Open() && !on {
			col = th.Dim
		}
		g.TextAttr(2, 0, canvas.Trunc(string(q.From), 13), authorColor(g, string(q.From)), canvas.Bold)
		g.TextAttr(16, 0, canvas.Trunc(kit.Unmark(q.Body), g.W-24), col, a)
		g.TextRight(g.W-1, 0, kit.Short(f.World.Clock-q.At), th.Dim)
		lead := swarm.AgentID("its lead")
		if t := f.World.Team(q.Team); t != nil && t.Lead != "" {
			lead = t.Lead
		}
		word, wcol := "WITH "+strings.ToUpper(string(lead)), th.Accent
		switch {
		case q.Open() && q.Brief != 0:
			word, wcol = "IN A BRIEF FOR YOU", th.Warn
		case !q.Open() && q.By == board.You:
			word, wcol = "ANSWERED BY YOU", th.Good
		case !q.Open():
			word, wcol = "ANSWERED BY "+strings.ToUpper(q.By), th.Dim
		}
		x := g.Text(16, 1, word, wcol) + 2
		g.Text(x, 1, canvas.Trunc(q.Answer, g.W-x-1), th.Dim)
	})
}
