package github

import (
	"fmt"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/changes"
)

// pullView is one open pull request: which page of it, and where the reader is.
type pullView struct {
	ref    forge.Ref
	number int
	page   page
	text   kit.Scroll
	diff   *changes.View
}

func newPullView(ref forge.Ref, n int) *pullView {
	id := fmt.Sprintf("gh/%s/%d", ref, n)
	return &pullView{ref: ref, number: n, text: kit.Scroll{ID: id + "/text"}, diff: changes.New(id)}
}

func (p *pullView) wheel(e frame.Pointer) {
	if p.page == diffs {
		p.diff.Wheel(e)
		return
	}
	p.text.Wheel(e.DY)
}

func (s *Screen) drawChanges(f *frame.Frame) {
	p := s.pull
	slot := s.hub.Files(p.ref, p.number)
	if trouble(f, slot.Err, slot.Known) {
		return
	}
	if !slot.Known {
		kit.Shimmer(f, 18)
		return
	}
	if len(slot.Val.List) == 0 {
		kit.Empty(f, "No files changed", "The branch holds the same content as its base.")
		return
	}
	p.diff.Remarks(s.detail().Threads)
	p.diff.Draw(f, slot.Val.List)
}
