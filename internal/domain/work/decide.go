package work

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
)

// Kinds of decisions. There is at most one of each for a repository, however many pull
// requests it is about.
const (
	broken = 1 // the default branch fails
	ready  = 2 // everything is done but the merge
	asked  = 3 // the repository wants a review first
	stuck  = 4 // checks fail, conflicts, or changes that were asked for
)

// keys start the numbers of a repository's decisions.
var keys = map[stack.RepoID]string{
	stack.Hairy: "HC", stack.Lean: "LEAN", stack.VM: "VM", stack.Blockifier: "BLK", stack.SNOS: "SNOS", stack.Persevere: "PRS", stack.Jezero: "JEZ",
}

// Teams has one for each repository with decisions.
func (f *Facts) Teams() []*brief.Team {
	out := make([]*brief.Team, 0, len(f.Repos))
	for i := range f.Repos {
		id := f.Repos[i].ID
		out = append(out, &brief.Team{ID: brief.TeamID(id), Key: keys[id], Name: string(id), Repos: []stack.RepoID{id}, Agents: len(f.Repos[i].Open)})
	}
	return out
}

// Briefs lists the decisions that wait: what fails for everybody first, then what only
// needs a yes, then what needs work.
func (f *Facts) Briefs() []*brief.Brief {
	var out []*brief.Brief
	for kind := broken; kind <= stuck; kind++ {
		for i := range f.Repos {
			if b := f.brief(&f.Repos[i], kind); b != nil {
				// The place in the stack, and not among those that are known: the number must
				// not change when another repository appears.
				place := slices.IndexFunc(stack.Repos, func(r stack.Repo) bool { return r.ID == f.Repos[i].ID })
				b.ID, b.Team = kind*10+place, brief.TeamID(f.Repos[i].ID)
				for _, q := range b.Requests {
					q.Brief = b.ID
				}
				out = append(out, b)
			}
		}
	}
	return out
}

