// Package live is the swarm as it really is: what GitHub, CI and the agents on this
// computer report, seen through the rules of domain/work.
//
// Contract: while GitHub is connected nothing simulated gets in here, except the list of
// tools on the Crew screen, which says so itself. Without GitHub, the simulation takes
// over, and [port.World] says that it is one.
package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/domain/work"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/depot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
)

// Live is a port.Swarm.
type Live struct {
	hub   *hub.Hub
	depot *depot.Depot
	atlas *stack.Atlas
	sim   port.Swarm
	wall  func() time.Time

	world  port.World
	real   bool
	calm   bool          // everything had been read once before the last look, so what is new is news
	lived  time.Duration // since the start
	since  time.Time     // what clocks count from
	start  time.Time     // of watching real work: what ended before is no news
	next   time.Duration // until the world is read again
	later  map[int]string
	merged map[string]bool // seen already
	asked  map[int]string
	due    map[forge.Ref]time.Duration // when a repository is looked at again
}

var _ port.Swarm = (*Live)(nil)

// New makes the real swarm. sim is what is shown without GitHub.
func New(h *hub.Hub, d *depot.Depot, a *stack.Atlas, sim port.Swarm, wall func() time.Time) *Live {
	if wall == nil {
		wall = time.Now
	}
	return &Live{hub: h, depot: d, atlas: a, sim: sim, wall: wall}
}

const (
	every    = time.Second // how often the facts are read again; reading them is cheap
	mostRead = 6           // pull requests of one repository whose files are looked at
	pace     = time.Minute // between looks at a repository that is not on the screen, to spare the rate limit
)

// Advance implements port.Swarm.
func (l *Live) Advance(dt time.Duration) (*port.World, []port.Event) {
	if l.hub.Phase == hub.Resuming { // nothing is known yet, not even whether to simulate
		w, _ := l.sim.Advance(0)
		return &port.World{Simulated: true, Running: w.Running, Speed: w.Speed, Tools: w.Tools, Loop: swarm.Loop{Speedup: 1}}, nil
	}
	if !l.hub.Live() {
		l.real = false
		return l.sim.Advance(dt)
	}
	l.lived += dt
	if !l.real {
		l.real, l.next, l.calm = true, 0, false
		l.start = l.wall()
		l.since = l.start.AddDate(-20, 0, 0) // before anything on GitHub
		l.later, l.merged, l.asked = map[int]string{}, map[string]bool{}, map[int]string{}
		l.due = map[forge.Ref]time.Duration{}
	}
	l.next -= dt
	if l.next > 0 {
		l.world.Clock += dt
		return &l.world, nil
	}
	l.next = every
	return &l.world, l.read()
}

// facts gathers what has been read so far.
func (l *Live) facts() *work.Facts {
	f := &work.Facts{Now: l.wall(), Since: l.since}
	for _, r := range stack.Repos {
		ref := l.hub.StackRef(r.ID)
		if ref.IsZero() {
			continue
		}
		x := work.Repo{
			ID: r.ID, Ref: ref, Known: l.hub.Pulls(ref, port.OnlyOpen).Known, Standing: l.hub.Repo(ref).Val, Open: l.hub.Pulls(ref, port.OnlyOpen).Val, Latest: l.hub.Pulls(ref, port.AnyState).Val,
			Runs: l.hub.Runs(ref).Val, Series: l.hub.Bench(ref).Val, Merged: l.hub.Merged(ref).Val, Stations: map[int]string{},
		}
		for i, p := range x.Open {
			if i < mostRead {
				x.Stations[p.Number] = l.station(r.ID, ref, p.Number)
			}
		}
		f.Repos = append(f.Repos, x)
	}
	if l.depot.Live() {
		f.Runs = l.depot.Runs().Val
	}
	return f
}

// station is where most of the files of a pull request belong.
func (l *Live) station(id stack.RepoID, ref forge.Ref, number int) string {
	files := l.hub.Files(ref, number).Val.List
	paths := make([]string, len(files))
	for i := range files {
		paths[i] = files[i].Path
	}
	best, most := "", 0
	for st, n := range l.atlas.Touched(id, paths) {
		if n > most || n == most && st < best {
			best, most = st, n
		}
	}
	return best
}

