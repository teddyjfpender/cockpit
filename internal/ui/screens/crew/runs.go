package crew

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
)

func (s *Screen) currentRun() *model.Run {
	rs := s.depot.Runs().Val
	i := slices.IndexFunc(rs, func(r model.Run) bool { return r.ID == s.run })
	if i < 0 {
		if len(rs) == 0 {
			return nil
		}
		i = min(s.list.Cursor, len(rs)-1)
		s.openRun(rs[i].ID)
	}
	s.list.Cursor = i
	return &rs[i]
}

func (s *Screen) openRun(id string) {
	s.run, s.diff = id, nil
	s.log.reset()
}

func (s *Screen) followRun() tea.Cmd {
	if rs := s.depot.Runs().Val; s.list.Cursor < len(rs) && rs[s.list.Cursor].ID != s.run {
		s.openRun(rs[s.list.Cursor].ID)
	}
	return s.want()
}

func (s *Screen) runKey(k string) tea.Cmd {
	r := s.currentRun()
	if r == nil {
		return nil
	}
	if s.diff != nil {
		if k == "esc" || k == "d" {
			s.diff = nil
			return nil
		}
		s.diff.Key(k, s.depot.Changes(r.ID).Val)
		return nil
	}
	a := s.asking()
	switch k {
	case "d":
		s.diff = changes.New("crew/" + r.ID)
		return s.want()
	case "pgup", "pgdown":
		if a == nil || !s.asker.page.Key(k) || s.asker.short {
			s.log.key(k)
		}
		return nil
	case "r":
		return s.reply(*r)
	case "x":
		return s.stop(*r)
	case "left", "right", "h", "l":
		if a != nil && a.Leave {
			n := len(a.Questions[0].Options)
			d := 1
			if k == "left" || k == "h" {
				d = n - 1
			}
			s.asker.choice = (s.chosen(a) + d) % n
		}
		return nil
	case "y", "N":
		if a == nil || !a.Leave {
			return frame.Say("This run doesn't ask for leave")
		}
		answer := model.Once
		if k == "N" {
			answer = model.Reject
		}
		return s.answerWith(slices.IndexFunc(a.Questions[0].Options, func(o model.Choice) bool { return o.Value == answer }))
	case "enter":
		return s.answer()
	}
	if s.list.Key(k, len(s.depot.Runs().Val)) {
		return s.followRun()
	}
	return nil
}

// answerForm asks the agent's questions one after the other.
func (s *Screen) answerForm(a model.Ask) tea.Cmd {
	n := len(a.Questions)
	one, many, own := make([]string, n), make([][]string, n), make([]string, n)
	groups := make([]*huh.Group, 0, n)
	for i, q := range a.Questions {
		opts := make([]huh.Option[string], len(q.Options))
		for k, o := range q.Options {
			opts[k] = huh.NewOption(strings.TrimSuffix(o.Label+": "+o.Hint, ": "), o.Value)
		}
		var fields []huh.Field
		switch {
		case len(opts) == 0:
		case q.Several:
			fields = append(fields, huh.NewMultiSelect[string]().Title(q.Text).Options(opts...).Value(&many[i]))
		default:
			fields = append(fields, huh.NewSelect[string]().Title(q.Text).Options(opts...).Value(&one[i]))
		}
		if q.Free || len(opts) == 0 {
			title := "Or in your own words"
			if len(opts) == 0 {
				title = q.Text
			}
			fields = append(fields, huh.NewInput().Title(title).Value(&own[i]))
		}
		groups = append(groups, huh.NewGroup(fields...))
	}
	return frame.Send(frame.Fill{Title: "AN AGENT ASKS", Form: huh.NewForm(groups...), Then: func() tea.Cmd {
		out := make([][]string, n)
		for i, q := range a.Questions {
			switch {
			case strings.TrimSpace(own[i]) != "":
				out[i] = []string{strings.TrimSpace(own[i])}
			case q.Several:
				out[i] = many[i]
			case one[i] != "":
				out[i] = []string{one[i]}
			}
		}
		return s.depot.Answer(a, out)
	}})
}

func (s *Screen) reply(r model.Run) tea.Cmd {
	if s.sampled() {
		return frame.Complain(port.ErrSample)
	}
	text := new(string)
	form := huh.NewForm(huh.NewGroup(huh.NewText().ExternalEditor(false).Title("What do you want to say?").Description("The agent goes on with it, on " + r.Model.String() + ". " + s.price(r.Model)).Lines(5).Value(text).Validate(huh.ValidateNotEmpty())))
	return frame.Send(frame.Fill{Title: "REPLY", Form: form, Then: func() tea.Cmd { return s.depot.Say(r, *text, nil) }})
}

func (s *Screen) stop(r model.Run) tea.Cmd {
	switch {
	case s.sampled():
		return frame.Complain(port.ErrSample)
	case r.State != model.Working && r.State != model.Retrying:
		return frame.Say("This run is not going on")
	}
	return frame.Send(frame.Ask{Title: "Stop this run?", Body: r.Title + "\n\nWhat it has done so far stays. You can reply later to go on.", Yes: "Stop it", Danger: true, Then: s.depot.Stop(r)})
}

func runColor(th *theme.Theme, r *model.Run) canvas.RGB {
	return [...]canvas.RGB{th.Dim, th.Good, th.Warn, th.Bad}[r.State]
}

