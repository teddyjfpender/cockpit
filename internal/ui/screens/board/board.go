// Package board is the screen where agents and people talk. What needs the person comes
// first: briefs from the leads. Behind them are the single requests, and the talk itself.
package board

import (
	"fmt"
	"strconv"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/desk"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

type view int

const (
	forYou view = iota
	yours
	requests
	talk
	views
)

// Screen is the message board.
type Screen struct {
	real   bool // the world is no simulation, as last drawn
	view   view
	ox, oy int // where the screen starts, as last drawn
	desk   *desk.Desk
	work   kit.List
	groups kit.List
	group  string // the word of the open one
	md     kit.Markdown

	// The briefs.
	list   kit.List
	listed canvas.Rect // where the list stands on the screen
	top    int         // the first row of the list in view
	page   kit.Scroll
	toEnd  bool // the page stays at its end, where the discussion goes on
	over   talkOver
	brief  int // the ID of the open one
	option int
	briefs []*brief.Brief // as last drawn
	teams  []*brief.Team

	// The single requests.
	asks    kit.List
	request int
	single  []*brief.Request

	// The talk.
	channel  int
	selected int // a message ID, or 0 to follow the newest
	input    textinput.Model
	to       string
	reply    int
	shown    []*board.Message
	all      []*board.Message
	read     map[string]int // the newest message seen in each channel
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(d *desk.Desk, dp *depot.Depot) *Screen {
	return &Screen{
		desk: d, over: newTalkOver(dp), work: kit.List{ID: "board/work"}, groups: kit.List{ID: "board/groups"},
		list: kit.List{ID: "board/briefs"}, page: kit.Scroll{ID: "board/brief"}, asks: kit.List{ID: "board/requests"},
		input: kit.Field("› ", "Write to the swarm"), read: map[string]int{},
	}
}

type (
	pickView    struct{ to view }
	pickOption  struct{ to int }
	pickBrief   struct{ id int }
	pickTeam    struct{ id brief.TeamID }
	pickChannel struct{ to int }
	pickMessage struct{ id int }
	write       struct{}
	press       struct{ key string }
)

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	s.over.keep(s.brief)
	defer func() { s.over.keep(s.brief) }()
	switch m := msg.(type) {
	case frame.Opened:
		return tea.Batch(s.arrive(m.Arg), s.desk.Want(), s.wantTalk())
	case frame.Pulse:
		return tea.Batch(s.desk.Want(), s.wantTalk())
	case frame.Heard:
	case pickView:
		s.show(m.to)
	case pickBrief:
		s.openBrief(m.id)
	case pickSide:
		return s.pickSide(m.real)
	case pickTip:
		return s.say(m.text)
	case pickOption:
		s.option = m.to
	case pickTeam:
		return s.delegate(m.id)
	case press:
		return s.keyOf(m.key)
	case kit.Pick:
		return s.pick(m)
	case pickChannel:
		s.channel, s.selected = m.to, 0
	case pickMessage:
		return s.pickMessage(m.id)
	case write:
		return s.input.Focus()
	case frame.Pointer:
		if m.Phase == frame.Wheel {
			s.wheel(m)
		}
	case tea.KeyPressMsg:
		if s.input.Focused() {
			return s.talkKey(m)
		}
		if s.over.input.Focused() {
			return s.discussKey(m)
		}
		switch k := m.String(); {
		case k == "tab":
			s.show((s.view + 1) % views)
		case k == "shift+tab":
			s.show((s.view + views - 1) % views)
		case s.view == talk && s.real:
			return s.eventKey(k)
		case s.view == talk:
			return s.talkKey(m)
		default:
			return s.keyOf(k)
		}
	default:
		var a, b tea.Cmd
		s.input, a = s.input.Update(msg)
		s.over.input, b = s.over.input.Update(msg)
		return tea.Batch(a, b)
	}
	return nil
}

func (s *Screen) pick(m kit.Pick) tea.Cmd {
	if mine, _ := s.groups.Update(m); mine {
		s.followGroup()
	}
	if mine, again := s.work.Update(m); mine && again {
		return s.workKey("enter")
	}
	if mine, again := s.asks.Update(m); mine {
		s.followRequest()
		if again {
			return s.keyOf("enter")
		}
	}
	return nil
}

func (s *Screen) pickMessage(id int) tea.Cmd {
	if s.real && s.selected == id {
		return s.eventKey("enter")
	}
	s.selected = id
	return nil
}

func (s *Screen) keyOf(k string) tea.Cmd {
	if s.view == yours {
		return s.workKey(k)
	}
	if s.real {
		if cmd, ok := s.realKey(k); ok {
			return cmd
		}
	}
	if s.view == requests {
		return s.requestKey(k)
	}
	return s.briefKey(k)
}

func (s *Screen) arrive(arg any) tea.Cmd {
	switch a := arg.(type) {
	case frame.OnAgent:
		if s.real {
			return nil
		}
		s.view, s.to, s.reply = talk, string(a.ID), 0
		return s.input.Focus()
	case frame.OnWork:
		s.show(yours)
		if a.Group != "" {
			s.group, s.work.Cursor = a.Group, 0
		}
	case frame.OnBrief:
		s.show(forYou)
		s.openBrief(a.ID)
	}
	return nil
}

func (s *Screen) show(v view) {
	s.view = v
	s.input.Blur()
	s.over.input.Blur()
	s.to, s.reply = "", 0
}

func (s *Screen) wheel(p frame.Pointer) {
	switch s.view {
	case forYou:
		if !s.listed.Contains(p.X, p.Y) {
			s.toEnd = false
			s.page.Wheel(p.DY)
			return
		}
		s.list.Wheel(p.DY, len(s.briefs))
		s.follow()
	case yours:
		s.wheelWork(p)
	case requests:
		s.asks.Wheel(p.DY, len(s.single))
		s.followRequest()
	case talk, views:
		s.move(p.DY)
	}
}

func decide(id int, yes bool) tea.Cmd {
	word := "You said no"
	if yes {
		word = "You said yes"
	}
	return frame.Send(frame.Do{Cmd: port.Decide{Request: id, Yes: yes}, Say: word})
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return s.input.Focused() || s.over.input.Focused() }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	switch {
	case s.real && !s.over.input.Focused() && s.view != yours:
		return s.realKeys()
	case s.input.Focused():
		return []key.Binding{kit.Bind("enter", "post"), kit.Bind("esc", "leave")}
	case s.over.input.Focused():
		return []key.Binding{kit.Bind("enter", "send"), kit.Bind("↑↓", "common questions"), kit.Bind("tab", "the lead or a real agent"), kit.Bind("pgup", "read back"), kit.Bind("esc", "leave")}
	case s.view == forYou:
		return []key.Binding{
			kit.Bind("↑↓", "brief"), kit.Bind("←→", "option"), kit.Bind("enter", "go with it"), kit.Bind("c", "discuss"), kit.Bind("s", "send back"), kit.Bind("A", "accept all advice"),
			kit.Bind("d", "what the team may settle"), kit.Bind("u", "take back"), kit.Bind("m", "on the map"), kit.Bind("tab", "your work, requests, talk"),
		}
	case s.view == yours:
		return []key.Binding{kit.Bind("↑↓", "select"), kit.Bind("←→", "kind of work"), kit.Bind("enter", "open"), kit.Bind("tab", "requests, talk, briefs")}
	case s.view == requests:
		return []key.Binding{kit.Bind("↑↓", "request"), kit.Bind("y/n", "answer it yourself"), kit.Bind("enter", "its brief"), kit.Bind("a", "agent"), kit.Bind("tab", "talk, briefs")}
	}
	return []key.Binding{kit.Bind("↑↓", "message"), kit.Bind("←→", "channel"), kit.Bind("enter", "write"), kit.Bind("r", "reply"), kit.Bind("+", "vote"), kit.Bind("a", "agent"), kit.Bind("tab", "briefs, requests")}
}