func (l *Live) read() []port.Event {
	f := l.facts()
	tools, _ := l.sim.Advance(0)
	w := port.World{
		Clock: f.Now.Sub(l.since), Running: true, Speed: 1, Agents: f.Agents(), Loop: f.Loop(), Series: l.hub.Series(),
		Tools: tools.Tools, Messages: f.News(), Teams: f.Teams(), Health: map[stack.RepoID]port.Health{},
	}
	for i := range f.Repos {
		if r := &f.Repos[i]; !r.Known {
			w.Unread = append(w.Unread, string(r.ID))
			if err := l.hub.Pulls(r.Ref, port.OnlyOpen).Err; err != nil {
				w.Why = err.Error()
			}
		}
		w.Health[f.Repos[i].ID] = port.Health{Agents: len(f.Repos[i].Open)}
	}
	var evs []port.Event
	w.Briefs = f.Briefs()
	open := map[int]bool{}
	for _, b := range w.Briefs {
		open[b.ID] = true
		p := work.Print(b)
		if l.later[b.ID] == p {
			b.State, b.By, b.Answer = brief.Settled, board.You, len(b.Options)-1
		}
		if _, seen := l.asked[b.ID]; !seen && l.calm {
			evs = append(evs, port.Event{Kind: port.Asked, Text: b.Question, Brief: b.ID})
		}
		l.asked[b.ID] = p
		w.Requests = append(w.Requests, b.Requests...)
	}
	for id := range l.asked { // it may come back, and is news then
		if !open[id] {
			delete(l.asked, id)
			delete(l.later, id)
		}
	}
	for i := range f.Repos {
		r := &f.Repos[i]
		known := l.hub.Pulls(r.Ref, port.AnyState).Known
		for _, p := range r.Latest {
			k := work.Name(r.ID, p.Number)
			if p.State != forge.Merged || l.merged[k] {
				continue
			}
			l.merged[k] = true
			if l.calm && known && l.merged[string(r.ID)] && p.EndedAt.After(l.start) {
				evs = append(evs, port.Event{Kind: port.RolledOver, Repo: r.ID, Text: "Merged: " + k + " " + p.Title})
			}
		}
		l.merged[string(r.ID)] = l.merged[string(r.ID)] || known // the first list is no news
	}
	l.world, l.calm = w, l.known()
	return evs
}

// known reports whether every repository has been read once. Before that nothing is news.
func (l *Live) known() bool {
	for _, r := range stack.Repos {
		if ref := l.hub.StackRef(r.ID); !ref.IsZero() {
			if s := l.hub.Pulls(ref, port.OnlyOpen); !s.Known && s.Err == nil {
				return false
			}
			if s := l.hub.Runs(ref); !s.Known && s.Err == nil {
				return false
			}
			if s := l.hub.Bench(ref); l.hub.Measures(r.ID) && !s.Known && s.Err == nil {
				return false
			}
		}
	}
	return true
}

// Want keeps the facts fresh. Call it about once a second: it only reads what is old.
func (l *Live) Want() tea.Cmd {
	if !l.real || !l.hub.Live() {
		return nil
	}
	cmds := []tea.Cmd{l.hub.WantSeries(), l.depot.WantRuns()}
	for _, r := range stack.Repos {
		ref := l.hub.StackRef(r.ID)
		stale := l.hub.Pulls(ref, port.OnlyOpen).At.IsZero() // not read yet, or something was changed
		if ref.IsZero() || !stale && l.lived < l.due[ref] {
			continue
		}
		l.due[ref] = l.lived + pace
		if stale { // the files are named by the list, which is on its way
			l.due[ref] = l.lived + 5*time.Second
		}
		cmds = append(cmds, l.hub.WantRepo(ref), l.hub.WantPulls(ref, port.OnlyOpen), l.hub.WantPulls(ref, port.AnyState), l.hub.WantRuns(ref), l.hub.WantMerged(ref, len(l.world.Loop.Days)))
		for i, p := range l.hub.Pulls(ref, port.OnlyOpen).Val {
			if i < mostRead {
				cmds = append(cmds, l.hub.WantFiles(ref, p.Number, p.HeadSHA))
			}
		}
	}
	return tea.Batch(cmds...)
}

var errReal = errors.New("this is real work: open it to change something")

// Do implements port.Swarm.
func (l *Live) Do(cmd port.Command) error {
	if !l.real {
		return l.sim.Do(cmd)
	}
	switch c := cmd.(type) {
	case port.Reopen:
		delete(l.later, c.Brief)
		l.next = 0
		return nil
	case port.Connect, port.Disconnect, port.SetShare:
		return l.sim.Do(cmd)
	}
	return errReal
}

