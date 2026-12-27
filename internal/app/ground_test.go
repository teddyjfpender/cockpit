package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/driver"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// place is a computer that counts what it is asked.
type place struct {
	mu     sync.Mutex
	asked  []string
	login  crew.Login
	clouds error
}

func (p *place) note(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, s)
}

func (p *place) times(s string) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.asked {
		if a == s {
			n++
		}
	}
	return n
}

func (p *place) Tools(context.Context) ([]crew.Found, error) {
	p.note("tools")
	return []crew.Found{{ID: "claude", Path: "/x/claude", Version: "9.8.7", Login: p.login}, {ID: "codex"}}, nil
}

func (p *place) Vitals(context.Context) (fleet.Vitals, error) {
	p.note("vitals")
	return fleet.Vitals{At: time.Now(), System: "testos 1", Cores: []float64{0.25, 0.75}, MemGB: 8, MemUsed: 4, Rated: true, Processes: []fleet.Process{{Name: "claude", Count: 3, CPU: 1.5, Agent: true}}}, nil
}

func (p *place) Servers(_ context.Context, c fleet.Place) ([]fleet.Rented, error) {
	p.note(string(c))
	if p.clouds != nil {
		return nil, p.clouds
	}
	return []fleet.Rented{{Name: "forge", Kind: "ccx63", State: "running", On: true, Hourly: 0.55, Currency: "€"}}, nil
}

func groundWith(t *testing.T, p *place, r frame.Route) *driver.Driver {
	t.Helper()
	d := cockpit(t, 160, 50, func(o *Options) { o.Start, o.Here = r, &port.Here{Tools: p, Machine: p, Clouds: p} })
	d.Run(0.3)
	return d
}

func TestThisComputerIsReal(t *testing.T) {
	d := groundWith(t, &place{}, frame.Fleet)
	see(t, d, "THIS COMPUTER", "LIVE", "testos 1", "50% of 2 cores", "4 of 8 GB", "claude ×3", "AI TOOL")
}

func TestCloudsAreReadOnlyWhenAsked(t *testing.T) {
	p := &place{}
	d := groundWith(t, p, frame.Fleet)
	see(t, d, "NOT READ", "through hcloud")
	for _, c := range fleet.Clouds {
		if p.times(string(c)) != 0 {
			t.Fatalf("%s was read before the user asked", c)
		}
	}
	d.Key("enter")
	see(t, d, "1 machine", "forge", "€0.550/h", "RUNNING")
	if !slices.Equal(d.Shell.Config.Clouds, []fleet.Place{fleet.Hetzner}) {
		t.Errorf("it remembers %v", d.Shell.Config.Clouds)
	}
	if p.times(string(fleet.AWS)) != 0 {
		t.Error("it read more than the user asked for")
	}
	d.Key("x")
	see(t, d, "is not read any more")
	if strings.Contains(d.Text(), "forge") || len(d.Shell.Config.Clouds) != 0 {
		t.Error("it is still there")
	}
}

func TestACloudThatSaysNo(t *testing.T) {
	d := groundWith(t, &place{clouds: errors.New("hcloud says: token is not valid")}, frame.Fleet)
	d.Key("enter")
	see(t, d, "NO ANSWER", "token is not valid")
}

func TestToolsOnThisComputer(t *testing.T) {
	p := &place{login: crew.Out}
	d := groundWith(t, p, frame.Crew)
	if p.times("tools") != 0 {
		t.Error("the tools were looked for before anybody wanted to see them")
	}
	d.Key("tab", "tab")
	see(t, d, "SIGNED OUT", "9.8.7", "/x/claude", "NOT INSTALLED", "SIMULATED")
	d.Key("enter")
	see(t, d, "only be opened on your own computer")

	var acts []port.ToolAct
	d.Shell.Hand = func(id string, act port.ToolAct, done func(error) tea.Msg) (tea.Cmd, error) {
		if id != "claude" {
			t.Errorf("it opened %s", id)
		}
		acts = append(acts, act)
		p.login = crew.In
		return func() tea.Msg { return done(nil) }, nil
	}
	d.Key("s")
	see(t, d, "SIGNED IN") // it looks again when the user comes back
	d.Key("s")
	see(t, d, "is signed in already")
	d.Key("enter")
	d.Run(0.2)
	if !slices.Equal(acts, []port.ToolAct{port.ToolSignIn, port.ToolOpen}) {
		t.Errorf("got %v", acts)
	}
	d.Key("down", "enter")
	see(t, d, "Codex is not installed")
}

func TestVisitorsSeeNothingOfTheHost(t *testing.T) {
	d := cockpit(t, 160, 50, start(frame.Fleet))
	see(t, d, "not shown over SSH")
	d.Key("enter")
	see(t, d, "NO ANSWER")
}
