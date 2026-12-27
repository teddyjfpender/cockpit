// Package hub keeps what the cockpit has read from GitHub, and who is signed in.
//
// Contract: screens ask with a Want method, which returns a command, or nil if a fresh
// answer is already here or on its way. They then read the Slot. Old values stay
// visible while new ones load. All state changes on the UI's goroutine, in Update.
package hub

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const patience = 45 * time.Second

// Slot is one answer, its age, and what went wrong if anything did.
type Slot[T any] struct {
	Val     T
	Err     error
	Loading bool
	At      time.Time // of the last attempt that finished
	Known   bool      // Val has been read at least once
}

// Phase is where signing in stands.
type Phase uint8

// Phases of signing in.
const (
	Resuming Phase = iota
	SignedOut
	Working
	AwaitingCode
	SignedIn
)

type pullKey struct {
	ref forge.Ref
	n   int
}

type listKey struct {
	ref    forge.Ref
	filter port.PullFilter
}

type runKey struct {
	ref forge.Ref
	id  int64
}

// Files is a pull request's diff, which arrives in pages.
type Files struct {
	List []diff.File
	Head string // the commit it leads to, or empty if that isn't known
	More bool
}

// Hub is the cache.
type Hub struct {
	Config    *config.Config
	Phase     Phase
	Err       error
	Methods   map[port.SignInMethod]error
	Device    port.DeviceCode
	DeviceEnd time.Time
	Viewer    forge.User

	keys    port.Keyring
	sample  port.Forge
	forge   port.Forge
	gen     int // of the forge in use: answers from an earlier one are dropped
	attempt int // of signing in: only the latest one counts

	repos  *Slot[[]forge.Repo]
	inbox  *Slot[forge.Inbox]
	repo   map[forge.Ref]*Slot[forge.Repo]
	pulls  map[listKey]*Slot[[]forge.Pull]
	pull   map[pullKey]*Slot[forge.PullDetail]
	files  map[pullKey]*Slot[Files]
	issues map[listKey]*Slot[[]forge.Issue]
	issue  map[pullKey]*Slot[forge.Issue]
	runs   map[forge.Ref]*Slot[[]forge.Run]
	jobs   map[runKey]*Slot[[]forge.Job]
	logs   map[runKey]*Slot[forge.Log]
	bench  map[forge.Ref]*Slot[[]*bench.Series]
	merged map[forge.Ref]*Slot[[]int]
}

// New makes a hub that shows sample data until someone signs in.
func New(c *config.Config, keys port.Keyring, sample port.Forge) *Hub {
	h := &Hub{Config: c, keys: keys, sample: sample}
	h.use(sample)
	return h
}

func (h *Hub) use(f port.Forge) {
	h.forge = f
	h.gen++
	h.repos, h.inbox = &Slot[[]forge.Repo]{}, &Slot[forge.Inbox]{}
	h.repo = map[forge.Ref]*Slot[forge.Repo]{}
	h.pulls = map[listKey]*Slot[[]forge.Pull]{}
	h.pull = map[pullKey]*Slot[forge.PullDetail]{}
	h.files = map[pullKey]*Slot[Files]{}
	h.issues = map[listKey]*Slot[[]forge.Issue]{}
	h.issue = map[pullKey]*Slot[forge.Issue]{}
	h.runs = map[forge.Ref]*Slot[[]forge.Run]{}
	h.jobs = map[runKey]*Slot[[]forge.Job]{}
	h.logs = map[runKey]*Slot[forge.Log]{}
	h.bench = map[forge.Ref]*Slot[[]*bench.Series]{}
	h.merged = map[forge.Ref]*Slot[[]int]{}
}

// Live reports whether the data comes from GitHub. False means samples.
func (h *Hub) Live() bool { return h.forge.Live() }

// StackRef is where a repository of the stack is read from. The settings say where. If
// they don't, it is the latest repository of that name that the viewer can reach, so a
// planned repository appears as soon as somebody makes it. It is zero if there is none.
func (h *Hub) StackRef(id stack.RepoID) forge.Ref {
	if !h.Live() {
		return forge.Ref{Owner: "sample", Name: string(id)}
	}
	if ref := h.Config.Ref(id); !ref.IsZero() {
		return ref
	}
	for _, r := range h.repos.Val {
		if r.Ref.Name == string(id) && !r.Fork {
			return r.Ref
		}
	}
	return forge.Ref{}
}

