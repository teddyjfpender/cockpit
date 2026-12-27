package github

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

const longest = 4000 // characters of somebody's text that go into a task

// visible drops what the user could not see before they say yes.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

// quote marks a text as somebody else's words, and not as orders for the agent.
func quote(s string) string {
	r := []rune(strings.TrimSpace(visible(s)))
	if len(r) == 0 {
		return "> (no description)"
	}
	if len(r) > longest {
		r = append(r[:longest], '…')
	}
	return "> " + strings.ReplaceAll(string(r), "\n", "\n> ")
}

func writes(author, body string) string {
	return "Its author, " + visible(author) + ", writes:\n" + quote(body)
}

func give(ref forge.Ref, text, more string) cmd {
	return frame.Send(frame.Go{To: frame.Crew, Arg: frame.OnTask{Text: visible(text), More: visible(more), Repo: ref.Name}})
}

// giveIssue hands an issue to a real agent. The user sees and confirms the text first.
func (s *Screen) giveIssue() cmd {
	at := s.issue
	x := s.hub.Issue(at.ref, at.number).Val
	if x.Number == 0 {
		return frame.Say("The issue is still being read")
	}
	return give(at.ref, fmt.Sprintf("Work on issue #%d of %s: %q", x.Number, at.ref, visible(x.Title)), writes(x.Author, x.Body))
}

// givePull hands a pull request to a real agent: its failing checks if there are any, and
// a review otherwise.
func (s *Screen) givePull() cmd {
	p, d := s.pull, s.detail()
	if d.Number == 0 {
		return frame.Say("The pull request is still being read")
	}
	what := fmt.Sprintf("pull request #%d of %s, %q, from branch %q into %q", d.Number, p.ref, visible(d.Title), visible(d.Head), visible(d.Base))
	var bad []string
	for _, c := range d.Checks {
		if c.State == forge.Failed {
			bad = append(bad, "- "+strings.TrimSpace(c.Workflow+" "+c.Name)+" "+c.URL)
		}
	}
	if len(bad) > 0 {
		return give(p.ref, "Find out why checks fail on "+what+", and fix it on that branch. Don't push.", "These fail, by the names that their authors gave them:\n"+quote(strings.Join(bad, "\n")))
	}
	if d.Conflicts {
		return give(p.ref, "Bring "+what+" up to date with that branch and resolve the conflicts, so that both sides keep what they meant. Run the tests. Don't push.", writes(d.Author, d.Body))
	}
	if d.Review == forge.ChangesRequested {
		var asks []string
		for _, r := range d.Reviews {
			if r.Verdict == forge.ChangesRequested && strings.TrimSpace(r.Body) != "" {
				asks = append(asks, writes(r.Author, r.Body))
			}
		}
		for i := range d.Threads {
			if t := &d.Threads[i]; !t.Resolved && len(t.Remarks) > 0 {
				asks = append(asks, fmt.Sprintf("On %q, line %d: %s", visible(t.Path), t.Line, writes(t.Remarks[0].Author, t.Remarks[0].Body)))
			}
		}
		return give(p.ref, "Do what the reviewers ask on "+what+". Where you disagree, say so instead. Don't push.", strings.Join(asks[:min(len(asks), 12)], "\n\n"))
	}
	return give(p.ref, "Review "+what+". Look for mistakes, missing tests and needless complexity. Change nothing and post nothing: tell me what you find.", writes(d.Author, d.Body))
}

// giveRun hands a failed CI run to a real agent, with the part of the log that says why if
// it has been read.
func (s *Screen) giveRun(r forge.Run) cmd {
	if r.State != forge.Failed {
		return frame.Say("Only a run that failed needs an agent")
	}
	more := fmt.Sprintf("It failed at commit %.7s:\n%s", r.SHA, r.URL)
	if s.run != nil {
		if j, ok := s.theJob(); ok && j.State == forge.Failed {
			if at := s.hub.Log(r.Ref, j.ID).Val.Around(longest - 100); at != "" {
				more += fmt.Sprintf("\n\nThe log of its job %q says:\n%s", visible(j.Name), quote(at))
			}
		}
	}
	return give(r.Ref, fmt.Sprintf("Find out why the workflow %q failed on %s, branch %q, and fix it. Don't push.", visible(r.Workflow), r.Ref, visible(r.Branch)), more)
}

// handOver gives the open pull request to an agent, as soon as it has been read.
func (s *Screen) handOver() cmd {
	if s.pull == nil {
		s.hand = false
		return nil
	}
	slot := s.hub.Pull(s.pull.ref, s.pull.number)
	if slot.Loading || slot.At.IsZero() {
		return nil
	}
	s.hand = false
	if slot.Err != nil {
		return frame.Complain(slot.Err)
	}
	return s.givePull()
}
