package crew

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/plot"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/ground"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// plans is the AI tools on this computer, and how new work is shared between them.
//
// What is said of this computer is real: whether a tool is there, its version, and
// whether it is signed in. The shares and the limits belong to the simulated swarm.
type plans struct {
	ground *ground.Ground
	list   kit.List
	tools  []*crew.Tool
	field  light.Field
}

func (s *plans) key(k string) tea.Cmd {
	if len(s.tools) == 0 || s.list.Key(k, len(s.tools)) {
		return nil
	}
	t := s.tools[min(s.list.Cursor, len(s.tools)-1)]
	inSwarm := t.Status == crew.Ready || t.Status == crew.Limited
	switch k {
	case "enter", "o":
		return s.open(t, port.ToolOpen)
	case "s":
		return s.open(t, port.ToolSignIn)
	case "r":
		return tea.Batch(s.ground.LookAgain(), frame.Say("Looking for your tools again"))
	case "x":
		if inSwarm {
			return frame.Send(frame.Ask{
				Title: "Take " + t.Name + " out of the swarm?", Body: "The swarm is simulated. The real program and its sign-in stay as they are.", Yes: "Take it out",
				Then: frame.Send(frame.Do{Cmd: port.Disconnect{Tool: t.ID}, Say: t.Name + " gets no more simulated work"}),
			})
		}
	case "left", "h", "right", "l", "-", "+", "=":
		less := slices.Contains([]string{"left", "h", "-"}, k)
		switch {
		case inSwarm && less:
			return frame.Send(frame.Do{Cmd: port.SetShare{Tool: t.ID, Share: t.Share - 5}})
		case inSwarm:
			return frame.Send(frame.Do{Cmd: port.SetShare{Tool: t.ID, Share: t.Share + 5}})
		case !less && t.Status != crew.Connecting:
			return frame.Send(frame.Do{Cmd: port.Connect{Tool: t.ID, Auth: t.Auth[0]}, Say: t.Name + " joins the simulated swarm"})
		}
	}
	return nil
}

// open hands the terminal to the real tool.
func (s *plans) open(t *crew.Tool, act port.ToolAct) tea.Cmd {
	found, known := s.ground.Tool(t.ID)
	switch {
	case !known:
		return frame.Say("The cockpit has not looked for " + t.Name + " yet")
	case found.Path == "":
		return frame.Say(t.Name + " is not installed on this computer")
	case act == port.ToolSignIn && found.Login == crew.In:
		return frame.Say(t.Name + " is signed in already")
	}
	return frame.Send(frame.Tool{ID: t.ID, Name: t.Name, Act: act})
}

// state is what is known of a tool on this computer, in a word or two.
func (s *plans) state(th *theme.Theme, id string) (string, canvas.RGB) {
	found, known := s.ground.Tool(id)
	switch {
	case !known && s.ground.Tools().Err != nil:
		return "NOT KNOWN", th.Dim
	case !known:
		return "LOOKING", th.Dim
	case found.Path == "":
		return "NOT INSTALLED", th.Dim
	case found.Login == crew.In:
		return "SIGNED IN", th.Good
	case found.Login == crew.Out:
		return "SIGNED OUT", th.Warn
	}
	return "INSTALLED", th.Text
}

func color(th *theme.Theme, t *crew.Tool) canvas.RGB { return kit.Legible(th, canvas.Hex(t.Color)) }

func (s *plans) draw(f *frame.Frame) {
	th := f.Theme
	r := f.Bounds()
	top, r := r.CutTop(6)
	s.drawShare(kit.Panel{ID: "crew/share", Title: "WHO GETS NEW WORK, SIMULATED", Icon: icon.People, Right: "←→ changes the selected tool's share"}.Draw(f, top))
	left, right := r.CutLeft(min(48, f.W*2/5))
	if f.W < 90 {
		left, right = r.CutTop(r.H / 2)
	} else {
		_, right = right.CutLeft(3)
	}
	tall := 3
	g := kit.Panel{ID: "crew/list", Title: "TOOLS", Icon: icon.Terminal, Right: "on this computer", Focus: true}.Draw(f, left)
	s.list.Draw(g, len(s.tools), tall, true, func(g *frame.Frame, i int, on bool) {
		t := s.tools[i]
		col := color(th, t)
		found, _ := s.ground.Tool(t.ID)
		if found.Path == "" {
			col = canvas.Mix(th.BG, col, 0.5)
		}
		for x := 2; x < 5; x++ { // a badge in the tool's colour
			g.Put(x, 0, '█', col)
			g.Put(x, 1, '▀', col)
		}
		a, name := canvas.Attr(0), th.Text
		if on {
			a, name = canvas.Bold, th.Bright
		}
		g.TextAttr(6, 0, t.Name, name, a)
		word, tone := s.state(th, t.ID)
		g.TextRight(g.W-1, 0, word, tone)
		g.Text(6, 1, strings.TrimSpace(t.Vendor+"  "+found.Version), th.Dim)
	})
	if len(s.tools) > 0 {
		s.inspect(f.Sub(right), s.tools[min(s.list.Cursor, len(s.tools)-1)])
	}
}

