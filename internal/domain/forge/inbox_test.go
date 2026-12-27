package forge

import (
	"testing"
	"time"
)

func TestItems(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC) }
	b := Inbox{
		Review: []Pull{{Number: 1, UpdatedAt: at(9)}, {Number: 2, UpdatedAt: at(3)}},
		Mine: []Pull{
			{Number: 3, Review: Approved, CI: Passed},
			{Number: 4, Review: Approved, CI: Failed}, // approval doesn't help while checks fail
			{Number: 5, Review: ReviewNeeded, CI: Passed},
			{Number: 6, Review: Approved, CI: Running},
			{Number: 7, Conflicts: true, Review: Approved},
			{Number: 8, Review: ChangesRequested, Conflicts: true},
			{Number: 9, State: Draft, Review: Approved, CI: Passed},
		},
		Issues: []Issue{{Number: 10}},
	}
	items, waiting := b.Items()
	want := []struct {
		n    int
		need Need
	}{{1, ToReview}, {2, ToReview}, {4, ToFix}, {8, ToChange}, {7, ToRebase}, {3, ToMerge}, {10, ToDo}}
	if len(items) != len(want) || waiting != 3 {
		t.Fatalf("got %d items and %d waiting: %+v", len(items), waiting, items)
	}
	for i, w := range want {
		if items[i].Number != w.n || items[i].Need != w.need {
			t.Errorf("%d is #%d %s, not #%d %s", i, items[i].Number, items[i].Need, w.n, w.need)
		}
	}
}
