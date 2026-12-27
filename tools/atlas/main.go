// Command atlas extracts Perseverance's schematic model into the cockpit's atlas.
//
//	go run ./tools/atlas -from ../perseverance/tools/schematic-explorer/model
//
// It keeps names, positions, handoffs, journeys, invariants and source paths, and leaves
// out what the cockpit does not show. The result is checked in; run this again after the
// model changes there.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

type model struct {
	Lines    []struct{ ID, Name, Colour, Summary string }
	Stations []struct {
		ID, Name, Map, Invariant, Today string
		Guarantees, Assumptions         []string
		Evidence                        []struct{ Status, Title string }
	}
	Externals []struct{ ID, Name, Detail string }
	Maps      []struct {
		ID, Title, Parent, Summary string
		Zones                      []struct{ ID, Name, Detail string }
		Ports                      []struct{ ID, Name string }
		Sections                   []struct{ ID, Line, From, To, Status, Kind, Note string }
	}
	Journeys []struct {
		ID, Name, Group, Map string
		Stations             []struct{ Station, Note string }
		Steps                []struct{ Station, Note string }
	}
}

type xy [2]float64

func (p xy) point() stack.Point { return stack.Point{X: p[0], Y: p[1]} }

type layout struct {
	Maps map[string]struct {
		Size  xy
		Nodes map[string]struct {
			At    xy
			Label string
		}
		Sections map[string][]xy
		Zones    map[string]struct {
			Points []xy
			Label  xy
		}
	}
}

func main() {
	from := flag.String("from", "", "the explorer's model directory")
	out := flag.String("out", "internal/domain/stack/atlas/perseverance.json", "file to write")
	flag.Parse()
	if err := run(*from, *out); err != nil {
		fmt.Fprintln(os.Stderr, "atlas:", err)
		os.Exit(1)
	}
}

func run(from, out string) error {
	var m model
	var l layout
	var bound struct {
		Bindings []struct {
			Station string
			Paths   []string
		}
	}
	for name, into := range map[string]any{"model.json": &m, "layout.json": &l, "resolved.json": &bound} {
		b, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, into); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	paths := map[string][]string{}
	for _, b := range bound.Bindings {
		paths[b.Station] = b.Paths
	}
	a := convert(&m, &l, paths)
	b, err := json.MarshalIndent(a, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(b, '\n'), 0o644)
}

func convert(m *model, l *layout, paths map[string][]string) *stack.Atlas {
	a := &stack.Atlas{}
	for _, x := range m.Lines {
		a.Lines = append(a.Lines, stack.Line{ID: x.ID, Name: x.Name, Color: x.Colour, Summary: x.Summary})
	}
	inner := map[string]string{}
	for _, x := range m.Stations {
		inner[x.ID] = x.Map
		s := stack.Station{
			ID: x.ID, Name: x.Name, Repo: stack.Persevere, Invariant: x.Invariant, Today: x.Today,
			Guarantees: x.Guarantees, Assumptions: x.Assumptions, Paths: paths[x.ID],
		}
		for _, e := range x.Evidence {
			s.Evidence = append(s.Evidence, stack.Evidence{Status: e.Status, Title: e.Title})
		}
		a.Stations = append(a.Stations, s)
	}
	for _, x := range m.Externals {
		a.Stations = append(a.Stations, stack.Station{ID: x.ID, Name: x.Name, Port: true, Repo: stack.Persevere, Today: x.Detail})
	}
	home := map[string]string{} // station -> the first map it is drawn on
	for _, x := range m.Maps {
		for id := range l.Maps[x.ID].Nodes {
			if _, ok := home[id]; !ok {
				home[id] = x.ID
			}
		}
	}
	for _, x := range m.Maps {
		lay := l.Maps[x.ID]
		sheet := stack.Map{
			ID: x.ID, Title: x.Title, Repo: stack.Persevere, Summary: x.Summary,
			Parent: home[x.Parent], Size: lay.Size.point(),
		}
		if x.Parent == "" {
			sheet.Parent, sheet.Title = stack.RootMap, "Perseverance"
		}
		for _, p := range x.Ports {
			a.Stations = append(a.Stations, stack.Station{ID: p.ID, Name: p.Name, Port: true, Repo: stack.Persevere})
		}
		for _, s := range m.Stations { // the model's order, so that the output is stable
			if n, ok := lay.Nodes[s.ID]; ok {
				sheet.Stops = append(sheet.Stops, stack.Stop{Station: s.ID, At: n.At.point(), Label: n.Label, Map: inner[s.ID]})
			}
		}
		for _, p := range m.Externals {
			if n, ok := lay.Nodes[p.ID]; ok {
				sheet.Stops = append(sheet.Stops, stack.Stop{Station: p.ID, At: n.At.point(), Label: n.Label})
			}
		}
		for _, p := range x.Ports {
			if n, ok := lay.Nodes[p.ID]; ok {
				sheet.Stops = append(sheet.Stops, stack.Stop{Station: p.ID, At: n.At.point(), Label: n.Label})
			}
		}
		for _, z := range x.Zones {
			g := lay.Zones[z.ID]
			sheet.Zones = append(sheet.Zones, stack.Zone{Name: z.Name, Detail: z.Detail, Outline: points(g.Points), Label: g.Label.point()})
		}
		for _, s := range x.Sections {
			st := stack.Standing(s.Status)
			if st == "inferred" {
				st = stack.Planned
			}
			sheet.Sections = append(sheet.Sections, stack.Section{
				Line: s.Line, From: s.From, To: s.To, Standing: st, Kind: stack.Handoff(s.Kind), Note: s.Note,
				Via: points(lay.Sections[s.ID]),
			})
		}
		a.Maps = append(a.Maps, sheet)
	}
	for _, x := range m.Journeys {
		j := stack.Journey{ID: x.ID, Name: x.Name, Group: x.Group, Map: x.Map}
		for _, s := range append(x.Stations, x.Steps...) {
			j.Legs = append(j.Legs, stack.Leg{Station: s.Station, Note: s.Note})
		}
		a.Journeys = append(a.Journeys, j)
	}
	return a
}

func points(ps []xy) []stack.Point {
	out := make([]stack.Point, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.point())
	}
	return out
}
