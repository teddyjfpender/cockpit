package board

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

func (s *Screen) index() int {
	for i, m := range s.shown {
		if m.ID == s.selected {
			return i
		}
	}
	return len(s.shown) - 1
}

func (s *Screen) move(d int) {
	if len(s.shown) == 0 {
		return
	}
	i := min(max(s.index()+d, 0), len(s.shown)-1)
	s.selected = s.shown[i].ID
	if i == len(s.shown)-1 {
		s.selected = 0
	}
}

func (s *Screen) message() *board.Message {
	if i := s.index(); i >= 0 && i < len(s.shown) {
		return s.shown[i]
	}
	return nil
}

func (s *Screen) talkKey(m tea.KeyPressMsg) tea.Cmd {
	k := m.String()
	if s.input.Focused() {
		switch k {
		case "esc":
			s.input.Blur()
			s.to, s.reply = "", 0
			return nil
		case "enter":
			body := s.input.Value()
			post := port.Post{Channel: board.Channels[s.channel], Body: body, To: s.to, Reply: s.reply}
			s.input.SetValue("")
			s.input.Blur()
			s.to, s.reply, s.selected = "", 0, 0
			if strings.TrimSpace(body) == "" {
				return nil
			}
			return frame.Send(frame.Do{Cmd: post})
		}
		var cmd tea.Cmd
		s.input, cmd = s.input.Update(m)
		return cmd
	}
	cur := s.message()
	switch k {
	case "up", "k":
		s.move(-1)
	case "down", "j":
		s.move(1)
	case "pgup":
		s.move(-6)
	case "pgdown":
		s.move(6)
	case "end", "G", "esc":
		s.selected = 0
	case "right", "l":
		s.channel, s.selected = (s.channel+1)%len(board.Channels), 0
	case "left", "h":
		s.channel, s.selected = (s.channel+len(board.Channels)-1)%len(board.Channels), 0
	case "enter", "c":
		return s.input.Focus()
	}
	if cur == nil {
		return nil
	}
	switch k {
	case "r":
		s.selected, s.to, s.reply = cur.ID, cur.From, cur.ID
		return s.input.Focus()
	case "+":
		return frame.Send(frame.Do{Cmd: port.Vote{Message: cur.ID}})
	case "a":
		return frame.Send(frame.Go{To: frame.Swarm, Arg: frame.OnAgent{ID: swarm.AgentID(cur.From)}})
	case "y", "n":
		if cur.Kind != board.Decision || cur.Done {
			return frame.Say("That message asks for no decision")
		}
		return decide(cur.ID, k == "y")
	}
	return nil
}

func kindColor(th *theme.Theme, k board.Kind) canvas.RGB {
	switch k {
	case board.Alert:
		return th.Bad
	case board.Decision, board.Question:
		return th.Warn
	case board.Merge, board.Finding:
		return th.Good
	case board.Handoff, board.Claim:
		return th.Route("dlr")
	case board.Note:
	}
	return th.Dim
}

func authorColor(f *frame.Frame, name string) canvas.RGB {
	if name == board.You {
		return f.Theme.Accent
	}
	if a := f.World.Agent(swarm.AgentID(name)); a != nil {
		return f.Theme.Repo(a.Repo)
	}
	return f.Theme.Bright
}

func (s *Screen) drawTalk(f *frame.Frame) {
	s.all = f.World.Messages
	name := board.Channels[s.channel]
	s.shown = s.shown[:0]
	newest := map[string]int{}
	for _, m := range s.all {
		newest[m.Channel] = m.ID
		if s.channel == 0 || m.Channel == name {
			s.shown = append(s.shown, m)
		}
	}
	for c, id := range newest {
		if s.channel == 0 || c == name || s.read[c] == 0 {
			s.read[c] = id
		}
	}
	r := f.Bounds()
	if f.W >= 90 {
		var left canvas.Rect
		left, r = r.CutLeft(22)
		s.drawChannels(f.Sub(left))
		_, r = r.CutLeft(2)
	}
	foot, r := r.CutBottom(3)
	s.drawFeed(kit.Panel{ID: "board/feed", Icon: icon.Discuss, Title: "#" + strings.ToUpper(name), Right: fmt.Sprintf("%d messages", len(s.shown)), Focus: !s.input.Focused()}.Draw(f, r))
	s.drawInput(f.Sub(foot))
}

