package main

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// staged is a made-up computer, so that no picture shows anybody's own.
type staged struct{}

func (staged) all() *port.Here {
	return &port.Here{Tools: staged{}, Machine: staged{}, Clouds: staged{}}
}

func (staged) Tools(context.Context) ([]crew.Found, error) {
	return []crew.Found{
		{ID: "claude", Path: "/usr/local/bin/claude", Version: "2.1.358", Login: crew.In, How: "with a Max plan"},
		{ID: "codex", Path: "/usr/local/bin/codex", Version: "0.179.0", Login: crew.In, How: "with ChatGPT"},
		{ID: "antigravity"},
		{ID: "grok"},
		{ID: "cursor", Path: "/usr/local/bin/cursor-agent", Version: "2026.11.20"},
		{ID: "opencode", Path: "/usr/local/bin/opencode", Version: "1.17.13"},
		{ID: "crush"},
	}, nil
}

func (staged) Vitals(context.Context) (fleet.Vitals, error) {
	v := fleet.Vitals{
		At: time.Now(), System: "example 1.0", Load: 5.2, MemGB: 64, MemUsed: 38, DiskGB: 1000, DiskUsed: 612, In: 1.4e6, Out: 210e3, Rated: true, Up: 76 * time.Hour,
		Processes: []fleet.Process{
			{Name: "lean", Count: 6, CPU: 3.4, MemGB: 11.2},
			{Name: "claude", Count: 4, CPU: 0.9, MemGB: 2.1, Agent: true},
			{Name: "clang", Count: 8, CPU: 0.8, MemGB: 1.3},
			{Name: "opencode", Count: 1, CPU: 0.3, MemGB: 0.4, Agent: true},
			{Name: "cockpit", Count: 1, CPU: 0.1, MemGB: 0.1},
		},
	}
	for i := range 12 {
		v.Cores = append(v.Cores, 0.5+0.42*math.Sin(float64(i)*1.7))
	}
	return v, nil
}

func (staged) Servers(_ context.Context, p fleet.Place) ([]fleet.Rented, error) {
	since := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	switch p {
	case fleet.Hetzner:
		return []fleet.Rented{
			{Name: "forge-1", Kind: "ccx63", Region: "fsn1", State: "running", On: true, Cores: 48, MemGB: 192, Since: since, Hourly: 0.55, Currency: "€"},
			{Name: "forge-2", Kind: "ccx33", Region: "hel1", State: "off", Cores: 8, MemGB: 32, Since: since, Hourly: 0.1, Currency: "€"},
		}, nil
	case fleet.GCP:
		return nil, errors.New("gcloud says: you do not currently have an active account selected")
	case fleet.AWS, fleet.Local:
	}
	return nil, nil
}
