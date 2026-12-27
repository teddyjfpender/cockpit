package github

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
)

// runView is one open CI run: its jobs, and the log of one of them.
type runView struct {
	run    forge.Run
	job    int64 // the one chosen, or 0 for the one that matters most
	scroll kit.Scroll
	side   int   // columns scrolled to the right
	laid   int64 // the job whose log has been put at its first error
	height int
}

type pickJob struct{ id int64 }

func (s *Screen) openRun(r forge.Run, job int64) {
	s.run, s.focus = &runView{run: r, job: job}, onRun
}

// theRun is the open run as it is now, if the list knows more than when it was opened.
func (s *Screen) theRun() forge.Run {
	for _, r := range s.hub.Runs(s.run.run.Ref).Val {
		if r.ID == s.run.run.ID {
			return r
		}
	}
	return s.run.run
}

func (s *Screen) jobs() []forge.Job { return s.hub.Jobs(s.run.run.Ref, s.run.run.ID).Val }

// theJob is the job in view: the one chosen, or the first that failed.
func (s *Screen) theJob() (forge.Job, bool) {
	js := s.jobs()
	i := slices.IndexFunc(js, func(j forge.Job) bool { return j.ID == s.run.job })
	for _, st := range []forge.State{forge.Failed, forge.Running, forge.Cancelled} {
		if i < 0 {
			i = slices.IndexFunc(js, func(j forge.Job) bool { return j.State == st })
		}
	}
	if len(js) == 0 {
		return forge.Job{}, false
	}
	return js[max(i, 0)], true
}

// wantRun reads the jobs, and the log of the one in view once there is one.
func (s *Screen) wantRun() []cmd {
	r := s.run.run
	out := []cmd{s.hub.WantRuns(r.Ref), s.hub.WantJobs(r.Ref, r.ID)}
	if j, ok := s.theJob(); ok && hasLog(j) {
		out = append(out, s.hub.WantLog(r.Ref, j.ID))
	}
	return out
}

func hasLog(j forge.Job) bool { return !j.State.Live() && j.State != forge.Skipped }

func (s *Screen) runKeys(k string) cmd {
	v := s.run
	switch k {
	case "esc":
		s.back()
	case "tab", "shift+tab":
		js := s.jobs()
		if j, ok := s.theJob(); ok {
			i, d := slices.IndexFunc(js, func(x forge.Job) bool { return x.ID == j.ID }), 1
			if k == "shift+tab" {
				d = len(js) - 1
			}
			v.job, v.side = js[(i+d)%len(js)].ID, 0
		}
	case "n", "p", "N":
		return s.nextError(k == "n")
	case "right", "l":
		v.side += 8
	case "left", "h":
		v.side = max(0, v.side-8)
	case "w":
		return s.giveRun(s.theRun())
	case "R":
		return s.rerun(s.theRun())
	case "o":
		return s.browse()
	default:
		v.scroll.Key(k)
	}
	return nil
}

func (s *Screen) nextError(down bool) cmd {
	j, _ := s.theJob()
	es := s.hub.Log(s.run.run.Ref, j.ID).Val.Errors()
	if len(es) == 0 {
		return frame.Say("No line of this log is marked as an error")
	}
	at, to := s.run.scroll.Top, -1
	for _, e := range es {
		if top := s.run.above(e); down && top > at && to < 0 || !down && top < at {
			to = top
		}
	}
	if to >= 0 {
		s.run.scroll.Top = to
	}
	return nil
}

// above is where to scroll so that a line stands low in the view: what led to an error is
// above it.
func (v *runView) above(line int) int { return max(0, line-max(v.height-4, 0)) }

func (v *runView) keys() []key.Binding {
	return []key.Binding{
		kit.Bind("↑↓", "scroll"), kit.Bind("tab", "next job"), kit.Bind("n/p", "error"), kit.Bind("w", "give to an agent"),
		kit.Bind("R", "run failed again"), kit.Bind("←→", "sideways"), kit.Bind("esc", "back"),
	}
}