// Act carries out an answer to a real decision. ok is false if the command is not one.
func (l *Live) Act(cmd port.Command) (then tea.Cmd, ok bool) {
	c, is := cmd.(port.Answer)
	if !l.real || !is {
		return nil, false
	}
	i := slices.IndexFunc(l.world.Briefs, func(b *brief.Brief) bool { return b.ID == c.Brief })
	if i < 0 || c.Option < 0 || c.Option >= len(l.world.Briefs[i].Options) {
		return frame.Say("That decision is gone: something about it has changed"), true
	}
	b := l.world.Briefs[i]
	return l.deed(b, b.Options[c.Option].Do), true
}

func (l *Live) deed(b *brief.Brief, a brief.Act) tea.Cmd {
	ref := l.hub.StackRef(stack.RepoID(b.Team))
	switch a.Deed {
	case brief.Merge:
		return l.ask(ref, a.Pulls)
	case brief.Open, brief.Hand:
		to := frame.OnGitHub{Ref: ref, Hand: a.Deed == brief.Hand}
		if a.Run.ID != 0 {
			to.Run = a.Run
		} else if len(a.Pulls) > 0 {
			to.Pull = a.Pulls[0].Number
		}
		return frame.Send(frame.Go{To: frame.GitHub, Arg: to})
	case brief.Rerun:
		r := a.Run
		return frame.Send(frame.Ask{
			Title: "Run the failed jobs again?", Yes: "Run again", Body: fmt.Sprintf("Run %d of %s on %s, branch %s, commit %.7s:\n%s", r.Number, r.Workflow, ref, r.Branch, r.SHA, r.Title),
			Then: l.hub.Write(ref, func(ctx context.Context, w port.ForgeWriter) error { return w.RerunFailed(ctx, ref, r.ID) }, told("The failed jobs are running again")),
		})
	case brief.Later:
		l.later[b.ID] = work.Print(b)
		l.next = 0
		return frame.Say("It comes back when something about it changes")
	case brief.Tell:
	}
	return nil
}

func told(say string) func(error) tea.Cmd {
	return func(err error) tea.Cmd {
		if err != nil {
			return frame.Complain(err)
		}
		return frame.Say(say)
	}
}

// ask names everything that would be merged, and merges only that.
func (l *Live) ask(ref forge.Ref, ps []forge.Pull) tea.Cmd {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = fmt.Sprintf("#%d at %.7s into %s: %s", p.Number, p.HeadSHA, p.Base, p.Title)
	}
	title := fmt.Sprintf("Merge %d pull requests into %s?", len(ps), ref)
	if len(ps) == 1 {
		title = fmt.Sprintf("Merge #%d into %s?", ps[0].Number, ref)
	}
	return frame.Send(frame.Ask{
		Title: title, Yes: "Merge", Danger: true, Then: l.merge(l.hub.Account(), ref, ps, nil),
		Body: strings.Join(lines, "\n") + "\n\nEverybody who can see the repository sees this. One after the other: if one fails, the rest stays open.",
	})
}

// merge merges one after the other, all with the account that was asked.
func (l *Live) merge(account int, ref forge.Ref, ps []forge.Pull, done []string) tea.Cmd {
	if len(ps) == 0 {
		return frame.Say("Merged " + strings.Join(done, ", ") + " in " + ref.String())
	}
	if account != l.hub.Account() {
		return frame.Complain(fmt.Errorf("%w; merged before that: %s", hub.ErrAccount, strings.Join(done, ", ")))
	}
	p := ps[0]
	return l.hub.Write(ref, func(ctx context.Context, w port.ForgeWriter) error { return w.Merge(ctx, ref, p.Number, p.HeadSHA) }, func(err error) tea.Cmd {
		if err != nil {
			word := "nothing was merged"
			if errors.Is(err, port.ErrNoAnswer) { // then nobody knows
				word = "the others were left alone"
			} else if len(done) > 0 {
				word = "merged before that: " + strings.Join(done, ", ")
			}
			return frame.Complain(fmt.Errorf("#%d: %w; %s", p.Number, err, word))
		}
		return l.merge(account, ref, ps[1:], append(slices.Clone(done), fmt.Sprintf("#%d", p.Number)))
	})
}
