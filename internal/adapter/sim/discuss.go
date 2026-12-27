package sim

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const keepSaid = 200 // remarks in one discussion

// discuss adds what the person says about a brief, and has the lead answer, or the agent
// that they name.
func (s *Sim) discuss(c port.Discuss) error {
	b := s.brief(c.Brief)
	body := strings.TrimSpace(c.Body)
	switch {
	case b == nil:
		return errors.New("that brief is gone")
	case body == "":
		return errors.New("there is nothing to say")
	}
	b.Thread = append(b.Thread, brief.Remark{From: board.You, Body: body, At: s.w.Clock})
	who, says := s.answerTo(b, body)
	b.Writing = who
	s.after(s.between(900, 2200), func() {
		if b.Writing == who {
			b.Writing = ""
		}
		b.Thread = append(b.Thread, brief.Remark{From: string(who), Body: says, At: s.w.Clock})
		b.Thread = b.Thread[max(0, len(b.Thread)-keepSaid):]
	})
	return nil
}

// answerTo works out who answers, and what. Everything that is said comes from the brief:
// an agent that makes things up would be of no use for a decision, not even here.
func (s *Sim) answerTo(b *brief.Brief, body string) (swarm.AgentID, string) {
	low := strings.ToLower(body)
	for _, r := range b.Requests {
		if strings.Contains(low, "@"+strings.ToLower(string(r.From))) {
			return r.From, "I asked because I am stuck on this: " + r.Body + " Either answer lets me go on."
		}
	}
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(low, w) })
	}
	var out []string
	if has("against", "risk", "downside", "wrong", "break", "worst", "danger") {
		out = append(out, "The best argument against it: "+b.Against)
	}
	if has("who", "agree", "everyone", "@all", "team think") {
		var from []string
		for _, r := range b.Requests {
			if !slices.Contains(from, string(r.From)) {
				from = append(from, string(r.From))
			}
		}
		out = append(out, fmt.Sprintf("I asked %d agents, and %d agree with me. The question came from %s.", b.Of, b.For, strings.Join(from, ", ")))
	}
	if has("check", "evidence", "sure", "know", "prove", "test", "data") {
		out = append(out, s.more[b.ID])
	}
	if has("wait", "later", "instead", "other option", "alternative", "if we don") && len(b.Options) > 1 {
		for _, o := range b.Options[1:] {
			out = append(out, "**"+o.Name+".** "+o.Then)
		}
	}
	if has("undo", "back out", "revert", "go back", "reverse") {
		out = append(out, map[brief.Stakes]string{
			brief.Easy:   "We can undo it in minutes.",
			brief.Costly: "We can undo it, but it takes work.",
			brief.Final:  "No. Once it is done we can't go back, so this one is yours.",
		}[b.Stakes])
	}
	if has("why", "reason", "recommend") {
		out = append(out, b.Why)
	}
	if has("how long", "when", "cost", "how much", "deadline") {
		out = append(out, "I have no number for that, and I won't guess one. Send it back to me if you need it before you decide.")
	}
	if len(out) == 0 {
		return b.Lead, "I can't answer that from what I have. I can tell you why I recommend it, what speaks against it, who agrees, what I checked, and what happens if we wait. Or send it back with your question."
	}
	return b.Lead, strings.Join(out[:min(len(out), 2)], "\n\n")
}