func (s *Screen) drawRun(f *frame.Frame) {
	th := f.Theme
	r := s.theRun()
	x := f.Text(0, 0, "‹ ", th.Accent)
	x = f.Text(x, 0, r.Ref.String()+" ", th.Dim)
	f.Hit(canvas.Rect{W: x, H: 1}, "gh/back", goBack{})
	mark, col := kit.StateMark(th, r.State, f.Now)
	x = f.TextAttr(x, 0, string(mark)+" "+r.State.String(), col, canvas.Bold) + 2
	name := r.Workflow
	if r.Number > 0 {
		name += fmt.Sprintf(", run %d", r.Number)
	}
	f.Text(x, 0, canvas.Trunc(name, f.W-x-8), th.Text)
	if !r.StartedAt.IsZero() {
		f.TextRight(f.W, 0, kit.Took(r.Took(f.Wall)), th.Dim)
	}
	f.TextAttr(0, 1, canvas.Trunc(r.Title, f.W), th.Bright, canvas.Bold)
	x = f.Icon(0, 2, icon.Branch, th.Dim)
	x = f.Text(x, 2, canvas.Trunc(r.Branch, f.W/2), th.Accent) + 2
	x = f.Icon(x, 2, icon.Commit, th.Dim)
	f.Text(x, 2, forge.Commit{SHA: r.SHA}.Short()+"  "+r.Event, th.Dim)
	_, rest := f.Bounds().CutTop(4)
	jobs := s.hub.Jobs(r.Ref, r.ID)
	g := f.Sub(rest)
	switch {
	case trouble(g, jobs.Err, jobs.Known):
		return
	case !jobs.Known:
		kit.Shimmer(g, 14)
		return
	case len(jobs.Val) == 0:
		kit.Empty(g, "No jobs", "GitHub lists none for this run.")
		return
	}
	j, _ := s.theJob()
	left, right := rest.CutLeft(34)
	if f.W < 90 {
		left, right = rest.CutTop(min(len(jobs.Val)+1, rest.H/3))
		_, right = right.CutTop(1)
	} else {
		_, right = right.CutLeft(2)
	}
	s.drawRunJobs(f.Sub(left), jobs.Val, j.ID)
	s.drawLog(f.Sub(right), j)
}

// drawRunJobs lists the jobs, and the steps of the one in view if there is room.
func (s *Screen) drawRunJobs(f *frame.Frame, js []forge.Job, at int64) {
	th := f.Theme
	g := kit.Panel{ID: "gh/run/jobs", Title: "JOBS", Icon: icon.Tasks, Right: strconv.Itoa(len(js))}.Draw(f, f.Bounds())
	i := slices.IndexFunc(js, func(j forge.Job) bool { return j.ID == at })
	steps := js[i].Steps
	if len(js)+len(steps)+2 > g.H {
		steps = nil
	}
	first := max(0, min(i-g.H/2, len(js)-g.H))
	y := 0
	line := func(x int, name string, st forge.State, took string, col canvas.RGB, a canvas.Attr) {
		mark, c := kit.StateMark(th, st, f.Now)
		g.TextAttr(x, y, string(mark), c, canvas.Bold)
		g.TextAttr(x+2, y, canvas.Trunc(name, g.W-x-4-len(took)), col, a)
		g.TextRight(g.W-1, y, took, th.Dim)
		y++
	}
	for n, j := range js[first:] {
		if y >= g.H {
			return
		}
		id := fmt.Sprintf("gh/run/job/%d", j.ID)
		took, col, a := "", th.Text, canvas.Attr(0)
		if !j.StartedAt.IsZero() && !j.EndedAt.IsZero() {
			took = kit.Took(j.EndedAt.Sub(j.StartedAt))
		} else if j.State == forge.Running {
			took = kit.Took(f.Wall.Sub(j.StartedAt))
		}
		if g.Hot(id) {
			col = th.Bright
		}
		if first+n == i {
			col, a = th.Bright, canvas.Bold
			kit.Glide(g, float64(y), 1, true)
		}
		g.Hit(canvas.Rect{Y: y, W: g.W, H: 1}, id, pickJob{j.ID})
		line(1, j.Name, j.State, took, col, a)
		if first+n != i {
			continue
		}
		for _, st := range steps {
			took := ""
			if !st.StartedAt.IsZero() && !st.EndedAt.IsZero() {
				took = kit.Took(st.EndedAt.Sub(st.StartedAt))
			}
			line(3, st.Name, st.State, took, th.Dim, 0)
		}
	}
}