func (s *plans) drawShare(f *frame.Frame) {
	th := f.Theme
	total := 0
	for _, t := range s.tools {
		total += t.Share
	}
	if total == 0 {
		f.Text(0, 1, "Nobody. Give a tool a share, or no new agent can start.", th.Warn)
		return
	}
	at := 0.0
	for i, t := range s.tools {
		w := f.Ease("crew/share/"+t.ID, float64(t.Share)/float64(total), nil) * float64(f.W)
		x0, x1 := int(at+0.5), int(at+w+0.5)
		at += w
		col := color(th, t)
		if i != s.list.Cursor {
			col = canvas.Mix(th.BG, col, 0.62)
		}
		for x := x0; x < x1; x++ {
			f.Put(x, 1, '█', col)
			f.Put(x, 2, '▀', canvas.Mix(th.BG, col, 0.5))
		}
		if x1-x0 > canvas.Width(t.Name)+6 {
			f.Text(x0, 0, t.Name, canvas.Mix(color(th, t), th.Bright, 0.3))
			f.TextRight(x1-1, 0, fmt.Sprintf("%d%%", t.Share*100/total), th.Dim)
		}
	}
}

func (s *plans) inspect(f *frame.Frame, t *crew.Tool) {
	th := f.Theme
	col := color(th, t)
	g := kit.Panel{ID: "crew/tool", Icon: icon.Terminal, Title: strings.ToUpper(t.Name), Right: t.Vendor, Color: col}.Draw(f, f.Bounds())
	y := s.here(g, t)
	if y+3 >= g.H {
		return
	}
	x := kit.Pill(g, 0, y, "SIMULATED", th.Warn)
	word := map[crew.Status]string{
		crew.NotInstalled: "Not in the swarm. → adds it.", crew.SignedOut: "Not in the swarm. → adds it.", crew.Connecting: string(kit.Spin(f.Now)) + " Joining the swarm",
		crew.Ready: count(t.Agents, "agent") + " of the swarm on it", crew.Limited: "Its limit is reached",
	}[t.Status]
	g.Text(x, y, canvas.Trunc(word, g.W-x), th.Text)
	y += 2
	switch t.Status {
	case crew.SignedOut, crew.NotInstalled, crew.Connecting:
	case crew.Ready, crew.Limited:
		g.TextAttr(0, y, "USED", th.Dim, canvas.Bold)
		y++
		for _, w := range t.Windows {
			g.Text(0, y, w.Name, th.Text)
			c := th.Good
			if w.Used > 0.6 {
				c = th.Warn
			}
			if w.Used > 0.9 {
				c = th.Bad
			}
			bar := max(8, min(g.W-46, 60))
			kit.Bar(g, 18, y, bar, f.Ease("crew/used/"+t.ID+w.Name, w.Used, nil), c)
			g.TextAttr(20+bar, y, fmt.Sprintf("%3.0f%%", w.Used*100), th.Bright, canvas.Bold)
			g.Text(26+bar, y, "back "+w.Resets, th.Dim)
			y++
		}
		y++
		now := 0.0
		if n := len(t.Spark); n > 0 {
			now = t.Spark[n-1]
		}
		g.TextAttr(0, y, "TOKENS A SECOND", th.Dim, canvas.Bold)
		g.TextRight(g.W, y, kit.Num(int(now)), th.Bright)
		y++
		if h := min(g.H-y-3, 16); h > 2 {
			vs := plot.Tail(t.Spark, max(min(len(t.Spark), g.W*2), 2))
			_, hi := plot.Span(vs)
			kit.Area(g, "crew/used/"+t.ID, &s.field, canvas.Rect{Y: y, W: g.W, H: h}, vs, 0, max(hi, 1), col)
		}
	}
}

// here is what is really on this computer. It returns the row below.
func (s *plans) here(g *frame.Frame, t *crew.Tool) int {
	th := g.Theme
	found, known := s.ground.Tool(t.ID)
	if err := s.ground.Tools().Err; err != nil && !known {
		return kit.Paragraph(g, 0, 0, min(g.W, 70), err.Error(), th.Dim) + 1
	}
	x := kit.Pill(g, 0, 0, "LIVE", th.Good)
	word, tone := s.state(th, t.ID)
	x = g.Text(x, 0, word, tone) + 1
	g.Text(x, 0, canvas.Trunc(found.How, g.W-x), th.Text)
	y := 2
	pair := func(k, v string) {
		if v == "" {
			return
		}
		g.Text(0, y, k, th.Dim)
		g.Text(13, y, canvas.Trunc(v, g.W-13), th.Text)
		y++
	}
	pair("program", found.Path)
	pair("version", found.Version)
	pair("models", strings.Join(t.Models, ", "))
	pair("good at", strings.Join(t.Good, ", "))
	if !known {
		return y + 1
	}
	y++
	if found.Path == "" {
		return kit.Paragraph(g, 0, y, min(g.W, 70), "The program "+t.Command+" was not found on this computer. Install it, and it appears here.", th.Dim) + 1
	}
	x = kit.Button(g, 0, y, "Open it", "o", "crew/open", press{"o"})
	if found.Login != crew.In {
		kit.Button(g, x, y, "Sign in", "s", "crew/in", press{"s"})
	}
	y += 2
	return kit.Paragraph(g, 0, y, min(g.W, 70), t.Name+" takes over the terminal, and the cockpit is back when you leave it.", th.Dim) + 1
}
