// Package frame is the contract between the shell and everything it shows.
//
// Contract: a screen draws itself from scratch, every frame, into the Frame it is given,
// and keeps no copy of it. It reports what can be clicked while drawing, so that what is
// seen and what reacts can't drift apart. It changes the outside world only by returning
// commands and messages from Update.
package frame

import (
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/icon"
)

// Motion is how much may move.
type Motion uint8

// Motion levels.
const (
	Full  Motion = iota
	Calm         // no splash
	Still        // values jump to where they belong
)

// Frame is one screenful in the making, or a part of one.
type Frame struct {
	canvas.Canvas
	Theme  *theme.Theme
	World  *port.World
	Now    float64 // seconds since the cockpit started
	Wall   time.Time
	Dt     float64 // seconds since the last frame
	Pixels light.Pixels
	Icons  bool // the terminal has them; without, words stand alone
	Motion Motion
	store  *Store
}

// Store is what survives from frame to frame on behalf of drawing code: springs by
// name, and the places that can be clicked.
type Store struct {
	springs map[string]*springSlot
	sweeps  map[string]*sweep
	hits    []hit
	last    []hit
	hover   string
	round   uint64
}

type sweep struct {
	since float64
	seen  uint64
	done  bool
}

type springSlot struct {
	motion.Spring
	seen uint64
}

type hit struct {
	r   canvas.Rect // on the whole screen
	id  string
	msg tea.Msg
}

// NewStore makes an empty store.
func NewStore() *Store { return &Store{springs: map[string]*springSlot{}, sweeps: map[string]*sweep{}} }

// Begin starts a frame on the store. mx and my are where the mouse is, or -1.
func (s *Store) Begin(mx, my int) {
	s.last, s.hits = s.hits, s.last[:0]
	s.round++
	s.hover = ""
	if h, ok := s.at(mx, my); ok {
		s.hover = h.id
	}
	if s.round%600 == 0 { // forget springs nobody has asked for in a while
		for k, v := range s.springs {
			if s.round-v.seen > 600 {
				delete(s.springs, k)
			}
		}
	}
}

func (s *Store) at(x, y int) (hit, bool) {
	for _, v := range slices.Backward(s.last) {
		if v.r.Contains(x, y) {
			return v, true
		}
	}
	return hit{}, false
}

// Click is the message of whatever is drawn on top at (x, y), or nil.
func (s *Store) Click(x, y int) tea.Msg {
	for _, v := range slices.Backward(s.hits) {
		if v.r.Contains(x, y) {
			return v.msg
		}
	}
	return nil
}

// Mute forgets what can be clicked so far, because something now lies over it.
func (s *Store) Mute() { s.hits = s.hits[:0] }

// Busy reports whether any spring asked for lately is still moving.
func (s *Store) Busy() bool {
	for _, v := range s.springs {
		if v.seen == s.round && !v.Resting() {
			return true
		}
	}
	for _, v := range s.sweeps {
		if v.seen == s.round && !v.done {
			return true
		}
	}
	return false
}

// New makes the frame for a whole screen.
func New(c canvas.Canvas, th *theme.Theme, w *port.World, st *Store) *Frame {
	return &Frame{Canvas: c, Theme: th, World: w, store: st}
}

// Sub is the part of the frame inside r.
func (f *Frame) Sub(r canvas.Rect) *Frame {
	g := *f
	g.Canvas = f.Canvas.Sub(r)
	return &g
}

// Hit makes a rectangle clickable. The message goes to the current screen, or to the
// shell if the shell knows it. Later hits lie on top of earlier ones.
func (f *Frame) Hit(r canvas.Rect, id string, msg tea.Msg) {
	ox, oy := f.Origin()
	r.X, r.Y = r.X+ox, r.Y+oy
	f.store.hits = append(f.store.hits, hit{r, id, msg})
}

// Hot reports whether the mouse is over the hit with this ID.
func (f *Frame) Hot(id string) bool { return f.store.hover == id }

// Ease is a named value that moves to its target on a spring. The first time a name is
// used, the value starts at its target. A nil feel means [motion.Smooth].
func (f *Frame) Ease(name string, target float64, feel *motion.Feel) float64 {
	return f.EaseFrom(name, target, target, feel)
}

// EaseFrom is Ease with a starting point for a name that is new.
func (f *Frame) EaseFrom(name string, from, target float64, feel *motion.Feel) float64 {
	if feel == nil {
		feel = &motion.Smooth
	}
	s, ok := f.store.springs[name]
	if !ok {
		s = &springSlot{Spring: motion.At(from, feel)}
		f.store.springs[name] = s
	}
	fresh := s.seen != f.store.round
	s.seen, s.Target = f.store.round, target
	if f.Motion == Still {
		s.Snap(target)
	} else if fresh {
		s.Step(f.Dt)
	}
	return s.Pos
}

// Icon draws an icon and returns the column where its word begins. An icon that only
// repeats its word is left out where the terminal has none.
func (f *Frame) Icon(x, y int, r rune, col canvas.RGB) int {
	if r == 0 || !f.Icons && !icon.Alone(r) {
		return x
	}
	f.Put(x, y, r, col)
	return x + 2
}

// Sweep is how much of a chart to draw, from the left. It runs from 0 to 1 once, when the
// name is used for the first time: a chart that comes back is there at once.
func (f *Frame) Sweep(name string) float64 {
	const lasts = 0.4 // seconds
	s, ok := f.store.sweeps[name]
	if !ok {
		s = &sweep{since: f.Now, done: f.Motion == Still}
		f.store.sweeps[name] = s
	}
	s.seen = f.store.round
	if s.done {
		return 1
	}
	k := motion.Clamp((f.Now - s.since) / lasts)
	s.done = k >= 1
	return motion.InOut(k)
}

// Lamp is 1 for true and 0 for false, with a short fade between them.
func (f *Frame) Lamp(name string, on bool) float64 {
	t := 0.0
	if on {
		t = 1
	}
	return motion.Clamp(f.Ease(name, t, &motion.Snappy))
}

// Look is how light is drawn on this frame, with bloom and dither for a picture.
func (f *Frame) Look(bloom, dither float64) light.Look {
	if f.Theme.Light {
		bloom *= 0.5
	}
	return light.Look{Pixels: f.Pixels, Hot: f.Theme.Bright, Bloom: bloom, Dither: dither, Floor: 0.28}
}

// Screen is one full-size view of the cockpit.
type Screen interface {
	// Update handles a message. The shell sends keys, [Pointer] events, and the messages
	// that the screen itself attached to hits.
	Update(msg tea.Msg) tea.Cmd
	Draw(f *Frame)
	// Keys lists what works here, for the help line and the help page.
	Keys() []key.Binding
	// Typing reports whether keys are text at the moment. The shell then keeps its
	// single-letter shortcuts to itself.
	Typing() bool
}
