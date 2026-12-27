package github

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Everything here changes something that other people can see. What a question names is
// fixed when it is asked: nothing that is read later may change where the answer goes.

func (s *Screen) rerun(r forge.Run) tea.Cmd {
	if r.State != forge.Failed && r.State != forge.Cancelled {
		return frame.Say("Only a run that failed or was cancelled can be run again")
	}
	return frame.Send(frame.Ask{
		Title: "Run the failed jobs again?", Body: fmt.Sprintf("Run %d of %s on %s, branch %s, commit %.7s:\n%s", r.Number, r.Workflow, r.Ref, r.Branch, r.SHA, r.Title), Yes: "Run again",
		Then: s.write(r.Ref, "The failed jobs are running again", func(ctx context.Context, w port.ForgeWriter) error { return w.RerunFailed(ctx, r.Ref, r.ID) }),
	})
}

func (s *Screen) write(ref forge.Ref, say string, do func(context.Context, port.ForgeWriter) error) tea.Cmd {
	return s.post(ref, "", nil, say, do)
}

// post is write for a text. If that fails, the text is there again at the next try.
func (s *Screen) post(ref forge.Ref, what string, body *string, say string, do func(context.Context, port.ForgeWriter) error) tea.Cmd {
	return s.hub.Write(ref, do, func(err error) tea.Cmd {
		if body != nil {
			delete(s.draft, what)
		}
		if err != nil {
			if body != nil && *body != "" {
				s.draft[what] = *body
			}
			return frame.Complain(err)
		}
		return frame.Say(say)
	})
}

// compose opens a form for a text and sends it after a last confirmation. about says more
// about what the text is for.
func (s *Screen) compose(title, about, yes string, need bool, body *string, then tea.Cmd) tea.Cmd {
	*body = s.draft[title]
	t := huh.NewText().ExternalEditor(false).Title("Text").Description("Markdown. It will be posted under your name.").Lines(6).Value(body)
	if need {
		t = t.Validate(huh.ValidateNotEmpty())
	}
	form := huh.NewForm(huh.NewGroup(t))
	return frame.Send(frame.Fill{Title: title, Form: form, Then: func() tea.Cmd {
		preview := *body
		if preview == "" {
			preview = "(no text)"
		}
		return frame.Send(frame.Ask{Title: title + "?", Body: about + preview, Yes: yes, Then: then})
	}})
}

func (s *Screen) comment(ref forge.Ref, n int) tea.Cmd {
	body := new(string)
	title := "Comment on " + ref.String() + numbered(n)
	return s.compose(title, "", "Post the comment", true, body,
		s.post(ref, title, body, "The comment is posted", func(ctx context.Context, w port.ForgeWriter) error { return w.Comment(ctx, ref, n, *body) }))
}
