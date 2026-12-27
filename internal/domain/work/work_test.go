package work

import (
	"strings"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
)

var now = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

func facts(ps ...forge.Pull) *Facts {
	for i := range ps {
		p := &ps[i]
		p.Number, p.Base = i+1, "main"
		if p.UpdatedAt.IsZero() {
			p.UpdatedAt = now.Add(-48 * time.Hour)
		}
	}
	ref := forge.Ref{Owner: "o", Name: "cairo-vm-c"}
	return &Facts{Now: now, Since: now.AddDate(-1, 0, 0), Repos: []Repo{{ID: stack.VM, Ref: ref, Standing: forge.Repo{DefaultBranch: "main"}, Open: ps}}}
}

func only(t *testing.T, f *Facts) *brief.Brief {
	t.Helper()
	bs := f.Briefs()
	if len(bs) != 1 {
		t.Fatalf("%d decisions", len(bs))
	}
	return bs[0]
}

func TestOnlyWhatIsApprovedIsRecommendedForAMerge(t *testing.T) {
	good := forge.Pull{CI: forge.Passed, Review: forge.Approved, HeadSHA: "aaa"}
	b := only(t, facts(good, good))
	if do := b.Options[b.Advice].Do; do.Deed != brief.Merge || len(do.Pulls) != 2 || do.Pulls[0].HeadSHA != "aaa" {
		t.Errorf("approved work: advice %+v", do)
	}
	unread := forge.Pull{CI: forge.Passed}
	b = only(t, facts(good, unread))
	if do := b.Options[b.Advice].Do; do.Deed != brief.Open {
		t.Errorf("unread work: advice %+v", do)
	}
	if !strings.Contains(b.Why, "1 of 2 have no approval") {
		t.Errorf("why = %q", b.Why)
	}
}

func TestASlowerBranchIsNoRecommendation(t *testing.T) {
	f := facts(forge.Pull{CI: forge.Passed, Review: forge.Approved, Head: "slow"})
	f.Repos[0].Series = []*bench.Series{{Points: []bench.Point{{Value: 100, Main: true, Branch: "main"}, {Value: 110, Branch: "slow"}}}}
	b := only(t, f)
	if do := b.Options[b.Advice].Do; do.Deed == brief.Merge {
		t.Error("recommends to merge what makes the stack slower")
	}
	if !strings.Contains(b.Against, "-9.1%") && !strings.Contains(b.Against, "-10.0%") {
		t.Errorf("against = %q", b.Against)
	}
}

func TestWhatGoesOnByItselfNeedsNobody(t *testing.T) {
	fresh := now.Add(-time.Hour)
	f := facts(
		forge.Pull{State: forge.Draft, CI: forge.Failed, UpdatedAt: fresh}, forge.Pull{CI: forge.Running, Review: forge.Approved},
		forge.Pull{State: forge.Draft, CI: forge.Passed}, forge.Pull{CI: forge.NoChecks},
	)
	if bs := f.Briefs(); len(bs) != 0 {
		t.Errorf("asks %q", bs[0].Question)
	}
}

func TestEachPullRequestIsInOneDecision(t *testing.T) {
	f := facts(
		forge.Pull{CI: forge.Failed}, forge.Pull{CI: forge.Passed, Review: forge.ReviewNeeded}, forge.Pull{CI: forge.Passed, Conflicts: true},
		forge.Pull{CI: forge.Passed, Review: forge.ChangesRequested}, forge.Pull{CI: forge.Passed, Review: forge.Approved},
	)
	seen, ids := map[int]int{}, map[int]bool{}
	for _, b := range f.Briefs() {
		if ids[b.ID] {
			t.Errorf("two decisions with the number %d", b.ID)
		}
		ids[b.ID] = true
		for _, r := range b.Requests {
			seen[r.Pull]++
			if r.Brief != b.ID {
				t.Errorf("#%d points at decision %d, not %d", r.Pull, r.Brief, b.ID)
			}
		}
		if last := b.Options[len(b.Options)-1].Do.Deed; last != brief.Later {
			t.Errorf("%q can't be put off", b.Question)
		}
	}
	for n := 1; n <= 5; n++ {
		if seen[n] != 1 {
			t.Errorf("#%d is in %d decisions", n, seen[n])
		}
	}
}

func TestMainFailsOnlyWhenItsOwnTestsDo(t *testing.T) {
	f := facts()
	run := func(event string, st forge.State, ago time.Duration) forge.Run {
		return forge.Run{ID: int64(ago), Workflow: "ci", Branch: "main", Event: event, State: st, UpdatedAt: now.Add(-ago)}
	}
	f.Repos[0].Runs = []forge.Run{run("dynamic", forge.Failed, time.Hour), run("pull_request", forge.Failed, time.Hour)}
	if n := len(f.Briefs()); n != 0 {
		t.Error("a run that doesn't test main counts")
	}
	f.Repos[0].Runs = []forge.Run{run("push", forge.Passed, time.Hour), run("push", forge.Failed, 2*time.Hour)}
	if n := len(f.Briefs()); n != 0 {
		t.Error("an old failure counts after a pass")
	}
	f.Repos[0].Runs = []forge.Run{run("push", forge.Running, time.Minute), run("push", forge.Failed, 2*time.Hour)}
	if b := only(t, f); b.Options[0].Do.Run.ID == 0 {
		t.Error("no run to open")
	}
}

