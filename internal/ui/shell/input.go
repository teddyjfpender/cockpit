package shell

import (
	"cmp"
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/overlay"
)

type (
	openLook    struct{}
	openPalette struct{}
	openHelp    struct{}
	toggleRun   struct{}
)

func (s *Shell) key(m tea.KeyPressMsg) tea.Cmd {
	s.touched = s.now
	k := m.String()
	if k == "ctrl+c" {
		return s.quit(k)
	}
	if s.boot != nil {
		s.boot = nil
		return nil
	}
	if k == "ctrl+z" {
		return tea.Suspend
	}
	if s.over != nil {
		return s.toFront(m)
	}
	if k == "ctrl+k" {
		return s.openPalette()
	}
	scr := s.Screens[s.route]
	if scr.Typing() {
		return scr.Update(m)
	}
	if len(k) == 1 && k[0] >= '1' && int(k[0]-'1') < len(frame.Routes) {
		return s.goTo(frame.Go{To: frame.Routes[k[0]-'1']})
	}
	switch k {
	case "q":
		return s.quit(k)
	case "?":
		return s.serve(openHelp{})
	case ":":
		return s.openPalette()
	case "t":
		return s.serve(openLook{})
	case "L":
		return s.serve(frame.Launch{})
	case "space":
		return s.serve(toggleRun{})
	case "<", ">":
		if !s.world.Simulated {
			return s.serve(toggleRun{})
		}
		f := s.world.Speed * 2
		if k == "<" {
			f = s.world.Speed / 2
		}
		f = min(max(f, 0.25), 8)
		return s.serve(frame.Do{Cmd: port.SetSpeed{Factor: f}, Say: fmt.Sprintf("The swarm runs at %g×", f)})
	}
	return scr.Update(m)
}

// quit leaves. The program that runs real agents ends with the cockpit, so if any are at
// work it asks first. Pressing ctrl+c again leaves at once.
func (s *Shell) quit(k string) tea.Cmd {
	n := s.Depot.Working()
	asked := s.over != nil && s.over == s.bye
	if n == 0 || !s.Depot.Ends() || k == "ctrl+c" && asked {
		return tea.Quit
	}
	s.bye = overlay.NewQuestion(frame.Ask{
		Title: "Leave while agents work?", Yes: "Leave", Danger: true, Then: tea.Quit,
		Body: fmt.Sprintf("Runs going on: %d. They stop when the cockpit closes. Their work so far is kept, and you can go on with them later.", n),
	})
	s.over = s.bye
	return nil
}

func (s *Shell) mouse(msg tea.MouseMsg) tea.Cmd {
	m := msg.Mouse()
	dx, dy := m.X-s.mx, m.Y-s.my
	s.mx, s.my = m.X, m.Y
	if s.boot != nil {
		if _, ok := msg.(tea.MouseClickMsg); ok {
			s.boot = nil
		}
		return nil
	}
	p := frame.Pointer{X: m.X, Y: m.Y - navH, DX: dx, DY: dy}
	switch msg.(type) {
	case tea.MouseClickMsg:
		s.touched = s.now
		if m.Button != tea.MouseLeft {
			return nil
		}
		p.Phase = frame.Press
		p.Double = time.Since(s.click) < frame.DoubleClick && s.cx == m.X && s.cy == m.Y
		s.click, s.cx, s.cy = time.Now(), m.X, m.Y
		hit := s.store.Click(m.X, m.Y)
		p.Taken = hit != nil
		s.drag = s.over == nil && m.Y >= navH
		return tea.Batch(s.toFront(p), s.press(hit))
	case tea.MouseReleaseMsg:
		if !s.drag {
			return nil
		}
		s.drag = false
		p.Phase = frame.Release
	case tea.MouseWheelMsg:
		s.touched = s.now
		p.Phase, p.DX, p.DY = frame.Wheel, 0, 0
		switch m.Button {
		case tea.MouseWheelUp:
			p.DY = -1
		case tea.MouseWheelDown:
			p.DY = 1
		case tea.MouseWheelLeft:
			p.DX = -1
		case tea.MouseWheelRight:
			p.DX = 1
		}
	case tea.MouseMotionMsg:
		p.Phase = frame.Hover
		if s.drag && m.Button == tea.MouseLeft {
			p.Phase, s.touched = frame.Drag, s.now
		}
	}
	return s.toFront(p)
}

