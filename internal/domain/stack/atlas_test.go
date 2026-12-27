package stack

import "testing"

func atlas(t *testing.T) *Atlas {
	t.Helper()
	a, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAtlasKeepsItsOwnRules(t *testing.T) {
	if err := atlas(t).Check(); err != nil {
		t.Fatal(err)
	}
}

func TestEveryRepositoryHasAMapBelowTheStack(t *testing.T) {
	a := atlas(t)
	seen := map[RepoID]bool{}
	for _, m := range a.Maps {
		if m.Parent == RootMap {
			seen[m.Repo] = true
		}
	}
	for _, r := range Repos {
		if !seen[r.ID] {
			t.Errorf("%s has no map", r.ID)
		}
	}
}

func TestTheImprovementLoopReachesEverything(t *testing.T) {
	m := atlas(t).Map(RootMap)
	reach := m.Downstream("lp.merge")
	for _, id := range []string{"vm.step", "durable-application", "jz.verify", "lp.measure", "lp.merge"} {
		if _, ok := reach[id]; !ok {
			t.Errorf("a merge never reaches %s, so the loop is not closed", id)
		}
	}
}

func TestTouchedPrefersTheDeepestPath(t *testing.T) {
	got := atlas(t).Touched(VM, []string{"src/cpu.c", "src/dict.c", "bench/speed.c", "README.md"})
	if got["vm.step"] != 1 || got["vm.dict"] != 1 || got["vm.bench"] != 1 || len(got) != 3 {
		t.Errorf("touched = %v", got)
	}
}

func TestEveryRepositoryCanBeEntered(t *testing.T) {
	a, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	root := a.Map(RootMap)
	for _, r := range Repos {
		m := a.Of(r.ID)
		if m == nil {
			t.Errorf("%s has no map", r.ID)
			continue
		}
		in := false
		for _, s := range root.Stops {
			in = in || a.Inside(root, s.Station) == m
		}
		if !in {
			t.Errorf("no station of the stack leads into %s", r.ID)
		}
	}
	for i := range a.Maps { // and there is a way into every map from the one around it
		m := &a.Maps[i]
		if m.Parent == "" {
			continue
		}
		up, in := a.Map(m.Parent), false
		for _, s := range up.Stops {
			in = in || a.Inside(up, s.Station) == m
		}
		if !in {
			t.Errorf("%s can't be reached from %s", m.ID, up.ID)
		}
	}
}
