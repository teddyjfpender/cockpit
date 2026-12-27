package bench

import (
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// How long CI takes is the one benchmark that every repository has already. It comes from
// GitHub, so it is as real as the sign-in.

func (s *Screen) wants() tea.Cmd {
	if s.view != ci {
		return s.wantSeries()
	}
	var cmds []tea.Cmd
	for _, r := range stack.Repos {
		if ref := s.hub.StackRef(r.ID); !ref.IsZero() {
			cmds = append(cmds, s.hub.WantRuns(ref))
		}
	}
	return tea.Batch(cmds...)
}

// collect gathers the workflows of the stack's repositories.
func (s *Screen) collect() {
	s.shown = s.shown[:0]
	for _, r := range stack.Repos {
		if ref := s.hub.StackRef(r.ID); !ref.IsZero() && (s.only == "" || s.only == r.ID) {
			s.shown = append(s.shown, bench.FromCI(r.ID, s.hub.Runs(ref).Val)...)
		}
	}
	s.list.Clamp(len(s.shown))
}

// known draws why there is nothing to see, if that is so.
func (s *Screen) known(f *frame.Frame) bool {
	if len(s.shown) > 0 {
		return true
	}
	var err error
	for _, r := range stack.Repos {
		ref := s.hub.StackRef(r.ID)
		if ref.IsZero() || s.only != "" && s.only != r.ID {
			continue
		}
		x := s.hub.Runs(ref)
		if x.Err != nil {
			err = x.Err
		} else if !x.Known {
			kit.Shimmer(f, 8)
			return false
		}
	}
	if err != nil {
		kit.Empty(f, "CI can't be read", err.Error())
		return false
	}
	why := "None of the latest 50 runs of a repository passed."
	if s.only != "" {
		why = "None of the latest 50 runs of " + string(s.only) + " passed. Press f for other repositories."
	}
	kit.Empty(f, "No run to measure", why)
	return false
}

func (s *Screen) drawTabs(f *frame.Frame) {
	note, kind := "sample", "simulated"
	if s.hub.Live() {
		note, kind = "live", "live"
	}
	end := kit.Tabs(f, "bench/views", 1, 0, []kit.Tab{{Name: "Benchmarks", Icon: icon.Meter, Note: kind}, {Name: "CI time", Icon: icon.Workflow, Note: note}}, int(s.view),
		func(i int) tea.Msg { return pickView{view(i)} })
	word := "What the stack does, against its targets"
	if s.hub.Live() {
		word = "What CI has measured, branch by branch"
	}
	if s.view == ci {
		word = "How long the stack's workflows take on GitHub"
	}
	if w := canvas.Width(word); end+3+w < f.W {
		f.TextRight(f.W, 0, word, f.Theme.Dim)
	}
}

// about explains the numbers of a series.
func (s *Screen) about(x *bench.Series) string {
	if x.Real {
		return x.About
	}
	if s.view == ci {
		return "Only runs that passed. Waiting for a machine counts."
	}
	return "Band: 95% confidence interval of the median."
}

// source says where the numbers of a series come from.
func (s *Screen) source(x *bench.Series, p bench.Point, th *theme.Theme) (string, canvas.RGB) {
	switch {
	case x.Real && p.Note != "":
		return "LIVE from " + x.Source + ". " + p.Note, th.Warn
	case x.Real:
		return "LIVE from " + x.Source, th.Good
	case s.view != ci:
		return "SIMULATED. Sign in to GitHub to read your own", th.Warn
	case s.hub.Live():
		return "LIVE from GitHub Actions of " + x.Source, th.Good
	}
	return "SAMPLE. Sign in to GitHub to see your own", th.Warn
}
