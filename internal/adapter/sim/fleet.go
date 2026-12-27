package sim

import (
	"math"
	"math/rand/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
)

func makeFleet(rng *rand.Rand) ([]*fleet.Host, fleet.Budget) {
	hosts := []*fleet.Host{
		{Name: "m5-max", Place: fleet.Local, Region: "desk", Kind: "MacBook Pro", Cores: make([]float64, 16), MemGB: 128, Slots: 8, UpHours: 212},
		{Name: "judge-01", Place: fleet.Hetzner, Region: "fsn1", Kind: "AX162-R", Cores: make([]float64, 48), MemGB: 256, Slots: 4, Hourly: 0.41, UpHours: 1960},
		{Name: "forge-01", Place: fleet.Hetzner, Region: "fsn1", Kind: "AX102", Cores: make([]float64, 32), MemGB: 128, Slots: 12, Hourly: 0.19, UpHours: 1604},
		{Name: "forge-02", Place: fleet.Hetzner, Region: "hel1", Kind: "AX102", Cores: make([]float64, 32), MemGB: 128, Slots: 12, Hourly: 0.19, UpHours: 910},
		{Name: "prover-a", Place: fleet.AWS, Region: "eu-central-1", Kind: "c8g.12xlarge", Cores: make([]float64, 48), MemGB: 96, Slots: 10, Hourly: 1.92, UpHours: 74},
		{Name: "replay-a", Place: fleet.GCP, Region: "europe-west4", Kind: "c4-highmem-16", Cores: make([]float64, 16), MemGB: 124, Slots: 6, Hourly: 1.05, UpHours: 31},
		{Name: "burst-7", Place: fleet.GCP, Region: "europe-west4", Kind: "c4-standard-8", Status: fleet.Stopped, Cores: make([]float64, 8), MemGB: 30, Slots: 4, Hourly: 0.42},
	}
	services := map[string][]fleet.Service{
		"m5-max":   {{Name: "cockpit"}, {Name: "agent-runner"}, {Name: "perseverance devnet", Note: "4 validators"}},
		"judge-01": {{Name: "bench-judge", Note: "pinned, one job at a time"}, {Name: "result-store"}},
		"forge-01": {{Name: "agent-runner"}, {Name: "build-cache", Note: "1.4 TB"}, {Name: "merge-queue"}},
		"forge-02": {{Name: "agent-runner"}, {Name: "fuzz-farm", Note: "12 corpora"}},
		"prover-a": {{Name: "agent-runner"}, {Name: "lean-server"}, {Name: "proof-cache"}},
		"replay-a": {{Name: "snos-replay"}, {Name: "archive-reader", Note: "mainnet"}},
		"burst-7":  {{Name: "agent-runner"}},
	}
	for _, h := range hosts {
		h.Services = services[h.Name]
		h.DiskUsed = 0.2 + 0.6*rng.Float64()
		if h.Status == fleet.Up {
			h.MemUsed = h.MemGB * (0.3 + 0.3*rng.Float64())
		}
	}
	bills := []fleet.Bill{
		{Name: "Hetzner", Month: 512, Forecast: 588},
		{Name: "AWS", Month: 341, Forecast: 402},
		{Name: "GCP", Month: 96, Forecast: 131},
		{Name: "Claude Code", Model: true, Month: 400, Forecast: 400},
		{Name: "Codex", Model: true, Month: 200, Forecast: 200},
		{Name: "API usage", Model: true, Month: 612, Forecast: 745},
	}
	for i := range bills {
		b := &bills[i]
		left := b.Month
		for d := range 26 {
			v := b.Month / 26 * (0.5 + rng.Float64())
			if d == 25 {
				v = max(left, 0)
			}
			b.Daily = append(b.Daily, v)
			left -= v
		}
	}
	return hosts, fleet.Budget{Monthly: 2800, Bills: bills}
}

func (s *Sim) host(name string) *fleet.Host {
	for _, h := range s.w.Hosts {
		if h.Name == name {
			return h
		}
	}
	return nil
}

