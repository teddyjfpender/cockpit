package github

import (
	"context"
	"sync"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

type gWhere struct {
	Repository struct {
		Name  string `json:"name"`
		Owner actor  `json:"owner"`
	} `json:"repository"`
}

func (g gWhere) ref() forge.Ref {
	return forge.Ref{Owner: g.Repository.Owner.Login, Name: g.Repository.Name}
}

// Searches of the viewer's inbox.
const (
	toReview = "is:pr is:open archived:false draft:false review-requested:@me sort:updated-desc"
	mine     = "is:pr is:open archived:false author:@me sort:updated-desc"
	assigned = "is:issue is:open archived:false assignee:@me sort:updated-desc"

	whereField = ` repository{name owner{login}} `
	search     = `query($q:String!,$n:Int!){search(type:ISSUE,first:$n,query:$q){nodes{`
	pullNode   = `... on PullRequest{` + whereField + pullFields + ` commits(last:1){nodes{commit{` + commitWithCI + `}}}}`
	issueNode  = `... on Issue{` + whereField + issueFields + `}`
)

// find runs one search.
func find[T any](ctx context.Context, c *Client, node, query string) ([]T, error) {
	var res struct {
		Search struct {
			Nodes []T `json:"nodes"`
		} `json:"search"`
	}
	err := c.graph(ctx, search+node+`}}}`, map[string]any{"q": query, "n": forge.InboxMax}, &res)
	return res.Search.Nodes, err
}

// Inbox finds what involves the viewer, wherever it is. The searches run side by side,
// because GitHub takes seconds for each.
func (c *Client) Inbox(ctx context.Context) (forge.Inbox, error) {
	type pull struct {
		gWhere
		gPull
	}
	type issue struct {
		gWhere
		gIssue
	}
	var b forge.Inbox
	var errs [3]error
	var wg sync.WaitGroup
	pulls := func(err *error, to *[]forge.Pull, query string) {
		wg.Go(func() {
			var ns []pull
			ns, *err = find[pull](ctx, c, pullNode, query)
			for _, n := range ns {
				if ref := n.ref(); !ref.IsZero() { // GitHub leaves out what the sign-in may not read
					*to = append(*to, n.pull(ref))
				}
			}
		})
	}
	pulls(&errs[0], &b.Review, toReview)
	pulls(&errs[1], &b.Mine, mine)
	wg.Go(func() {
		var ns []issue
		ns, errs[2] = find[issue](ctx, c, issueNode, assigned)
		for _, n := range ns {
			if ref := n.ref(); !ref.IsZero() {
				b.Issues = append(b.Issues, n.issue(ref))
			}
		}
	})
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return forge.Inbox{}, err
		}
	}
	return b, nil
}
