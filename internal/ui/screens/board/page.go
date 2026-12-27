package board

import (
	"fmt"
	"strconv"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/briefs"
)

const (
	listW  = 48 // the list beside an open brief
	propsW = 30 // what is known about it, at its right
)

// number is how people refer to a brief.
func (s *Screen) number(b *brief.Brief) string {
	if t := s.team(b.Team); t != nil {
		return fmt.Sprintf("%s-%d", t.Key, b.ID)
	}
	return fmt.Sprintf("#%d", b.ID)
}

func (s *Screen) team(id brief.TeamID) *brief.Team {
	for _, t := range s.teams {
		if t.ID == id {
			return t
		}
	}
	return nil
}

var (
	states = map[brief.State]string{brief.Waiting: "Needs you", brief.SentBack: "The lead looks into it", brief.Settled: "Settled"}
	stakes = map[brief.Stakes]string{brief.Nothing: "nothing", brief.Easy: "easy to undo", brief.Costly: "costly to undo", brief.Final: "can't be undone"}
)

func stateMark(f *frame.Frame, st brief.State) (rune, canvas.RGB) {
	switch st {
	case brief.SentBack:
		return icon.Back, f.Theme.Accent
	case brief.Settled:
		return icon.Passed, f.Theme.Good
	case brief.Waiting:
	}
	return icon.Bell, f.Theme.Warn
}

// bars draws stakes as one, two or three rising bars.
func bars(f *frame.Frame, x, y int, s brief.Stakes) int {
	th := f.Theme
	for i, r := range []rune("▂▄▆") {
		col := th.Line
		if i < int(s) {
			col = briefs.Color(th, s)
		}
		f.Put(x+i, y, r, col)
	}
	return x + 4
}

func (s *Screen) drawForYou(f *frame.Frame) {
	if len(s.briefs) == 0 {
		if s.real {
			if kit.Unread(f) {
				return
			}
			kit.Empty(f, "Nothing needs you", "What is ready to merge, waits for a review, is stuck or fails on the default branch shows up here.")
			return
		}
		kit.Empty(f, "Nothing needs you", "Agents ask their lead. The lead settles what it may, and brings you the rest.")
		return
	}
	r := f.Bounds()
	if f.W < 112 {
		high, rest := r.CutTop(min(2*len(s.briefs)+3, f.H/3))
		_, rest = rest.CutTop(1)
		s.drawList(f.Sub(high))
		s.drawBrief(f.Sub(rest), true)
		return
	}
	left, rest := r.CutLeft(listW)
	line, rest := rest.CutLeft(4)
	f.Sub(line).VLine(1, 0, f.H, '│', f.Theme.Line)
	s.drawList(f.Sub(left))
	wide := rest.W >= 70+propsW
	if wide {
		var right canvas.Rect
		right, rest = rest.CutRight(propsW)
		_, rest = rest.CutRight(3)
		s.drawProps(f.Sub(right))
	}
	s.drawBrief(f.Sub(rest), !wide)
}

