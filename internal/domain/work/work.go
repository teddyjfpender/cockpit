// Package work reads the state of the stack out of facts: what is being worked on, how far
// it is, and which decisions wait for the person.
//
// Contract: rules only. Nothing here is guessed or made up. What a fact does not say stays
// empty, and every recommendation names the facts it rests on.
package work

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
)

// Repo is what is known about one repository.
type Repo struct {
	ID       stack.RepoID
	Ref      forge.Ref
	Known    bool         // the open pull requests have been read
	Standing forge.Repo   // zero until it has been read
	Open     []forge.Pull // the open pull requests, the latest first
	Latest   []forge.Pull // of any state
	Runs     []forge.Run  // of CI, the latest first
	Series   []*bench.Series
	Merged   []int          // on each of the last days, today last; empty if unknown
	Stations map[int]string // where on the map a pull request works, as far as known
}

// Facts is all that the rules look at.
type Facts struct {
	Now   time.Time
	Since time.Time // what clocks count from
	Repos []Repo
	Runs  []model.Run // real agents on this computer
}

func (f *Facts) at(t time.Time) time.Duration { return max(0, t.Sub(f.Since)) }

// Name is how people refer to a pull request of the stack.
func Name(id stack.RepoID, number int) string { return fmt.Sprintf("%s#%d", id, number) }

// Agents lists all the work that is under way: open pull requests, and the runs of agents
// on this computer.
func (f *Facts) Agents() []*swarm.Agent {
	var out []*swarm.Agent
	for i := range f.Runs {
		r := &f.Runs[i]
		if r.Archived || r.Parent != "" || r.State == model.Idle && f.Now.Sub(r.Changed) > 24*time.Hour {
			continue
		}
		a := &swarm.Agent{
			ID: swarm.AgentID("run " + r.ID[max(0, len(r.ID)-5):]), Role: r.Agent, Repo: f.repoOf(r.Dir), Provider: r.Model.Provider, Model: r.Model.String(),
			Host: "this computer", Since: f.at(r.Changed), Stage: swarm.Patch, Task: r.Title, Branch: r.Dir, Tokens: r.In + r.Out, Cost: r.Cost, Run: r.ID, State: r.State.String(),
		}
		switch r.State {
		case model.Working, model.Retrying:
			a.Activity = swarm.Editing
		case model.Failed:
			a.Activity = swarm.Blocked
		case model.Idle:
			a.Activity = swarm.Waiting
		}
		out = append(out, a)
	}
	for i := range f.Repos {
		r := &f.Repos[i]
		for k := range r.Open {
			p := &r.Open[k]
			act, stage, state := place(p)
			out = append(out, &swarm.Agent{
				ID: swarm.AgentID(Name(r.ID, p.Number)), Role: p.Author, Repo: r.ID, Host: "GitHub", Station: r.Stations[p.Number], Activity: act,
				Since: f.at(p.UpdatedAt), Stage: stage, Task: p.Title, Branch: p.Head, Ref: r.Ref, Pull: p.Number, State: state,
			})
		}
	}
	return out
}

func (f *Facts) repoOf(dir string) stack.RepoID {
	for i := range f.Repos {
		if r := &f.Repos[i]; r.Ref.Name != "" && len(dir) > len(r.Ref.Name) && dir[len(dir)-len(r.Ref.Name)-1:] == "/"+r.Ref.Name {
			return r.ID
		}
	}
	return ""
}

// place says how far a pull request is, and in what state.
func place(p *forge.Pull) (swarm.Activity, swarm.Stage, string) {
	switch {
	case p.Conflicts:
		return swarm.Blocked, swarm.Patch, "CONFLICTS"
	case p.CI == forge.Failed:
		return swarm.Blocked, swarm.Prove, "CHECKS FAIL"
	case p.CI.Live():
		return swarm.Testing, swarm.Prove, "CHECKS RUN"
	case p.State == forge.Draft:
		return swarm.Editing, swarm.Patch, "DRAFT"
	case p.Review == forge.ChangesRequested:
		return swarm.Blocked, swarm.Judge, "CHANGES ASKED"
	case p.Review == forge.ReviewNeeded:
		return swarm.Reviewing, swarm.Judge, "REVIEW NEEDED"
	case p.CI == forge.Passed:
		return swarm.Waiting, swarm.Merge, "READY"
	}
	word := map[forge.State]string{forge.Unread: "CHECKS NOT READ", forge.Cancelled: "CHECKS CANCELLED", forge.Skipped: "CHECKS SKIPPED"}[p.CI]
	return swarm.Waiting, swarm.Judge, cmp.Or(word, "NO CHECKS")
}