// StackID is the stack's name for a repository, or empty if it is not part of it.
func (h *Hub) StackID(ref forge.Ref) stack.RepoID {
	for _, r := range stack.Repos {
		if x := h.StackRef(r.ID); !x.IsZero() && x == ref {
			return r.ID
		}
	}
	return ""
}

// Quota is what is left of the hourly allowance.
func (h *Hub) Quota() forge.Quota { return h.forge.Quota() }

// Msg is a message only the hub understands. The shell passes it to [Hub.Update].
type Msg interface{ hub() }

type loaded struct {
	gen   int
	apply func() tea.Cmd
}

func (loaded) hub() {}

// Update applies an answer.
func (h *Hub) Update(m Msg) tea.Cmd {
	switch m := m.(type) {
	case loaded:
		if m.gen == h.gen {
			return m.apply()
		}
	case authed:
		return h.authed(m)
	case methods:
		h.Methods = m.can
	case pollNow:
		return h.poll(m.try)
	case answered:
		m.apply()
	case written:
		return m.apply()
	case leave:
		return h.signOut()
	}
	return nil
}

// written is the result of a change. It is always reported, also if the account that made
// it has left.
type written struct{ apply func() tea.Cmd }

func (written) hub() {}

type answered struct{ apply func() }

func (answered) hub() {}

// Read reads into a slot that is not about GitHub, unless it is fresh. done runs after
// a value has arrived, and may be nil.
func Read[T any](s *Slot[T], ttl time.Duration, read func(context.Context) (T, error), done func(T)) tea.Cmd {
	if s.Loading || !s.At.IsZero() && time.Since(s.At) < ttl {
		return nil
	}
	s.Loading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		v, err := read(ctx)
		return answered{func() {
			s.Loading, s.Err, s.At = false, err, time.Now()
			if err != nil {
				return
			}
			s.Val, s.Known = v, true
			if done != nil {
				done(v)
			}
		}}
	}
}

// slot finds or makes an entry of a cache.
func slot[K comparable, T any](m map[K]*Slot[T], k K) *Slot[T] {
	s, ok := m[k]
	if !ok {
		s = &Slot[T]{}
		m[k] = s
	}
	return s
}

// patient is how long to wait before reading again. When the allowance is used up, asking
// more only makes it worse.
func (h *Hub) patient(err error, ttl time.Duration) time.Duration {
	if !errors.Is(err, port.ErrRateLimited) {
		return ttl
	}
	return max(ttl, min(time.Until(h.Quota().Resets), 15*time.Minute), time.Minute)
}

// want reads into a slot unless it is fresh. After a failure it waits a little longer
// than ttl, so that a broken connection is not hammered.
func want[T any](h *Hub, s *Slot[T], ttl time.Duration, read func(context.Context, port.Forge) (T, error)) tea.Cmd {
	if s.Loading || !s.At.IsZero() && time.Since(s.At) < h.patient(s.Err, ttl) {
		return nil
	}
	s.Loading = true
	// The account is the one signed in now, not whichever is when the command runs.
	gen, account := h.gen, h.forge
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		v, err := read(ctx, account)
		return loaded{gen, func() tea.Cmd {
			s.Loading, s.Err, s.At = false, err, time.Now()
			if err == nil {
				s.Val, s.Known = v, true
			}
			if errors.Is(err, port.ErrSignedOut) && h.Phase == SignedIn {
				h.Phase, h.Err = SignedOut, err
				h.use(h.sample)
			}
			return nil
		}}
	}
}

// Repos is the viewer's repositories.
func (h *Hub) Repos() *Slot[[]forge.Repo] { return h.repos }

// WantRepos reads the viewer's repositories.
func (h *Hub) WantRepos() tea.Cmd {
	return want(h, h.repos, 3*time.Minute, func(ctx context.Context, a port.Forge) ([]forge.Repo, error) { return a.Repos(ctx) })
}

// Inbox is what involves the viewer.
func (h *Hub) Inbox() *Slot[forge.Inbox] { return h.inbox }

// WantInbox reads what involves the viewer.
func (h *Hub) WantInbox() tea.Cmd {
	return want(h, h.inbox, 75*time.Second, func(ctx context.Context, a port.Forge) (forge.Inbox, error) { return a.Inbox(ctx) })
}

// Repo is one repository.
func (h *Hub) Repo(ref forge.Ref) *Slot[forge.Repo] { return slot(h.repo, ref) }

// WantRepo reads one repository.
func (h *Hub) WantRepo(ref forge.Ref) tea.Cmd {
	return want(h, h.Repo(ref), time.Minute, func(ctx context.Context, a port.Forge) (forge.Repo, error) { return a.Repo(ctx, ref) })
}

