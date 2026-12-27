// Package github is the screen for repositories, pull requests, issues and CI.
//
// It has three levels: the rail of repositories, the tabs of one repository, and one
// pull request or issue. Enter goes in, escape goes back out.
package github

import (
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

type tab int

const (
	overview tab = iota
	pulls
	issues
	ci
	tabs
)

type focus int

const (
	onRail focus = iota
	onRepo
	onPull
	onIssue
	onRun
)

// entry is a line of the rail.
type entry struct {
	id  stack.RepoID // empty if it is not part of the stack
	ref forge.Ref    // zero if it does not exist yet
}

// Screen is the GitHub screen.
type Screen struct {
	hand  bool // the open pull request goes to an agent once it has been read
	hub   *hub.Hub
	atlas *stack.Atlas
	md    kit.Markdown

	focus  focus
	door   door
	rail   int   // where at is among the entries; see current
	at     entry // the repository selected
	mine   kit.List
	find   textinput.Model
	tab    tab
	filter port.PullFilter
	lists  [tabs]kit.List
	held   [tabs]int64 // what is selected in each list, by its number or ID
	map1   sheet.Sheet

	pull  *pullView
	issue *issueView
	run   *runView
	draft map[string]string // texts that could not be posted, by what they are for
	read  kit.Scroll
	live  bool        // what the rail was last built from
	extra []forge.Ref // opened from elsewhere, and not among the viewer's latest
}

var _ frame.Screen = (*Screen)(nil)

// New makes the screen.
func New(h *hub.Hub, a *stack.Atlas) *Screen {
	s := &Screen{hub: h, atlas: a, mine: kit.List{ID: "gh/mine"}, find: kit.Field("/ ", "owner/name"), draft: map[string]string{}}
	for i := range s.lists {
		s.lists[i].ID = "gh/list" + string(rune('0'+i))
	}
	s.read.ID = "gh/read"
	s.map1.Atlas = a
	return s
}

// entries lists the stack first and then everything else the viewer can see.
func (s *Screen) entries() []entry {
	out := make([]entry, 0, len(stack.Repos)+40)
	for _, r := range stack.Repos {
		out = append(out, entry{r.ID, s.hub.StackRef(r.ID)})
	}
	if !s.hub.Live() {
		return out
	}
	q := strings.ToLower(s.find.Value())
	for _, r := range s.hub.Repos().Val {
		if s.hub.StackID(r.Ref) == "" && strings.Contains(strings.ToLower(r.Ref.String()), q) {
			out = append(out, entry{ref: r.Ref})
		}
	}
	for _, x := range s.extra {
		if !slices.ContainsFunc(out, func(e entry) bool { return e.ref == x }) && strings.Contains(strings.ToLower(x.String()), q) {
			out = append(out, entry{ref: x})
		}
	}
	return out
}

// is reports whether both are the same line. A repository of the stack stays the same one
// when its address becomes known.
func (e entry) is(x entry) bool { return e.id == x.id && (e.id != "" || e.ref == x.ref) }

// current is the repository selected. The list gets a new order whenever somebody pushes,
// so the selection is the repository, and its row follows.
func (s *Screen) current() entry {
	es := s.entries()
	i := slices.IndexFunc(es, s.at.is)
	if i < 0 && !s.at.ref.IsZero() { // it may have joined the stack
		i = slices.IndexFunc(es, func(e entry) bool { return e.ref == s.at.ref })
	}
	if i < 0 && !s.at.ref.IsZero() && s.live == s.hub.Live() && s.find.Value() == "" {
		s.extra = append(s.extra, s.at.ref) // it is no longer among the latest
		i, es = len(es), append(es, s.at)
	}
	if i < 0 {
		i = min(s.rail, len(es)-1)
	}
	s.rail, s.at = i, es[i]
	return s.at
}

// ids names what a list shows, in its order.
func (s *Screen) ids(t tab) []int64 {
	var out []int64
	switch t {
	case overview:
		for _, p := range s.hub.Pulls(s.ref(), port.OnlyOpen).Val {
			out = append(out, int64(p.Number))
		}
	case pulls:
		for _, p := range s.pullList() {
			out = append(out, int64(p.Number))
		}
	case issues:
		for _, x := range s.issueList() {
			out = append(out, int64(x.Number))
		}
	case ci, tabs:
		for _, r := range s.runList() {
			out = append(out, r.ID)
		}
	}
	return out
}

// follow moves the cursor to what was selected, after new entries have pushed it down.
func (s *Screen) follow() {
	if i := slices.Index(s.ids(s.tab), s.held[s.tab]); i >= 0 {
		s.lists[s.tab].Cursor = i
	}
}

// hold remembers what is under the cursor.
func (s *Screen) hold() {
	s.held[s.tab] = 0
	if ids := s.ids(s.tab); s.lists[s.tab].Cursor < len(ids) {
		s.held[s.tab] = ids[s.lists[s.tab].Cursor]
	}
}

func (s *Screen) ref() forge.Ref { return s.current().ref }

func (s *Screen) pullList() []forge.Pull { return s.hub.Pulls(s.ref(), s.filter).Val }

func (s *Screen) issueList() []forge.Issue { return s.hub.Issues(s.ref(), s.filter).Val }

func (s *Screen) runList() []forge.Run { return s.hub.Runs(s.ref()).Val }

// want asks for whatever is on the screen and not fresh.
func (s *Screen) want() tea.Cmd {
	if s.live != s.hub.Live() { // signed in or out: what was open belongs to the other side
		s.live, s.pull, s.issue, s.run, s.rail, s.at, s.extra = s.hub.Live(), nil, nil, nil, 0, entry{}, nil
		s.held, s.draft = [tabs]int64{}, map[string]string{}
		s.focus = onRail
	}
	h := s.hub
	cmds := []tea.Cmd{h.WantRepos()}
	for _, r := range stack.Repos {
		if ref := h.StackRef(r.ID); !ref.IsZero() {
			cmds = append(cmds, h.WantRepo(ref))
		}
	}
	ref := s.ref()
	if ref.IsZero() {
		return tea.Batch(cmds...)
	}
	cmds = append(cmds, h.WantRepo(ref))
	switch s.tab {
	case overview:
		cmds = append(cmds, h.WantPulls(ref, port.OnlyOpen), h.WantRuns(ref), h.WantIssues(ref, port.OnlyOpen))
	case pulls:
		cmds = append(cmds, h.WantPulls(ref, s.filter))
	case issues:
		cmds = append(cmds, h.WantIssues(ref, s.filter))
	case ci, tabs:
		cmds = append(cmds, h.WantRuns(ref))
		if rs := s.runList(); len(rs) > 0 {
			cmds = append(cmds, h.WantJobs(ref, rs[min(s.lists[ci].Cursor, len(rs)-1)].ID))
		}
	}
	if s.pull != nil {
		cmds = append(cmds, h.WantPull(s.pull.ref, s.pull.number), h.WantFiles(s.pull.ref, s.pull.number, s.detail().HeadSHA))
	}
	if s.run != nil {
		cmds = append(cmds, s.wantRun()...)
	}
	if s.issue != nil {
		cmds = append(cmds, h.WantIssue(s.issue.ref, s.issue.number))
	}
	return tea.Batch(cmds...)
}

type (
	pickTab    struct{ to tab }
	pickPage   struct{ to page }
	pickRail   struct{ to int }
	pickFilter struct{}
	pickCheck  struct{ at int }
	goBack     struct{}
	openDoor   struct{}
)

// Update implements frame.Screen.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	s.follow()
	defer func() { s.hold() }()
	switch m := msg.(type) {
	case frame.Opened:
		s.arrive(m.Arg)
	case frame.Pulse:
	case frame.Pointer:
		return s.pointer(m)
	case tea.KeyPressMsg:
		cmd = s.key(m)
	case pickTab:
		s.tab, s.focus = m.to, onRepo
		s.follow()
		s.leave()
	case pickPage:
		if s.pull != nil {
			s.pull.page = m.to
		}
	case pickRail:
		if s.rail == m.to {
			s.leave()
			s.focus = onRepo
		}
		s.choose(m.to)
	case pickJob:
		if s.run != nil {
			s.run.job, s.run.side = m.id, 0
		}
	case pickCheck:
		if s.pull != nil {
			cmd = s.openCheck(m.at)
		}
	case pickFilter:
		s.nextFilter()
	case goBack:
		s.back()
	case toSchematic:
		cmd = s.toMap()
	case openDoor:
		s.door.open = !s.door.open
	case doorPick:
		cmd = s.enter(m.to)
	case kit.Pick:
		cmd = s.pick(m)
	case changes.Pick:
		if s.pull != nil {
			s.pull.page = diffs
			s.pull.diff.Pick(m)
		}
	default: // the cursor's blinking
		s.find, cmd = s.find.Update(msg)
	}
	if _, ok := msg.(frame.Pulse); ok && s.hand { // only while the screen is visible
		cmd = tea.Batch(cmd, s.handOver())
	}
	return tea.Batch(cmd, s.want())
}

