package bench

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// exact is how far two single counts may differ and still be called the same.
const exact = 0.001

// Accepted is the newest point on the main line: what a branch has to beat.
func (s *Series) Accepted() (Point, bool) {
	for _, p := range slices.Backward(s.Points) {
		if p.Main {
			return p, true
		}
	}
	return Point{}, false
}

// before is the point on the main line that came before the one at i.
func (s *Series) before(i int) (Point, bool) {
	for _, p := range slices.Backward(s.Points[:i]) {
		if p.Main {
			return p, true
		}
	}
	return Point{}, false
}

// Beats judges a point against another one. A difference inside the noise is none.
func (s *Series) Beats(p, than Point) (Verdict, float64) {
	ch := s.Change(than.Value, p.Value)
	noise := exact
	if p.Value > 0 && than.Value > 0 {
		noise = max(noise, p.Spread/p.Value+than.Spread/than.Value)
	}
	switch {
	case ch > noise:
		return Improved, ch
	case ch < -noise:
		return Regressed, ch
	}
	return Steady, ch
}

// Standing is how a branch does against the main line, over several series.
type Standing struct {
	Branch         string
	SHA            string
	At             time.Time
	Faster, Slower int
	Same           int
	Mean           float64 // of all changes, as a geometric mean: positive is better
	Note           string
}

// Of reports whether the standing is that of a pull request. Branches in forks often have
// the same name, so there the commit must be the same.
func (b *Standing) Of(p *forge.Pull) bool {
	return b.Branch == p.Head && (!p.Fork || b.SHA == p.HeadSHA)
}

// Standings compares the newest point of each branch with the main line, the best first.
// Branches without a common series are left out.
func Standings(all []*Series) []Standing {
	by := map[string]*Standing{}
	logs := map[string]float64{}
	for _, s := range all {
		main, ok := s.Accepted()
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, p := range slices.Backward(s.Points) {
			if p.Main || p.Branch == "" || p.Branch == main.Branch || seen[p.Branch] {
				continue
			}
			seen[p.Branch] = true
			b := by[p.Branch]
			if b == nil {
				b = &Standing{Branch: p.Branch}
				by[p.Branch] = b
			}
			if b.SHA == "" || p.At.After(b.At) {
				b.At, b.SHA, b.Note = p.At, p.SHA, p.Note
			}
			v, ch := s.Beats(p, main)
			switch v {
			case Improved:
				b.Faster++
			case Regressed:
				b.Slower++
			case Steady, TooFew:
				b.Same++
			}
			logs[p.Branch] += math.Log1p(ch)
		}
	}
	out := make([]Standing, 0, len(by))
	for name, b := range by {
		b.Mean = math.Expm1(logs[name] / float64(b.Faster+b.Slower+b.Same))
		out = append(out, *b)
	}
	slices.SortFunc(out, func(a, b Standing) int { return cmp.Or(cmp.Compare(b.Mean, a.Mean), cmp.Compare(a.Branch, b.Branch)) })
	return out
}

// Headline picks the series that stand for a repository: its first suite, which is the one
// that the settings name first.
func Headline(all []*Series) []*Series {
	var out []*Series
	for _, s := range all {
		if s.Suite == all[0].Suite {
			out = append(out, s)
		}
	}
	return out
}

// Result is what a pull request does to one series.
type Result struct {
	Series  *Series
	Value   float64
	Verdict Verdict
	Change  float64 // positive is better
}

// Results compares a pull request with the main line, what got worse first and then by the size of
// the change. ok is false
// if it has not been measured.
func Results(all []*Series, p *forge.Pull) (b Standing, rs []Result, ok bool) {
	all = Headline(all)
	list := Standings(all)
	i := slices.IndexFunc(list, func(b Standing) bool { return b.Of(p) })
	if i < 0 {
		return Standing{}, nil, false
	}
	for _, s := range all {
		main, has := s.Accepted()
		if !has {
			continue
		}
		for _, q := range slices.Backward(s.Points) {
			if q.Branch == p.Head && !q.Main {
				v, ch := s.Beats(q, main)
				rs = append(rs, Result{s, q.Value, v, ch})
				break
			}
		}
	}
	worse := func(r Result) int {
		if r.Verdict == Regressed {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(rs, func(a, b Result) int {
		return cmp.Or(cmp.Compare(worse(a), worse(b)), cmp.Compare(math.Abs(b.Change), math.Abs(a.Change)))
	})
	return list[i], rs, true
}
