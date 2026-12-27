package sample

import (
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
)

func TestEverySampleParses(t *testing.T) {
	f, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.pulls) < 6 {
		t.Fatalf("only %d samples", len(f.pulls))
	}
	words := 0
	for _, p := range f.pulls {
		if len(p.files) == 0 || p.pull.Body == "" {
			t.Errorf("%s has no files or no text", p.pull.Title)
		}
		for _, x := range p.files {
			a, d := diff.Count(x.Hunks)
			if a+d == 0 || x.Path == "" {
				t.Errorf("%s: %q changes nothing", p.pull.Title, x.Path)
			}
			for _, h := range x.Hunks {
				for _, l := range h.Lines {
					words += len(l.Words)
				}
			}
		}
	}
	if words == 0 {
		t.Error("no line has its changed words marked")
	}
}
