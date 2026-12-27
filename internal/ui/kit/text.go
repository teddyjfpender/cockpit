package kit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/swarm"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
)

// Ago writes how long ago something was: 40s, 12m, 5h, 3d, 8w.
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return Short(now.Sub(t))
}

// Short writes a duration in one unit.
func Short(d time.Duration) string {
	switch d = max(d, 0); {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
	return fmt.Sprintf("%dw", int(d.Hours()/24/7))
}

// Took writes a duration in minutes and seconds: 48s, 3:07, 1:02:10.
func Took(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%d:%02d", s/60, s%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

// Unmark takes the Markdown marks out of a short text.
func Unmark(s string) string { return strings.NewReplacer("**", "", "`", "").Replace(s) }

// Num writes a count in at most five characters: 940, 12.4k, 3.1M.
func Num(n int) string {
	switch v := float64(n); {
	case n < 1000:
		return strconv.Itoa(n)
	case v < 99950:
		return strings.Replace(fmt.Sprintf("%.1fk", v/1e3), ".0k", "k", 1)
	case v < 999500:
		return fmt.Sprintf("%.0fk", v/1e3)
	default:
		return fmt.Sprintf("%.1fM", v/1e6)
	}
}

// Val writes a measurement with three significant digits.
func Val(v float64) string {
	switch a := math.Abs(v); {
	case a >= 1000:
		return Num(int(math.Round(v)))
	case a >= 100:
		return fmt.Sprintf("%.0f", v)
	case a >= 10:
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%.2f", v)
	}
}

// Money writes US dollars.
func Money(v float64) string {
	if v >= 100 {
		return "$" + group(int(math.Round(v)))
	}
	return fmt.Sprintf("$%.2f", v)
}

func group(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Percent writes a change with its sign.
func Percent(v float64) string { return fmt.Sprintf("%+.1f%%", v*100) }

// StateMark is the sign and colour of a CI state. Always show the word beside it, or
// where there is no room, on the selected row.
func StateMark(th *theme.Theme, s forge.State, now float64) (rune, canvas.RGB) {
	switch s {
	case forge.Passed:
		return icon.Passed, th.Good
	case forge.Failed:
		return icon.Failed, th.Bad
	case forge.Running:
		return Spin(now), th.Warn
	case forge.Queued:
		return icon.Queued, th.Warn
	case forge.Cancelled:
		return icon.Cancelled, th.Dim
	case forge.Skipped:
		return icon.Skipped, th.Dim
	case forge.NoChecks, forge.Unread:
	}
	return icon.Unknown, th.Dim
}

// PullIcon is the icon of a pull request's state.
func PullIcon(s forge.PullState) rune {
	return [...]rune{icon.PullOpen, icon.PullDraft, icon.PullMerged, icon.PullClosed}[s]
}

// ActivityIcon is the icon of what an agent does.
func ActivityIcon(a swarm.Activity) rune {
	return [...]rune{icon.Idea, icon.Book, icon.Pencil, icon.Beaker, icon.Proof, icon.Watch, icon.Review, icon.Queued, icon.Blocked, icon.Stopped}[a]
}

// PullColor is the colour of a pull request's state.
func PullColor(th *theme.Theme, s forge.PullState) canvas.RGB {
	return [...]canvas.RGB{th.Good, th.Dim, th.Route("elizabeth"), th.Bad}[s]
}

// VerdictColor is the colour of a review verdict.
func VerdictColor(th *theme.Theme, v forge.Verdict) canvas.RGB {
	switch v {
	case forge.Approved:
		return th.Good
	case forge.ChangesRequested:
		return th.Bad
	case forge.ReviewNeeded:
		return th.Warn
	case forge.NoReview, forge.Commented, forge.Dismissed:
	}
	return th.Dim
}

// ActivityColor is the colour of what an agent does.
func ActivityColor(th *theme.Theme, a swarm.Activity) canvas.RGB {
	switch a {
	case swarm.Thinking:
		return th.Route("piccadilly")
	case swarm.Reading:
		return th.Route("dlr")
	case swarm.Editing:
		return th.Route("lioness")
	case swarm.Testing:
		return th.Route("tramlink")
	case swarm.Proving:
		return th.Route("elizabeth")
	case swarm.Timing:
		return th.Route("overground")
	case swarm.Reviewing:
		return th.Route("hammersmith")
	case swarm.Blocked:
		return th.Bad
	case swarm.Waiting, swarm.Paused:
	}
	return th.Dim
}

var spinner = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// Spin is the spinner's rune at a moment.
func Spin(now float64) rune { return spinner[int(now*12)%len(spinner)] }

// Pill writes a word on a coloured ground and returns the column after it.
func Pill(f *frame.Frame, x, y int, word string, col canvas.RGB) int {
	bg := canvas.Mix(f.Theme.BG, col, 0.24)
	w := canvas.Width(word) + 2
	for i := range w {
		f.Set(x+i, y, canvas.Cell{Bg: bg})
	}
	f.TextAttr(x+1, y, word, col, canvas.Bold)
	return x + w + 1
}

// Tag writes a label with the colour GitHub gives it, made readable on this theme.
func Tag(f *frame.Frame, x, y int, l forge.Label) int {
	return Pill(f, x, y, canvas.Trunc(l.Name, 18), Legible(f.Theme, canvas.Hex(l.Color)))
}

// Legible moves a foreign colour towards the text colour until it can be read.
func Legible(th *theme.Theme, c canvas.RGB) canvas.RGB {
	for range 8 {
		if theme.Contrast(c, th.BG) >= 4.5 {
			break
		}
		c = canvas.Mix(c, th.Bright, 0.25)
	}
	return c
}

// Pair writes a quiet label and its value, and returns the column after them.
func Pair(f *frame.Frame, x, y int, label, value string) int {
	x = f.Text(x, y, label+" ", f.Theme.Dim)
	return f.TextAttr(x, y, value, f.Theme.Bright, canvas.Bold) + 2
}

// Paragraph writes wrapped text and returns the row after it.
func Paragraph(f *frame.Frame, x, y, w int, s string, col canvas.RGB) int {
	for _, l := range canvas.Wrap(s, w) {
		f.Text(x, y, l, col)
		y++
	}
	return y
}

// Shimmer draws rows that stand in for something on its way, with a light passing over.
func Shimmer(f *frame.Frame, rows int) {
	for y := range min(rows, f.H) {
		w := int(float64(f.W-2) * (0.45 + 0.5*motion.Hash(y, 3)))
		for x := range w {
			k := math.Exp(-math.Pow((math.Mod(f.Now*46-float64(y*4), float64(f.W)+60)-20-float64(x))/9, 2))
			f.Put(1+x, y, '▁', canvas.Mix(f.Theme.Raise, f.Theme.Dim, k*0.8))
		}
	}
}

// Empty explains why there is nothing to show, and what to do about it.
func Empty(f *frame.Frame, head, why string) {
	lines := canvas.Wrap(why, min(f.W-4, 56))
	y := max(0, (f.H-len(lines)-2)/2)
	f.TextAttr((f.W-canvas.Width(head))/2, y, head, f.Theme.Bright, canvas.Bold)
	for i, l := range lines {
		f.TextCenter(y+1+i, l, f.Theme.Dim)
	}
}

// Many counts things: "1 FILE", "12 FILES", "30+ FILES" if there are more.
func Many(n int, more bool, what string) string {
	plus, s := "", "s"
	if what == strings.ToUpper(what) {
		s = "S"
	}
	if more {
		plus = "+"
	} else if n == 1 {
		s = ""
	}
	return strconv.Itoa(n) + plus + " " + what + s
}

// Ticks writes the labels of an axis from hi down to lo, with as many digits as it takes
// to tell them apart.
func Ticks(lo, hi float64, n int) []string {
	unit, word := 1.0, ""
	switch top := max(math.Abs(lo), math.Abs(hi)); {
	case top >= 999500:
		unit, word = 1e6, "M"
	case top >= 1000:
		unit, word = 1e3, "k"
	}
	step := (hi - lo) / float64(max(n-1, 1)) / unit
	digits := 0
	if step > 0 {
		digits = min(max(int(math.Ceil(-math.Log10(step))), 0), 4)
	}
	out := make([]string, n)
	for i := range out {
		out[i] = strconv.FormatFloat(hi/unit-step*float64(i), 'f', digits, 64) + word
	}
	return out
}
