package stack

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"sync"
)

//go:embed atlas/*.json
var files embed.FS

// RootMap is the map of the whole stack.
const RootMap = "stack"

// Atlas is every map, with everything drawn on them.
type Atlas struct {
	Lines    []Line
	Stations []Station
	Maps     []Map
	Journeys []Journey

	stations map[string]*Station
	maps     map[string]*Map
	lines    map[string]*Line
}

// Load reads the embedded atlas once. The result is shared: do not change it.
var Load = sync.OnceValues(func() (*Atlas, error) {
	names, err := files.ReadDir("atlas")
	if err != nil {
		return nil, fmt.Errorf("list the atlas: %w", err)
	}
	a := &Atlas{}
	for _, n := range names {
		b, err := files.ReadFile(path.Join("atlas", n.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", n.Name(), err)
		}
		var part Atlas
		if err := json.Unmarshal(b, &part); err != nil {
			return nil, fmt.Errorf("read %s: %w", n.Name(), err)
		}
		a.Lines = append(a.Lines, part.Lines...)
		a.Stations = append(a.Stations, part.Stations...)
		a.Maps = append(a.Maps, part.Maps...)
		a.Journeys = append(a.Journeys, part.Journeys...)
	}
	a.index()
	return a, nil
})

func (a *Atlas) index() {
	a.stations, a.maps, a.lines = map[string]*Station{}, map[string]*Map{}, map[string]*Line{}
	for i := range a.Stations {
		a.stations[a.Stations[i].ID] = &a.Stations[i]
	}
	for i := range a.Maps {
		a.maps[a.Maps[i].ID] = &a.Maps[i]
	}
	for i := range a.Lines {
		a.lines[a.Lines[i].ID] = &a.Lines[i]
	}
}

// Station finds a station by its ID, or returns nil.
func (a *Atlas) Station(id string) *Station { return a.stations[id] }

// Map finds a map by its ID, or returns nil.
func (a *Atlas) Map(id string) *Map { return a.maps[id] }

// Line finds a line by its ID, or returns nil.
func (a *Atlas) Line(id string) *Line { return a.lines[id] }

// Lineage is the chain of maps from the root down to this one.
func (a *Atlas) Lineage(id string) []*Map {
	var out []*Map
	for m := a.maps[id]; m != nil && len(out) < 8; m = a.maps[m.Parent] {
		out = append([]*Map{m}, out...)
	}
	return out
}

// Inside is the map one level down from a station of m, or nil. On the map of the whole
// stack that is the map of the station's repository, so that no level is left out on the
// way down that one passes on the way up.
func (a *Atlas) Inside(m *Map, station string) *Map {
	s, ok := m.Stop(station)
	switch {
	case !ok:
		return nil
	case s.Map != "":
		return a.Map(s.Map)
	case m.ID != RootMap:
		return nil
	}
	if st := a.Station(station); st != nil {
		return a.Of(st.Repo)
	}
	return nil
}

// Of is the map of a whole repository, or nil.
func (a *Atlas) Of(repo RepoID) *Map {
	for i := range a.Maps {
		if m := &a.Maps[i]; repo != "" && m.Repo == repo && m.Parent == RootMap {
			return m
		}
	}
	return nil
}

// Beside is the map d places further among those with the same parent.
func (a *Atlas) Beside(m *Map, d int) *Map {
	var all []*Map
	at := 0
	for i := range a.Maps {
		if x := &a.Maps[i]; x.Parent == m.Parent {
			if x == m {
				at = len(all)
			}
			all = append(all, x)
		}
	}
	return all[((at+d)%len(all)+len(all))%len(all)]
}

// MapsOf lists the maps on which a station is drawn.
func (a *Atlas) MapsOf(station string) []*Map {
	var out []*Map
	for i := range a.Maps {
		if _, ok := a.Maps[i].Stop(station); ok {
			out = append(out, &a.Maps[i])
		}
	}
	return out
}

// Downstream is every station reached from one along declared handoffs, with its distance
// in handoffs: what may break if it fails. The start itself is at 0.
func (m *Map) Downstream(from string) map[string]int {
	seen := map[string]int{from: 0}
	queue := []string{from}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, s := range m.Sections {
			if _, done := seen[s.To]; s.From == at && !done {
				seen[s.To] = seen[at] + 1
				queue = append(queue, s.To)
			}
		}
	}
	return seen
}

