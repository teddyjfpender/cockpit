package fleet

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

type pickCloud struct{ to int }

// programs are the clouds' own command-line tools, which the cockpit reads with.
var programs = map[fleet.Place]string{fleet.Hetzner: "hcloud", fleet.AWS: "aws", fleet.GCP: "gcloud"}

func (s *Screen) yoursKey(k string) tea.Cmd {
	n := len(fleet.Clouds)
	p := fleet.Clouds[s.cloud]
	switch k {
	case "up", "k":
		s.cloud = (s.cloud + n - 1) % n
	case "down", "j":
		s.cloud = (s.cloud + 1) % n
	case "enter", "r":
		return s.ground.Watch(p)
	case "x":
		if !s.ground.Watched(p) {
			return frame.Say(p.String() + " is not read")
		}
		return tea.Batch(s.ground.Forget(p), frame.Say(p.String()+" is not read any more"))
	}
	return nil
}

func (s *Screen) drawYours(f *frame.Frame) {
	left, right := f.Bounds().CutLeft(f.W * 55 / 100)
	if f.W < 100 {
		left, right = f.Bounds().CutTop(f.H * 55 / 100)
		_, right = right.CutTop(1)
	} else {
		_, right = right.CutLeft(3)
	}
	s.drawVitals(f.Sub(left))
	s.drawClouds(f.Sub(right))
}

func (s *Screen) drawVitals(f *frame.Frame) {
	th := f.Theme
	slot := s.ground.Vitals()
	v := &slot.Val
	note := ""
	if slot.Known {
		note = v.System + ", up " + kit.Short(v.Up)
	}
	g := kit.Panel{ID: "fleet/here", Title: "THIS COMPUTER", Icon: icon.Desktop, Right: note, Color: th.Good}.Draw(f, f.Bounds())
	if !slot.Known {
		if slot.Err != nil {
			kit.Paragraph(g, 0, 0, g.W, slot.Err.Error(), th.Dim)
			return
		}
		kit.Shimmer(g, 4)
		return
	}
	x := kit.Pill(g, 0, 0, "LIVE", th.Good)
	total := f.Ease("here/total", v.Total(), nil)
	x = g.TextAttr(x, 0, fmt.Sprintf("%.0f%%", total*100), th.Bright, canvas.Bold)
	x = g.Text(x, 0, fmt.Sprintf(" of %d cores", len(v.Cores)), th.Text) + 2
	g.Text(x, 0, canvas.Trunc(fmt.Sprintf("load %.1f", v.Load), g.W-x), th.Dim)

	// Every core is a column of the same width. Two rows of eighths show its load.
	y := 2
	wide := min(max((g.W+1)/max(len(v.Cores), 1), 2), 5)
	for i, c := range v.Cores {
		at := i * wide
		if at+wide-1 > g.W {
			break
		}
		c = f.Ease(fmt.Sprintf("here/core/%d", i), c, nil)
		for d := range wide - 1 {
			cell := g.Sub(canvas.Rect{X: at + d, Y: y, W: 1, H: 2})
			cell.Clear(canvas.Mix(th.BG, th.Raise, 0.8))
			plot.Bars(cell.Canvas, []float64{c}, 0, 1, func(float64) canvas.RGB { return kit.LoadColor(th, c) })
		}
	}
	y += 3
	meter := func(name string, used, all float64) {
		if all <= 0 {
			return
		}
		note := fmt.Sprintf("%.0f of %.0f GB", used, all)
		g.Text(0, y, name, th.Dim)
		col := th.Good
		if used/all > 0.75 {
			col = th.Warn
		}
		if used/all > 0.9 {
			col = th.Bad
		}
		kit.Bar(g, 8, y, g.W-26, f.Ease("here/"+name, used/all, nil), col)
		g.TextRight(g.W, y, note, th.Text)
		y++
	}
	meter("memory", v.MemUsed, v.MemGB)
	meter("disk", v.DiskUsed, v.DiskGB)
	g.Text(0, y, "network", th.Dim)
	if v.Rated {
		g.Text(8, y, fmt.Sprintf("↓ %s   ↑ %s", bytes(v.In), bytes(v.Out)), th.Text)
	} else {
		g.Text(8, y, "measuring", th.Dim)
	}
	y += 2

	rows := min(len(v.Processes), 10, g.H-y-1)
	if h := g.H - y - rows - 4; h >= 4 {
		h = min(h, 9)
		g.TextAttr(0, y, "LOAD", th.Dim, canvas.Bold)
		g.TextRight(g.W, y, "since you came here", th.Dim)
		// Two readings share a cell, so the chart grows from the right and is never stretched.
		vs := s.ground.Loads()
		vs = vs[max(0, len(vs)-g.W*2):]
		if len(vs) < 2 {
			g.Text(0, y+1, "The line starts with the second reading", th.Dim)
		}
		if w := len(vs) / 2; w > 0 {
			kit.Area(g, "here/load", &s.field, canvas.Rect{X: g.W - w, Y: y + 1, W: w, H: h}, vs[len(vs)-2*w:], 0, 1, th.Accent)
		}
		g.HLine(0, y+1+h, g.W, '─', th.Line)
		y += h + 3
	}
	if rows < 1 {
		return
	}
	g.TextAttr(0, y, "BUSIEST PROGRAMS", th.Dim, canvas.Bold)
	g.TextRight(g.W-10, y, "cores", th.Dim)
	g.TextRight(g.W, y, "GB", th.Dim)
	for i, p := range v.Processes[:rows] {
		row := y + 1 + i
		col := th.Text
		if p.Agent {
			col = th.Accent
		}
		name := p.Name
		if p.Count > 1 {
			name = fmt.Sprintf("%s ×%d", name, p.Count)
		}
		g.Text(0, row, canvas.Trunc(name, g.W-30), col)
		if p.Agent {
			g.TextRight(g.W-20, row, "AI TOOL", th.Accent)
		}
		g.TextRight(g.W-10, row, fmt.Sprintf("%.1f", p.CPU), th.Bright)
		g.TextRight(g.W, row, fmt.Sprintf("%.1f", p.MemGB), th.Dim)
	}
}