func (s *Screen) drawChannels(f *frame.Frame) {
	th := f.Theme
	g := kit.Panel{ID: "board/channels", Title: "CHANNELS", Icon: icon.Channel}.Draw(f, f.Bounds())
	kit.Glide(g, g.Ease("board/channel", float64(s.channel), &motion.Snappy), 1, false)
	for i, c := range board.Channels {
		id := "board/channel/" + c
		n, fresh := 0, 0
		for _, m := range s.all {
			if m.Channel == c || i == 0 {
				n++
				if m.ID > s.read[m.Channel] && i > 0 {
					fresh++
				}
			}
		}
		col, a := th.Text, canvas.Attr(0)
		if i == s.channel {
			col, a = th.Bright, canvas.Bold
		} else if g.Hot(id) {
			col = th.Bright
		}
		g.TextAttr(1, i, "# "+c, col, a)
		if fresh > 0 {
			g.TextRight(g.W-1, i, fmt.Sprintf("%d new", fresh), th.Accent)
		} else {
			g.TextRight(g.W-1, i, strconv.Itoa(n), th.Dim)
		}
		g.Hit(canvas.Rect{Y: i, W: g.W, H: 1}, id, pickChannel{i})
	}
	y := len(board.Channels) + 2
	g.TextAttr(0, y, "MOST TALKATIVE", th.Dim, canvas.Bold)
	count := map[string]int{}
	for _, m := range s.all {
		count[m.From]++
	}
	most := 1
	for _, n := range count {
		most = max(most, n)
	}
	y++
	for n := most; n > 0 && y < g.H; n-- {
		for _, a := range f.World.Agents { // in a fixed order, so that ties don't dance
			if count[string(a.ID)] == n && y < g.H {
				g.Text(0, y, canvas.Trunc(string(a.ID), 11), th.Text)
				kit.Bar(g, 12, y, g.W-13, float64(n)/float64(most), th.Repo(a.Repo))
				y++
			}
		}
	}
}

// drawFeed draws from the bottom up, and keeps the selected message in view.
func (s *Screen) drawFeed(f *frame.Frame) {
	th := f.Theme
	if len(s.shown) == 0 {
		kit.Empty(f, "Nobody has said anything here", "Press enter to begin.")
		return
	}
	w := f.W - 5
	last := s.index()
	if s.selected != 0 { // leave room below, so that there is something to go on to
		last = min(last+3, len(s.shown)-1)
	}
	y := f.H
	for i := last; i >= 0 && y > 0; i-- {
		m := s.shown[i]
		body := s.md.Lines(th, m.Body, w)
		h := len(body) + 2
		quote := s.find(m.Reply)
		if quote != nil {
			h++
		}
		y -= h
		id := fmt.Sprintf("board/%d", m.ID)
		top := int(math.Round(f.EaseFrom(id, float64(f.H+2), float64(y), &motion.Smooth)))
		r := canvas.Rect{Y: top, W: f.W, H: h - 1}
		on := s.selected == m.ID
		if on {
			f.Tint(r, th.Raise, 1)
		} else if f.Hot(id) {
			f.Tint(r, th.Raise, 0.5)
		}
		f.Hit(r, id, pickMessage{m.ID})
		col := authorColor(f, m.From)
		for k := range h - 1 {
			f.Put(0, top+k, '▎', canvas.Mix(f.At(0, top+k).Bg, col, 0.8))
		}
		x := f.TextAttr(2, top, m.From, col, canvas.Bold) + 1
		if m.Kind != board.Note {
			x = kit.Pill(f, x, top, m.Kind.String(), kindColor(th, m.Kind))
		}
		if m.To != "" {
			x = f.Text(x, top, "to "+m.To, th.Dim) + 1
		}
		if m.Votes > 0 {
			c := th.Dim
			if m.Voted {
				c = th.Accent
			}
			x = f.Text(x, top, fmt.Sprintf("▲ %d", m.Votes), c) + 1
		}
		if m.Done && (m.Kind == board.Decision || m.Kind == board.Question) {
			f.Text(x, top, "✓ ANSWERED", th.Good)
		}
		f.TextRight(f.W-1, top, "#"+m.Channel+"  "+kit.Short(f.World.Clock-m.At), th.Dim)
		at := top + 1
		if quote != nil {
			f.Text(2, at, canvas.Trunc("┌ "+quote.From+": "+strings.ReplaceAll(quote.Body, "**", ""), w), th.Dim)
			at++
		}
		for _, l := range body {
			f.Styled(2, at, l, th.Text)
			at++
		}
	}
}

func (s *Screen) find(id int) *board.Message {
	if id == 0 {
		return nil
	}
	for _, m := range s.all {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (s *Screen) drawInput(f *frame.Frame) {
	th := f.Theme
	r := canvas.Rect{Y: 1, W: f.W, H: 1}
	lit := f.Lamp("board/input", s.input.Focused())
	f.Tint(r, th.Raise, 0.5+0.5*lit)
	word := "to everyone in #" + board.Channels[s.channel]
	if s.to != "" {
		word = "to " + s.to
	}
	if s.reply != 0 {
		word = "answering " + s.to
	}
	kit.Dress(&s.input, th, f.W-canvas.Width(word)-4)
	f.Styled(1, 1, s.input.View(), th.Bright)
	f.TextRight(f.W-1, 1, word, canvas.Mix(th.Dim, th.Accent, lit))
	f.Hit(r, "board/input", write{})
}