func (f *Facts) brief(r *Repo, kind int) *brief.Brief {
	if kind == broken {
		return f.broken(r)
	}
	var ps []forge.Pull
	for _, p := range r.Open {
		if f.sort(&p) == kind {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return nil
	}
	marks := map[int]bench.Standing{} // by pull request
	for _, b := range bench.Standings(bench.Headline(r.Series)) {
		for i := range ps {
			if b.Of(&ps[i]) {
				marks[ps[i].Number] = b
			}
		}
	}
	b := &brief.Brief{Stakes: brief.Easy, At: f.at(ps[0].UpdatedAt), Station: r.Stations[ps[0].Number]}
	for _, p := range ps {
		b.Requests = append(b.Requests, &brief.Request{
			ID: key(string(r.ID), "pull", strconv.Itoa(p.Number)), From: swarm.AgentID(fmt.Sprintf("#%d", p.Number)), Team: brief.TeamID(r.ID), Body: say(&p, marks), At: f.at(p.UpdatedAt),
			Ref: r.Ref, Pull: p.Number,
		})
	}
	switch kind {
	case ready:
		merge(b, r, ps, marks)
	case asked:
		review(b, r, ps)
	default:
		unblock(b, r, ps)
	}
	b.Options = append(b.Options, brief.Option{Name: "Not now", Then: "It comes back as soon as something about it changes.", Do: brief.Act{Deed: brief.Later}})
	return b
}

// sort says which decision a pull request belongs to, or 0 if it goes on by itself.
func (f *Facts) sort(p *forge.Pull) int {
	switch {
	case p.State != forge.Open && p.State != forge.Draft:
		return 0
	case p.State == forge.Draft && f.Now.Sub(p.UpdatedAt) < 24*time.Hour:
		return 0 // a draft that somebody is at may fail
	case p.Conflicts || p.CI == forge.Failed || p.Review == forge.ChangesRequested:
		return stuck
	case p.State == forge.Draft || p.CI.Live() || p.CI != forge.Passed:
		return 0 // somebody still works on it, or nothing shows that it works
	case p.Review == forge.ReviewNeeded:
		return asked
	}
	return ready
}

func say(p *forge.Pull, marks map[int]bench.Standing) string {
	_, _, state := place(p)
	out := fmt.Sprintf("%s. %s, by %s, %s", strings.TrimRight(p.Title, "."), strings.ToLower(state), p.Author, size(p))
	if m, ok := marks[p.Number]; ok {
		out += ", " + speed(p, m)
	}
	return out
}

func size(p *forge.Pull) string {
	return fmt.Sprintf("+%d −%d in %s", p.Additions, p.Deletions, count(p.ChangedFiles, "file"))
}

func speed(p *forge.Pull, m bench.Standing) string {
	out := fmt.Sprintf("benchmarks %+.1f%% (%d better, %d worse)", m.Mean*100, m.Faster, m.Slower)
	if m.SHA != p.HeadSHA {
		out += fmt.Sprintf(" at an older commit, %.7s", m.SHA)
	}
	return out
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func numbers(ps []forge.Pull) string {
	all := make([]string, len(ps))
	for i, p := range ps {
		all[i] = fmt.Sprintf("#%d", p.Number)
	}
	if len(all) > 4 {
		return strings.Join(all[:3], ", ") + fmt.Sprintf(" and %d more", len(all)-3)
	}
	return strings.Join(all, ", ")
}

// into names the pull requests with the branches that they go to.
func into(ps []forge.Pull) string {
	var bases []string
	by := map[string][]forge.Pull{}
	for _, p := range ps {
		if by[p.Base] == nil {
			bases = append(bases, p.Base)
		}
		by[p.Base] = append(by[p.Base], p)
	}
	for i, b := range bases {
		bases[i] = numbers(by[b]) + " into " + b
	}
	return strings.Join(bases, ", and ")
}

const (
	large  = 1000  // changed lines that nobody should merge unread
	slower = -0.01 // a mean change of the benchmarks that needs a look
)

// merge recommends to merge what a person has approved and nothing speaks against, and to
// look at the rest.
func merge(b *brief.Brief, r *Repo, ps []forge.Pull, marks map[int]bench.Standing) {
	b.Stakes = brief.Costly
	b.Question = fmt.Sprintf("Merge %s in %s?", count(len(ps), "finished pull request"), r.ID)
	var against []string
	unread, first := 0, ps[0]
	doubt := func(p forge.Pull, why string) {
		if len(against) == 0 {
			first = p
		}
		against = append(against, fmt.Sprintf("#%d %s.", p.Number, why))
	}
	for _, p := range ps {
		if p.Review != forge.Approved {
			unread++
		}
		if m, ok := marks[p.Number]; ok && m.Mean < slower {
			doubt(p, "makes the "+speed(&p, m))
		}
		if n := p.Additions + p.Deletions; n > large && p.Review != forge.Approved {
			doubt(p, fmt.Sprintf("changes %d lines, and nobody has approved it", n))
		}
	}
	one := "Merges " + into(ps) + ". A pull request that got new commits in the meantime is left alone."
	b.Options = []brief.Option{
		{Name: "Merge " + count(len(ps), "pull request"), Then: one, Do: brief.Act{Deed: brief.Merge, Pulls: slices.Clone(ps)}},
		{Name: fmt.Sprintf("Read #%d first", first.Number), Then: "Opens it here, with its diff, checks and comments.", Do: brief.Act{Deed: brief.Open, Pulls: []forge.Pull{first}}},
		{Name: fmt.Sprintf("Have an agent review #%d", first.Number), Then: "A real agent reads it and tells you what it finds. It posts nothing. You see the model and the text first.", Do: brief.Act{Deed: brief.Hand, Pulls: []forge.Pull{first}}},
	}
	facts := "All checks pass and nothing conflicts."
	if unclear := slices.DeleteFunc(slices.Clone(ps), func(p forge.Pull) bool { return !p.Unclear }); len(unclear) > 0 {
		facts = "All checks pass. GitHub is still working out whether " + numbers(unclear) + " conflicts, and merges nothing that does."
	}
	switch {
	case len(against) > 0:
		b.Advice = 1
		b.Why = facts + " But there is something to look at first, see below."
	case unread > 0:
		b.Advice = 1
		b.Why = fmt.Sprintf("%s But %d of %d have no approval, and passing checks don't say that a change is wanted.", facts, unread, len(ps))
	default:
		b.Why = facts + " All of them are approved."
	}
	b.Against = strings.Join(against, " ")
	if b.Against == "" {
		b.Against = "Checks only find what they look for. A merge can be reverted, but others may build on it by then."
	}
}

func review(b *brief.Brief, r *Repo, ps []forge.Pull) {
	oldest := slices.MinFunc(ps, func(a, b forge.Pull) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
	b.Question = fmt.Sprintf("Who reviews %s in %s?", count(len(ps), "finished pull request"), r.ID)
	b.Options = []brief.Option{
		{Name: fmt.Sprintf("Have an agent read #%d first", oldest.Number), Then: "A real agent looks for mistakes and missing tests, and tells you. It posts nothing. The approval stays with a person.", Do: brief.Act{Deed: brief.Hand, Pulls: []forge.Pull{oldest}}},
		{Name: fmt.Sprintf("Read #%d yourself", oldest.Number), Then: "Opens it here. You can approve it there.", Do: brief.Act{Deed: brief.Open, Pulls: []forge.Pull{oldest}}},
	}
	b.Why = fmt.Sprintf("The checks pass, and the repository wants an approval before a merge. #%d has waited longest.", oldest.Number)
	b.Against = "An agent costs what its model costs, and somebody still has to approve."
}

func unblock(b *brief.Brief, r *Repo, ps []forge.Pull) {
	fails, conflicts, changes := 0, 0, 0
	for i := range ps {
		switch p := &ps[i]; {
		case p.Conflicts:
			conflicts++
		case p.CI == forge.Failed:
			fails++
		default:
			changes++
		}
	}
	var what []string
	for _, x := range []struct {
		n    int
		word string
	}{{fails, "with failing checks"}, {conflicts, "with conflicts"}, {changes, "with changes asked for"}} {
		if x.n > 0 {
			what = append(what, fmt.Sprintf("%d %s", x.n, x.word))
		}
	}
	p := ps[0] // the latest: somebody cares about it now
	b.Question = fmt.Sprintf("Put an agent on %s in %s?", count(len(ps), "stuck pull request"), r.ID)
	b.Options = []brief.Option{
		{Name: fmt.Sprintf("Start with #%d", p.Number), Then: "A real agent looks into it on its branch, and doesn't push. You see the model and the text first.", Do: brief.Act{Deed: brief.Hand, Pulls: []forge.Pull{p}}},
		{Name: fmt.Sprintf("Look at #%d yourself", p.Number), Then: "Opens it here, with the checks that fail and their logs.", Do: brief.Act{Deed: brief.Open, Pulls: []forge.Pull{p}}},
	}
	b.Why = strings.Join(what, ", ") + ". None of them goes on by itself. #" + strconv.Itoa(p.Number) + " changed last."
	b.Against = "Their authors may be on it already. An agent costs what its model costs."
}

// tests are the events after which a run says something about the branch itself. Dependabot
// and Pages, for example, run as "dynamic" and only happen to name the default branch.
var tests = map[string]bool{"push": true, "schedule": true, "workflow_dispatch": true, "merge_group": true, "workflow_run": true}

// broken looks at the newest finished run of each workflow on the default branch.
func (f *Facts) broken(r *Repo) *brief.Brief {
	main := r.Standing.DefaultBranch
	if main == "" {
		return nil
	}
	seen := map[string]bool{}
	var bad []forge.Run
	for _, x := range r.Runs { // the latest first
		if x.Branch != main || !tests[x.Event] || x.State.Live() || seen[x.Workflow] {
			continue
		}
		seen[x.Workflow] = true
		if x.State == forge.Failed && f.Now.Sub(x.UpdatedAt) < 14*24*time.Hour {
			bad = append(bad, x)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	x := bad[0]
	b := &brief.Brief{Stakes: brief.Easy, At: f.at(x.UpdatedAt), Question: fmt.Sprintf("%s fails on %s. Look into it?", r.ID, main)}
	for _, x := range bad {
		b.Requests = append(b.Requests, &brief.Request{
			ID: key(string(r.ID), "run", x.Workflow), From: swarm.AgentID(x.Workflow), Team: brief.TeamID(r.ID), At: f.at(x.UpdatedAt), Ref: r.Ref, Body: fmt.Sprintf("failed at %.7s: %s", x.SHA, x.Title),
		})
	}
	b.Options = []brief.Option{
		{Name: "Open the log", Then: "Shows " + x.Workflow + " at its first error. From there an agent can take over.", Do: brief.Act{Deed: brief.Open, Run: x}},
		{Name: "Run the failed jobs again", Then: "Tells a passing fault of a machine from a real one.", Do: brief.Act{Deed: brief.Rerun, Run: x}},
		{Name: "Not now", Then: "It comes back as soon as something about it changes.", Do: brief.Act{Deed: brief.Later}},
	}
	b.Why = "The newest run of " + x.Workflow + " on " + main + " failed. Until it passes, nobody can tell whether their own change is right."
	b.Against = "If somebody is on it already, this is work done twice."
	return b
}

// Print is what a decision rests on, in short. As long as it stays the same, an answer
// holds.
func Print(b *brief.Brief) string {
	var w strings.Builder
	fmt.Fprint(&w, b.Question)
	for _, o := range b.Options {
		for _, p := range o.Do.Pulls {
			fmt.Fprintf(&w, " %d@%s", p.Number, p.HeadSHA)
		}
		fmt.Fprint(&w, " ", o.Do.Run.ID)
	}
	for _, q := range b.Requests {
		fmt.Fprint(&w, " ", q.Body)
	}
	return w.String()
}
