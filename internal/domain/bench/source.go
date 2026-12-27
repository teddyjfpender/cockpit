package bench

import (
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// Source is a family of series in one repository, and the files that hold its numbers.
// The repository need not know the cockpit: a source points at the JSON that its own
// benchmarks write anyway.
type Source struct {
	Repo     stack.RepoID `json:"repo"`
	Suite    string       `json:"suite"`
	Name     string       `json:"name,omitempty"` // {1} stands for what the first * matched
	Unit     string       `json:"unit,omitempty"`
	Higher   bool         `json:"higher,omitempty"` // more is better
	Baseline string       `json:"baseline,omitempty"`
	// Relative makes the value how many times better it is than what it runs against. Both
	// were measured in one run on one machine, so runs on different machines compare.
	Relative bool   `json:"relative,omitempty"`
	About    string `json:"about,omitempty"` // a sentence on how to read the numbers
	From     []From `json:"from"`
}

// From is one place where numbers are kept: a file in the repository, whose history is
// the history of the numbers, or a file in an artifact that CI stores with each run.
type From struct {
	// Artifact is the name of a CI artifact. Without it, File is in the repository.
	Artifact string `json:"artifact,omitempty"`
	// Branch is where the file is. Empty means the default branch.
	Branch string `json:"branch,omitempty"`
	// File is a JSON file, or one of JSON lines that each hold a [Row].
	File string `json:"file"`
	// Pick is the way to the numbers in a JSON file, such as builds.fast.*.pairs.#.0. A *
	// matches every key, and # every element of a list, of which the median counts.
	Pick string `json:"pick,omitempty"`
	// Against leads to the numbers to beat, and Per to what to divide both by.
	Against string `json:"against,omitempty"`
	Per     string `json:"per,omitempty"`
	// Note says what one must know to read these numbers right.
	Note string `json:"note,omitempty"`
}

// Row is a line of a JSON lines file: one measurement.
type Row struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Spread float64 `json:"spread,omitempty"`
	Target float64 `json:"target,omitempty"`
	SHA    string  `json:"sha"`
	Branch string  `json:"branch,omitempty"`
	At     string  `json:"at"` // RFC 3339
}

// Sources are those that the cockpit knows by itself.
var Sources = []Source{
	{
		Repo: stack.VM, Suite: "instructions", Name: "{1}", Unit: "instr.", Baseline: "Rust",
		About: "Processor instructions for one call. A count is the same on every machine.",
		From: []From{
			{File: "bench/public/baseline.json", Pick: "instructions.tuned.*"},
			{Artifact: "bench-result", File: "result.json", Pick: "builds.tuned.workloads.*.instructions.c", Against: "builds.tuned.workloads.*.instructions.rust"},
			{Artifact: "new-baseline", File: "baseline.json", Pick: "instructions.tuned.*", Note: "CI stores this one only if a count rose by over 0.1%"},
		},
	},
	{
		Repo: stack.VM, Suite: "time against Rust", Name: "{1}", Unit: "× Rust", Baseline: "Rust", Relative: true,
		About: "How many times faster than Rust, in the same run on the same machine.",
		From: []From{
			{File: "bench/public/results/github-runner.json", Pick: "builds.tuned.workloads.*.pairs.#.0", Against: "builds.tuned.workloads.*.pairs.#.1"},
			{Artifact: "bench-result", File: "result.json", Pick: "builds.tuned.workloads.*.pairs.#.0", Against: "builds.tuned.workloads.*.pairs.#.1"},
		},
	},
}