func (s *Screen) arrive(arg any) {
	s.hand = false
	t, ok := arg.(frame.OnGitHub)
	if !ok {
		return
	}
	s.door.open = t.SignIn
	if s.live != s.hub.Live() { // see want
		s.leave()
		s.live, s.rail, s.at, s.extra = s.hub.Live(), 0, entry{}, nil
	}
	if !t.Ref.IsZero() {
		s.leave() // what is open would hide what was asked for, while the keys act on that
		s.find.SetValue("")
		if !slices.ContainsFunc(s.entries(), func(e entry) bool { return e.ref == t.Ref }) {
			s.extra = append(s.extra, t.Ref)
		}
	}
	for i, e := range s.entries() {
		if !t.Ref.IsZero() && e.ref == t.Ref {
			s.choose(i)
			s.focus = onRepo
		}
	}
	if t.Pull > 0 && s.ref() == t.Ref {
		s.tab = pulls
		s.openPull(t.Pull)
	}
	if t.Issue > 0 && s.ref() == t.Ref {
		s.tab = issues
		s.openIssue(t.Issue)
	}
	if t.Run.ID != 0 && s.ref() == t.Ref {
		s.tab = ci
		s.openRun(t.Run, 0)
	}
	if s.hand = t.Hand && s.pull != nil; s.hand {
		s.hub.Pull(s.pull.ref, s.pull.number).At = time.Time{} // what the task says must be so now
	}
}

