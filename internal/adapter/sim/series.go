package sim

import (
	"fmt"
	"math/rand/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/bench"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

type metric struct {
	repo              stack.RepoID
	suite, name, unit string
	better            bench.Better
	start, end        float64 // where the history begins and roughly ends
	target            float64
}

var metrics = []metric{
	{stack.Hairy, "compile", "ERC-20, source to CASM", "ms", bench.Lower, 412, 268, 200},
	{stack.Hairy, "compile", "Steps against Scarb", "%", bench.Lower, 100, 86, 80},
	{stack.Hairy, "certify", "Certify one contract", "s", bench.Lower, 18.4, 9.7, 5},
	{stack.Hairy, "certify", "Certificate size", "KB", bench.Lower, 940, 610, 400},
	{stack.Lean, "proofs", "Whole proof build", "s", bench.Lower, 212, 94, 60},
	{stack.Lean, "proofs", "Theorems checked", "", bench.Higher, 1180, 2460, 3000},
	{stack.Lean, "conformance", "Trace steps a second", "k/s", bench.Higher, 38, 71, 100},
	{stack.VM, "calls", "ERC-20 transfer", "µs", bench.Lower, 61, 24.5, 15},
	{stack.VM, "calls", "Ekubo two-hop swap", "µs", bench.Lower, 890, 338, 250},
	{stack.VM, "calls", "Speed against Rust", "×", bench.Higher, 1.8, 3.9, 10},
	{stack.VM, "loop", "Steps a second", "M/s", bench.Higher, 142, 318, 500},
	{stack.VM, "loop", "Class load", "ms", bench.Lower, 7.8, 3.2, 2},
	{stack.Blockifier, "transactions", "Transfers a second, one core", "tx/s", bench.Higher, 5200, 11800, 20000},
	{stack.Blockifier, "transactions", "Overhead above the call", "µs", bench.Lower, 31, 14, 10},
	{stack.Blockifier, "replay", "Mainnet blocks that match", "%", bench.Higher, 71, 97.4, 100},
	{stack.SNOS, "replay", "One block, replayed", "s", bench.Lower, 21, 8.3, 4},
	{stack.SNOS, "replay", "Witness for one block", "s", bench.Lower, 9.6, 3.1, 1.5},
	{stack.SNOS, "replay", "Peak memory", "GB", bench.Lower, 14.2, 6.8, 4},
	{stack.Persevere, "blocks", "Close and apply", "ms", bench.Lower, 385, 164, 100},
	{stack.Persevere, "blocks", "Transfers a second, one node", "tx/s", bench.Higher, 1450, 4120, 10000},
	{stack.Persevere, "blocks", "Block time, 99th percentile", "ms", bench.Lower, 2600, 1420, 1000},
	{stack.Persevere, "sync", "Blocks a second, catching up", "/s", bench.Higher, 18, 46, 80},
	{stack.Jezero, "client", "Check a storage proof", "ms", bench.Lower, 6.9, 3.1, 2},
	{stack.Jezero, "client", "WebAssembly size", "KB", bench.Lower, 512, 338, 300},
	{stack.Jezero, "client", "Sign and send", "ms", bench.Lower, 14, 8.2, 5},
}

const oldRuns = 48

func makeSeries(rng *rand.Rand) []*bench.Series {
	out := make([]*bench.Series, 0, len(metrics))
	for i, m := range metrics {
		s := &bench.Series{
			ID: fmt.Sprintf("%s/%s/%d", m.repo, m.suite, i), Repo: m.repo, Suite: m.suite, Name: m.name, Unit: m.unit,
			Better: m.better, Target: m.target, Baseline: "target",
			Source: fmt.Sprintf("%s@bench-data:results/%s.jsonl", m.repo, m.suite),
		}
		v, noise := m.start, m.start*0.012
		for k := range oldRuns {
			// Progress comes in steps, with long flat stretches and the odd setback.
			if rng.Float64() < 0.3 {
				v += (m.end - v) * (0.05 + 0.3*rng.Float64())
			}
			if rng.Float64() < 0.05 {
				v += (m.start - m.end) * 0.12
			}
			s.Points = append(s.Points, bench.Point{
				Value: v + noise*rng.NormFloat64()*0.6, Spread: noise * (0.6 + 0.8*rng.Float64()),
				SHA: sha(rng), At: age(float64(oldRuns-k) * 1.7),
			})
		}
		out = append(out, s)
	}
	return out
}

func sha(rng *rand.Rand) string { return fmt.Sprintf("%016x%016x", rng.Uint64(), rng.Uint64())[:32] }

// measure adds a run that is better by the given fraction, give or take the noise.
func (s *Sim) measure(x *bench.Series, gain float64) {
	p, ok := x.Last()
	if !ok {
		return
	}
	v := p.Value
	if x.Better == bench.Lower {
		v /= 1 + gain
	} else {
		v *= 1 + gain
	}
	if x.Unit == "%" && x.Better == bench.Higher {
		v = min(v, 100)
	}
	v += p.Spread * 0.4 * s.rng.NormFloat64()
	x.Points = append(x.Points, bench.Point{Value: v, Spread: p.Spread*0.9 + 0.1*v*0.012, SHA: sha(s.rng), At: age(0)})
	if len(x.Points) > histories {
		x.Points = append(x.Points[:0], x.Points[len(x.Points)-histories:]...)
	}
}