// Draw implements frame.Screen.
func (s *Screen) Draw(f *frame.Frame) {
	s.real = !f.World.Simulated
	s.over.alone = s.real
	s.gather(f.World)
	s.ox, s.oy = f.Origin()
	head, r := f.Bounds().CutTop(2)
	if f.H > 26 {
		_, r = r.CutTop(1)
	}
	g := f.Sub(head)
	open, alone := 0, 0
	for _, q := range s.single {
		if q.Open() {
			open++
		}
	}
	for _, t := range s.teams {
		alone += t.Settled
	}
	note := ""
	if n := len(f.World.Waiting()); n > 0 {
		note = strconv.Itoa(n)
	}
	third, fourth := "Requests", "Talk"
	if s.real {
		third, fourth = "Pull requests", "Activity"
	}
	work := ""
	if n := s.desk.Count(); n != "0" && s.desk.Live() {
		work = n
	}
	x := kit.Tabs(g, "board/views", 1, 0, []kit.Tab{{Name: "Needs you", Icon: icon.Bell, Note: note}, {Name: "Your work", Icon: icon.Tasks, Note: work}, {Name: third, Icon: icon.Agent, Note: strconv.Itoa(open)}, {Name: fourth, Icon: icon.Discuss}},
		int(s.view), func(i int) tea.Msg { return pickView{view(i)} })
	if word := fmt.Sprintf("%d settled by the leads without you", alone); !s.real && x+len(word)+2 < g.W {
		g.TextRight(g.W, 0, word, f.Theme.Dim)
	}
	g = f.Sub(r)
	switch s.view {
	case forYou:
		s.drawForYou(g)
	case yours:
		s.drawWork(g)
	case requests:
		s.drawRequests(g)
	case talk, views:
		if s.real {
			s.drawEvents(g)
			return
		}
		s.drawTalk(g)
	}
}