func (s *Screen) choose(i int) {
	es := s.entries()
	if i >= len(es) || s.current().is(es[i]) {
		return
	}
	s.rail, s.at = i, es[i]
	s.leave()
	s.held = [tabs]int64{}
	for k := range s.lists {
		s.lists[k].Cursor = 0
	}
}

// leave closes what is open inside the repository.
func (s *Screen) leave() {
	s.pull, s.issue, s.run = nil, nil, nil
	if s.focus > onRepo {
		s.focus = onRepo
	}
}

func (s *Screen) back() {
	switch s.focus {
	case onRun:
		s.run, s.focus = nil, onRepo
		if s.pull != nil {
			s.focus = onPull
		}
	case onPull, onIssue:
		s.leave()
	case onRepo:
		s.focus = onRail
	case onRail:
		s.find.SetValue("")
	}
}

func (s *Screen) nextFilter() {
	s.filter = (s.filter + 1) % 3
	s.lists[pulls].Cursor, s.lists[issues].Cursor = 0, 0
	s.held[pulls], s.held[issues] = 0, 0
}

func (s *Screen) openPull(n int) {
	s.pull = newPullView(s.ref(), n)
	s.focus = onPull
}

// issueView is one open issue. It keeps its repository, whatever else is selected.
type issueView struct {
	ref    forge.Ref
	number int
}

func (s *Screen) openIssue(n int) {
	s.issue, s.focus, s.read.Top = &issueView{s.ref(), n}, onIssue, 0
}

