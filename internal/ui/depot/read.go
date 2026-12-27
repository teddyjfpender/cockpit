package depot

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
)

// fetch reads into a slot unless it is fresh. mend corrects an answer with what events have
// told since the question left, and may be nil.
func fetch[T any](d *Depot, s *hub.Slot[T], ttl time.Duration, read func(context.Context, port.Runner) (T, error), mend func(T, time.Time) T) tea.Cmd {
	if s.Loading || !s.At.IsZero() && time.Since(s.At) < ttl {
		return nil
	}
	s.Loading = true
	gen, r, life := d.gen, d.runner, d.life.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(life, patience)
		defer cancel()
		left := time.Now()
		v, err := read(ctx, r)
		return loaded{gen, func() tea.Cmd {
			s.Loading, s.Err, s.At = false, err, time.Now()
			if err == nil {
				if mend != nil {
					v = mend(v, left)
				}
				s.Val, s.Known = v, true
			}
			return nil
		}}
	}
}

// Providers is who offers models.
func (d *Depot) Providers() *hub.Slot[[]model.Provider] { return &d.providers }

// WantProviders reads the providers.
func (d *Depot) WantProviders() tea.Cmd {
	return fetch(d, &d.providers, 10*time.Minute, func(ctx context.Context, r port.Runner) ([]model.Provider, error) { return r.Providers(ctx) }, nil)
}

// Runs is the latest runs, the newest first.
func (d *Depot) Runs() *hub.Slot[[]model.Run] { return &d.runs }

// WantRuns reads the runs, and what they wait for. Events keep both fresh.
func (d *Depot) WantRuns() tea.Cmd {
	var asks tea.Cmd
	if !d.askedFor {
		d.askedFor = true
		asks = d.wantAsks()
	}
	return tea.Batch(asks, d.readRuns())
}

func (d *Depot) readRuns() tea.Cmd {
	return fetch(d, &d.runs, 10*time.Minute, func(ctx context.Context, r port.Runner) ([]model.Run, error) { return r.Runs(ctx) }, d.mendRuns)
}

// mendRuns keeps what events have told since the list was asked for, or at the same moment:
// some clocks tick coarsely. It also keeps why a
// run failed: the list only knows that nothing goes on.
func (d *Depot) mendRuns(rs []model.Run, left time.Time) []model.Run {
	rs = slices.Clone(rs)
	for i := range rs {
		was := d.Run(rs[i].ID)
		if was == nil {
			continue
		}
		if !d.news[was.ID].Before(left) {
			rs[i] = *was
		} else if was.State == model.Failed && rs[i].State == model.Idle && !rs[i].Changed.After(was.Changed) {
			rs[i].State, rs[i].Why = was.State, was.Why
		}
	}
	for _, r := range d.runs.Val {
		if !d.news[r.ID].Before(left) && !slices.ContainsFunc(rs, func(x model.Run) bool { return x.ID == r.ID }) {
			rs = append(rs, r)
		}
	}
	slices.SortStableFunc(rs, func(a, b model.Run) int { return b.Changed.Compare(a.Changed) })
	return rs
}

// Run finds a run, or nil.
func (d *Depot) Run(id string) *model.Run {
	for i := range d.runs.Val {
		if d.runs.Val[i].ID == id {
			return &d.runs.Val[i]
		}
	}
	return nil
}

// Steps is what happened in a run.
func (d *Depot) Steps(id string) *hub.Slot[[]model.Step] {
	s, ok := d.steps[id]
	if !ok {
		s = &hub.Slot[[]model.Step]{}
		d.steps[id] = s
	}
	return s
}

// WantSteps reads what happened in a run.
func (d *Depot) WantSteps(id string) tea.Cmd {
	r := d.Run(id)
	if r == nil {
		return nil
	}
	run := *r
	return fetch(d, d.Steps(id), 10*time.Minute, func(ctx context.Context, r port.Runner) ([]model.Step, error) { return r.Steps(ctx, run) }, nil)
}

// Changes is what a run did to files.
func (d *Depot) Changes(id string) *hub.Slot[[]diff.File] {
	s, ok := d.changes[id]
	if !ok {
		s = &hub.Slot[[]diff.File]{}
		d.changes[id] = s
	}
	return s
}

// WantChanges reads what a run did to files, and reads it again while the run goes on.
func (d *Depot) WantChanges(id string) tea.Cmd {
	r := d.Run(id)
	if r == nil {
		return nil
	}
	run, ttl := *r, 10*time.Minute
	if run.State == model.Working || run.State == model.Retrying {
		ttl = 5 * time.Second
	}
	return fetch(d, d.Changes(id), ttl, func(ctx context.Context, r port.Runner) ([]diff.File, error) { return r.Changes(ctx, run) }, nil)
}

func (d *Depot) wantAsks() tea.Cmd {
	gen, r, life := d.gen, d.runner, d.life.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(life, patience)
		defer cancel()
		left := time.Now()
		as, err := r.Asks(ctx)
		if err != nil {
			return nil // events will tell
		}
		return loaded{gen, func() tea.Cmd {
			// What isn't waiting any more goes, unless an event has told of it since.
			d.asks = slices.DeleteFunc(d.asks, func(x model.Ask) bool {
				return d.news[x.ID].Before(left) && !slices.ContainsFunc(as, func(a model.Ask) bool { return a.ID == x.ID })
			})
			cmds := make([]tea.Cmd, 0, len(as))
			for _, a := range as {
				if d.news[a.ID].Before(left) {
					cmds = append(cmds, d.asked(a))
				}
			}
			return tea.Batch(cmds...)
		}}
	}
}