func TestAnAnswerHoldsUntilSomethingChanges(t *testing.T) {
	p := forge.Pull{CI: forge.Passed, Review: forge.Approved, HeadSHA: "a"}
	was := Print(only(t, facts(p)))
	if Print(only(t, facts(p))) != was {
		t.Error("the same facts give another print")
	}
	p.HeadSHA = "b"
	if Print(only(t, facts(p))) == was {
		t.Error("a new commit goes unnoticed")
	}
}

func TestTheLoopCountsWhatIsThere(t *testing.T) {
	f := facts(forge.Pull{CI: forge.Failed}, forge.Pull{State: forge.Draft}, forge.Pull{CI: forge.Passed})
	if l := f.Loop(); !l.Unsure || l.Merged != 0 || l.Open != 3 || l.Counts[swarm.Merge] != 1 || l.Rust != 0 {
		t.Errorf("loop = %+v", l)
	}
	f.Repos[0].Merged = make([]int, 14)
	f.Repos[0].Merged[13], f.Repos[0].Merged[2] = 4, 9
	if l := f.Loop(); l.Unsure || l.Merged != 4 || l.Days[2] != 9 {
		t.Errorf("loop = %+v", l)
	}
	f.Runs = []model.Run{{ID: "ses_12345678", Dir: "/w/cairo-vm-c", State: model.Working, Changed: now}, {ID: "old", State: model.Idle, Changed: now.AddDate(0, 0, -3)}}
	as := f.Agents()
	if len(as) != 4 || as[0].Repo != stack.VM || !as[0].Real() {
		t.Errorf("%d agents, the first %+v", len(as), as[0])
	}
}

func TestNewsIsInOrder(t *testing.T) {
	f := facts()
	f.Repos[0].Latest = []forge.Pull{
		{Number: 2, State: forge.Merged, CreatedAt: now.Add(-5 * time.Hour), EndedAt: now.Add(-time.Hour)},
		{Number: 1, State: forge.Closed, CreatedAt: now.Add(-9 * time.Hour), EndedAt: now.Add(-2 * time.Hour)},
	}
	var got []string
	ids := map[int]bool{}
	for _, m := range f.News() {
		got = append(got, m.Kind.String()+m.Body)
		if m.ID <= 0 || ids[m.ID] && m.Kind == 0 {
			t.Errorf("number %d", m.ID)
		}
		ids[m.ID] = true
	}
	if len(got) != 4 || len(ids) != 4 {
		t.Errorf("news = %q, %d numbers", got, len(ids))
	}
}

func TestADecisionKeepsItsNumber(t *testing.T) {
	good := forge.Pull{CI: forge.Passed, Review: forge.Approved}
	f := facts(good)
	was := only(t, f).ID
	f.Repos = append([]Repo{{ID: stack.Hairy, Ref: forge.Ref{Owner: "o", Name: "hairy-cairo"}}}, f.Repos...)
	if id := only(t, f).ID; id != was {
		t.Errorf("%d became %d when another repository appeared", was, id)
	}
}

func TestAForkIsNotMeasuredByItsBranchName(t *testing.T) {
	f := facts(forge.Pull{CI: forge.Passed, Review: forge.Approved, Head: "patch-1", HeadSHA: "new", Fork: true})
	f.Repos[0].Series = []*bench.Series{{Points: []bench.Point{{Value: 100, Main: true, Branch: "main"}, {Value: 150, Branch: "patch-1", SHA: "other"}}}}
	if b := only(t, f); strings.Contains(b.Requests[0].Body, "benchmarks") || b.Advice != 0 {
		t.Errorf("another fork's numbers count: %q", b.Requests[0].Body)
	}
	f.Repos[0].Open[0].Fork = false
	if b := only(t, f); !strings.Contains(b.Requests[0].Body, "at an older commit") {
		t.Errorf("an old measurement passes for a new one: %q", b.Requests[0].Body)
	}
}

func TestWhatIsNotKnownIsNotClaimed(t *testing.T) {
	f := facts(forge.Pull{CI: forge.Passed, Review: forge.Approved, Unclear: true}, forge.Pull{CI: forge.Passed, Review: forge.Approved})
	f.Repos[0].Open[1].Base = "release"
	b := only(t, f)
	if strings.Contains(b.Why, "nothing conflicts") || !strings.Contains(b.Why, "#1") {
		t.Errorf("why = %q", b.Why)
	}
	if !strings.Contains(b.Options[0].Then, "#1 into main, and #2 into release") {
		t.Errorf("then = %q", b.Options[0].Then)
	}
	if as := facts(forge.Pull{CI: forge.Unread}).Agents(); as[0].State != "CHECKS NOT READ" {
		t.Errorf("state = %q", as[0].State)
	}
}