func (s *Screen) pick(p kit.Pick) tea.Cmd {
	for i := range s.lists {
		if mine, again := s.lists[i].Update(p); mine {
			s.focus = onRepo
			if again {
				return s.open()
			}
		}
	}
	if mine, _ := s.mine.Update(p); mine {
		s.focus = onRail
		s.choose(len(stack.Repos) + p.Index)
	}
	return nil
}

// open goes into whatever is selected.
func (s *Screen) open() tea.Cmd {
	at := s.lists[s.tab].Cursor
	switch s.tab {
	case overview:
		if ps := s.hub.Pulls(s.ref(), port.OnlyOpen).Val; at < len(ps) {
			s.openPull(ps[at].Number)
		}
	case pulls:
		if ps := s.pullList(); at < len(ps) {
			s.openPull(ps[at].Number)
		}
	case issues:
		if is := s.issueList(); at < len(is) {
			s.openIssue(is[at].Number)
		}
	case ci, tabs:
		if rs := s.runList(); at < len(rs) {
			s.openRun(rs[at], 0)
		}
	}
	return nil
}

func (s *Screen) key(m tea.KeyPressMsg) tea.Cmd {
	k := m.String()
	if s.find.Focused() {
		if k == "enter" || k == "esc" || k == "down" {
			if k == "esc" {
				s.find.SetValue("")
			}
			s.find.Blur()
			if k == "esc" {
				return nil
			}
			ref, err := forge.ParseRef(strings.TrimSpace(s.find.Value()))
			if len(s.entries()) > len(stack.Repos) {
				s.choose(len(stack.Repos))
			} else if err == nil { // any repository opens by its full name
				s.arrive(frame.OnGitHub{Ref: ref})
			}
			return nil
		}
		var cmd tea.Cmd
		s.find, cmd = s.find.Update(m)
		return cmd
	}
	if s.door.open || s.busyDoor() {
		return s.doorKey(k)
	}
	if k == "i" {
		s.door.open = true
		return nil
	}
	if k == "r" && !s.ref().IsZero() {
		s.hub.Refresh(s.ref())
		return frame.Say("Reading " + s.ref().String() + " again")
	}
	switch s.focus {
	case onPull:
		return s.pullKeys(k)
	case onIssue:
		return s.issueKeys(k)
	case onRun:
		return s.runKeys(k)
	case onRepo:
		return s.repoKeys(k)
	case onRail:
	}
	s.current()
	n := len(s.entries())
	l := kit.List{Cursor: s.rail}
	switch {
	case l.Key(k, n):
		s.choose(l.Cursor)
	case k == "enter" || k == "right" || k == "l":
		s.focus = onRepo
	case k == "tab" || k == "shift+tab":
		s.turn(k)
	case k == "/" && s.hub.Live():
		return s.find.Focus()
	case k == "o":
		return s.browse()
	case k == "esc":
		s.back()
	}
	return nil
}

func (s *Screen) turn(k string) {
	d := tab(1)
	if k == "shift+tab" {
		d = tabs - 1
	}
	s.tab = (s.tab + d) % tabs
	s.follow()
}

func (s *Screen) browse() tea.Cmd {
	url := s.hub.Repo(s.ref()).Val.URL
	rs := s.runList()
	switch {
	case s.run != nil:
		url = s.theRun().URL
		if j, ok := s.theJob(); ok && j.URL != "" {
			url = j.URL
		}
	case s.focus == onRepo && s.tab == ci && len(rs) > 0:
		url = rs[min(s.lists[ci].Cursor, len(rs)-1)].URL
	case s.pull != nil:
		url = s.hub.Pull(s.pull.ref, s.pull.number).Val.URL
	case s.issue != nil:
		url = s.hub.Issue(s.issue.ref, s.issue.number).Val.URL
	}
	if url == "" {
		return frame.Say("There is no page to open")
	}
	return frame.Send(frame.OpenURL{URL: url})
}

