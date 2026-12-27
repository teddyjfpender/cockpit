package sample

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// Runner implements port.Runner with a few providers and runs that show what the real
// ones look like. Nothing runs, and nothing can be changed.
type Runner struct{ start time.Time }

var _ port.Runner = Runner{}

// NewRunner makes the samples. now is when they pretend to be read.
func NewRunner(now time.Time) Runner { return Runner{now} }

func one(id, name string, context, output int, in, out float64, released string) model.Model {
	return model.Model{ID: id, Name: name, Context: context, Output: output, In: in, Out: out, Priced: true, Thinks: true, Tools: true, Sees: true, Status: "active", Released: released}
}

func own(id, name string, context int) model.Model {
	return model.Model{ID: id, Name: name, Context: context, Output: context / 8, Tools: true, Status: "active"}
}

// Live implements port.Runner.
func (Runner) Live() bool { return false }

// Providers implements port.Runner.
func (Runner) Providers(context.Context) ([]model.Provider, error) {
	key := model.Way{Label: "API key", Key: true}
	return []model.Provider{
		{ID: "anthropic", Name: "Anthropic", Ready: true, Source: "env", Env: []string{"ANTHROPIC_API_KEY"}, Models: []model.Model{
			one("claude-opus-5-6", "Claude Opus 5.6", 1_000_000, 128_000, 4, 20, "2026-12-21"),
			one("claude-sonnet-5-6", "Claude Sonnet 5.6", 1_000_000, 128_000, 2, 10, "2026-12-21"),
			one("claude-fable-5-2", "Claude Fable 5.2", 1_000_000, 128_000, 8, 40, "2026-11-09"),
			one("claude-haiku-5-5", "Claude Haiku 5.5", 1_000_000, 128_000, 0.1, 0.5, "2026-10-07"),
		}},
		{ID: "gpu-box", Name: "GPU box", Ready: true, Source: "config", Custom: true, URL: "http://192.168.1.20:8000/v1", Models: []model.Model{
			own("qwen3.8-27b", "Qwen3.8 27B", 131_072), own("gpt-oss-120b", "GPT OSS 120B", 131_072),
		}},
		{ID: "ollama", Name: "Ollama", Ready: true, Source: "config", Custom: true, URL: "http://127.0.0.1:11434/v1", Models: []model.Model{own("gpt-oss:20b", "GPT OSS 20B", 131_072)}},
		{ID: "deepseek", Name: "DeepSeek", Env: []string{"DEEPSEEK_API_KEY"}, Models: []model.Model{
			one("deepseek-flash", "DeepSeek V4.1 Flash 1214", 1_048_576, 393_216, 0.15, 0.6, "2026-12-14"),
			one("deepseek-v4-pro", "DeepSeek V4 Pro", 1_048_576, 393_216, 0.66, 1.98, "2026-08-13"),
		}},
		{ID: "google", Name: "Google", Env: []string{"GOOGLE_API_KEY", "GEMINI_API_KEY"}, Models: []model.Model{
			one("gemini-helium", "Gemini Helium", 1_048_576, 65_536, 1.5, 7.5, "2026-12-18"),
			one("gemini-4-neon", "Gemini 4 Neon", 1_048_576, 65_536, 3, 15, "2026-11-18"),
		}},
		{ID: "mistral", Name: "Mistral", Env: []string{"MISTRAL_API_KEY"}, Models: []model.Model{one("mistral-large-4", "Mistral Large 4", 1_048_576, 262_144, 0.7, 2.1, "2026-10-05")}},
		{ID: "openai", Name: "OpenAI", Env: []string{"OPENAI_API_KEY"}, Ways: []model.Way{{Label: "ChatGPT in the browser"}, key}, Models: []model.Model{
			one("gpt-6.3-astra", "GPT-6.3 Astra", 1_050_000, 128_000, 8, 40, "2026-12-11"),
		}},
		{ID: "xai", Name: "xAI", Env: []string{"XAI_API_KEY"}, Models: []model.Model{one("grok-4.7", "Grok 4.7", 500_000, 500_000, 2, 6, "2026-09-21")}},
	}, nil
}

// SetKey implements port.Runner.
func (Runner) SetKey(context.Context, string, string) error { return port.ErrSample }

// Consent implements port.Runner.
func (Runner) Consent(context.Context, string, int, map[string]string) (model.Consent, error) {
	return model.Consent{}, port.ErrSample
}

// Finish implements port.Runner.
func (Runner) Finish(context.Context, string, int, string) error { return port.ErrSample }

// Reload implements port.Runner.
func (Runner) Reload(context.Context) error { return port.ErrSample }

// Add implements port.Runner.
func (Runner) Add(context.Context, model.Custom) error { return port.ErrSample }

// Remove implements port.Runner.
func (Runner) Remove(context.Context, model.Provider) error { return port.ErrSample }

