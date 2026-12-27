package bench

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

var at = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

func version(sha, branch string, main bool, hours int, text string) forge.Version {
	return forge.Version{SHA: sha, Branch: branch, Main: main, At: at.Add(time.Duration(hours) * time.Hour), Text: text}
}

func find(t *testing.T, all []*Series, name string) *Series {
	t.Helper()
	for _, s := range all {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no series %q among %d", name, len(all))
	return nil
}

func TestASourceFollowsItsPaths(t *testing.T) {
	s := Source{Repo: "r", Suite: "count", Name: "{1}", Unit: "instr.", From: []From{
		{File: "base.json", Pick: "n.*"}, {Artifact: "result", File: "r.json", Pick: "w.*.c", Against: "w.*.rust", Note: "careful"},
	}}
	all, err := s.Read(forge.Ref{Owner: "o", Name: "r"}, [][]forge.Version{
		{version("m2", "main", true, 2, `{"n":{"a":100,"b":50}}`), version("m1", "main", true, 1, `{"n":{"a":120}}`)},
		{version("x", "fast", false, 3, `{"w":{"a":{"c":90,"rust":700}}}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := find(t, all, "a")
	if len(a.Points) != 3 || a.Points[0].SHA != "m1" || a.Points[2].Value != 90 || a.Points[2].Note != "careful" || a.Target != 700 || !a.Real {
		t.Errorf("a = %+v", a)
	}
	if len(find(t, all, "b").Points) != 1 {
		t.Error("b has points that nobody measured")
	}
	if v, ch := a.Judge(); v != Improved || math.Abs(ch-0.111) > 0.01 && math.Abs(ch-0.1) > 0.01 {
		t.Errorf("judged %v %v against main", v, ch)
	}
	st := Standings(all)
	if len(st) != 1 || st[0].Branch != "fast" || st[0].Faster != 1 || st[0].Mean <= 0 {
		t.Errorf("standings = %+v", st)
	}
}

func TestRelativeTakesTheMedianOfPairs(t *testing.T) {
	s := Source{Repo: "r", Suite: "time", Name: "{1}", Relative: true, From: []From{{File: "f", Pick: "w.*.p.#.0", Against: "w.*.p.#.1"}}}
	all, err := s.Read(forge.Ref{}, [][]forge.Version{{version("m", "main", true, 0, `{"w":{"a":{"p":[[1,4],[2,8],[1,400]]}}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	a := find(t, all, "a")
	if v := a.Points[0].Value; v < 3.9 || v > 8.1 { // the outlier must not count
		t.Errorf("value = %v", v)
	}
	if !a.Relative || a.Better != Higher {
		t.Errorf("series = %+v", a)
	}
}

func TestNothingToReadIsAnErrorAndNoZero(t *testing.T) {
	s := Source{Repo: "r", Name: "{1}", From: []From{{File: "f", Pick: "a.*.b"}}}
	for _, text := range []string{`{`, `{"z":1}`, `{"a":{"x":{"b":"word"}}}`, `[]`, ``} {
		all, err := s.Read(forge.Ref{}, [][]forge.Version{{version("m", "main", true, 0, text)}})
		if err == nil || len(all) != 0 {
			t.Errorf("%q gives %d series and %v", text, len(all), err)
		}
	}
	if _, err := s.Read(forge.Ref{}, [][]forge.Version{{version("m", "main", true, 0, `{"z":1}`)}}); !errors.Is(err, ErrNoNumbers) {
		t.Errorf("err = %v", err)
	}
}

func TestLinesKnowTheirOwnBranch(t *testing.T) {
	s := Source{Repo: "r", From: []From{{Branch: "bench-data", File: "f.jsonl"}}}
	text := `{"name":"a","value":10,"sha":"1","at":"2026-05-01T00:00:00Z"}
not a line
{"name":"a","value":8,"sha":"2","branch":"fast","at":"2026-05-02T00:00:00Z"}`
	all, err := s.Read(forge.Ref{}, [][]forge.Version{{version("x", "bench-data", false, 0, text)}})
	if err != nil {
		t.Fatal(err)
	}
	a := find(t, all, "a")
	if main, ok := a.Accepted(); !ok || main.Value != 10 || len(a.Points) != 2 || a.Points[1].Main {
		t.Errorf("a = %+v", a)
	}
}

func TestARowWithoutItsTargetMakesNoSeries(t *testing.T) {
	s := Source{Repo: "r", Name: "{1}", Relative: true, From: []From{{File: "f", Pick: "*.c", Against: "*.rust"}}}
	all, _ := s.Read(forge.Ref{}, [][]forge.Version{{version("m", "main", true, 0, `{"a":{"c":3}}`)}})
	if len(all) != 0 {
		t.Errorf("an empty series: %+v", all[0])
	}
}

func TestResultsPutWhatGotWorseFirst(t *testing.T) {
	line := func(name string, v float64) *Series {
		return &Series{Name: name, Points: []Point{{Value: 100, Main: true, Branch: "main"}, {Value: v, Branch: "x", SHA: "s"}}}
	}
	_, rs, ok := Results([]*Series{line("a", 50), line("b", 101), line("c", 110)}, &forge.Pull{Head: "x"})
	if !ok || len(rs) != 3 || rs[0].Series.Name != "c" || rs[1].Series.Name != "b" {
		t.Errorf("%v %+v", ok, rs)
	}
	if _, _, ok := Results(nil, &forge.Pull{Head: "x"}); ok {
		t.Error("measured without a series")
	}
}
