// Package depot keeps what the cockpit knows about real agents: the program that runs
// them, the providers of their models, their runs, and what they wait for.
//
// Contract: as in package hub. Screens ask with a Want method and read the Slot. After
// that, events from the program keep the values fresh. All state changes on the UI's
// goroutine, in Update. Close must be called at the end, or the program goes on alone.
package depot

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
)

const (
	patience = 45 * time.Second
	// consent is how long the person may take on a provider's page.
	consent = 5 * time.Minute
	again   = 3 * time.Second // before listening again after the connection broke
)

// Phase is where the connection stands.
type Phase uint8

// Phases of the connection.
const (
	Looking Phase = iota
	Missing       // the program is not here
	Off           // it is here, but not connected
	Connecting
	On
)

// Signing is a sign-in that goes on in the browser.
type Signing struct {
	Provider string
	Page     model.Consent
}

// Depot is the cache.
type Depot struct {
	Phase   Phase
	Err     error
	Program model.Program
	Signing *Signing // a page that the user has to say yes on, if there is one

	config  *config.Config
	runners port.Runners
	sample  port.Runner
	runner  port.Runner
	gen     int // of the runner in use: answers from an earlier one are dropped

	providers hub.Slot[[]model.Provider]
	runs      hub.Slot[[]model.Run]
	steps     map[string]*hub.Slot[[]model.Step]
	changes   map[string]*hub.Slot[[]diff.File]
	asks      []model.Ask
	news      map[string]time.Time // when an event last told about a run or an ask
	askedFor  bool

	life *life
}

// life makes sure that a program that is just starting is stopped too.
type life struct {
	ctx  context.Context //nolint:containedctx // it is the life of the connection
	end  context.CancelFunc
	mu   sync.Mutex // held while a program starts or stops
	open port.Runner
}

func newLife() *life {
	ctx, end := context.WithCancel(context.Background())
	return &life{ctx: ctx, end: end}
}

func (l *life) start(rs port.Runners) (port.Runner, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := rs.Connect(l.ctx)
	if err != nil {
		return nil, err
	}
	l.open = r
	return r, nil
}

func (l *life) stop() error {
	l.end()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil {
		return nil
	}
	r := l.open
	l.open = nil
	return r.Close()
}

// New makes a depot that shows samples until it is connected.
func New(c *config.Config, rs port.Runners, sample port.Runner) *Depot {
	d := &Depot{config: c, runners: rs, sample: sample, life: newLife()}
	d.use(sample)
	return d
}

func (d *Depot) use(r port.Runner) {
	d.runner = r
	d.gen++
	d.providers, d.runs = hub.Slot[[]model.Provider]{}, hub.Slot[[]model.Run]{}
	d.steps = map[string]*hub.Slot[[]model.Step]{}
	d.changes = map[string]*hub.Slot[[]diff.File]{}
	d.asks, d.askedFor, d.Signing, d.news = nil, false, nil, map[string]time.Time{}
}

// Live reports whether the data is real. False means samples.
func (d *Depot) Live() bool { return d.runner.Live() }

// Close stops the program if the cockpit has started it.
func (d *Depot) Close() error { return d.life.stop() }

// Msg is a message only the depot understands. The shell passes it to [Depot.Update].
type Msg interface{ depot() }

type (
	found struct {
		p   model.Program
		err error
	}
	connected struct {
		life *life
		r    port.Runner
		err  error
	}
	// loaded carries an answer, and what to do with it.
	loaded struct {
		gen   int
		apply func() tea.Cmd
	}
	heard struct {
		gen    int
		events []port.RunEvent
		more   <-chan port.RunEvent // nil if the connection broke
		open   bool                 // it has just been made
	}
	listen struct{ gen int }
)

func (found) depot()     {}
func (connected) depot() {}
func (loaded) depot()    {}
func (heard) depot()     {}
func (listen) depot()    {}

// Start looks for the program, and connects if the user did so last time.
func (d *Depot) Start() tea.Cmd {
	d.Phase = Looking
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		p, err := d.runners.Find(ctx)
		return found{p, err}
	}
}

// Connect starts the program or finds the one that runs, and remembers to do so again.
func (d *Depot) Connect() tea.Cmd {
	if d.Phase == Connecting || d.Phase == On {
		return nil
	}
	d.Phase, d.Err = Connecting, nil
	l := d.life
	return func() tea.Msg {
		r, err := l.start(d.runners)
		return connected{l, r, err}
	}
}

// Disconnect goes back to samples, and stops the program if the cockpit started it.
func (d *Depot) Disconnect() tea.Cmd {
	old := d.life
	d.life = newLife()
	d.use(d.sample)
	d.Phase, d.Err = Off, nil
	keep := d.remember(false)
	return tea.Batch(keep, func() tea.Msg {
		if err := old.stop(); err != nil {
			return frame.Toast{Text: err.Error(), Bad: true}
		}
		return nil
	})
}