// Runs implements port.Runner.
func (r Runner) Runs(context.Context) ([]model.Run, error) {
	opus, sonnet := model.Ref{Provider: "anthropic", Model: "claude-opus-5-6"}, model.Ref{Provider: "anthropic", Model: "claude-sonnet-5-6"}
	at := func(d time.Duration) time.Time { return r.start.Add(-d) }
	return []model.Run{
		{ID: "s1", Title: "Prove that the jump table lowering keeps memory", Dir: "~/stack/hairy-cairo", Agent: "build", Model: opus, State: model.Working, Cost: 3.42, In: 812_000, Out: 41_300, Files: 2, Adds: 19, Dels: 3, Started: at(26 * time.Minute), Changed: at(4 * time.Second)},
		{ID: "s2", Title: "Time the Pedersen builtin on the pinned runner", Dir: "~/stack/cairo-vm-c", Agent: "build", Model: sonnet, State: model.Working, Cost: 0.61, In: 190_000, Out: 9_800, Files: 1, Adds: 4, Dels: 1, Started: at(9 * time.Minute), Changed: at(20 * time.Second)},
		{ID: "s3", Title: "Explain the order of receipts to a new reader", Dir: "~/stack/perseverance", Agent: "plan", Model: model.Ref{Provider: "gpu-box", Model: "qwen3.8-27b"}, In: 64_000, Out: 5_100, Started: at(3 * time.Hour), Changed: at(2 * time.Hour)},
		{ID: "s4", Title: "Read contract storage in batches", Dir: "~/stack/jezero", Agent: "build", Model: sonnet, State: model.Failed, Why: "the provider is out of credit", Cost: 1.08, In: 402_000, Out: 17_000, Files: 1, Adds: 6, Dels: 4, Started: at(26 * time.Hour), Changed: at(25 * time.Hour)},
	}, nil
}

// Steps implements port.Runner.
func (r Runner) Steps(_ context.Context, run model.Run) ([]model.Step, error) {
	all := map[string][]model.Step{
		"s1": {
			{Kind: model.Said, Text: "Prove that lowering a match to a jump table never writes to memory that the match did not write to. Start from the lemma about builtin segments."},
			{Kind: model.Thought, Text: "The lemma covers one segment. The table adds a read of the code segment, so I need a frame rule for reads first."},
			{Kind: model.Used, Tool: "read", State: "completed", Text: "checker/HC/Memory.lean"},
			{Kind: model.Used, Tool: "edit", State: "completed", Text: "checker/HC/JumpTable.lean"},
			{Kind: model.Used, Tool: "bash", State: "error", Text: "lake build HC.JumpTable: unsolved goals, case succ"},
			{Kind: model.Spoke, Text: "The base case holds. The step fails because the table's offset is not known to be in range. I add that as a hypothesis and prove it from the bounds check that comes before the jump."},
			{Kind: model.Used, Tool: "edit", State: "completed", Text: "checker/HC/JumpTable.lean"},
			{Kind: model.Used, Tool: "bash", State: "running", Text: "lake build HC.JumpTable"},
		},
		"s2": {
			{Kind: model.Said, Text: "Time the Pedersen builtin against the last release on the pinned runner, 20 paired runs."},
			{Kind: model.Spoke, Text: "The runner is not pinned yet. I need to set its clock before I time anything."},
			{Kind: model.Used, Tool: "bash", State: "pending", Text: "sudo cpupower frequency-set -g performance"},
		},
		"s3": {
			{Kind: model.Said, Text: "Explain the order of receipts to a new reader."},
			{Kind: model.Spoke, Text: "A receipt is written when a transaction has been applied, so receipts follow the order of the block, not the order in which transactions arrived."},
		},
		"s4": {
			{Kind: model.Said, Text: "Read contract storage in batches of 100 keys."},
			{Kind: model.Used, Tool: "edit", State: "completed", Text: "src/provider/storage.ts"},
			{Kind: model.Broke, Text: "The provider is out of credit."},
		},
	}
	out := slices.Clone(all[run.ID])
	for i := range out {
		out[i].ID = run.ID + strings.Repeat("·", i+1)
		out[i].At = r.start.Add(-time.Duration(len(out)-i) * time.Minute)
	}
	return out, nil
}

// Changes implements port.Runner.
func (Runner) Changes(_ context.Context, r model.Run) ([]diff.File, error) {
	return diff.Parse(edits[r.ID]), nil
}

// Asks implements port.Runner.
func (Runner) Asks(context.Context) ([]model.Ask, error) {
	return []model.Ask{{ID: "a1", Run: "s2", Dir: "~/stack/cairo-vm-c", Leave: true, Questions: []model.Question{{
		Text: "May I run a command?", Detail: []string{"sudo cpupower frequency-set -g performance"},
		Options: []model.Choice{
			{Value: model.Once, Label: "Yes, this once"}, {Value: model.Always, Label: "Yes, until opencode ends", Hint: "sudo cpupower *"}, {Value: model.Reject, Label: "No"},
		},
	}}}}, nil
}

// Answer implements port.Runner.
func (Runner) Answer(context.Context, model.Ask, [][]string) error { return port.ErrSample }

// Start implements port.Runner.
func (Runner) Start(context.Context, model.Task) (model.Run, error) {
	return model.Run{}, port.ErrSample
}

// Say implements port.Runner.
func (Runner) Say(context.Context, model.Run, string) error { return port.ErrSample }

// Stop implements port.Runner.
func (Runner) Stop(context.Context, model.Run) error { return port.ErrSample }

// Events implements port.Runner. Nothing ever happens in a sample.
func (Runner) Events(ctx context.Context) (<-chan port.RunEvent, error) {
	ch := make(chan port.RunEvent)
	context.AfterFunc(ctx, func() { close(ch) })
	return ch, nil
}

// Close implements port.Runner.
func (Runner) Close() error { return nil }
