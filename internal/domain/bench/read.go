package bench

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// ErrNoNumbers says that a file holds nothing where the source points.
var ErrNoNumbers = errors.New("there are no numbers where the settings say")

// Read makes the series of a source from what was read at each of its places. The order
// of read is that of s.From.
func (s *Source) Read(ref forge.Ref, read [][]forge.Version) ([]*Series, error) {
	all := map[string]*Series{}
	var bad error
	for i, vs := range read {
		from := &s.From[i]
		for _, v := range vs {
			rows, err := from.rows(v)
			if err != nil {
				bad = fmt.Errorf("%s in %s: %w", from.File, ref, err)
				continue
			}
			for _, r := range rows {
				name := r.Name
				if s.Name != "" && from.Pick != "" {
					name = strings.ReplaceAll(s.Name, "{1}", r.Name)
				}
				at, err := time.Parse(time.RFC3339, r.At)
				if err != nil {
					bad = fmt.Errorf("%s in %s: a line without a time", from.File, ref)
					continue
				}
				if s.Relative {
					if r.Value <= 0 || r.Target <= 0 {
						continue
					}
					r.Value, r.Spread, r.Target = r.Target/r.Value, r.Target/r.Value*(r.Spread/r.Value), 0
				}
				x := all[name]
				if x == nil {
					x = &Series{
						ID: "real/" + ref.String() + "/" + s.Suite + "/" + name, Repo: s.Repo, Suite: s.Suite, Name: name, Unit: s.Unit,
						Baseline: s.Baseline, Source: ref.String(), Real: true, Relative: s.Relative, About: s.About,
					}
					if s.Higher || s.Relative {
						x.Better = Higher
					}
					all[name] = x
				}
				x.add(Point{Value: r.Value, Spread: r.Spread, SHA: r.SHA, At: at, Branch: r.Branch, Main: from.main(v, r), Note: from.Note}, r.Target)
			}
		}
	}
	out := slices.Collect(maps.Values(all))
	for _, x := range out {
		slices.SortStableFunc(x.Points, func(a, b Point) int { return a.At.Compare(b.At) })
	}
	slices.SortFunc(out, func(a, b *Series) int { return cmp.Compare(a.Name, b.Name) })
	if len(out) == 0 && bad != nil {
		return nil, bad
	}
	return out, nil
}

// add puts a point in, unless the same commit has been measured already: of two sources,
// the first counts.
func (s *Series) add(p Point, target float64) {
	if target > 0 {
		s.Target = target
	}
	for i := range s.Points {
		if q := &s.Points[i]; q.SHA == p.SHA && q.Main == p.Main {
			if p.At.After(q.At) && q.Note == p.Note { // measured again
				*q = p
			}
			return
		}
	}
	s.Points = append(s.Points, p)
}

// main reports whether a measurement is of the main line. A file of JSON lines often lives
// on a branch of its own, and only its lines know what they measured.
func (f *From) main(v forge.Version, r Row) bool {
	if f.Pick != "" {
		return v.Main
	}
	return r.Branch == "" || r.Branch == "main" || r.Branch == "master"
}

func (f *From) rows(v forge.Version) ([]Row, error) {
	if f.Pick == "" {
		return lines(v)
	}
	var doc any
	if err := json.Unmarshal([]byte(v.Text), &doc); err != nil {
		return nil, errors.New("it is not JSON")
	}
	val, against, per := map[string][]float64{}, map[string][]float64{}, map[string][]float64{}
	walk(doc, strings.Split(f.Pick, "."), "", val)
	if f.Against != "" {
		walk(doc, strings.Split(f.Against, "."), "", against)
	}
	if f.Per != "" {
		walk(doc, strings.Split(f.Per, "."), "", per)
	}
	if len(val) == 0 {
		return nil, ErrNoNumbers
	}
	out := make([]Row, 0, len(val))
	for _, name := range slices.Sorted(maps.Keys(val)) {
		by := 1.0
		if d, _ := median(per[name]); d > 0 {
			by = d
		}
		m, spread := median(val[name])
		t, _ := median(against[name])
		out = append(out, Row{Name: name, Value: m / by, Spread: spread / by, Target: t / by, SHA: v.SHA, Branch: v.Branch, At: v.At.Format(time.RFC3339)})
	}
	return out, nil
}

// lines reads JSON lines. A line that can't be read is left out, unless all are.
func lines(v forge.Version) ([]Row, error) {
	var out []Row
	sc := bufio.NewScanner(strings.NewReader(v.Text))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var r Row
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.Name != "" && r.SHA != "" && good(r.Value) {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoNumbers
	}
	return out, nil
}

func good(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// walk follows a path through a document, and collects the numbers at its end by the name
// that the * matched.
func walk(at any, path []string, name string, out map[string][]float64) {
	if len(path) == 0 {
		if n, ok := at.(float64); ok && good(n) {
			out[name] = append(out[name], n)
		}
		return
	}
	switch x := at.(type) {
	case map[string]any:
		if path[0] != "*" {
			walk(x[path[0]], path[1:], name, out)
			return
		}
		for k, v := range x {
			n := k
			if name != "" {
				n = name + ", " + k
			}
			walk(v, path[1:], n, out)
		}
	case []any:
		if path[0] == "#" {
			for _, v := range x {
				walk(v, path[1:], name, out)
			}
		} else if i, err := strconv.Atoi(path[0]); err == nil && i >= 0 && i < len(x) {
			walk(x[i], path[1:], name, out)
		}
	}
}

// median also gives half the width of the median's 95% confidence interval, which it
// takes from the order of the values and not from their shape. It is 0 for fewer than 6
// values, where there is no such interval.
func median(vs []float64) (m, spread float64) {
	n := len(vs)
	if n == 0 {
		return 0, 0
	}
	vs = slices.Sorted(slices.Values(vs))
	m = (vs[(n-1)/2] + vs[n/2]) / 2
	if k := int(float64(n)/2 - 0.98*math.Sqrt(float64(n))); n >= 6 {
		spread = (vs[n-1-max(k, 0)] - vs[max(k, 0)]) / 2
	}
	return m, spread
}