// Loop sums up where the work stands.
func (f *Facts) Loop() swarm.Loop {
	l := swarm.Loop{Speedup: 1}
	unknown := false
	logs, n := 0.0, 0
	for i := range f.Repos {
		r := &f.Repos[i]
		l.Open += len(r.Open)
		l.More = l.More || len(r.Open) >= forge.PullsMax || !r.Known
		l.Counts[swarm.Hypothesis] += r.Standing.OpenIssues
		measured := map[string]bool{}
		for _, x := range r.Series {
			for _, p := range x.Points {
				measured[p.Branch] = true
			}
			if main, ok := x.Accepted(); ok && x.Relative && main.Value > 0 {
				logs += math.Log(main.Value)
				n++
			}
		}
		for k := range r.Open {
			_, stage, _ := place(&r.Open[k])
			l.Counts[stage]++
			if measured[r.Open[k].Head] {
				l.Counts[swarm.Measure]++
			}
		}
		if len(r.Merged) != len(l.Days) {
			unknown = true
			continue
		}
		for d, n := range r.Merged {
			l.Days[d] += float64(n)
			if d >= len(l.Days)-7 {
				l.Merged += n
			}
		}
	}
	l.Unsure = unknown
	if n > 0 {
		l.Rust = math.Exp(logs / float64(n))
	}
	// The stage where most of the work is stuck: that is where a decision helps most.
	for s := swarm.Patch; s < swarm.Stages; s++ {
		if l.Stage < swarm.Patch || l.Counts[s] > l.Counts[l.Stage] {
			l.Stage = s
		}
	}
	return l
}

// News lists what has happened, oldest first: pull requests that came and went, and runs of
// CI on the default branch that failed.
func (f *Facts) News() []*board.Message {
	type entry struct {
		at time.Time
		m  board.Message
	}
	var all []entry
	for i := range f.Repos {
		r := &f.Repos[i]
		for k := range r.Latest {
			p := &r.Latest[k]
			m := board.Message{Channel: string(r.ID), From: p.Author, Ref: r.Ref, Pull: p.Number}
			m.Kind, m.Body = board.Claim, fmt.Sprintf("#%d %s", p.Number, p.Title)
			all = append(all, entry{p.CreatedAt, m})
			switch p.State {
			case forge.Merged:
				m.Kind, m.Body = board.Merge, fmt.Sprintf("#%d %s", p.Number, p.Title)
				all = append(all, entry{p.EndedAt, m})
			case forge.Closed:
				m.Kind, m.Body = board.Note, fmt.Sprintf("#%d %s", p.Number, p.Title)
				all = append(all, entry{p.EndedAt, m})
			case forge.Open, forge.Draft:
			}
		}
		for _, x := range r.Runs {
			if x.State != forge.Failed || !tests[x.Event] || r.Standing.DefaultBranch == "" || x.Branch != r.Standing.DefaultBranch {
				continue
			}
			all = append(all, entry{x.UpdatedAt, board.Message{
				Kind: board.Alert, Channel: string(r.ID), From: x.Workflow, Ref: r.Ref, Run: x.ID, Body: fmt.Sprintf("%s at %.7s: %s", x.Branch, x.SHA, x.Title),
			}})
		}
	}
	slices.SortStableFunc(all, func(a, b entry) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.m.Channel, b.m.Channel), cmp.Compare(a.m.Body, b.m.Body))
	})
	all = all[max(0, len(all)-120):]
	out := make([]*board.Message, len(all))
	for i := range all {
		m := all[i].m
		m.At = f.at(all[i].at)
		m.ID = key(m.Channel, m.Kind.String(), strconv.FormatInt(m.Run, 10), m.Body)
		out[i] = &m
	}
	return out
}

// key makes a number that stays the same for as long as the parts do.
func key(parts ...string) int {
	h := uint32(2166136261)
	for _, p := range parts {
		for i := range len(p) {
			h = (h ^ uint32(p[i])) * 16777619
		}
		h *= 16777619 // so that where one part ends counts too
	}
	return int(h>>1) + 1
}
