package bench

import (
	"slices"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// FromCI turns workflow runs into one series for each workflow: how long a run that
// passed took, from its start to its end. Runs that failed or were cancelled stop early,
// so they would look fast, and are left out. So are the "dynamic" runs that GitHub starts
// itself, such as those of Dependabot: each has a name of its own.
func FromCI(repo stack.RepoID, runs []forge.Run) []*Series {
	var out []*Series
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b forge.Run) int { return a.StartedAt.Compare(b.StartedAt) })
	for _, r := range runs {
		took := r.UpdatedAt.Sub(r.StartedAt)
		if r.State != forge.Passed || r.Event == "dynamic" || r.StartedAt.IsZero() || took <= 0 {
			continue
		}
		i := slices.IndexFunc(out, func(s *Series) bool { return s.Name == r.Workflow })
		if i < 0 {
			i = len(out)
			out = append(out, &Series{ID: "ci/" + r.Ref.String() + "/" + r.Workflow, Repo: repo, Suite: "CI", Name: r.Workflow, Unit: "s", Source: r.Ref.String()})
		}
		out[i].Points = append(out[i].Points, Point{Value: took.Seconds(), SHA: r.SHA, At: r.StartedAt})
	}
	for _, s := range out {
		vals := make([]float64, len(s.Points))
		for i, p := range s.Points {
			vals[i] = p.Value
		}
		slices.Sort(vals)
		if vals[len(vals)/2] < 120 {
			continue
		}
		s.Unit = "min"
		for i := range s.Points {
			s.Points[i].Value /= 60
		}
	}
	slices.SortStableFunc(out, func(a, b *Series) int { return len(b.Points) - len(a.Points) })
	return out
}