func (s *Screen) drawRuns(f *frame.Frame) {
	slot := s.depot.Runs()
	switch {
	case !slot.Known && slot.Err != nil:
		kit.Empty(f, "The runs can't be read", slot.Err.Error())
		return
	case !slot.Known:
		kit.Shimmer(f, 8)
		return
	case len(slot.Val) == 0:
		kit.Empty(f, "No runs yet", "n starts an agent on one of your models. Runs that you start in opencode itself appear here too.")
		return
	}
	r := s.currentRun()
	if s.diff != nil {
		s.drawDiff(f, r)
		return
	}
	left, right := f.Bounds().CutLeft(min(listW, f.W*2/5))
	if f.W < 90 {
		left, right = f.Bounds().CutTop(f.H / 3)
		_, right = right.CutTop(1)
	} else {
		_, right = right.CutLeft(3)
	}
	s.drawRunList(f.Sub(left))
	s.drawRun(f.Sub(right), r)
}

func (s *Screen) drawRunList(f *frame.Frame) {
	th := f.Theme
	rs := s.depot.Runs().Val
	tall := 3
	if f.H < 14 {
		tall = 2
	}
	g := kit.Panel{ID: "crew/runs", Title: "RUNS", Icon: icon.Play, Right: "newest first", Focus: true}.Draw(f, f.Bounds())
	s.list.Draw(g, len(rs), tall, true, func(g *frame.Frame, i int, on bool) {
		r := &rs[i]
		col, a := th.Text, canvas.Attr(0)
		if on {
			col, a = th.Bright, canvas.Bold
		}
		g.TextAttr(2, 0, canvas.Trunc(r.Title, g.W-3), col, a)
		word, wcol := r.State.String(), runColor(th, r)
		if len(s.depot.Asks(r.ID)) > 0 {
			word, wcol = "ASKS YOU", th.Warn
		}
		x := g.Text(2, 1, word, wcol) + 1
		cost := kit.Money(r.Cost)
		g.TextRight(g.W-1, 1, cost, th.Dim)
		g.Text(x, 1, canvas.Trunc(base(r.Dir), g.W-x-canvas.Width(cost)-2), th.Dim)
	})
}

// base is the last part of a path.
func base(dir string) string {
	dir = strings.TrimRight(dir, "/")
	return dir[strings.LastIndexByte(dir, '/')+1:]
}

func (s *Screen) drawRun(f *frame.Frame, r *model.Run) {
	th := f.Theme
	g := kit.Panel{ID: "crew/run", Icon: icon.Agent, Title: strings.ToUpper(base(r.Dir)), Right: kit.Ago(r.Changed, f.Wall) + " ago", Color: runColor(th, r)}.Draw(f, f.Bounds())
	g.TextAttr(0, 0, canvas.Trunc(r.Title, g.W), th.Bright, canvas.Bold)
	x := kit.Pill(g, 0, 1, r.State.String(), runColor(th, r))
	facts := []string{r.Model.String(), r.Agent, kit.Num(r.In) + " tokens read, " + kit.Num(r.Out) + " written", kit.Money(r.Cost)}
	if r.Files > 0 {
		facts = append(facts, fmt.Sprintf("%s +%d -%d", count(r.Files, "file"), r.Adds, r.Dels))
	}
	facts = slices.DeleteFunc(facts, func(s string) bool { return s == "" })
	g.Text(x, 1, canvas.Trunc(strings.Join(facts, "   "), g.W-x), th.Dim)
	y := 2
	if r.Why != "" {
		y = kit.Paragraph(g, 0, y, g.W, r.Why, th.Bad)
	}
	y++
	_, rest := g.Bounds().CutTop(y)
	foot, rest := rest.CutBottom(1)
	if a := s.asking(); a != nil {
		rows := s.askRows(g, a)
		box, above := rest.CutBottom(min(len(rows)+1, rest.H*2/3))
		s.drawAsk(g.Sub(box), a, rows)
		_, rest = above.CutBottom(1)
	}
	s.drawLog(g.Sub(rest), r)
	x = 0
	for _, b := range []struct{ name, key string }{{"New run", "n"}, {"Reply", "r"}, {"What it changed", "d"}, {"Stop", "x"}} {
		if b.key == "x" && r.State != model.Working && r.State != model.Retrying {
			continue
		}
		x = kit.Button(g, x, foot.Y, b.name, b.key, "crew/run/"+b.key, press{b.key}) + 1
	}
}

// drawDiff shows what a run did to files, as one reads a pull request.
func (s *Screen) drawDiff(f *frame.Frame, r *model.Run) {
	th := f.Theme
	x := kit.Button(f, 0, 0, "Back", "esc", "crew/diff/back", press{"esc"}) + 1
	x = kit.Pill(f, x, 0, r.State.String(), runColor(th, r))
	f.TextAttr(x, 0, canvas.Trunc(r.Title, f.W-x), th.Bright, canvas.Bold)
	_, rest := f.Bounds().CutTop(2)
	g := f.Sub(rest)
	switch slot := s.depot.Changes(r.ID); {
	case !slot.Known && slot.Err != nil:
		kit.Empty(g, "The changes can't be read", slot.Err.Error())
	case !slot.Known:
		kit.Shimmer(g, 12)
	case len(slot.Val) == 0:
		kit.Empty(g, "It has changed no files", "opencode only keeps track of changes inside a git repository.")
	default:
		s.diff.Draw(g, slot.Val)
	}
}
