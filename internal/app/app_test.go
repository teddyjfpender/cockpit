package app

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/config"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/driver"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// cockpit is a whole cockpit with no way out: no browser, keychain or network.
func cockpit(t testing.TB, w, h int, set func(o *Options)) *driver.Driver {
	t.Helper()
	conf, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	wall := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	o := Options{Config: conf, Seed: 7, Keys: guest{}, Runners: guestRunners{}, Here: guestHere(), Solid: true, Open: func(string) error { return nil }, Wall: func() time.Time { return wall }}
	if set != nil {
		set(&o)
	}
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return driver.New(m, w, h)
}

func start(r frame.Route) func(*Options) { return func(o *Options) { o.Start = r } }

// Every screen must draw in every window, however silly, in every theme.
func TestEveryScreenFitsEveryWindow(t *testing.T) {
	sizes := [][2]int{{1, 1}, {20, 5}, {64, 20}, {80, 24}, {100, 30}, {113, 26}, {160, 45}, {240, 70}, {64, 90}, {300, 20}}
	for i, r := range frame.Routes {
		t.Run(string(r), func(t *testing.T) {
			t.Parallel()
			for k, size := range sizes {
				d := cockpit(t, size[0], size[1], func(o *Options) {
					o.Start = r
					o.Config.Theme = theme.All[(i+k)%len(theme.All)].ID
					o.Config.Pixels = []string{"solid", "dots"}[k%2]
				})
				d.Run(0.3)
				lines := strings.Split(d.Shell.View().Content, "\n")
				if len(lines) != size[1] {
					t.Errorf("%v: %d lines", size, len(lines))
				}
				if size[0] >= 64 && !strings.Contains(d.Text(), "COCKPIT") {
					t.Errorf("%v: no navigation:\n%s", size, d.Text())
				}
			}
		})
	}
}

// A user with no plan at all must not be able to break anything.
func TestRandomInput(t *testing.T) {
	keys := strings.Fields("up down left right enter esc tab shift+tab space pgup pgdown home end backspace ctrl+k " +
		"1 2 3 4 5 6 7 8 a b c d f g h i j k l m n o p r s t u v x y z L M [ ] + - < > ? /")
	for seed := range uint64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewPCG(seed, 1))
			w, h := 64+rng.IntN(140), 20+rng.IntN(40)
			d := cockpit(t, w, h, start(frame.Routes[int(seed)%len(frame.Routes)]))
			var did []string
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("%v after %v", p, did[max(0, len(did)-20):])
				}
			}()
			for range 350 {
				switch n := rng.IntN(20); {
				case n < 14:
					k := keys[rng.IntN(len(keys))]
					did = append(did, k)
					d.Key(k)
				case n < 17:
					x, y := rng.IntN(w), rng.IntN(h)
					did = append(did, fmt.Sprintf("click:%d,%d", x, y))
					d.Click(x, y)
				case n < 19:
					d.Send(tea.MouseWheelMsg{X: rng.IntN(w), Y: rng.IntN(h), Button: tea.MouseWheelDown})
				default:
					w, h = 64+rng.IntN(140), 20+rng.IntN(40)
					did = append(did, fmt.Sprintf("size:%d,%d", w, h))
					d.Send(tea.WindowSizeMsg{Width: w, Height: h})
				}
				d.Run(0.04)
			}
		})
	}
}

func TestTheSameSeedDrawsTheSamePicture(t *testing.T) {
	look := func() string {
		d := cockpit(t, 120, 36, start(frame.Swarm))
		d.Run(3)
		return d.Shell.View().Content
	}
	if a, b := look(), look(); a != b {
		t.Error("two runs with one seed differ")
	}
}

func TestMadeUpDataSaysSo(t *testing.T) {
	for _, r := range frame.Routes {
		d := cockpit(t, 150, 44, start(r))
		d.Run(0.5)
		for _, want := range []string{"SIMULATED SWARM", "GITHUB SAMPLE"} {
			if !strings.Contains(d.Text(), want) {
				t.Errorf("%s does not say %s", r, want)
			}
		}
	}
}

func TestStoppingTheSwarmStopsTime(t *testing.T) {
	d := cockpit(t, 150, 44, start(frame.Bridge))
	d.Key("space")
	d.Run(0.3)
	if !strings.Contains(d.Text(), "STOPPED") {
		t.Fatal("space did not stop the swarm")
	}
}

func TestVisitorsCannotReachTheHostsAccounts(t *testing.T) {
	ctx := context.Background()
	for m, err := range (guest{}).Available(ctx) {
		if err == nil {
			t.Errorf("a visitor may sign in by %v", m)
		}
	}
	if f, err := (guest{}).Resume(ctx); f != nil || err == nil {
		t.Error("a visitor got the host's sign-in")
	}
}

func TestServeAsksForKeysWhenOthersCanConnect(t *testing.T) {
	for _, at := range []string{"0.0.0.0:0", ":0", "192.0.2.1:0", "example.com:22"} {
		if err := Serve(context.Background(), ServeOptions{Listen: at, HostKey: t.TempDir() + "/k"}); err == nil || !strings.Contains(err.Error(), "authorized-keys") {
			t.Errorf("%s: %v", at, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	up := make(chan string, 1)
	done := make(chan error, 1)
	conf, _ := config.Load("")
	go func() {
		done <- Serve(ctx, ServeOptions{Listen: "127.0.0.1:0", HostKey: t.TempDir() + "/k", Config: *conf, Ready: func(a string) { up <- a }})
	}()
	select {
	case <-up:
	case err := <-done:
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func BenchmarkFrame(b *testing.B) {
	for _, r := range frame.Routes {
		b.Run(string(r), func(b *testing.B) {
			d := cockpit(b, 180, 50, start(r))
			d.Run(1)
			b.ReportAllocs()
			for b.Loop() {
				d.Shell.Step(1.0 / 60)
				_ = d.Shell.View()
			}
		})
	}
}