func (s *Shell) press(msg tea.Msg) tea.Cmd {
	if msg == nil {
		return nil
	}
	return s.serve(msg)
}

// openPalette gathers everything that has a name.
func (s *Shell) openPalette() tea.Cmd {
	th := s.theme()
	var items []overlay.Item
	add := func(group, name, note string, msg tea.Msg) *overlay.Item {
		items = append(items, overlay.Item{Group: group, Name: name, Note: note, Msg: msg})
		return &items[len(items)-1]
	}
	for i, r := range frame.Routes {
		add("SCREEN", title(r), strconv.Itoa(i+1), frame.Go{To: r}).Color = th.Accent
	}
	add("ACTION", "Launch agents", "L", frame.Launch{})
	add("ACTION", "Sign in to GitHub", "", frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{SignIn: true}})
	add("ACTION", "Your work", "reviews, checks, issues", frame.Go{To: frame.Board, Arg: frame.OnWork{}})
	add("ACTION", "Add your own model provider", "", frame.Go{To: frame.Crew, Arg: frame.OnModels{Add: true}})
	add("ACTION", "Change the theme", "t", openLook{})
	add("ACTION", "Show the keys", "?", openHelp{})
	if s.world.Simulated {
		word := "Stop the swarm"
		if !s.world.Running {
			word = "Start the swarm"
		}
		add("ACTION", word, "space", toggleRun{})
	}
	seen := map[forge.Ref]bool{}
	for _, r := range stack.Repos {
		ref := s.Hub.StackRef(r.ID)
		seen[ref] = true
		add("REPOSITORY", string(r.ID), r.Role, frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref}}).Color = th.Repo(r.ID)
		for _, p := range s.Hub.Pulls(ref, port.OnlyOpen).Val {
			add("PULL REQUEST", fmt.Sprintf("#%d %s", p.Number, p.Title), string(r.ID), frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref, Pull: p.Number}}).Color = th.Repo(r.ID)
		}
	}
	for _, r := range s.Hub.Repos().Val {
		if !seen[r.Ref] {
			add("REPOSITORY", r.Ref.Name, r.Description, frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: r.Ref}})
		}
	}
	if s.Depot.Live() {
		for _, r := range s.Depot.Runs().Val {
			add("RUN", r.Title, r.State.String(), frame.Go{To: frame.Crew, Arg: frame.OnRun{ID: r.ID}}).Color = th.Good
		}
	}
	for _, p := range s.Depot.Providers().Val {
		note := "not signed in"
		if p.Ready {
			note = "ready"
		}
		add("PROVIDER", p.Name, note, frame.Go{To: frame.Crew, Arg: frame.OnModels{Provider: p.ID}})
	}
	for _, b := range s.world.Waiting() {
		add("NEEDS YOU", b.Question, string(cmp.Or(b.Lead, swarm.AgentID(b.Team))), frame.Go{To: frame.Board, Arg: frame.OnBrief{ID: b.ID}}).Color = th.Warn
	}
	for _, a := range s.world.Agents {
		add("AGENT", string(a.ID), a.Task, frame.Go{To: frame.Swarm, Arg: frame.OnAgent{ID: a.ID}}).Color = kit.ActivityColor(th, a.Activity)
	}
	for _, x := range s.world.Series {
		add("BENCHMARK", x.Name, string(x.Repo), frame.Go{To: frame.Bench, Arg: frame.OnSeries{ID: x.ID}}).Color = th.Repo(x.Repo)
	}
	for i := range s.Atlas.Stations {
		st := &s.Atlas.Stations[i]
		if ms := s.Atlas.MapsOf(st.ID); len(ms) > 0 {
			add("STATION", st.Name, ms[0].Title, frame.Go{To: frame.Schematic, Arg: frame.OnMap{Station: st.ID}}).Color = th.Repo(st.Repo)
		}
	}
	for _, t := range theme.All {
		add("THEME", t.Name, t.Blurb, overlay.Style{Theme: t.ID, Pixels: s.Config.Pixels, Icons: s.Config.Icons, Motion: s.Config.Motion, Keep: true}).Color = t.Accent
	}
	p, cmd := overlay.NewPalette(items)
	s.over = p
	return cmd
}