func (d *Depot) remember(on bool) tea.Cmd {
	if d.config.OpenCode.Connect == on {
		return nil
	}
	d.config.OpenCode.Connect = on
	write := d.config.Save()
	return func() tea.Msg {
		if err := write(); err != nil {
			return frame.Toast{Text: err.Error(), Bad: true}
		}
		return nil
	}
}

// Update applies a message.
func (d *Depot) Update(m Msg) tea.Cmd {
	switch m := m.(type) {
	case found:
		d.Program = m.p
		switch {
		case errors.Is(m.err, port.ErrNotInstalled):
			d.Phase = Missing
			return nil
		case m.err != nil:
			d.Phase, d.Err = Missing, m.err
			return nil
		}
		d.Phase = Off
		if d.config.OpenCode.Connect {
			return d.Connect()
		}
	case connected:
		if m.life != d.life {
			return nil // the user has changed their mind; stop took care of the program
		}
		if m.err != nil {
			d.Phase, d.Err = Off, m.err
			return frame.Complain(m.err)
		}
		d.Phase = On
		d.use(m.r)
		return tea.Batch(d.remember(true), d.listen(), d.WantProviders(), d.WantRuns())
	case loaded:
		if m.gen == d.gen {
			return m.apply()
		}
	case listen:
		if m.gen == d.gen {
			return d.listen()
		}
	case heard:
		return d.heard(m)
	}
	return nil
}

// listen opens the stream of events.
func (d *Depot) listen() tea.Cmd {
	gen, r, ctx := d.gen, d.runner, d.life.ctx
	return func() tea.Msg {
		ch, err := r.Events(ctx)
		if err != nil {
			return heard{gen: gen}
		}
		return heard{gen: gen, more: ch, open: true}
	}
}

// next waits for an event, and takes along what else is there already.
func next(gen int, ch <-chan port.RunEvent) heard {
	e, ok := <-ch
	if !ok {
		return heard{gen: gen}
	}
	h := heard{gen: gen, events: []port.RunEvent{e}, more: ch}
	for len(h.events) < 256 {
		select {
		case e, ok := <-ch:
			if !ok {
				h.more = nil
				return h
			}
			h.events = append(h.events, e)
		default:
			return h
		}
	}
	return h
}

func (d *Depot) heard(m heard) tea.Cmd {
	if m.gen != d.gen {
		return nil
	}
	var cmds []tea.Cmd
	for _, e := range m.events {
		cmds = append(cmds, d.hear(e))
	}
	if m.more == nil {
		if d.life.ctx.Err() != nil {
			return nil
		}
		d.Err = errors.New("the connection to opencode broke")
		gen := d.gen
		cmds = append(cmds, tea.Tick(again, func(time.Time) tea.Msg { return listen{gen} }))
		return tea.Batch(cmds...)
	}
	d.Err = nil
	if m.open {
		cmds = append(cmds, d.catchUp())
	}
	return tea.Batch(append(cmds, func() tea.Msg { return next(m.gen, m.more) })...)
}

// catchUp reads everything again that is in view, because events may have been missed.
func (d *Depot) catchUp() tea.Cmd {
	d.runs.At, d.providers.At = time.Time{}, time.Time{}
	for _, s := range d.steps {
		s.At = time.Time{}
	}
	for _, s := range d.changes {
		s.At = time.Time{}
	}
	d.askedFor = false
	return d.WantRuns()
}

func (d *Depot) hear(e port.RunEvent) tea.Cmd {
	switch {
	case e.Run != nil:
		d.news[e.Run.ID] = time.Now()
	case e.State != nil:
		d.news[e.ID] = time.Now()
	case e.Ask != nil:
		d.news[e.Ask.ID] = time.Now()
	case e.Told != "":
		d.news[e.Told] = time.Now()
	}
	switch {
	case e.Run != nil:
		d.put(*e.Run)
	case e.Gone != "":
		d.runs.Val = slices.DeleteFunc(d.runs.Val, func(r model.Run) bool { return r.ID == e.Gone })
	case e.State != nil:
		return d.changed(e.ID, *e.State)
	case e.Step != nil:
		d.step(e.ID, *e.Step)
	case e.Delta != nil:
		if s, ok := d.steps[e.ID]; ok {
			for i := range slices.Backward(s.Val) {
				if s.Val[i].ID == e.Delta.Step {
					s.Val[i].Text += e.Delta.Text
					break
				}
			}
		}
	case e.Changed:
		if s, ok := d.changes[e.ID]; ok { // somebody looks at them
			s.At = time.Time{}
			return d.WantChanges(e.ID)
		}
	case e.Ask != nil:
		return d.asked(*e.Ask)
	case e.Told != "":
		d.asks = slices.DeleteFunc(d.asks, func(a model.Ask) bool { return a.ID == e.Told })
	case e.Models: // opencode starts afresh after such a change, and drops what was going on
		d.providers.At = time.Time{}
		d.asks = nil
		for i := range d.runs.Val {
			if r := &d.runs.Val[i]; r.State == model.Working || r.State == model.Retrying {
				r.State, r.Why = model.Failed, "opencode was reloaded"
			}
		}
		return d.WantProviders()
	}
	return nil
}

