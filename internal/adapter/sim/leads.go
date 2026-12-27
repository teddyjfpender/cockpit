package sim

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const (
	warmUp     = 5 * time.Minute // history made before the cockpit opens
	keepAsked  = 120
	keepBriefs = 40
)

// desk is what a lead is working on.
type desk struct {
	next int              // the matter it collects questions about, or will next
	open []*brief.Request // collected so far
	at   time.Duration    // when something happens next
}

// stepLeads lets agents ask their leads, and leads act on what they have collected.
func (s *Sim) stepLeads() {
	for _, t := range s.w.Teams {
		s.seat(t)
		d := s.desks[t.ID]
		if s.w.Clock < d.at || t.Lead == "" || d.next >= len(matters[t.ID]) {
			continue
		}
		m := &matters[t.ID][d.next]
		if len(d.open) < len(m.asks) {
			s.askLead(t, d, m.asks[len(d.open)])
		} else {
			s.bring(t, d, m)
		}
		wait := s.between(24000, 60000)
		if s.w.Clock < warmUp {
			wait = s.between(18000, 44000)
		}
		d.at = s.w.Clock + wait
	}
}

// seat counts a team, and finds a new lead if the old one has left.
func (s *Sim) seat(t *brief.Team) {
	t.Agents = 0
	var first *swarm.Agent
	led := false
	for _, a := range s.w.Agents {
		if !t.Has(a.Repo) {
			continue
		}
		t.Agents++
		if first == nil {
			first = a
		}
		led = led || a.ID == t.Lead
	}
	switch {
	case led:
	case first == nil:
		t.Lead = ""
	default:
		t.Lead, first.Role = first.ID, "lead"
	}
}

func (s *Sim) askLead(t *brief.Team, d *desk, q ask) {
	var could []*swarm.Agent
	for _, a := range s.w.Agents {
		if t.Has(a.Repo) && a.ID != t.Lead && (a.Repo == q.repo || !s.staffed(q)) {
			could = append(could, a)
		}
	}
	if len(could) == 0 { // the lead is alone, and asks itself nothing
		could = append(could, s.w.Agent(t.Lead))
	}
	from := pick(s, could)
	s.post(board.Message{Kind: board.Decision, Channel: "decisions", From: string(from.ID), To: string(t.Lead), Body: q.body})
	r := &brief.Request{ID: s.nextID, From: from.ID, Team: t.ID, Body: q.body, At: s.w.Clock}
	d.open = append(d.open, r)
	s.w.Requests = trim(append(s.w.Requests, r), keepAsked, func(r *brief.Request) bool { return r.Open() })
}

func (s *Sim) staffed(q ask) bool {
	for _, a := range s.w.Agents {
		if a.Repo == q.repo && a.Role != "lead" {
			return true
		}
	}
	return false
}

// trim drops the oldest entries over a limit, but never one that is still needed.
func trim[T any](xs []T, most int, needed func(T) bool) []T {
	for i := 0; len(xs) > most && i < len(xs); {
		if needed(xs[i]) {
			i++
			continue
		}
		xs = append(xs[:i], xs[i+1:]...)
	}
	return xs
}

// bring turns what a lead has collected into a brief. If the team may, it settles it.
func (s *Sim) bring(t *brief.Team, d *desk, m *matter) {
	asked := d.open
	d.open = nil
	d.next++
	left := 0
	for _, r := range asked {
		if r.Open() {
			left++
		}
	}
	if left == 0 { // you answered them all yourself
		return
	}
	s.briefNo++
	b := &brief.Brief{
		ID: s.briefNo, Team: t.ID, Lead: t.Lead, Question: m.question, Why: m.why, Against: m.against, Options: m.options,
		For: m.agree[0], Of: m.agree[1], Stakes: m.stakes, Station: m.station, Requests: asked, At: s.w.Clock,
	}
	s.more[b.ID] = m.more
	for _, r := range asked {
		r.Brief = b.ID
	}
	s.w.Briefs = trim(append(s.w.Briefs, b), keepBriefs, func(b *brief.Brief) bool { return b.State != brief.Settled })
	if m.stakes <= t.Alone {
		t.Settled++
		s.settle(b, 0, string(t.Lead))
		return
	}
	t.Brought++
	s.emit(port.Event{Kind: port.Asked, From: t.Lead, Text: m.question, Brief: b.ID})
}