// drawList draws the briefs under the state that they are in.
func (s *Screen) drawList(f *frame.Frame) {
	th := f.Theme
	x0, y0 := f.Origin()
	s.listed = canvas.Rect{X: x0 - s.ox, Y: y0 - s.oy, W: f.W, H: f.H}
	count := map[brief.State]int{}
	for _, b := range s.briefs {
		count[b.State]++
	}
	// Where everything goes, and then which part of it is in view.
	type place struct{ y, i int }
	tall := 2
	if len(s.briefs)*3+len(count)*3 <= f.H {
		tall = 3 // room to breathe
	}
	at, y, rows, heads := 0, 0, make([]place, 0, len(s.briefs)), []place{}
	for i, b := range s.briefs {
		if i == 0 || s.briefs[i-1].State != b.State {
			if i > 0 {
				y += 4 - tall
			}
			heads = append(heads, place{y, i})
			y += 2
		}
		if i == s.list.Cursor {
			at = y
		}
		rows = append(rows, place{y, i})
		y += tall
	}
	if at < s.top+3 {
		s.top = at - 3
	}
	if at+2 > s.top+f.H {
		s.top = at + 2 - f.H
	}
	s.top = max(0, min(s.top, y-f.H))
	top := int(f.Ease("board/list/top", float64(s.top), &motion.Snappy) + 0.5)
	kit.Glide(f, f.Ease("board/list/at", float64(at), &motion.Snappy)-float64(top), 2, true)
	for _, h := range heads {
		st := s.briefs[h.i].State
		mark, col := stateMark(f, st)
		if h.y-top < 0 || h.y-top >= f.H {
			continue
		}
		f.Put(1, h.y-top, mark, col)
		x := f.TextAttr(3, h.y-top, states[st], th.Bright, canvas.Bold) + 1
		f.Text(x, h.y-top, strconv.Itoa(count[st]), th.Dim)
		f.HLine(0, h.y-top+1, f.W-1, '─', canvas.Mix(th.BG, th.Line, 0.6))
	}
	for _, p := range rows {
		if y := p.y - top; y > -2 && y < f.H {
			s.drawEntry(f, y, s.briefs[p.i], p.i == s.list.Cursor)
		}
	}
	kit.Scrollbar(f.Sub(canvas.Rect{X: f.W - 1, W: 1, H: f.H}), float64(top), float64(f.H), float64(y))
}

func (s *Screen) drawEntry(f *frame.Frame, y int, b *brief.Brief, on bool) {
	th := f.Theme
	id := fmt.Sprintf("board/entry/%d", b.ID)
	col, a := th.Text, canvas.Attr(0)
	switch {
	case on:
		col, a = th.Bright, canvas.Bold
	case f.Hot(id):
		col = th.Bright
	case b.State == brief.Settled:
		col = th.Dim
	}
	f.Hit(canvas.Rect{Y: y, W: f.W - 1, H: 2}, id, pickBrief{b.ID})
	f.TextAttr(3, y, canvas.Trunc(b.Question, f.W-10), col, a)
	f.TextRight(f.W-2, y, kit.Short(f.World.Clock-b.At), th.Dim)
	x := bars(f, 3, y+1, b.Stakes)
	x = f.Text(x, y+1, s.number(b), th.Dim) + 2
	x = f.Text(x, y+1, s.from(b), briefs.TeamColor(th, s.team(b.Team))) + 2
	word := fmt.Sprintf("%d requests", len(b.Requests))
	if s.real {
		word = things(b)
	}
	if b.State == brief.Settled {
		word = "by " + b.By
	}
	x = f.Text(x, y+1, canvas.Trunc(word, f.W-x-2), th.Dim) + 2
	if n := len(b.Thread); n > 0 && x+8 < f.W {
		f.Text(x, y+1, fmt.Sprintf("%d said", n), th.Accent)
	}
}