// bytes writes a rate of bytes.
func bytes(v float64) string {
	for _, u := range []string{"B/s", "KB/s", "MB/s"} {
		if v < 1000 {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " " + u
		}
		v /= 1000
	}
	return fmt.Sprintf("%.1f GB/s", v)
}

func (s *Screen) drawClouds(f *frame.Frame) {
	th := f.Theme
	g := kit.Panel{ID: "fleet/clouds", Title: "YOUR CLOUDS", Icon: icon.Cloud, Right: "read only", Focus: true}.Draw(f, f.Bounds())
	y := 0
	for i, p := range fleet.Clouds {
		if y >= g.H {
			return
		}
		slot := s.ground.Cloud(p)
		id := "fleet/cloud/" + string(p)
		on := i == s.cloud
		tall := s.cloudHeight(p)
		r := canvas.Rect{Y: y, W: g.W, H: 1}
		g.Tint(r, th.Raise, max(g.Lamp(id, on), 0.5*g.Lamp(id+"/hot", g.Hot(id))))
		for k := range tall {
			g.Put(0, y+k, '▎', placeColor(th, p))
		}
		x := g.TextAttr(g.Icon(2, y, placeIcon(p), placeColor(th, p)), y, p.String(), th.Bright, canvas.Bold) + 2
		word, col := "NOT READ", th.Dim
		switch {
		case slot.Loading && !slot.Known:
			word, col = string(kit.Spin(f.Now))+" READING", th.Warn
		case slot.Err != nil:
			word, col = "NO ANSWER", th.Bad
		case slot.Known:
			word, col = "LIVE", th.Good
			n := fmt.Sprintf("%d machines", len(slot.Val))
			if len(slot.Val) == 1 {
				n = "1 machine"
			}
			g.Text(x, y, n, th.Text)
		}
		g.TextRight(g.W-1, y, word, col)
		g.Hit(canvas.Rect{Y: y, W: g.W, H: tall}, id, pickCloud{i})
		y++
		switch {
		case slot.Err != nil:
			y = kit.Paragraph(g, 2, y, g.W-3, slot.Err.Error(), th.Dim)
		case !slot.Known:
			g.Text(2, y, canvas.Trunc("enter lists your machines, through "+programs[p], g.W-3), th.Dim)
			y++
		case len(slot.Val) == 0:
			g.Text(2, y, canvas.Trunc(none(p), g.W-3), th.Dim)
			y++
		}
		if slot.Known && slot.Err == nil {
			for _, m := range slot.Val {
				if y >= g.H {
					return
				}
				s.rented(g, y, &m)
				y++
			}
		}
		y++
	}
}

func none(p fleet.Place) string {
	if p == fleet.AWS {
		return "None in the region of your AWS settings"
	}
	return "None"
}

func (s *Screen) cloudHeight(p fleet.Place) int {
	if slot := s.ground.Cloud(p); slot.Known && slot.Err == nil {
		return 1 + max(len(slot.Val), 1)
	}
	return 2
}

func (s *Screen) rented(g *frame.Frame, y int, m *fleet.Rented) {
	th := g.Theme
	col := th.Dim
	if m.On {
		col = th.Good
	}
	g.Put(2, y, '●', col)
	right := strings.ToUpper(m.State)
	if m.Hourly > 0 {
		right = fmt.Sprintf("%s%.3f/h  %s", m.Currency, m.Hourly, right)
	}
	g.TextRight(g.W-1, y, right, col)
	room := g.W - 6 - canvas.Width(right)
	x := g.Text(4, y, canvas.Trunc(m.Name, room), th.Bright) + 2
	what := []string{m.Kind, m.Region}
	if m.Cores > 0 {
		what = append(what, fmt.Sprintf("%d cores", m.Cores))
	}
	if !m.Since.IsZero() {
		what = append(what, "since "+m.Since.Format(time.DateOnly))
	}
	g.Text(x, y, canvas.Trunc(strings.Join(what, "  "), room+4-x), th.Dim)
}