func (s *Screen) repoKeys(k string) tea.Cmd {
	n := map[tab]int{overview: len(s.hub.Pulls(s.ref(), port.OnlyOpen).Val), pulls: len(s.pullList()), issues: len(s.issueList()), ci: len(s.runList())}[s.tab]
	switch {
	case s.lists[s.tab].Key(k, n):
	case k == "tab" || k == "shift+tab":
		s.turn(k)
	case k == "enter" || k == "right" || k == "l":
		return s.open()
	case k == "esc" || k == "left" || k == "h":
		s.back()
	case k == "f" && (s.tab == pulls || s.tab == issues):
		s.nextFilter()
	case k == "o":
		return s.browse()
	case k == "m":
		return s.toMap()
	case k == "w" && s.tab == ci && n > 0:
		return s.giveRun(s.runList()[min(s.lists[ci].Cursor, n-1)])
	case k == "R" && s.tab == ci && n > 0:
		return s.rerun(s.runList()[min(s.lists[ci].Cursor, n-1)])
	}
	return nil
}

func (s *Screen) toMap() tea.Cmd {
	id := s.current().id
	if id == "" {
		return frame.Say("This repository is not on the map of the stack")
	}
	t := frame.OnMap{Map: s.mapOf(id).ID}
	if s.pull != nil {
		t = s.touched()
	}
	return frame.Send(frame.Go{To: frame.Schematic, Arg: t})
}

// mapOf is the map that shows a repository.
func (s *Screen) mapOf(id stack.RepoID) *stack.Map {
	if m := s.atlas.Map(string(id)); m != nil {
		return m
	}
	for i := range s.atlas.Maps {
		if s.atlas.Maps[i].Repo == id {
			return &s.atlas.Maps[i]
		}
	}
	return s.atlas.Map(stack.RootMap)
}

func (s *Screen) pointer(p frame.Pointer) tea.Cmd {
	if p.Phase == frame.Wheel {
		switch {
		case s.focus == onRun && p.DX != 0:
			s.run.side = max(0, s.run.side+p.DX*4)
		case s.focus == onRun:
			s.run.scroll.Wheel(p.DY)
		case s.focus == onPull:
			s.pull.wheel(p)
		case s.focus == onIssue:
			s.read.Wheel(p.DY)
		case p.X < railW:
			s.current()
			l := kit.List{Cursor: s.rail}
			l.Wheel(p.DY, len(s.entries()))
			s.choose(l.Cursor)
		default:
			s.lists[s.tab].Wheel(p.DY, map[tab]int{overview: len(s.hub.Pulls(s.ref(), port.OnlyOpen).Val), pulls: len(s.pullList()), issues: len(s.issueList()), ci: len(s.runList())}[s.tab])
		}
		return s.want()
	}
	return nil
}

// Typing implements frame.Screen.
func (s *Screen) Typing() bool { return s.find.Focused() }

// Keys implements frame.Screen.
func (s *Screen) Keys() []key.Binding {
	if s.door.open || s.busyDoor() {
		return []key.Binding{kit.Bind("↑↓", "choose"), kit.Bind("enter", "sign in"), kit.Bind("esc", "close")}
	}
	out := []key.Binding{}
	switch s.focus {
	case onRail:
		out = append(out, kit.Bind("↑↓", "repository"), kit.Bind("enter", "open"), kit.Bind("tab", "next tab"))
		if s.hub.Live() {
			out = append(out, kit.Bind("/", "find"))
		}
	case onRepo:
		out = append(out, kit.Bind("↑↓", "select"), kit.Bind("enter", "open"), kit.Bind("tab", "next tab"))
		if s.tab == pulls || s.tab == issues {
			out = append(out, kit.Bind("f", "filter"))
		}
		if s.tab == ci {
			out = append(out, kit.Bind("R", "run failed again"), kit.Bind("w", "give to an agent"))
		}
		out = append(out, kit.Bind("m", "on the map"), kit.Bind("esc", "back"))
	case onRun:
		out = append(out, s.run.keys()...)
	case onPull:
		out = append(out, s.pull.keys()...)
	case onIssue:
		out = append(out, kit.Bind("↑↓", "scroll"), kit.Bind("w", "give to an agent"), kit.Bind("c", "comment"), kit.Bind("esc", "back"))
	}
	return append(out, kit.Bind("o", "browser"), kit.Bind("r", "refresh"), kit.Bind("i", "account"))
}

const railW = 32