// drawProps lists what is known about the open brief, and what the teams may do alone.
func (s *Screen) drawProps(f *frame.Frame) {
	b := s.current()
	if b == nil {
		return
	}
	th := f.Theme
	team := s.team(b.Team)
	y := 0
	row := func(name string, r rune, draw func(x int)) {
		if y < f.H {
			f.Text(f.Icon(0, y, r, th.Dim), y, name, th.Dim)
			draw(11)
		}
		y++
	}
	text := func(word string, col canvas.RGB) func(int) {
		return func(x int) { f.Text(x, y, canvas.Trunc(word, f.W-x), col) }
	}
	row("Status", icon.Tasks, func(x int) {
		mark, col := stateMark(f, b.State)
		f.Put(x, y, mark, col)
		word := states[b.State]
		if b.State == brief.SentBack {
			word = "Sent back"
		}
		f.Text(x+2, y, word, th.Bright)
	})
	row("Stakes", icon.Law, func(x int) { f.Text(bars(f, x, y, b.Stakes), y, stakes[b.Stakes], briefs.Color(th, b.Stakes)) })
	if s.real {
		s.realProps(f, b, y)
		return
	}
	row("Lead", icon.Crew, text(string(b.Lead), briefs.TeamColor(th, team)))
	if team != nil {
		row("Team", icon.People, text(team.Name, th.Text))
	}
	row("Agree", icon.Checks, func(x int) {
		x = f.Text(x, y, fmt.Sprintf("%d of %d", b.For, b.Of), th.Text) + 1
		kit.Bar(f, x, y, f.W-x, float64(b.For)/float64(max(b.Of, 1)), th.Good)
	})
	row("Asked", icon.Discuss, text(fmt.Sprintf("%d agents", b.Agents()), th.Text))
	row("Brought", icon.Calendar, text(kit.Short(f.World.Clock-b.At)+" ago", th.Text))
	row("On map", icon.Place, func(x int) {
		f.Text(x, y, canvas.Trunc(b.Station, f.W-x-2), th.Text)
		f.TextRight(f.W, y, "m", th.Accent)
		f.Hit(canvas.Rect{Y: y, W: f.W, H: 1}, "board/props/map", press{"m"})
	})
	if y+3*len(s.teams)+3 > f.H {
		return
	}
	y += 2
	f.TextAttr(f.Icon(0, y, icon.Shield, th.Dim), y, "Settle without you", th.Bright, canvas.Bold)
	f.TextRight(f.W, y, "d", th.Accent)
	f.HLine(0, y+1, f.W, '─', canvas.Mix(th.BG, th.Line, 0.6))
	y += 2
	for _, t := range s.teams {
		id := "board/team/" + string(t.ID)
		r := canvas.Rect{Y: y, W: f.W, H: 2}
		if f.Hot(id) {
			f.Tint(r, th.Raise, 0.7)
		}
		f.Hit(r, id, pickTeam{t.ID})
		f.Text(0, y, canvas.Trunc(t.Name, f.W-10), briefs.TeamColor(th, t))
		f.TextRight(f.W, y, fmt.Sprintf("%d of %d", t.Settled, t.Settled+t.Brought), th.Text)
		word := "brings you everything"
		if t.Alone != brief.Nothing {
			word = map[brief.Stakes]string{brief.Easy: "what is easy to undo", brief.Costly: "also what is costly to undo"}[t.Alone]
		}
		f.Text(0, y+1, word, th.Dim)
		y += 3
	}
}

// drawBrief draws one brief as a page: the decision, the reasons, the discussion. Below it
// stay the buttons, and the line to write in.
func (s *Screen) drawBrief(f *frame.Frame, facts bool) {
	b := s.current()
	if b == nil {
		return
	}
	th := f.Theme
	var rows []rowFunc
	add := func(row rowFunc) { rows = append(rows, row) }
	w := min(f.W-3, 100)
	gap := func() { add(func(*frame.Frame) {}) }
	say := func(text string, col canvas.RGB, a canvas.Attr) {
		for _, l := range canvas.Wrap(text, w) {
			add(func(g *frame.Frame) { g.TextAttr(0, 0, l, col, a) })
		}
	}
	head := func(t string) {
		gap()
		say(t, th.Bright, canvas.Bold)
	}
	add(func(g *frame.Frame) {
		x := g.Text(0, 0, s.number(b), th.Dim) + 2
		if facts {
			x = g.Text(bars(g, x, 0, b.Stakes), 0, stakes[b.Stakes], briefs.Color(th, b.Stakes)) + 2
			word := fmt.Sprintf("%s, %d of %d agree", b.Lead, b.For, b.Of)
			if s.real {
				word = s.from(b) + ", " + things(b)
			}
			g.Text(x, 0, canvas.Trunc(word, g.W-x), th.Dim)
		}
	})
	say(b.Question, th.Bright, canvas.Bold)
	gap()
	pinned := len(rows) // these stay in view
	switch b.State {
	case brief.Settled:
		by := b.By
		if by == board.You {
			by = "you"
		}
		say("Settled by "+by+": "+b.Taken(), th.Good, 0)
		gap()
	case brief.SentBack:
		say(string(b.Lead)+" is looking into your question", th.Accent, 0)
		gap()
	case brief.Waiting:
	}
	for i, o := range b.Options {
		if i > 0 {
			gap()
		}
		s.optionRows(b, i, o, w, add)
	}
	if b.More != "" {
		head("Added after you sent it back")
		say(b.More, th.Text, 0)
	}
	why, all := "Why "+string(b.Lead)+" recommends it", fmt.Sprintf("One answer settles these %d requests", len(b.Requests))
	if s.real {
		why, all = "Why this is recommended", "What it is about"
	}
	head(why)
	say(b.Why, th.Text, 0)
	head("What speaks against it")
	say(b.Against, th.Text, 0)
	head(all)
	for _, q := range b.Requests {
		for i, l := range canvas.Wrap(kit.Unmark(q.Body), w-15) {
			add(func(g *frame.Frame) {
				if q.Pull > 0 {
					g.Hit(g.Bounds(), fmt.Sprintf("board/pull/%d/%d", q.ID, i), frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: q.Ref, Pull: q.Pull}})
				}
				if i == 0 {
					g.Text(0, 0, canvas.Trunc(string(q.From), 14), authorColor(g, string(q.From)))
				}
				g.Text(15, 0, l, th.Text)
			})
		}
	}
	gap()
	s.discussion(f, b, w, add)

	foot := 5
	if f.H < 20 {
		foot = 3
	}
	for y, row := range rows[:pinned] {
		row(f.Sub(canvas.Rect{Y: y, W: f.W - 2, H: 1}))
	}
	rows = rows[pinned:]
	body := f.Sub(canvas.Rect{Y: pinned, W: f.W, H: max(f.H-foot-pinned, 1)})
	if s.toEnd {
		s.page.Top = len(rows)
	}
	first := s.page.View(body, len(rows))
	for y := range body.H {
		if i := y + first; i < len(rows) {
			rows[i](body.Sub(canvas.Rect{Y: y, W: f.W - 2, H: 1}))
		}
	}
	if !s.over.input.Focused() { // the keys go to the text now
		s.buttons(f, b, f.H-foot+1)
	}
	write := canvas.Rect{Y: f.H - 2, W: f.W, H: 2}
	if foot == 3 {
		write = canvas.Rect{Y: f.H - 1, W: f.W, H: 1}
	}
	s.drawComposer(f.Sub(write), b)
}

