package bench

import (
	"testing"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

func series(b Better, vals ...float64) *Series {
	s := &Series{Better: b}
	for _, v := range vals {
		s.Points = append(s.Points, Point{Value: v, Spread: 1})
	}
	return s
}

func TestJudge(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    *Series
		want Verdict
	}{
		{"lower is better and it fell", series(Lower, 100, 101, 100, 99, 80), Improved},
		{"lower is better and it rose", series(Lower, 100, 101, 100, 99, 120), Regressed},
		{"higher is better and it rose", series(Higher, 100, 101, 100, 99, 120), Improved},
		{"inside the noise", series(Lower, 100, 101, 100, 99, 101.5), Steady},
		{"too short to judge", series(Lower, 100, 50), TooFew},
	} {
		if got, _ := tc.s.Judge(); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestChangeIsPositiveWhenBetter(t *testing.T) {
	if c := series(Lower).Change(100, 50); c != 1 {
		t.Errorf("twice as fast = %v, want 1", c)
	}
	if c := series(Higher).Change(100, 150); c != 0.5 {
		t.Errorf("half as much again = %v, want 0.5", c)
	}
}

func TestSingleRunsAreJudgedByTheirScatter(t *testing.T) {
	s := &Series{}
	for _, v := range []float64{60, 90, 65, 80, 70, 95, 62, 75, 92} {
		s.Points = append(s.Points, Point{Value: v})
	}
	if v, _ := s.Judge(); v != Steady {
		t.Errorf("a run like many before it is %v", v)
	}
	s.Points[8].Value = 200
	if v, _ := s.Judge(); v != Regressed {
		t.Errorf("a run far slower than all before it is %v", v)
	}
}

func TestFromCI(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	run := func(flow string, hour int, took time.Duration, st forge.State) forge.Run {
		from := at.Add(time.Duration(hour) * time.Hour)
		return forge.Run{Workflow: flow, State: st, StartedAt: from, UpdatedAt: from.Add(took)}
	}
	got := FromCI("x", []forge.Run{
		run("slow", 3, 6*time.Minute, forge.Passed), run("slow", 1, 4*time.Minute, forge.Passed), run("slow", 2, time.Second, forge.Failed),
		{Workflow: "Update one library", Event: "dynamic", State: forge.Passed, StartedAt: at, UpdatedAt: at.Add(time.Minute)},
		run("quick", 1, 30*time.Second, forge.Passed), run("quick", 2, 0, forge.Running),
	})
	if len(got) != 2 || got[0].Name != "slow" || got[1].Name != "quick" {
		t.Fatalf("got %+v", got)
	}
	if s := got[0]; s.Unit != "min" || len(s.Points) != 2 || s.Points[0].Value != 4 || s.Points[1].Value != 6 {
		t.Errorf("slow: %+v", s)
	}
	if s := got[1]; s.Unit != "s" || len(s.Points) != 1 || s.Points[0].Value != 30 {
		t.Errorf("quick: %+v", s)
	}
}
