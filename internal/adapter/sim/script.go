package sim

import (
	"github.com/teddyjfpender/cockpit/internal/domain/board"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

type task struct{ text, station string }

var tasks = map[stack.RepoID][]task{
	stack.Hairy: {
		{"Certify match arms with more than 16 variants", "hc.certify"},
		{"Fold constant felt chains before the backend", "hc.optimise"},
		{"Lower while loops with early return", "hc.frontend"},
		{"Share one frame between inlined wrappers", "hc.optimise"},
		{"Name the refused construct in every error", "hc.frontend"},
		{"Shorten range-check certificates for u128", "hc.certify"},
		{"Emit dense jump tables for small enums", "hc.casm"},
	},
	stack.Lean: {
		{"Prove squash_dict accounts for every access", "lean.checker"},
		{"Refine the fused add-jump step", "lean.refine"},
		{"State the segment-arena relation once", "lean.semantics"},
		{"Remove the last axiom from builtin memory", "lean.semantics"},
		{"Replay a mainnet trace against the model", "lean.refine"},
	},
	stack.VM: {
		{"Fuse assert-equal pairs in the hot loop", "vm.step"},
		{"Skip empty carry chains in field reduction", "vm.step"},
		{"Keep the journal in the worker's arena", "vm.receipt"},
		{"Cache decoded plans between workers", "vm.load"},
		{"Fuzz call trees with failing leaves", "vm.host"},
		{"Halve the cost of a storage read callback", "vm.host"},
	},
	stack.Blockifier: {
		{"Match the revert text of nested panics", "bf.execute"},
		{"Price blob felts from net changes only", "bf.price"},
		{"Order nonce and bounds checks as Rust does", "bf.validate"},
		{"List every state read in the receipt", "bf.receipt"},
		{"Refuse a missing price by its name", "bf.price"},
	},
	stack.SNOS: {
		{"Stream class commitments instead of buffering", "os.input"},
		{"Open patricia paths in one sorted pass", "os.input"},
		{"Replay a block on the shared engine", "os.replay"},
		{"Pack the state diff as the OS does", "os.output"},
		{"Name the first contract whose root differs", "os.agree"},
	},
	stack.Persevere: {
		{"Bind the journal to the staged input", "durable-application"},
		{"Bound relay queues for each peer", "admission"},
		{"Keep locked candidates across a restart", "candidate-validity"},
		{"Publish the head only after the barrier", "head-publication"},
		{"Drop one snapshot copy on each close", "candidate-isolation"},
		{"Reply to Decided after the receipt", "decision-certificate"},
		{"Serve proofs from the block's own root", "read-projection"},
	},
	stack.Jezero: {
		{"Check storage proofs in WebAssembly", "jz.verify"},
		{"Type calldata from the Sierra ABI", "jz.abi"},
		{"Sign with Falcon-512 through one trait", "jz.sign"},
		{"Refuse a server with another genesis", "jz.provider"},
	},
}

var sources = map[stack.RepoID][]string{
	stack.Hairy:      {"hs/src/Lower/Match.hs", "rs/optimizer/src/fold.rs", "checker/HC/Certificate.lean", "libfuncs/felt252.toml"},
	stack.Lean:       {"Cairo/Step.lean", "Cairo/Memory.lean", "Refine/Loop.lean", "Audit/Axioms.lean"},
	stack.VM:         {"src/cpu.c", "src/class_loop.h", "src/felt.c", "src/dict.c", "src/journal.h", "tests/cpu.py"},
	stack.Blockifier: {"src/validate.c", "src/price.c", "src/revert.c", "include/blockifier.h"},
	stack.SNOS:       {"src/input.c", "src/patricia.c", "src/replay.c", "os/program.json"},
	stack.Persevere:  {"domains/state/mc-db/src/application/journal.rs", "domains/admission/src/rules.rs", "domains/consensus/src/adapter.rs", "apps/node/src/main.rs"},
	stack.Jezero:     {"packages/proof/src/verify.zig", "bindings/ts/src/index.ts", "abi/jezero.h"},
}

var lemmas = []string{
	"step_deterministic", "squash_complete", "fuse_add_jmp_refines", "mem_write_once",
	"cert_sound", "range_check_exact", "frame_preserved", "gas_monotone",
}

type said struct {
	kind    board.Kind
	channel string
	body    string
}

var lines = map[stack.RepoID][]said{
	stack.Hairy: {
		{board.Finding, "proofs", "Certificates for `u128` arithmetic are **31% smaller** once the carry is shared."},
		{board.Claim, "stack", "I'm taking the lowering of early returns. Please leave `Lower/Loop.hs` alone until noon."},
		{board.Question, "proofs", "Does the checker accept a certificate whose CASM has unreachable padding?"},
		{board.Handoff, "stack", "The new jump tables are ready for timing. They change `cpu.c` hit rates, so measure both."},
	},
	stack.Lean: {
		{board.Finding, "proofs", "`step_deterministic` no longer needs classical choice. The axiom list is one line shorter."},
		{board.Alert, "proofs", "The model and the C engine disagree on a blake step with a **zero counter**. Trace attached."},
		{board.Claim, "proofs", "I'm proving the fused add-jump step. It blocks the next engine release."},
		{board.Note, "proofs", "Proof build is down to 94 s after splitting `Memory.lean`."},
	},
	stack.VM: {
		{board.Finding, "speed", "Fusing assert-equal pairs saves **6.2%** on Ekubo swaps and nothing on ERC-20 transfers."},
		{board.Finding, "speed", "Prefetching the next plan made things *slower* on Zen 4. Keeping the note, dropping the patch."},
		{board.Handoff, "stack", "Receipts now count memory holes. `blockifier-c` can drop its own estimate."},
		{board.Question, "speed", "Who owns the pinned runner? Two timing jobs ran at the same time."},
	},
	stack.Blockifier: {
		{board.Finding, "stack", "One extra space in a nested revert text gives another block hash. There's a test for it now."},
		{board.Question, "stack", "What does Rust do when the fee token panics after a successful execute?"},
		{board.Claim, "stack", "I'm taking resource bounds for deploy-account. Nonce rules stay with whoever has them."},
	},
	stack.SNOS: {
		{board.Finding, "speed", "One sorted pass over the trie opens **every** key of a block. Witness time fell by half."},
		{board.Handoff, "proofs", "The replay needs the same engine build as the node. Who can publish a shared one?"},
	},
	stack.Persevere: {
		{board.Alert, "releases", "A validator missed two rounds after a restart. The candidate was kept, the vote was not repeated."},
		{board.Finding, "stack", "Closing a block spends **41%** of its time copying a snapshot nobody reads."},
		{board.Claim, "stack", "I'm on the journal. Expect the schema version to move."},
		{board.Handoff, "stack", "Head publication is behind the barrier. `jezero` can trust the root it reads."},
	},
	stack.Jezero: {
		{board.Finding, "speed", "Proof checks in WebAssembly take **3.1 ms**, down from 4.4 ms, after dropping one copy."},
		{board.Question, "stack", "Which genesis does the devnet pin this week?"},
		{board.Note, "releases", "The Starknet.js import path works against all example contracts."},
	},
}

var replies = []string{
	"I can reproduce that. Same trace, same step.",
	"Agreed. I'll rebase on top of yours.",
	"Not on my machine: the difference is inside the noise.",
	"Taking it.",
	"The model says no. Look at the second operand.",
	"That's the test I was missing, thanks.",
	"Please hold the merge until the proof build is through.",
}
