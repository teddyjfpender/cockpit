package sim

import (
	"github.com/teddyjfpender/cockpit/internal/domain/brief"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

// matter is something a team needs decided, and the agents' questions that lead to it.
type matter struct {
	question, why, against, more string
	options                      []brief.Option
	stakes                       brief.Stakes
	agree                        [2]int // agents for the first option, of those asked
	station                      string
	asks                         []ask
}

type ask struct {
	repo stack.RepoID
	body string
}

func makeTeams() []*brief.Team {
	return []*brief.Team{
		{ID: "proofs", Key: "PRF", Name: "Compiler and proofs", Repos: []stack.RepoID{stack.Hairy, stack.Lean}, Alone: brief.Easy},
		{ID: "engine", Key: "EXE", Name: "Execution", Repos: []stack.RepoID{stack.VM, stack.Blockifier, stack.SNOS}, Alone: brief.Easy},
		{ID: "node", Key: "NOD", Name: "Node and client", Repos: []stack.RepoID{stack.Persevere, stack.Jezero}, Alone: brief.Easy},
	}
}

// matters lists what each team brings up, in order, once. The first option is always the
// lead's advice.
var matters = map[brief.TeamID][]matter{
	"proofs": {
		{
			question: "Release the compiler before the last axiom is gone?",
			why:      "The axiom is about builtin memory, and no certificate in use depends on it. Waiting holds up five finished optimisations.",
			against:  "Until it is gone, we can't say that the whole compiler is proved.",
			more:     "I had the last 400 certificates checked. None of them reaches the axiom.",
			options: []brief.Option{
				{Name: "Release, and name the axiom in the notes", Then: "The optimisations ship now. The proof goes on in parallel."},
				{Name: "Wait for the proof", Then: "Nothing ships until the axiom is gone. Nobody can say yet how long that takes."},
			},
			stakes: brief.Costly, agree: [2]int{5, 6}, station: "hc.certify",
			asks: []ask{
				{stack.Hairy, "The jump tables are ready. May they ship while `Memory.lean` still has an axiom?"},
				{stack.Lean, "Shall I drop the fused step and go for the last axiom?"},
				{stack.Hairy, "Does the release need the audit file to be empty?"},
			},
		},
		{
			question: "Run the proof build as two jobs?",
			why:      "The two halves share nothing, and each fits on one machine.",
			against:  "Two jobs use a little more processor time.",
			more:     "I tried it on a branch. Both halves pass by themselves.",
			options: []brief.Option{
				{Name: "Split it", Then: "A failed proof shows up sooner."},
				{Name: "Keep one job", Then: "Nothing changes."},
			},
			stakes: brief.Easy, agree: [2]int{4, 4}, station: "lean.checker",
			asks: []ask{
				{stack.Lean, "May I split the proof build? I wait for it on every push."},
				{stack.Lean, "Can `Refine/` have a job of its own?"},
			},
		},
		{
			question: "Change the certificate format now?",
			why:      "Shared carries make certificates smaller, and there are few old ones to replace today.",
			against:  "Every certificate made before the change stops checking. That can't be taken back once others rely on the new one.",
			more:     "A reader for both formats is possible, but the checker we trust would grow.",
			options: []brief.Option{
				{Name: "Change it with this release", Then: "All stored certificates are made again."},
				{Name: "Read both formats", Then: "Old certificates keep working. The trusted checker gets larger."},
				{Name: "Leave the format alone", Then: "Certificates stay as large as they are."},
			},
			stakes: brief.Final, agree: [2]int{3, 5}, station: "lean.checker",
			asks: []ask{
				{stack.Hairy, "Shared carries need a new field in the certificate. May I add it?"},
				{stack.Lean, "Must the checker still read certificates of the first format?"},
				{stack.Hairy, "Who makes the stored certificates again if the format moves?"},
				{stack.Lean, "Can I delete the old reader?"},
			},
		},
	},
	"engine": {
		{
			question: "Require a C99 compiler with 128-bit integers?",
			why:      "It removes 400 lines of helpers that three agents keep in step by hand. Every platform we test already has one.",
			against:  "Anyone who embeds the engine with MSVC has to change to clang.",
			more:     "I looked at who embeds the engine. We know of nobody who uses MSVC.",
			options: []brief.Option{
				{Name: "Require it", Then: "The helpers go. MSVC no longer builds the engine."},
				{Name: "Keep both ways", Then: "The helpers stay, and so does the work on them."},
			},
			stakes: brief.Costly, agree: [2]int{6, 7}, station: "vm.step",
			asks: []ask{
				{stack.VM, "Can the engine need a C99 compiler? It would remove 400 lines of 128-bit helpers."},
				{stack.Blockifier, "I have my own copy of the 128-bit helpers. May I drop it?"},
				{stack.VM, "Two helper files differ only for MSVC. Do we still want both?"},
			},
		},
		{
			question: "Freeze the OS program at 0.14.4 for this release?",
			why:      "Replays agree at 0.14.4. The next candidate still changes how the state diff is packed.",
			against:  "If the network moves first, the release can't prove its newest blocks.",
			more:     "The candidate changed the packing twice in its last three versions.",
			options: []brief.Option{
				{Name: "Freeze at 0.14.4", Then: "Published proofs are tied to this version for good."},
				{Name: "Follow the next candidate", Then: "Replays may disagree until it settles."},
			},
			stakes: brief.Final, agree: [2]int{4, 5}, station: "os.replay",
			asks: []ask{
				{stack.SNOS, "Freeze the OS program at 0.14.4, or follow the next release candidate?"},
				{stack.SNOS, "The packing changed again. Do I follow?"},
				{stack.Blockifier, "Which OS version do the receipts have to match?"},
			},
		},
		{
			question: "Give timing jobs the pinned runner to themselves?",
			why:      "Two timing jobs ran at once, and both results had to be thrown away.",
			against:  "Other jobs wait a little longer.",
			more:     "The runner is idle for most of the day, so the queue stays short.",
			options: []brief.Option{
				{Name: "Reserve it", Then: "Timings can be compared again."},
				{Name: "Share it", Then: "Jobs start sooner, and timings stay noisy."},
			},
			stakes: brief.Easy, agree: [2]int{5, 5}, station: "vm.step",
			asks: []ask{
				{stack.VM, "May I lock the pinned runner while I time the engine?"},
				{stack.Blockifier, "My timing job ran next to another one. Can I run it again alone?"},
			},
		},
	},
	"node": {
		{
			question: "Should a full node relay transactions it can't check yet?",
			why:      "During sync a node would pass on what it can't judge. Peers would then blame it for the bad ones.",
			against:  "New transactions spread a little slower while many nodes sync.",
			more:     "In the simulated network, spreading slowed only when most nodes were syncing.",
			options: []brief.Option{
				{Name: "No, wait until it can check them", Then: "A node relays once it has caught up."},
				{Name: "Yes, but only from trusted peers", Then: "Operators have to keep a list of peers."},
				{Name: "Yes", Then: "Transactions spread fastest, and so does junk."},
			},
			stakes: brief.Costly, agree: [2]int{6, 8}, station: "admission",
			asks: []ask{
				{stack.Persevere, "Should a full node relay transactions it can't validate yet?"},
				{stack.Persevere, "Do I count a bad transaction against a peer that is still syncing?"},
				{stack.Jezero, "Can the client submit to a node that hasn't caught up?"},
			},
		},
		{
			question: "Move the journal to a new schema version?",
			why:      "The journal has to name the staged input it belongs to. Without that, a crash in between needs a person.",
			against:  "A node that has upgraded can't go back to the old version with the same database.",
			more:     "I can write a check that refuses to upgrade without a backup.",
			options: []brief.Option{
				{Name: "Move, and refuse without a backup", Then: "Every operator makes a backup first."},
				{Name: "Wait for the next release", Then: "A crash at the wrong moment still needs a person."},
			},
			stakes: brief.Final, agree: [2]int{7, 8}, station: "durable-application",
			asks: []ask{
				{stack.Persevere, "The journal needs one more field. May the schema version move?"},
				{stack.Persevere, "Does an old node have to read a new journal?"},
				{stack.Persevere, "May I delete the migration from the first version?"},
			},
		},
		{
			question: "Pin one devnet genesis for a week at a time?",
			why:      "The client and the node were tested against different networks twice this week.",
			against:  "A broken genesis stays for longer.",
			more:     "Both sides can read it from one file.",
			options: []brief.Option{
				{Name: "Pin it weekly", Then: "Everyone tests against the same network."},
				{Name: "Change it at any time", Then: "Each test run says which one it used."},
			},
			stakes: brief.Easy, agree: [2]int{5, 6}, station: "read-projection",
			asks: []ask{
				{stack.Jezero, "Which genesis do I test against?"},
				{stack.Persevere, "May I start the devnet again with a new genesis?"},
			},
		},
	},
}