// put adds or replaces a run. Events about a run don't tell its state.
func (d *Depot) put(r model.Run) {
	i := slices.IndexFunc(d.runs.Val, func(x model.Run) bool { return x.ID == r.ID })
	switch {
	case i < 0 && !r.Archived:
		d.runs.Val = append(d.runs.Val, r)
	case i >= 0 && r.Archived:
		d.runs.Val = slices.Delete(d.runs.Val, i, i+1)
	case i >= 0:
		r.State, r.Why = d.runs.Val[i].State, d.runs.Val[i].Why
		d.runs.Val[i] = r
	}
	slices.SortStableFunc(d.runs.Val, func(a, b model.Run) int { return b.Changed.Compare(a.Changed) })
}

func (d *Depot) changed(id string, to port.StateEvent) tea.Cmd {
	r := d.Run(id)
	if r == nil {
		return nil
	}
	was := r.State
	if was == model.Failed && to.To == model.Idle {
		return nil // it is idle because it failed
	}
	r.State, r.Why = to.To, to.Why
	if s, ok := d.changes[id]; ok {
		s.At = time.Time{}
	}
	if r.Parent != "" || was == to.To {
		return nil
	}
	switch to.To {
	case model.Idle:
		return frame.Send(frame.Toast{Text: "Done: " + r.Title, Notify: true})
	case model.Failed:
		return frame.Send(frame.Toast{Text: r.Title + ": " + to.Why, Bad: true, Notify: true})
	case model.Working, model.Retrying:
	}
	return nil
}

func (d *Depot) step(run string, x model.Step) {
	s, ok := d.steps[run]
	if !ok {
		return // nobody looks at it
	}
	for i := range slices.Backward(s.Val) {
		if s.Val[i].ID == x.ID {
			s.Val[i] = x
			return
		}
	}
	s.Val = append(s.Val, x)
}

func (d *Depot) asked(a model.Ask) tea.Cmd {
	if slices.ContainsFunc(d.asks, func(x model.Ask) bool { return x.ID == a.ID }) {
		return nil
	}
	d.asks = append(d.asks, a)
	if !d.Live() {
		return nil
	}
	return frame.Send(frame.Toast{Text: "An agent asks: " + a.Questions[0].Text, Notify: true})
}

// Ends reports whether the runs end with the cockpit, because it started the program.
func (d *Depot) Ends() bool { return d.Live() && d.config.OpenCode.Server == "" }

// Asks is what agents wait for, the oldest first. An empty run means all of them.
func (d *Depot) Asks(run string) []model.Ask {
	if run == "" {
		return d.asks
	}
	var out []model.Ask
	for _, a := range d.asks {
		if a.Run == run {
			out = append(out, a)
		}
	}
	return out
}

// Working counts the real runs that are going on.
func (d *Depot) Working() (n int) {
	if !d.Live() {
		return 0
	}
	for _, r := range d.runs.Val {
		if r.State == model.Working || r.State == model.Retrying {
			n++
		}
	}
	return n
}

// Models lists the models that can be used now.
func (d *Depot) Models() []model.Ref {
	var out []model.Ref
	for _, p := range d.providers.Val {
		if !p.Ready {
			continue
		}
		for _, m := range p.Models {
			out = append(out, model.Ref{Provider: p.ID, Model: m.ID})
		}
	}
	return out
}

// Dirs lists the directories of the latest runs, for forms to suggest.
func (d *Depot) Dirs() []string {
	var out []string
	if !d.Live() {
		return nil
	}
	for _, r := range d.runs.Val {
		if !slices.Contains(out, r.Dir) {
			out = append(out, r.Dir)
		}
	}
	return out[:min(len(out), 12)]
}

// Last is the model of the latest run that can still be used.
func (d *Depot) Last() model.Ref {
	can := d.Models()
	for _, r := range d.runs.Val {
		if slices.Contains(can, r.Model) {
			return r.Model
		}
	}
	return model.Ref{}
}

// Find lists the providers whose name, ID or models hold every word of a query.
func Find(ps []model.Provider, query string) []model.Provider {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return ps
	}
	type hit struct {
		p    model.Provider
		rank int
	}
	var hits []hit
	for _, p := range ps {
		name := strings.ToLower(p.ID + " " + p.Name)
		rank := 0
		for _, w := range words {
			switch {
			case strings.Contains(name, w):
			case slices.ContainsFunc(p.Models, func(m model.Model) bool { return strings.Contains(strings.ToLower(m.ID+" "+m.Name), w) }):
				rank = max(rank, 1)
			default:
				rank = 2
			}
		}
		if rank < 2 {
			hits = append(hits, hit{p, rank})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.rank, b.rank) })
	out := make([]model.Provider, len(hits))
	for i, h := range hits {
		out[i] = h.p
	}
	return out
}
