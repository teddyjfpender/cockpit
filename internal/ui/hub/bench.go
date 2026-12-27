package hub

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const versions = 20 // of each file with benchmarks

// Bench is a repository's measured series.
func (h *Hub) Bench(ref forge.Ref) *Slot[[]*bench.Series] { return slot(h.bench, ref) }

// Measures reports whether the settings say where a repository keeps its benchmarks.
func (h *Hub) Measures(id stack.RepoID) bool {
	return slices.ContainsFunc(h.Config.Sources(), func(s bench.Source) bool { return s.Repo == id })
}

// Series is every measured series that has been read, in the order of the stack. It is
// empty for sample data.
func (h *Hub) Series() []*bench.Series {
	var out []*bench.Series
	if !h.Live() {
		return nil
	}
	for _, r := range stack.Repos {
		if ref := h.StackRef(r.ID); !ref.IsZero() {
			out = append(out, h.Bench(ref).Val...)
		}
	}
	return out
}

// WantSeries reads the benchmarks of the whole stack.
func (h *Hub) WantSeries() tea.Cmd {
	if !h.Live() {
		return nil
	}
	var cmds []tea.Cmd
	for _, r := range stack.Repos {
		if ref := h.StackRef(r.ID); !ref.IsZero() && h.Measures(r.ID) {
			cmds = append(cmds, want(h, h.Bench(ref), 3*time.Minute, h.measure(r.ID, ref)))
		}
	}
	return tea.Batch(cmds...)
}

func (h *Hub) measure(id stack.RepoID, ref forge.Ref) func(context.Context, port.Forge) ([]*bench.Series, error) {
	sources := h.Config.Sources()
	return func(ctx context.Context, a port.Forge) ([]*bench.Series, error) {
		type place struct{ artifact, branch, file string }
		seen := map[place][]forge.Version{} // several sources may share a file
		var out []*bench.Series
		var bad error
		for i := range sources {
			s := &sources[i]
			if s.Repo != id {
				continue
			}
			read := make([][]forge.Version, len(s.From))
			for k, from := range s.From {
				p := place{from.Artifact, from.Branch, from.File}
				vs, ok := seen[p]
				if !ok {
					var err error
					if p.artifact != "" {
						vs, err = a.Artifacts(ctx, ref, p.artifact, p.file, versions)
					} else {
						vs, err = a.History(ctx, ref, p.branch, p.file, versions)
					}
					if err != nil && !errors.Is(err, port.ErrNotFound) {
						return nil, err
					}
					if err != nil {
						bad = err
					}
					seen[p] = vs
				}
				read[k] = vs
			}
			xs, err := s.Read(ref, read)
			if err != nil {
				bad = err
			}
			out = append(out, xs...)
		}
		if len(out) == 0 && bad != nil {
			return nil, bad
		}
		return out, nil
	}
}
