// Package driver runs the cockpit without a terminal, for tests, screenshots and films.
// Time only passes when it is told to.
package driver

import (
	"reflect"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/ui/shell"
)

// Driver feeds a shell with input and with the results of its commands.
type Driver struct {
	Shell *shell.Shell
	msgs  chan tea.Msg
	Quit  bool
	Seen  func(tea.Msg) // gets every message before the shell does, if it is set
}

// New starts the shell in a window of w by h cells.
func New(s *shell.Shell, w, h int) *Driver {
	d := &Driver{Shell: s, msgs: make(chan tea.Msg, 4096)}
	d.Send(tea.WindowSizeMsg{Width: w, Height: h})
	d.run(s.Init())
	d.Settle(15 * time.Millisecond)
	return d
}

func (d *Driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		if msg := cmd(); msg != nil {
			d.msgs <- msg
		}
	}()
}

// Send gives the shell a message, as the terminal would.
func (d *Driver) Send(msg tea.Msg) {
	if d.Seen != nil {
		d.Seen(msg)
	}
	switch m := msg.(type) {
	case tea.BatchMsg:
		for _, c := range m {
			d.run(c)
		}
		return
	case tea.QuitMsg:
		d.Quit = true
		return
	}
	t := reflect.TypeOf(msg)
	if t.Name() == "tick" { // the driver is the clock
		return
	}
	if t.Name() == "sequenceMsg" { // Bubble Tea keeps this type to itself
		v := reflect.ValueOf(msg)
		for i := range v.Len() {
			if c, ok := reflect.TypeAssert[tea.Cmd](v.Index(i)); ok && c != nil {
				if m := c(); m != nil {
					d.Send(m)
				}
			}
		}
		return
	}
	_, cmd := d.Shell.Update(msg)
	d.run(cmd)
}

// Settle handles the results of commands until none has come for a while.
func (d *Driver) Settle(quiet time.Duration) {
	for {
		select {
		case m := <-d.msgs:
			d.Send(m)
		case <-time.After(quiet):
			return
		}
	}
}

// Run lets time pass, at 60 frames a second.
func (d *Driver) Run(seconds float64) {
	for range int(seconds * 60) {
		d.run(d.Shell.Step(1.0 / 60))
		d.Shell.Canvas()
		for more := true; more; {
			select {
			case m := <-d.msgs:
				d.Send(m)
			default:
				more = false
			}
		}
	}
	d.Settle(5 * time.Millisecond)
	d.Shell.Canvas()
}

var named = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
	"right": tea.KeyRight, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd, "backspace": tea.KeyBackspace,
}

// Key presses keys by name: "down", "ctrl+k", "a".
func (d *Driver) Key(keys ...string) {
	for _, k := range keys {
		var p tea.KeyPressMsg
		if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
			p.Mod, k = tea.ModCtrl, rest
		} else if rest, ok := strings.CutPrefix(k, "shift+"); ok {
			p.Mod, k = tea.ModShift, rest
		}
		switch c, ok := named[k]; {
		case ok:
			p.Code = c
		case k == "space":
			p.Code, p.Text = tea.KeySpace, " "
		default:
			p.Code = []rune(k)[0]
			if p.Mod == 0 {
				p.Text = k
			}
		}
		d.Send(p)
		d.Settle(5 * time.Millisecond)
	}
}

// Type presses a key for each letter.
func (d *Driver) Type(s string) {
	for _, r := range s {
		if r == ' ' {
			d.Key("space")
			continue
		}
		d.Key(string(r))
	}
}

// Click presses and releases the mouse.
func (d *Driver) Click(x, y int) {
	m := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
	d.Send(tea.MouseClickMsg(m))
	d.Send(tea.MouseReleaseMsg(m))
	d.Settle(5 * time.Millisecond)
}

// Text is what the screen says, without colours.
func (d *Driver) Text() string { return Text(d.Shell.Canvas()) }

// Text is what a canvas says, without colours.
func Text(c canvas.Canvas) string {
	var b strings.Builder
	for y := range c.H {
		for x := range c.W {
			switch r := c.At(x, y).R; {
			case r > 0:
				b.WriteRune(r)
			case r == 0:
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}