// settle gives every open request of a brief the same answer.
func (s *Sim) settle(b *brief.Brief, option int, by string) {
	b.State, b.Answer, b.By = brief.Settled, option, by
	for _, r := range b.Requests {
		if r.Open() {
			s.answer(r, b.Options[option].Name, by)
		}
	}
	s.post(board.Message{
		Kind: board.Decision, Channel: "decisions", From: by, Done: true,
		Body: fmt.Sprintf("%s **%s.** %s", b.Question, b.Options[option].Name, b.Options[option].Then),
	})
}

func (s *Sim) answer(r *brief.Request, word, by string) {
	r.Answer, r.By = word, by
	if m := s.message(r.ID); m != nil {
		m.Done = true
	}
}

func (s *Sim) brief(id int) *brief.Brief {
	for _, b := range s.w.Briefs {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func (s *Sim) doBrief(cmd port.Command) error {
	switch c := cmd.(type) {
	case port.Answer:
		b := s.brief(c.Brief)
		switch {
		case b == nil || b.State == brief.Settled:
			return errors.New("that is already settled")
		case c.Option < 0 || c.Option >= len(b.Options):
			return errors.New("that is not one of the options")
		}
		s.settle(b, c.Option, board.You)
	case port.SendBack:
		b := s.brief(c.Brief)
		if b == nil || b.State != brief.Waiting {
			return errors.New("that brief is not waiting for you")
		}
		note := strings.TrimSpace(c.Note)
		if note == "" {
			return errors.New("say what you want to know")
		}
		b.State = brief.SentBack
		s.post(board.Message{Kind: board.Question, Channel: "decisions", From: board.You, To: string(b.Lead), Body: note})
		id := s.nextID
		s.after(s.between(6000, 11000), func() {
			if b.State != brief.SentBack {
				return
			}
			b.State, b.More = brief.Waiting, s.more[b.ID]
			if q := s.message(id); q != nil {
				q.Done = true
			}
			s.post(board.Message{Kind: board.Note, Channel: "decisions", From: string(b.Lead), To: board.You, Reply: id, Body: b.More})
			s.emit(port.Event{Kind: port.Asked, From: b.Lead, Text: b.Question, Brief: b.ID})
		})
	case port.Reopen:
		b := s.brief(c.Brief)
		switch {
		case b == nil || b.State != brief.Settled:
			return errors.New("that brief is still open")
		case b.Stakes == brief.Final:
			return errors.New("that can't be undone")
		}
		for _, r := range b.Requests {
			r.Answer, r.By = "", ""
			if m := s.message(r.ID); m != nil {
				m.Done = false
			}
		}
		b.State, b.Answer, b.By = brief.Waiting, 0, ""
	case port.Delegate:
		if c.Alone >= brief.Final {
			return errors.New("what can't be undone always comes to you")
		}
		for _, t := range s.w.Teams {
			if t.ID == c.Team {
				t.Alone = c.Alone
				return nil
			}
		}
		return errors.New("there is no such team")
	}
	return nil
}

// decide answers one request by itself. If it was the last one open, its brief is done.
func (s *Sim) decide(c port.Decide) error {
	for _, r := range s.w.Requests {
		if r.ID != c.Request {
			continue
		}
		if !r.Open() {
			return errors.New("that is already decided")
		}
		word := "No"
		if c.Yes {
			word = "Yes"
		}
		s.answer(r, word, board.You)
		s.post(board.Message{Kind: board.Decision, Channel: "decisions", From: board.You, To: string(r.From), Reply: r.ID, Body: "**" + word + ".**", Done: true})
		if b := s.brief(r.Brief); b != nil && b.State != brief.Settled {
			for _, other := range b.Requests {
				if other.Open() {
					return nil
				}
			}
			b.State, b.Answer, b.By = brief.Settled, -1, board.You
		}
		return nil
	}
	return errors.New("that request is gone")
}
