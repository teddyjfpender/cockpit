// Package bench holds benchmark histories and the rules that judge them.
package bench

import (
	"math"
	"slices"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// Better says which way a metric should move.
type Better uint8

// Directions.
const (
	Lower Better = iota
	Higher
)

// Point is one measurement, tied to the commit that produced it.
type Point struct {
	Value, Spread float64 // the median, and half the width of its confidence interval
	SHA           string
	At            time.Time
	Branch        string // where the commit was measured, if that is known
	Main          bool   // it is part of the main line
	Note          string // what one must know to read it right
}

// Series is the history of one metric.
type Series struct {
	ID       string
	Repo     stack.RepoID
	Suite    string
	Name     string
	Unit     string
	Better   Better
	Target   float64 // 0 if there is none
	Baseline string  // what Target and Rust comparisons refer to
	Source   string  // where the numbers live, owner/repo@branch:path
	Points   []Point // oldest first
	Real     bool    // measured, and not made up
	Relative bool    // the values say how many times better than Baseline
	About    string  // how to read the numbers
}

// Last is the newest value. ok is false for an empty series.
func (s *Series) Last() (p Point, ok bool) {
	if len(s.Points) == 0 {
		return Point{}, false
	}
	return s.Points[len(s.Points)-1], true
}

// Change is the relative improvement from one value to another: positive is better.
func (s *Series) Change(from, to float64) float64 {
	if from == 0 || to == 0 {
		return 0
	}
	if s.Better == Lower {
		return from/to - 1
	}
	return to/from - 1
}

// Verdict is what the newest measurement means.
type Verdict uint8

// Verdicts.
const (
	Steady Verdict = iota
	Improved
	Regressed
	TooFew
)

// String is the word shown for a verdict.
func (v Verdict) String() string {
	return [...]string{"STEADY", "FASTER", "REGRESSED", "TOO FEW RUNS"}[v]
}

// window is how many earlier runs the newest one is compared with.
const window = 8

// Judge compares the newest run with the median of the runs before it. A difference
// inside the noise of either side is no difference. Single runs come without an interval,
// so for them the noise is how far apart most of the earlier runs are.
//
// Where the main line is known, that is what the newest run has to beat instead.
func (s *Series) Judge() (v Verdict, change float64) {
	n := len(s.Points)
	if main, ok := s.Accepted(); ok {
		last := s.Points[n-1]
		if last.Main { // the main line itself moves from one accepted value to the next
			if main, ok = s.before(n - 1); !ok {
				return TooFew, 0
			}
		}
		return s.Beats(last, main)
	}
	if n < 4 {
		return TooFew, 0
	}
	before := s.Points[max(0, n-1-window) : n-1]
	vals := make([]float64, len(before))
	noise := 0.0
	for i, p := range before {
		vals[i] = p.Value
		noise += p.Spread / float64(len(before))
	}
	slices.Sort(vals)
	mid := vals[len(vals)/2]
	last := s.Points[n-1]
	if noise == 0 && last.Spread == 0 {
		noise = vals[len(vals)*7/8] - vals[len(vals)/8]
	}
	change = s.Change(mid, last.Value)
	if math.Abs(last.Value-mid) <= noise+last.Spread {
		return Steady, change
	}
	if change > 0 {
		return Improved, change
	}
	return Regressed, change
}

// Range is the smallest and largest value, with their spread.
func (s *Series) Range() (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, p := range s.Points {
		lo, hi = min(lo, p.Value-p.Spread), max(hi, p.Value+p.Spread)
	}
	return lo, hi
}