// Touched lists the stations of a repository whose source holds one of the files, with
// how many files each holds. A file belongs to the station with the longest matching path.
func (a *Atlas) Touched(repo RepoID, paths []string) map[string]int {
	out := map[string]int{}
	for _, p := range paths {
		best, length := "", 0
		for i := range a.Stations {
			s := &a.Stations[i]
			if s.Repo != repo {
				continue
			}
			for _, own := range s.Paths {
				if len(own) > length && (p == own || strings.HasSuffix(own, "/") && strings.HasPrefix(p, own)) {
					best, length = s.ID, len(own)
				}
			}
		}
		if best != "" {
			out[best]++
		}
	}
	return out
}

// Check reports everything in the atlas that breaks its own rules.
func (a *Atlas) Check() error {
	var errs []error
	fail := func(f string, args ...any) { errs = append(errs, fmt.Errorf(f, args...)) }
	if len(a.stations) != len(a.Stations) || len(a.maps) != len(a.Maps) || len(a.lines) != len(a.Lines) {
		fail("an ID is used twice")
	}
	if a.Map(RootMap) == nil {
		fail("there is no map %q", RootMap)
	}
	for i := range a.Maps {
		m := &a.Maps[i]
		if m.Parent != "" && a.Map(m.Parent) == nil {
			fail("%s: parent %q does not exist", m.ID, m.Parent)
		}
		for _, s := range m.Stops {
			st := a.Station(s.Station)
			switch {
			case st == nil:
				fail("%s: station %q does not exist", m.ID, s.Station)
			case !st.Port && st.Invariant == "":
				fail("%s: a station needs an invariant", s.Station)
			}
			if s.Map != "" && a.Map(s.Map) == nil {
				fail("%s: inner map %q does not exist", s.Station, s.Map)
			} else if s.Map != "" && a.Map(s.Map).Parent != m.ID {
				fail("%s: the way into %q starts on %s, but the way out ends on %s", s.Station, s.Map, m.ID, a.Map(s.Map).Parent)
			}
			if s.At.X < 0 || s.At.Y < 0 || s.At.X > m.Size.X || s.At.Y > m.Size.Y {
				fail("%s: %s is off the sheet", m.ID, s.Station)
			}
		}
		for _, s := range m.Sections {
			if e := a.checkSection(m, s); e != nil {
				errs = append(errs, e)
			}
		}
	}
	for _, j := range a.Journeys {
		if e := a.checkJourney(j); e != nil {
			errs = append(errs, e)
		}
	}
	return errors.Join(errs...)
}

func (a *Atlas) checkSection(m *Map, s Section) error {
	_, ok1 := m.Stop(s.From)
	_, ok2 := m.Stop(s.To)
	if !ok1 || !ok2 || a.Line(s.Line) == nil {
		return fmt.Errorf("%s: section %s to %s on %q names something that is not there", m.ID, s.From, s.To, s.Line)
	}
	p := m.Path(s)
	for i := 1; i < len(p); i++ {
		dx, dy := math.Abs(p[i].X-p[i-1].X), math.Abs(p[i].Y-p[i-1].Y)
		if dx > 0.5 && dy > 0.5 && math.Abs(dx-dy) > 0.5 {
			return fmt.Errorf("%s: section %s to %s is not straight or at 45 degrees near %v", m.ID, s.From, s.To, p[i])
		}
	}
	return nil
}

func (a *Atlas) checkJourney(j Journey) error {
	m := a.Map(j.Map)
	if m == nil {
		return fmt.Errorf("journey %s: map %q does not exist", j.ID, j.Map)
	}
	for i := 1; i < len(j.Legs); i++ {
		if _, ok := m.Section(j.Legs[i-1].Station, j.Legs[i].Station); !ok {
			return fmt.Errorf("journey %s: no section from %s to %s", j.ID, j.Legs[i-1].Station, j.Legs[i].Station)
		}
	}
	return nil
}

// Section finds the handoff from one station to another. ok is false if there is none.
func (m *Map) Section(from, to string) (s Section, ok bool) {
	for _, s := range m.Sections {
		if s.From == from && s.To == to {
			return s, true
		}
	}
	return Section{}, false
}