// Pulls is a list of pull requests.
func (h *Hub) Pulls(ref forge.Ref, f port.PullFilter) *Slot[[]forge.Pull] {
	return slot(h.pulls, listKey{ref, f})
}

// WantPulls reads a list of pull requests.
func (h *Hub) WantPulls(ref forge.Ref, f port.PullFilter) tea.Cmd {
	return want(h, h.Pulls(ref, f), 45*time.Second, func(ctx context.Context, a port.Forge) ([]forge.Pull, error) { return a.Pulls(ctx, ref, f) })
}

// Merged is how many pull requests were merged on each of the last days, today last.
func (h *Hub) Merged(ref forge.Ref) *Slot[[]int] { return slot(h.merged, ref) }

// WantMerged counts the merges of the last n days.
func (h *Hub) WantMerged(ref forge.Ref, n int) tea.Cmd {
	return want(h, h.Merged(ref), 5*time.Minute, func(ctx context.Context, a port.Forge) ([]int, error) { return a.Merged(ctx, ref, time.Now(), n) })
}

// Pull is one pull request without its diff.
func (h *Hub) Pull(ref forge.Ref, n int) *Slot[forge.PullDetail] {
	return slot(h.pull, pullKey{ref, n})
}

// WantPull reads one pull request.
func (h *Hub) WantPull(ref forge.Ref, n int) tea.Cmd {
	return want(h, h.Pull(ref, n), 30*time.Second, func(ctx context.Context, a port.Forge) (forge.PullDetail, error) { return a.Pull(ctx, ref, n) })
}

// Files is the diff of a pull request, as far as it has arrived.
func (h *Hub) Files(ref forge.Ref, n int) *Slot[Files] { return slot(h.files, pullKey{ref, n}) }

// WantFiles reads the diff, page after page. head is the commit that the pull request is
// at now, or empty if that isn't known: a diff of another commit is out of date.
func (h *Hub) WantFiles(ref forge.Ref, n int, head string) tea.Cmd {
	s := h.Files(ref, n)
	ttl := 10 * time.Minute
	if s.Err != nil {
		ttl = 30 * time.Second
	} else if head != "" && s.Val.Head != "" && head != s.Val.Head {
		ttl = 5 * time.Second
	}
	if s.Loading || !s.At.IsZero() && time.Since(s.At) < h.patient(s.Err, ttl) {
		return nil
	}
	s.Loading = true
	return h.filePage(s, Files{}, ref, n, 1, s.Known)
}

// filePage reads one page and then the next. The first time, each page is shown as it
// comes. Again, the old diff stays until the new one is whole, so nobody loses their place.
func (h *Hub) filePage(s *Slot[Files], sofar Files, ref forge.Ref, n, page int, again bool) tea.Cmd {
	gen, f := h.gen, h.forge
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		p, err := f.Files(ctx, ref, n, page)
		return loaded{gen, func() tea.Cmd {
			s.Err, s.At = err, time.Now()
			if err != nil {
				s.Loading, s.Val.More = false, false
				return nil
			}
			if sofar.Head == "" {
				sofar.Head = p.Head
			} else if p.Head != "" && p.Head != sofar.Head { // somebody pushed between two pages
				s.Loading = false
				if !again {
					s.Val.Head = sofar.Head
				}
				return nil
			}
			sofar.List, sofar.More = append(sofar.List, p.Files...), p.Next > 0
			s.Loading = sofar.More
			if !again || !sofar.More {
				s.Val, s.Known = sofar, true
			}
			if sofar.More {
				return h.filePage(s, sofar, ref, n, p.Next, again)
			}
			return nil
		}}
	}
}

// Issues is a list of issues.
func (h *Hub) Issues(ref forge.Ref, f port.PullFilter) *Slot[[]forge.Issue] {
	return slot(h.issues, listKey{ref, f})
}

// WantIssues reads a list of issues.
func (h *Hub) WantIssues(ref forge.Ref, f port.PullFilter) tea.Cmd {
	return want(h, h.Issues(ref, f), time.Minute, func(ctx context.Context, a port.Forge) ([]forge.Issue, error) { return a.Issues(ctx, ref, f) })
}

// Issue is one issue with its comments.
func (h *Hub) Issue(ref forge.Ref, n int) *Slot[forge.Issue] { return slot(h.issue, pullKey{ref, n}) }