func (s *Sim) stepFleet() {
	t := s.w.Clock.Seconds()
	sample := s.w.Clock%sampling == 0
	for hi, h := range s.w.Hosts {
		aim := 0.0
		if h.Status == fleet.Up || h.Status == fleet.Draining {
			aim = 0.12 + 0.78*float64(h.Agents)/float64(max(h.Slots, 1))
			h.UpHours += tick.Hours()
			h.MemUsed += (h.MemGB*(0.25+0.5*aim) - h.MemUsed) * 0.01
		}
		for i := range h.Cores {
			// Work wanders over the cores, so that neighbours look alike.
			wave := motion.Noise(hi*100+i/4, t/3) * motion.Noise(hi*977+i, t*1.4)
			want := motion.Clamp(aim * (0.35 + 1.5*wave))
			if aim == 0 {
				want = 0
			}
			h.Cores[i] += (want - h.Cores[i]) * 0.2
		}
		h.NetMbps = aim * 420 * (0.4 + motion.Noise(hi*31, t/2))
		if sample {
			h.CPU = push(h.CPU, h.Load())
			for i := range h.Services {
				v := &h.Services[i]
				v.Healthy = h.Status == fleet.Up || h.Status == fleet.Draining
				v.CPU = h.Load() * motion.Noise(hi*7+i, t/5)
				v.MemGB = h.MemUsed * (0.1 + 0.25*motion.Noise(hi*3+i, t/20))
			}
		}
	}
	for i := range s.w.Budget.Bills {
		b := &s.w.Budget.Bills[i]
		rate := b.Forecast / (31 * 24 * 3600) * tick.Seconds()
		b.Month += rate
		b.Daily[len(b.Daily)-1] += rate
		b.Forecast = math.Max(b.Forecast, b.Month)
	}
}

func makeTools() []*crew.Tool {
	both := []crew.Auth{crew.Subscription, crew.APIKey}
	tools := []*crew.Tool{
		{
			ID: "claude", Name: "Claude Code", Vendor: "Anthropic", Command: "claude", Login: "claude auth login", Auth: both, Using: crew.Subscription,
			Plan: "Max", Status: crew.Ready, Models: []string{"Opus", "Sonnet", "Haiku"}, Good: []string{"proofs", "reviews", "long tasks"}, Share: 45, Color: 0xd97757,
			Windows: []crew.Window{{Name: "5 hours", Used: 0.46, Resets: "in 2 h 10 min"}, {Name: "Week", Used: 0.31, Resets: "Thursday"}},
		},
		{
			ID: "codex", Name: "Codex", Vendor: "OpenAI", Command: "codex", Login: "codex login", Auth: both, Using: crew.Subscription,
			Plan: "Pro", Status: crew.Ready, Models: []string{"Codex", "Codex mini"}, Good: []string{"C and Rust", "refactors"}, Share: 25, Color: 0x7dd3c0,
			Windows: []crew.Window{{Name: "5 hours", Used: 0.62, Resets: "in 48 min"}, {Name: "Week", Used: 0.44, Resets: "Monday"}},
		},
		{
			ID: "antigravity", Name: "Antigravity", Vendor: "Google", Command: "antigravity", Login: "antigravity login", Auth: both, Using: crew.Subscription,
			Plan: "Ultra", Status: crew.Ready, Models: []string{"Gemini Pro", "Gemini Flash"}, Good: []string{"large context", "docs"}, Share: 15, Color: 0x6ea8fe,
			Windows: []crew.Window{{Name: "Day", Used: 0.27, Resets: "at midnight"}},
		},
		{
			ID: "grok", Name: "Grok Build", Vendor: "xAI", Command: "grok", Login: "grok login", Auth: both, Using: crew.APIKey,
			Plan: "Pay as you go", Status: crew.Ready, Models: []string{"Grok", "Grok fast"}, Good: []string{"quick experiments"}, Share: 15, Color: 0xe6e6e6,
			Windows: []crew.Window{{Name: "Month, your limit", Used: 0.18, Resets: "on the 1st"}},
		},
		{ID: "cursor", Name: "Cursor CLI", Vendor: "Anysphere", Command: "cursor-agent", Login: "cursor-agent login", Auth: both, Status: crew.SignedOut, Models: []string{"Auto"}, Good: []string{"edits"}, Color: 0xc0c0c8},
		{ID: "opencode", Name: "OpenCode", Vendor: "Open source", Command: "opencode", Login: "opencode auth login", Auth: []crew.Auth{crew.APIKey}, Status: crew.SignedOut, Models: []string{"Any provider"}, Good: []string{"local models"}, Color: 0xfab283},
		{ID: "crush", Name: "Crush", Vendor: "Charm", Command: "crush", Login: "crush login", Auth: []crew.Auth{crew.APIKey}, Status: crew.NotInstalled, Models: []string{"Any provider"}, Good: []string{"looking good"}, Color: 0xff60ff},
	}
	for _, t := range tools {
		for range 20 {
			t.Spark = append(t.Spark, 0)
		}
	}
	return tools
}

func (s *Sim) tool(id string) *crew.Tool {
	for _, t := range s.w.Tools {
		if t.ID == id {
			return t
		}
	}
	return nil
}
