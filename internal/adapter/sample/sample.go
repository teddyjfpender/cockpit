// Package sample implements port.Forge with made-up repositories, so that every GitHub
// view can be tried before signing in. It never touches the network.
package sample

import (
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
)

//go:embed data
var data embed.FS

// owner stands in for the account of the sample repositories.
const owner = "sample"

// errReadOnly answers every attempt to change a sample.
var errReadOnly = errors.New("this is sample data: sign in to GitHub to do that")

// Forge is the sample code host.
type Forge struct {
	pulls []sampled
	start time.Time
}

type sampled struct {
	pull  forge.PullDetail
	files []diff.File
}

var _ port.Forge = (*Forge)(nil)

// New reads the embedded samples.
func New() (*Forge, error) {
	f := &Forge{start: time.Now()}
	es, err := data.ReadDir("data")
	if err != nil {
		return nil, fmt.Errorf("list samples: %w", err)
	}
	for _, e := range es {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok {
			continue
		}
		s, err := f.read(name)
		if err != nil {
			return nil, fmt.Errorf("sample %s: %w", name, err)
		}
		f.pulls = append(f.pulls, s)
	}
	slices.SortFunc(f.pulls, func(a, b sampled) int { return b.pull.UpdatedAt.Compare(a.pull.UpdatedAt) })
	return f, nil
}

func (f *Forge) read(name string) (sampled, error) {
	md, err := data.ReadFile("data/" + name + ".md")
	if err != nil {
		return sampled{}, fmt.Errorf("read its text: %w", err)
	}
	patch, err := data.ReadFile("data/" + name + ".patch")
	if err != nil {
		return sampled{}, fmt.Errorf("read its patch: %w", err)
	}
	head, body, _ := strings.Cut(string(md), "\n")
	var h struct {
		Repo, Title, Author, State, Base, Head, Review, CI string
		Number, Hours                                      int
		Labels                                             []string
	}
	if err := json.Unmarshal([]byte(head), &h); err != nil {
		return sampled{}, fmt.Errorf("read its heading: %w", err)
	}
	files := diff.Parse(string(patch))
	at := f.start.Add(-time.Duration(h.Hours) * time.Hour)
	p := forge.Pull{
		Ref: Ref(stack.RepoID(h.Repo)), Number: h.Number, Title: h.Title, Author: h.Author, Body: strings.TrimSpace(body),
		Base: h.Base, Head: h.Head, HeadSHA: sha(h.Number * 7919), ChangedFiles: len(files), Comments: 2,
		CreatedAt: at.Add(-7 * time.Hour), UpdatedAt: at,
		State:  map[string]forge.PullState{"open": forge.Open, "draft": forge.Draft, "merged": forge.Merged}[h.State],
		Review: map[string]forge.Verdict{"approved": forge.Approved, "changes": forge.ChangesRequested, "needed": forge.ReviewNeeded}[h.Review],
		CI:     map[string]forge.State{"passed": forge.Passed, "failed": forge.Failed, "running": forge.Running, "queued": forge.Queued}[h.CI],
	}
	if p.State == forge.Merged {
		p.EndedAt = at
	}
	for _, x := range files {
		p.Additions += x.Additions
		p.Deletions += x.Deletions
	}
	for _, l := range h.Labels {
		n, c, _ := strings.Cut(l, ":")
		v, err := strconv.ParseUint(c, 16, 24)
		if err != nil {
			return sampled{}, fmt.Errorf("read a label: %w", err)
		}
		p.Labels = append(p.Labels, forge.Label{Name: n, Color: uint32(v)})
	}
	d := detail(p)
	d.Threads = threads(files, p)
	d.ThreadCount = len(d.Threads)
	return sampled{pull: d, files: files}, nil
}

func detail(p forge.Pull) forge.PullDetail {
	d := forge.PullDetail{Pull: p}
	last := func(s forge.State) forge.State { // only the last check decides the outcome
		if p.CI == forge.Queued {
			return forge.Queued
		}
		return s
	}
	d.Checks = []forge.Check{
		{Name: "format and lint", Workflow: "quality", State: last(forge.Passed), Took: 41 * time.Second},
		{Name: "unit tests", Workflow: "quality", State: last(forge.Passed), Took: 3*time.Minute + 12*time.Second},
		{Name: "receipts against Rust", Workflow: "conformance", State: last(forge.Passed), Took: 11*time.Minute + 5*time.Second},
		{Name: "proof build", Workflow: "proofs", State: p.CI, Took: 6 * time.Minute},
	}
	d.Commits = []forge.Commit{
		{SHA: p.HeadSHA, Subject: p.Title, Author: p.Author, At: p.UpdatedAt},
		{SHA: sha(p.Number * 104729), Subject: "Add the test that fails without it", Author: p.Author, At: p.CreatedAt},
	}
	if p.CI == forge.Failed {
		d.Checks[3].Run, d.Checks[3].Job = 4, 41 // the fourth run has failed too
	}
	d.CheckCount, d.CommitCount = len(d.Checks), len(d.Commits)
	if p.Review == forge.Approved || p.Review == forge.ChangesRequested {
		body := "Read it twice. The invariant holds and the test would have caught the old bug."
		if p.Review == forge.ChangesRequested {
			body = "Refusing version 14 is right, but the error has to say how to finish on the old version first."
		}
		d.Reviews = []forge.Review{{Author: "novarupta", Verdict: p.Review, Body: body, At: p.UpdatedAt.Add(-time.Hour)}}
	}
	d.Comments = []forge.Comment{
		{Author: "kukaklek", Body: "Reproduced the numbers on `judge-01`: 20 paired runs, same machine, same commit.", At: p.UpdatedAt.Add(-3 * time.Hour)},
		{Author: p.Author, Body: "Rebased. The only conflict was in the test list.", At: p.UpdatedAt.Add(-30 * time.Minute)},
	}
	return d
}

