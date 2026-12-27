package github

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
	"github.com/teddyjfpender/cockpit/internal/ui/hub"
	"github.com/teddyjfpender/cockpit/internal/ui/kit"
	"github.com/teddyjfpender/cockpit/internal/ui/widget/sheet"
)

// door is the sign-in page.
type door struct {
	open   bool
	cursor int
	sheet  sheet.Sheet
}

type doorPick struct{ to int }

type way struct {
	method port.SignInMethod
	name   string
	what   string
}

var ways = []way{
	{port.ViaCLI, "GitHub CLI", "Uses the login of gh on this computer. Nothing new is stored."},
	{port.ViaDevice, "Code in the browser", "Type a short code on github.com. The token goes into the system keychain."},
	{port.ViaToken, "Access token", "Paste a fine-grained token. It goes into the system keychain."},
	{port.ViaEnv, "Environment", "Uses GH_TOKEN or GITHUB_TOKEN. Nothing is stored."},
	{"", "Look around first", "Seven sample repositories, no account and no network."},
}

func (s *Screen) busyDoor() bool {
	return s.hub.Phase == hub.Working || s.hub.Phase == hub.AwaitingCode
}

func (s *Screen) doorKey(k string) tea.Cmd {
	l := kit.List{Cursor: s.door.cursor}
	switch {
	case k == "esc":
		if s.busyDoor() {
			s.hub.Cancel()
			return nil
		}
		s.door.open = false
	case s.hub.Phase == hub.AwaitingCode:
		if k == "c" {
			return frame.Send(frame.Copy{Text: s.hub.Device.UserCode, Say: "The code is on the clipboard"})
		}
		if k == "enter" || k == "o" {
			return frame.Send(frame.OpenURL{URL: s.hub.Device.URL})
		}
	case s.busyDoor():
	case s.hub.Phase == hub.SignedIn:
		if k == "x" {
			return s.leaveGitHub()
		}
	case l.Key(k, len(ways)):
		s.door.cursor = l.Cursor
	case k == "enter":
		return s.enter(s.door.cursor)
	}
	return nil
}

func (s *Screen) leaveGitHub() tea.Cmd {
	s.door.open = false
	return frame.Send(frame.Ask{
		Title: "Sign out of GitHub?", Yes: "Sign out", Then: s.hub.SignOut(),
		Body: "The cockpit forgets the sign-in and shows samples. A login of the GitHub CLI stays as it is.",
	})
}

func (s *Screen) enter(i int) tea.Cmd {
	s.door.cursor = i
	if s.hub.Phase == hub.SignedIn {
		return s.leaveGitHub()
	}
	w := ways[i]
	if w.method == "" {
		s.door.open = false
		return nil
	}
	if err := s.hub.Methods[w.method]; err != nil {
		return frame.Complain(err)
	}
	switch w.method {
	case port.ViaDevice:
		return s.hub.SignInDevice()
	case port.ViaToken:
		token := new(string)
		form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Token").EchoMode(huh.EchoModePassword).Validate(huh.ValidateNotEmpty()).Value(token).
			Description("To look, it needs read access to contents, pull requests, issues, actions and commit statuses. To comment and merge, write access. Checks that it may not read say NOT READ.")))
		return frame.Send(frame.Fill{Title: "Sign in with an access token", Form: form, Then: func() tea.Cmd {
			t := strings.TrimSpace(*token)
			*token = ""
			return s.hub.SignInToken(t)
		}})
	case port.ViaCLI, port.ViaEnv:
	}
	return s.hub.SignIn(w.method)
}

func (s *Screen) drawDoor(f *frame.Frame) {
	th := f.Theme
	if s.door.sheet.Map == nil {
		s.door.sheet.Atlas = s.atlas
		s.door.sheet.Open(s.atlas.Map(stack.RootMap))
	}
	s.door.sheet.Draw(f, sheet.Options{Quiet: true})
	f.Map(func(x, _ int, c canvas.Cell) canvas.Cell { // keep the map a backdrop
		k := 0.86
		if f.W > 120 {
			k = 0.62 + 0.3*(1-float64(x)/float64(f.W))
		}
		c.Fg, c.Bg = canvas.Mix(c.Fg, th.BG, k), canvas.Mix(c.Bg, th.BG, k)
		return c
	})
	w := min(74, f.W-4)
	h := min(24, f.H)
	r := f.Bounds().Center(w, h)
	if f.W > 130 {
		r.X = f.W / 9
	}
	g := f.Sub(r)
	kit.Big(g, 0, 0, "GITHUB", th.Bright)
	switch s.hub.Phase {
	case hub.SignedIn:
		s.doorSignedIn(g)
	case hub.AwaitingCode:
		s.doorCode(g)
	case hub.Working:
		g.TextAttr(0, 5, string(kit.Spin(f.Now))+" Asking GitHub who you are", th.Bright, canvas.Bold)
		g.Text(0, 7, "esc to stop", th.Dim)
	case hub.Resuming, hub.SignedOut:
		s.doorWays(g)
	}
}

