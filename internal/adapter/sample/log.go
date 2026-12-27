package sample

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// History is empty: the samples hold no files.
func (f *Forge) History(context.Context, forge.Ref, string, string, int) ([]forge.Version, error) {
	return nil, port.ErrNotFound
}

// Merged counts the made-up merges.
func (f *Forge) Merged(ctx context.Context, ref forge.Ref, now time.Time, n int) ([]int, error) {
	ps, err := f.Pulls(ctx, ref, port.AnyState)
	out := make([]int, n)
	for _, p := range ps {
		if day := int(now.Sub(p.EndedAt).Hours() / 24); p.State == forge.Merged && day >= 0 && day < n {
			out[n-1-day]++
		}
	}
	return out, err
}

// Artifacts is empty: the samples hold no files.
func (f *Forge) Artifacts(context.Context, forge.Ref, string, string, int) ([]forge.Version, error) {
	return nil, port.ErrNotFound
}

// Log makes up what a job has printed. Its number holds the run that it is part of.
func (f *Forge) Log(ctx context.Context, ref forge.Ref, job int64) (forge.Log, error) {
	jobs, err := f.Jobs(ctx, ref, job/10)
	if err != nil {
		return forge.Log{}, err
	}
	i := slices.IndexFunc(jobs, func(j forge.Job) bool { return j.ID == job })
	if i < 0 {
		return forge.Log{}, port.ErrNotFound
	}
	j := jobs[i]
	var b strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	say("Runner %s, 16 cores, 64 GB", j.Name)
	say("##[group]Run actions/checkout")
	say("[command]git fetch --depth=1 origin %s", sha(int(job))[:12])
	say("From %s", ref)
	say(" * branch            main -> FETCH_HEAD")
	say("##[group]Run make tools")
	say("lean 4.31, clang 21, cbmc 6.8: all found in the cache")
	say("##[group]Run make build")
	for k := range 24 {
		say("[%2d/24] CC build/obj/part_%02d.o", k+1, k+1)
	}
	say("##[warning]part_07.c: a comparison is always true [-Wtautological-compare]")
	say("[24/24] LINK build/%s", ref.Name)
	say("##[group]Run make test")
	for k, s := range []string{"felt", "ec", "poseidon", "blake", "range_check", "dict", "segments", "syscalls"} {
		say("ok    test/%-14s %3d cases  %d ms", s, 40+k*17, 12+k*k*9)
	}
	switch j.State {
	case forge.Failed:
		say("--- FAIL: test/receipts/0412")
		say("    receipts differ at field 7 of 31")
		say("      rust: 0x4a1f03")
		say("      ours: 0x4a1f02")
		say("    step 18204, pc 0:771, last hint: SquashDict")
		say("fail  test/receipts        99 of 100 equal")
		say("make: *** [Makefile:88: test] Error 1")
		say("##[error]Process completed with exit code 2.")
	case forge.Cancelled:
		say("##[error]The operation was canceled.")
	case forge.NoChecks, forge.Unread, forge.Queued, forge.Running, forge.Passed, forge.Skipped:
		say("ok    test/receipts       100 cases  4120 ms")
		say("##[group]Upload results")
		say("results.json, 48 KB")
	}
	return forge.ParseLog(b.String(), false), nil
}