// sha makes up a commit ID.
func sha(n int) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte{byte(n), byte(n >> 8), byte(n >> 16)}))[:40]
}

// Ref names the sample of a repository of the stack.
func Ref(id stack.RepoID) forge.Ref { return forge.Ref{Owner: owner, Name: string(id)} }

// Live is false: nothing here is real.
func (f *Forge) Live() bool { return false }

// Quota is empty, because samples cost nothing.
func (f *Forge) Quota() forge.Quota { return forge.Quota{} }

// Viewer is nobody.
func (f *Forge) Viewer(context.Context) (forge.User, error) {
	return forge.User{}, port.ErrSignedOut
}

// Repos lists the stack.
func (f *Forge) Repos(ctx context.Context) ([]forge.Repo, error) {
	out := make([]forge.Repo, 0, len(stack.Repos))
	for _, r := range stack.Repos {
		x, err := f.Repo(ctx, Ref(r.ID))
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// Repo describes one repository of the stack. Any owner will do.
func (f *Forge) Repo(_ context.Context, ref forge.Ref) (forge.Repo, error) {
	i := slices.IndexFunc(stack.Repos, func(r stack.Repo) bool { return string(r.ID) == ref.Name })
	if i < 0 {
		return forge.Repo{}, port.ErrNotFound
	}
	r := stack.Repos[i]
	out := forge.Repo{
		Ref: ref, Description: r.Promise, Language: r.Language, DefaultBranch: "main", Stars: 12 + 31*i,
		PushedAt: f.start.Add(-time.Duration(i*37+4) * time.Minute), OpenIssues: len(issues),
		Head: forge.Commit{SHA: sha((i + 3) * 15485863), Subject: "Merge the last change of the night", Author: "merge-queue", At: f.start.Add(-time.Duration(i*37+4) * time.Minute)},
		CI:   []forge.State{forge.Passed, forge.Passed, forge.Running, forge.Passed, forge.Queued, forge.Failed, forge.Passed}[i],
	}
	for _, p := range f.pulls {
		if p.pull.Ref.Name == ref.Name && p.pull.State <= forge.Draft {
			out.OpenPulls++
		}
	}
	return out, nil
}

// Pulls lists the samples of a repository.
func (f *Forge) Pulls(_ context.Context, ref forge.Ref, want port.PullFilter) ([]forge.Pull, error) {
	var out []forge.Pull
	for _, p := range f.pulls {
		open := p.pull.State <= forge.Draft
		if p.pull.Ref.Name == ref.Name && (want == port.AnyState || open == (want == port.OnlyOpen)) {
			out = append(out, p.pull.Pull)
		}
	}
	return out, nil
}

// Inbox pretends that the viewer has written some of the samples and reviews the others.
func (f *Forge) Inbox(ctx context.Context) (forge.Inbox, error) {
	var b forge.Inbox
	for i, p := range f.pulls {
		switch {
		case p.pull.State > forge.Draft:
		case p.pull.State == forge.Open && p.pull.Review == forge.ReviewNeeded && i%2 == 0:
			b.Review = append(b.Review, p.pull.Pull)
		default:
			b.Mine = append(b.Mine, p.pull.Pull)
		}
	}
	is, err := f.Issues(ctx, Ref(stack.Repos[0].ID), port.OnlyOpen)
	b.Issues = is[:min(len(is), 1)]
	return b, err
}

func (f *Forge) find(ref forge.Ref, n int) (sampled, error) {
	for _, p := range f.pulls {
		if p.pull.Ref.Name == ref.Name && p.pull.Number == n {
			return p, nil
		}
	}
	return sampled{}, port.ErrNotFound
}

// Pull reads one sample.
func (f *Forge) Pull(_ context.Context, ref forge.Ref, n int) (forge.PullDetail, error) {
	p, err := f.find(ref, n)
	return p.pull, err
}

// Files reads the diff of one sample.
func (f *Forge) Files(_ context.Context, ref forge.Ref, n, _ int) (port.FilePage, error) {
	p, err := f.find(ref, n)
	return port.FilePage{Files: p.files, Head: p.pull.HeadSHA}, err
}

var issues = []struct {
	title, body, author, label string
	color                      uint32
}{
	{"Two engines disagree on a blake step with a zero counter", "The reference allows it and the engine refuses it.\n\n```\nstep 48112  pc 0x3f1  blake2s_last\n```\n\nA trace is attached to the run.", "shuyak", "conformance", 0x00b7a8},
	{"Publish the numbers behind the speed chart", "The chart has no link to its data. Every number should name its machine, commit and command.", "otis", "docs", 0x6ea8fe},
	{"Say which gate a merge is waiting for", "The queue only says *waiting*.", "pelican", "swarm", 0xffd300},
}

// Issues lists the sample issues.
func (f *Forge) Issues(_ context.Context, ref forge.Ref, want port.PullFilter) ([]forge.Issue, error) {
	if want == port.OnlyClosed {
		return nil, nil
	}
	out := make([]forge.Issue, 0, len(issues))
	for i, x := range issues {
		at := f.start.Add(-time.Duration(i*29+5) * time.Hour)
		out = append(out, forge.Issue{
			Ref: ref, Number: 60 + i*7, Title: x.title, Body: x.body, Author: x.author, Open: true, Count: 1,
			Labels: []forge.Label{{Name: x.label, Color: x.color}}, CreatedAt: at.Add(-50 * time.Hour), UpdatedAt: at,
		})
	}
	return out, nil
}

// Issue reads one sample issue.
func (f *Forge) Issue(ctx context.Context, ref forge.Ref, n int) (forge.Issue, error) {
	all, _ := f.Issues(ctx, ref, port.AnyState)
	for _, x := range all {
		if x.Number == n {
			x.Comments = []forge.Comment{{Author: "berea", Body: "I can take this one.", At: x.UpdatedAt}}
			return x, nil
		}
	}
	return forge.Issue{}, port.ErrNotFound
}

// Runs lists made-up workflow runs.
func (f *Forge) Runs(_ context.Context, ref forge.Ref) ([]forge.Run, error) {
	flows := []string{"quality", "conformance", "proofs", "bench"}
	usual := []int{95, 340, 760, 520} // seconds
	size := 0
	for _, c := range ref.Name {
		size += int(c)
	}
	out := make([]forge.Run, 0, 40)
	for i := range 40 {
		k := (i + size) % 4
		took := time.Duration(usual[k]*(70+size%50+i+(i*i*37+size*i)%21)/100) * time.Second
		at := f.start.Add(-time.Duration(i*i*3+i*11+13) * time.Minute)
		r := forge.Run{
			Ref: ref, ID: int64(i + 1), Number: 900 - i, Workflow: flows[k], Title: "Merge the last change of the night", Branch: "main",
			Event: []string{"push", "pull_request", "schedule"}[i%3], Actor: "merge-queue", SHA: sha((i + 3) * 15485863),
			State: forge.Passed, StartedAt: at, UpdatedAt: at.Add(took),
		}
		switch {
		case i == 0:
			r.State = forge.Running
		case i%7 == 3:
			r.State = forge.Failed
		case i%11 == 5:
			r.State = forge.Cancelled
		}
		out = append(out, r)
	}
	return out, nil
}

// Jobs lists made-up jobs.
func (f *Forge) Jobs(ctx context.Context, ref forge.Ref, id int64) ([]forge.Job, error) {
	runs, _ := f.Runs(ctx, ref)
	i := slices.IndexFunc(runs, func(r forge.Run) bool { return r.ID == id })
	if i < 0 {
		return nil, port.ErrNotFound
	}
	r := runs[i]
	var out []forge.Job
	for k, name := range []string{"ubuntu-24.04", "macos-15", "sanitizers"} {
		j := forge.Job{ID: id*10 + int64(k), Name: name, State: forge.Passed, StartedAt: r.StartedAt, EndedAt: r.UpdatedAt.Add(-time.Duration(k*20) * time.Second)}
		if k == 1 {
			j.State = r.State
		}
		t := r.StartedAt
		for n, step := range []string{"Check out", "Set up tools", "Build", "Test", "Upload results"} {
			took := time.Duration(3+n*n*7+k*4) * time.Second
			st := forge.Passed
			if n == 3 {
				st = j.State
			} else if n > 3 && j.State != forge.Passed {
				st = forge.Skipped
			}
			j.Steps = append(j.Steps, forge.Step{Name: step, State: st, StartedAt: t, EndedAt: t.Add(took)})
			t = t.Add(took)
		}
		out = append(out, j)
	}
	slices.SortStableFunc(out, func(a, b forge.Job) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

// Comment refuses: samples can't change.
func (f *Forge) Comment(context.Context, forge.Ref, int, string) error { return errReadOnly }

// Review refuses: samples can't change.
func (f *Forge) Review(context.Context, forge.Ref, int, forge.Verdict, string, string) error {
	return errReadOnly
}

// Merge refuses: samples can't change.
func (f *Forge) Merge(context.Context, forge.Ref, int, string) error { return errReadOnly }

// RerunFailed refuses: samples can't change.
func (f *Forge) RerunFailed(context.Context, forge.Ref, int64) error { return errReadOnly }