// drawLog shows what a job has printed, from the first error if there is one.
func (s *Screen) drawLog(f *frame.Frame, j forge.Job) {
	th := f.Theme
	v := s.run
	slot := s.hub.Log(v.run.Ref, j.ID)
	log := slot.Val
	errs := log.Errors()
	note := ""
	if slot.Known {
		note = atMost(len(log.Lines), 0, "line")
		if log.Cut {
			note = "the last " + note
		}
		if len(errs) > 0 {
			note = atMost(len(errs), 0, "error") + ", " + note
		}
	}
	_, col := kit.StateMark(th, j.State, f.Now)
	g := kit.Panel{ID: "gh/run/log", Icon: icon.Log, Title: strings.ToUpper(j.Name), Right: note, Color: col, Focus: true}.Draw(f, f.Bounds())
	v.height = g.H
	switch {
	case j.State == forge.Skipped:
		kit.Empty(g, "This job was skipped", "So it has printed nothing.")
		return
	case !hasLog(j):
		kit.Empty(g, "The job has not ended", "GitHub hands out a log once its job has ended. It appears here by itself.")
		return
	case trouble(g, slot.Err, slot.Known):
		return
	case !slot.Known:
		kit.Shimmer(g, 14)
		return
	case len(log.Lines) == 0:
		kit.Empty(g, "The log is empty", "This job has printed nothing.")
		return
	}
	if v.laid != j.ID {
		v.laid = j.ID
		v.scroll = kit.Scroll{ID: fmt.Sprintf("gh/log/%d", j.ID)}
		if len(errs) > 0 {
			v.scroll.Top = v.above(errs[0])
		} else if j.State != forge.Passed {
			v.scroll.Top = len(log.Lines)
		}
	}
	first := v.scroll.View(g, len(log.Lines))
	for y := range min(g.H, len(log.Lines)-first) {
		drawLogLine(g.Sub(canvas.Rect{Y: y, W: g.W - 2, H: 1}), log.Lines[first+y], v.side)
	}
}

func drawLogLine(f *frame.Frame, l forge.LogLine, side int) {
	th := f.Theme
	col, a, mark := th.Text, canvas.Attr(0), ' '
	switch l.Kind {
	case forge.Began:
		col, a, mark = th.Bright, canvas.Bold, '▸'
	case forge.Command:
		col, mark = th.Accent, '$'
	case forge.Warned:
		col, mark = th.Warn, '!'
	case forge.Suspect:
		col = th.Bad
	case forge.Broke:
		col, a, mark = th.Bad, canvas.Bold, icon.Failed
		f.Fill(f.Bounds(), canvas.Mix(th.BG, th.Bad, 0.16))
	case forge.Said:
	}
	f.Put(0, 0, mark, col)
	text := []rune(l.Text)
	text = text[min(side, len(text)):]
	f.TextAttr(2, 0, canvas.Trunc(string(text), f.W-2), col, a)
}

// openCheck opens the log of a check. If n is negative, it is the first one that failed.
func (s *Screen) openCheck(n int) cmd {
	d := s.detail()
	if n < 0 {
		n = slices.IndexFunc(d.Checks, func(c forge.Check) bool { return c.State == forge.Failed })
	}
	if n < 0 || n >= len(d.Checks) {
		return frame.Say("No check has failed")
	}
	c := d.Checks[n]
	switch {
	case c.Job != 0:
		s.openRun(forge.Run{Ref: s.pull.ref, ID: c.Run, Workflow: c.Workflow, Title: d.Title, Branch: d.Head, SHA: d.HeadSHA, State: c.State, URL: c.URL}, c.Job)
		return nil
	case c.URL != "":
		return frame.Send(frame.OpenURL{URL: c.URL}) // another service keeps this one
	}
	return frame.Say("GitHub says nothing about where this check's log is")
}