func (s *Screen) optionRows(b *brief.Brief, i int, o brief.Option, w int, add func(rowFunc)) {
	open := b.State != brief.Settled
	on := open && i == s.option || !open && i == b.Answer
	row := func(draw rowFunc) {
		add(func(g *frame.Frame) {
			th := g.Theme
			id := fmt.Sprintf("board/option/%d", i)
			lit := g.Lamp(id, on)
			if open && g.Hot(id) {
				lit = max(lit, 0.5)
			}
			g.Tint(g.Bounds(), th.Raise, lit)
			g.Put(0, 0, '▎', canvas.Mix(th.Line, th.Accent, lit))
			draw(g)
			if open {
				g.Hit(g.Bounds(), id, pickOption{i})
			}
		})
	}
	mark := "○ "
	if on {
		mark = "◉ "
	}
	row(func(g *frame.Frame) {
		th := g.Theme
		x := g.Text(2, 0, mark, th.Accent)
		x = g.TextAttr(x, 0, o.Name, th.Bright, canvas.Bold) + 2
		if i == b.Advice && x+11 <= g.W {
			g.Text(x, 0, "recommended", th.Good)
		}
	})
	for _, l := range canvas.Wrap(o.Then, w-4) {
		row(func(g *frame.Frame) { g.Text(4, 0, l, g.Theme.Text) })
	}
}

func (s *Screen) buttons(g *frame.Frame, b *brief.Brief, y int) {
	x := 0
	button := func(label, k string) {
		if x+canvas.Width(label)+canvas.Width(k)+3 <= g.W {
			x = kit.Button(g, x, y, label, k, "board/do/"+k, press{k}) + 1
		}
	}
	if b.State == brief.Settled {
		if s.real {
			button("Bring it back", "u")
		} else if b.Stakes != brief.Final {
			button("Take back", "u")
		}
		return
	}
	word := "Go with the advice"
	if s.option != b.Advice {
		word = "Go with this instead"
	}
	button(word, "enter")
	if s.real {
		button("Discuss with an agent", "c")
		return
	}
	if b.State == brief.Waiting {
		button("Send back", "s")
	}
	button("Discuss", "c")
	button("What the team may settle", "d")
}
