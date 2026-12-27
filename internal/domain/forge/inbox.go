package forge

import (
	"slices"
	"time"
)

// Inbox is what involves the viewer, over all repositories. Everything in it is open.
type Inbox struct {
	Review []Pull  // somebody asks for the viewer's review
	Mine   []Pull  // the viewer's own
	Issues []Issue // assigned to the viewer
}

// Need is what a person has to do next.
type Need uint8

// Needs, the most pressing first.
const (
	ToReview Need = iota // others wait for it
	ToFix                // checks fail
	ToChange             // a reviewer asked for changes
	ToRebase             // it conflicts with its base
	ToMerge              // approved, and nothing fails
	ToDo                 // an issue
)

// String is the words shown for a need.
func (n Need) String() string {
	return [...]string{"WAITS FOR YOUR REVIEW", "CHECKS FAIL", "CHANGES ASKED", "CONFLICTS", "READY TO MERGE", "ASSIGNED TO YOU"}[n]
}

// Item is one thing to do.
type Item struct {
	Need   Need
	Ref    Ref
	Number int
	Title  string
	Author string
	Since  time.Time
}

// InboxMax is how many of each kind an inbox holds. If it is full, there may be more.
const InboxMax = 30

// Items lists what waits for the viewer, the most pressing first and then the newest.
// waiting counts the viewer's pull requests that wait for somebody else.
func (b *Inbox) Items() (items []Item, waiting int) {
	for i := range b.Review {
		items = append(items, item(ToReview, &b.Review[i]))
	}
	for i := range b.Mine {
		p := &b.Mine[i]
		switch {
		case p.CI == Failed:
			items = append(items, item(ToFix, p))
		case p.Review == ChangesRequested:
			items = append(items, item(ToChange, p))
		case p.Conflicts:
			items = append(items, item(ToRebase, p))
		case p.State == Open && p.Review == Approved && !p.CI.Live():
			items = append(items, item(ToMerge, p))
		default:
			waiting++
		}
	}
	for _, x := range b.Issues {
		items = append(items, Item{ToDo, x.Ref, x.Number, x.Title, x.Author, x.UpdatedAt})
	}
	slices.SortStableFunc(items, func(a, b Item) int {
		if a.Need != b.Need {
			return int(a.Need) - int(b.Need)
		}
		return b.Since.Compare(a.Since)
	})
	return items, waiting
}

func item(n Need, p *Pull) Item {
	return Item{n, p.Ref, p.Number, p.Title, p.Author, p.UpdatedAt}
}