// WantIssue reads one issue.
func (h *Hub) WantIssue(ref forge.Ref, n int) tea.Cmd {
	return want(h, h.Issue(ref, n), 30*time.Second, func(ctx context.Context, a port.Forge) (forge.Issue, error) { return a.Issue(ctx, ref, n) })
}

// Runs is the latest workflow runs.
func (h *Hub) Runs(ref forge.Ref) *Slot[[]forge.Run] { return slot(h.runs, ref) }

// WantRuns reads the workflow runs, more often while one of them is going.
func (h *Hub) WantRuns(ref forge.Ref) tea.Cmd {
	s := h.Runs(ref)
	ttl := 45 * time.Second
	for _, r := range s.Val {
		if r.State.Live() {
			ttl = 12 * time.Second
		}
	}
	return want(h, s, ttl, func(ctx context.Context, a port.Forge) ([]forge.Run, error) { return a.Runs(ctx, ref) })
}

// Jobs is the jobs of a run.
func (h *Hub) Jobs(ref forge.Ref, run int64) *Slot[[]forge.Job] {
	return slot(h.jobs, runKey{ref, run})
}

// WantJobs reads the jobs of a run, more often while one of them is going.
func (h *Hub) WantJobs(ref forge.Ref, run int64) tea.Cmd {
	s := h.Jobs(ref, run)
	ttl := 2 * time.Minute
	if len(s.Val) == 0 || slices.ContainsFunc(s.Val, func(j forge.Job) bool { return j.State.Live() }) {
		ttl = 12 * time.Second
	}
	return want(h, s, ttl, func(ctx context.Context, a port.Forge) ([]forge.Job, error) { return a.Jobs(ctx, ref, run) })
}

// Log is what a job has printed.
func (h *Hub) Log(ref forge.Ref, job int64) *Slot[forge.Log] { return slot(h.logs, runKey{ref, job}) }

// WantLog reads the log of a job that has ended. It never changes after that.
func (h *Hub) WantLog(ref forge.Ref, job int64) tea.Cmd {
	if _, ok := h.logs[runKey{ref, job}]; !ok && len(h.logs) >= 8 { // they are large
		clear(h.logs)
	}
	s, ttl := h.Log(ref, job), 24*time.Hour
	if s.Err != nil {
		ttl = 30 * time.Second
	}
	return want(h, s, ttl, func(ctx context.Context, a port.Forge) (forge.Log, error) { return a.Log(ctx, ref, job) })
}

// Refresh makes everything about a repository count as old. Values stay visible.
func (h *Hub) Refresh(ref forge.Ref) {
	h.inbox.At = time.Time{}
	old(h.repo, func(k forge.Ref) bool { return k == ref })
	old(h.pulls, func(k listKey) bool { return k.ref == ref })
	old(h.pull, func(k pullKey) bool { return k.ref == ref })
	old(h.files, func(k pullKey) bool { return k.ref == ref })
	old(h.issues, func(k listKey) bool { return k.ref == ref })
	old(h.issue, func(k pullKey) bool { return k.ref == ref })
	old(h.merged, func(k forge.Ref) bool { return k == ref })
	old(h.runs, func(k forge.Ref) bool { return k == ref })
	old(h.jobs, func(k runKey) bool { return k.ref == ref })
}

func old[K comparable, T any](m map[K]*Slot[T], match func(K) bool) {
	for k, s := range m {
		if match(k) {
			s.At = time.Time{}
		}
	}
}

// ErrAccount says that somebody else is signed in than when the question was asked.
var ErrAccount = errors.New("nothing was sent: the account has changed since the question was asked")

// Account changes whenever somebody signs in or out.
func (h *Hub) Account() int { return h.gen }

// Write changes something on GitHub. Make it for the question that the user answers, and
// run it only after a yes: it belongs to the account of the moment when it was made, and
// does nothing if that has changed. done runs with the result, on the UI's goroutine.
func (h *Hub) Write(ref forge.Ref, do func(context.Context, port.ForgeWriter) error, done func(error) tea.Cmd) tea.Cmd {
	gen, f := h.gen, h.forge
	send := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		err := do(ctx, f)
		return written{func() tea.Cmd {
			if gen == h.gen && (err == nil || errors.Is(err, port.ErrNoAnswer)) {
				h.Refresh(ref)
			}
			return done(err)
		}}
	}
	return func() tea.Msg {
		return written{func() tea.Cmd {
			if gen != h.gen {
				return done(ErrAccount)
			}
			return send
		}}
	}
}