func (s *Screen) doorWays(g *frame.Frame) {
	th := g.Theme
	g.Text(0, 4, "Sign in to see repositories, pull requests, issues and CI as they are now.", th.Text)
	y := 6
	for i, w := range ways {
		id := fmt.Sprintf("door/%d", i)
		r := canvas.Rect{Y: y, W: g.W, H: 3}
		lit := g.Lamp(id, i == s.door.cursor)
		g.Fill(r, canvas.Mix(th.BG, th.Raise, 0.35+0.65*max(lit, 0.5*g.Lamp(id+"/hot", g.Hot(id)))))
		for k := range 3 {
			c := g.At(0, y+k)
			c.R, c.Fg = '▌', canvas.Mix(th.Line, th.Accent, lit)
			g.Set(0, y+k, c)
		}
		x := g.TextAttr(3, y, w.name, th.Bright, canvas.Bold)
		g.Text(3, y+1, canvas.Trunc(w.what, g.W-4), th.Dim)
		if w.method != "" {
			err, known := s.hub.Methods[w.method]
			switch {
			case !known:
				g.Text(x+2, y, string(kit.Spin(g.Now)), th.Dim)
			case err != nil:
				g.TextRight(g.W-2, y, "NOT SET UP", th.Dim)
				if i == s.door.cursor {
					g.Text(3, y+2, canvas.Trunc(err.Error(), g.W-4), th.Warn)
				}
			default:
				g.TextRight(g.W-2, y, "READY", th.Good)
			}
		}
		g.Hit(r, id, doorPick{i})
		y += 3
	}
	if s.hub.Err != nil {
		kit.Paragraph(g, 0, y+1, g.W, "✗ "+s.hub.Err.Error(), th.Bad)
	}
}

func (s *Screen) doorCode(g *frame.Frame) {
	th := g.Theme
	g.Text(0, 4, "Open github.com/login/device and type this code:", th.Text)
	r := canvas.Rect{Y: 6, W: min(g.W, kit.BigWidth(s.hub.Device.UserCode)+6), H: 5}
	g.Fill(r, th.Raise)
	kit.Big(g, 3, 7, s.hub.Device.UserCode, th.Bright)
	left := max(0, time.Until(s.hub.DeviceEnd))
	g.Text(0, 12, string(kit.Spin(g.Now))+" Waiting for you to approve it. The code works for another "+kit.Took(left)+".", th.Dim)
	x := kit.Button(g, 0, 14, "Open the page", "enter", "door/url", frame.OpenURL{URL: s.hub.Device.URL})
	kit.Button(g, x+1, 14, "Copy the code", "c", "door/copy", frame.Copy{Text: s.hub.Device.UserCode, Say: "The code is on the clipboard"})
	g.Text(0, 16, "Never type a code that somebody sent you.", th.Dim)
}

func (s *Screen) doorSignedIn(g *frame.Frame) {
	th := g.Theme
	x := g.Text(0, 4, "Signed in as ", th.Text)
	g.TextAttr(x, 4, "@"+s.hub.Viewer.Login, th.Bright, canvas.Bold)
	how := map[string]string{
		string(port.ViaCLI): "through the GitHub CLI on this computer", string(port.ViaEnv): "with the token in the environment",
		string(port.ViaDevice): "with a code. The token is in the system keychain", string(port.ViaToken): "with an access token in the system keychain",
	}[s.hub.Config.SignIn()]
	g.Text(0, 5, how, th.Dim)
	q := s.hub.Quota()
	if q.Limit > 0 {
		g.Text(0, 7, "Requests left this hour", th.Dim)
		k := float64(q.Left) / float64(q.Limit)
		kit.Bar(g, 0, 8, min(40, g.W-20), k, th.Accent)
		g.Text(min(40, g.W-20)+2, 8, fmt.Sprintf("%d of %d, back in %s", q.Left, q.Limit, kit.Short(time.Until(q.Resets))), th.Text)
	}
	kit.Button(g, 0, 10, "Sign out", "x", "door/out", doorPick{0})
	g.Text(0, 12, "esc to close", th.Dim)
}
