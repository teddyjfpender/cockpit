package depot

import (
	"context"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// act does something with the runner, and then tells how it went. done may be nil. It gets
// the error, which has been shown already.
func (d *Depot) act(patience time.Duration, say string, do func(context.Context, port.Runner) error, done func(error) tea.Cmd) tea.Cmd {
	gen, r, life := d.gen, d.runner, d.life.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(life, patience)
		defer cancel()
		err := do(ctx, r)
		return loaded{gen, func() tea.Cmd {
			var cmds []tea.Cmd
			switch {
			case err != nil:
				cmds = append(cmds, frame.Complain(err))
			case say != "":
				cmds = append(cmds, frame.Say(say))
			}
			if done != nil {
				cmds = append(cmds, done(err))
			}
			return tea.Batch(cmds...)
		}}
	}
}

// ok runs a command only if nothing went wrong.
func ok(then func() tea.Cmd) func(error) tea.Cmd {
	return func(err error) tea.Cmd {
		if err != nil {
			return nil
		}
		return then()
	}
}

func (d *Depot) reread() tea.Cmd {
	d.providers.At = time.Time{}
	return d.WantProviders()
}

// Probe asks a server which models it has. then gets the answer.
func (d *Depot) Probe(c model.Custom, then func([]model.Model, error) tea.Cmd) tea.Cmd {
	gen, rs := d.gen, d.runners
	if !d.Live() {
		return frame.Complain(port.ErrSample)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		ms, err := rs.Probe(ctx, c)
		return loaded{gen, func() tea.Cmd { return then(ms, err) }}
	}
}

// Nearby asks the usual servers on this computer which models they have. then gets those
// that answered, by the ID of their preset.
func (d *Depot) Nearby(then func(map[string][]model.Model) tea.Cmd) tea.Cmd {
	gen, rs := d.gen, d.runners
	if !d.Live() {
		return frame.Complain(port.ErrSample)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
		defer cancel()
		var mu sync.Mutex
		var wg sync.WaitGroup
		up := map[string][]model.Model{}
		for _, p := range model.Presets {
			if !p.Local {
				continue
			}
			wg.Go(func() {
				if ms, err := rs.Probe(ctx, model.Custom{URL: p.URL, Dialect: p.Dialect}); err == nil {
					mu.Lock()
					up[p.ID] = ms
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		return loaded{gen, func() tea.Cmd { return then(up) }}
	}
}

// Add adds a provider of the user's own.
func (d *Depot) Add(c model.Custom) tea.Cmd {
	return d.act(patience, c.Name+" is ready", func(ctx context.Context, r port.Runner) error { return r.Add(ctx, c) }, ok(d.reread))
}

// SetKey signs in to a provider with a key.
func (d *Depot) SetKey(p model.Provider, key string) tea.Cmd {
	return d.act(patience, p.Name+" is ready", func(ctx context.Context, r port.Runner) error { return r.SetKey(ctx, p.ID, key) }, ok(d.reread))
}

// Remove forgets a provider's key, or turns off one of the user's own.
func (d *Depot) Remove(p model.Provider) tea.Cmd {
	return d.act(patience, p.Name+" is signed out", func(ctx context.Context, r port.Runner) error { return r.Remove(ctx, p) }, ok(d.reread))
}

// Consent starts signing in on a page. then gets the page.
func (d *Depot) Consent(p model.Provider, way int, fields map[string]string, then func(model.Consent) tea.Cmd) tea.Cmd {
	var c model.Consent
	return d.act(patience, "", func(ctx context.Context, r port.Runner) (err error) {
		c, err = r.Consent(ctx, p.ID, way, fields)
		return err
	}, ok(func() tea.Cmd {
		d.Signing = &Signing{Provider: p.ID, Page: c}
		return then(c)
	}))
}

// Finish ends signing in on a page. Without a code it waits for the user to be done
// there. That can take minutes, and the last step stops runs, so ask gets it and decides.
func (d *Depot) Finish(p model.Provider, way int, code string, ask func(last tea.Cmd) tea.Cmd) tea.Cmd {
	return d.act(consent, "", func(ctx context.Context, r port.Runner) error { return r.Finish(ctx, p.ID, way, code) }, func(err error) tea.Cmd {
		d.Signing = nil
		return ok(func() tea.Cmd {
			return ask(d.act(patience, p.Name+" is ready", func(ctx context.Context, r port.Runner) error { return r.Reload(ctx) }, ok(d.reread)))
		})(err)
	})
}

// Launch starts a run. then gets its ID.
func (d *Depot) Launch(t model.Task, then func(id string) tea.Cmd) tea.Cmd {
	var run model.Run
	return d.act(patience, "", func(ctx context.Context, r port.Runner) (err error) {
		run, err = r.Start(ctx, t)
		return err
	}, ok(func() tea.Cmd {
		if d.Run(run.ID) == nil {
			d.put(run)
		}
		return then(run.ID)
	}))
}

// Say sends a message to a run. done may be nil. It gets the error, which has been shown.
func (d *Depot) Say(run model.Run, text string, done func(error) tea.Cmd) tea.Cmd {
	return d.act(patience, "", func(ctx context.Context, r port.Runner) error { return r.Say(ctx, run, text) }, done)
}

// Stop interrupts a run.
func (d *Depot) Stop(run model.Run) tea.Cmd {
	return d.act(patience, "Stopped: "+run.Title, func(ctx context.Context, r port.Runner) error { return r.Stop(ctx, run) }, nil)
}

// Answer answers an ask. No answers refuse it.
func (d *Depot) Answer(a model.Ask, answers [][]string) tea.Cmd {
	return d.act(patience, "", func(ctx context.Context, r port.Runner) error { return r.Answer(ctx, a, answers) }, ok(func() tea.Cmd {
		return d.hear(port.RunEvent{Told: a.ID})
	}))
}
