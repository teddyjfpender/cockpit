package github

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// The types here mirror GitHub's GraphQL answers. They stay inside this package.

type actor struct {
	Login string `json:"login"`
}

// name survives deleted accounts, for which GitHub sends null.
func (a *actor) name() string {
	if a == nil || a.Login == "" {
		return "ghost"
	}
	return a.Login
}

// nodes are the entries that GitHub did not refuse. A refused one is null.
func nodes[T any](all []T, there func(*T) bool) []T {
	return slices.DeleteFunc(all, func(x T) bool { return !there(&x) })
}

type count struct {
	TotalCount int `json:"totalCount"`
}

type rollup struct {
	State string `json:"state"`
}

type gCommit struct {
	Oid             string    `json:"oid"`
	MessageHeadline string    `json:"messageHeadline"`
	CommittedDate   time.Time `json:"committedDate"`
	Author          struct {
		Name string `json:"name"`
		User *actor `json:"user"`
	} `json:"author"`
	Rollup *rollup `json:"statusCheckRollup"`
}

func (g gCommit) commit() forge.Commit {
	by := g.Author.Name
	if g.Author.User != nil {
		by = g.Author.User.Login
	}
	return forge.Commit{SHA: g.Oid, Subject: g.MessageHeadline, Author: by, At: g.CommittedDate}
}

func (g gCommit) state() forge.State {
	if g.Rollup == nil {
		return forge.NoChecks
	}
	if g.Rollup.State == unread {
		return forge.Unread
	}
	return stateOf(g.Rollup.State, "")
}

type labels struct {
	Nodes []struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	} `json:"nodes"`
}

func (l labels) list() []forge.Label {
	out := make([]forge.Label, 0, len(l.Nodes))
	for _, n := range l.Nodes {
		v, err := strconv.ParseUint(n.Color, 16, 24)
		if err != nil {
			v = 0x888888
		}
		out = append(out, forge.Label{Name: n.Name, Color: uint32(v)})
	}
	return out
}

type gRepo struct {
	Name             string    `json:"name"`
	Owner            actor     `json:"owner"`
	Description      string    `json:"description"`
	URL              string    `json:"url"`
	IsPrivate        bool      `json:"isPrivate"`
	IsFork           bool      `json:"isFork"`
	IsArchived       bool      `json:"isArchived"`
	StargazerCount   int       `json:"stargazerCount"`
	PushedAt         time.Time `json:"pushedAt"`
	PullRequests     count     `json:"pullRequests"`
	Issues           count     `json:"issues"`
	PrimaryLanguage  *struct{ Name string }
	DefaultBranchRef *struct {
		Name   string  `json:"name"`
		Target gCommit `json:"target"`
	} `json:"defaultBranchRef"`
}

// The outcome of all checks is dear: with it and the bodies, a page of 50 pull requests
// of a large repository timed out. So the list of repositories leaves it out and says
// Unread, one repository asks for it, and bodies are read one at a time.
const (
	commitFields = `oid messageHeadline committedDate author{name user{login}}`
	commitWithCI = commitFields + ` statusCheckRollup{state}`

	repoFields = `name owner{login} description url isPrivate isFork isArchived stargazerCount pushedAt
 primaryLanguage{name} pullRequests(states:OPEN){totalCount} issues(states:OPEN){totalCount}`
)

func headFields(commit string) string {
	return ` defaultBranchRef{name target{... on Commit{` + commit + `}}}`
}

func (g gRepo) repo() forge.Repo {
	r := forge.Repo{
		Ref:         forge.Ref{Owner: g.Owner.Login, Name: g.Name},
		Description: g.Description, URL: g.URL,
		Private: g.IsPrivate, Fork: g.IsFork, Archived: g.IsArchived,
		Stars: g.StargazerCount, PushedAt: g.PushedAt,
		OpenPulls: g.PullRequests.TotalCount, OpenIssues: g.Issues.TotalCount,
	}
	if g.PrimaryLanguage != nil {
		r.Language = g.PrimaryLanguage.Name
	}
	if b := g.DefaultBranchRef; b != nil {
		r.DefaultBranch, r.Head, r.CI = b.Name, b.Target.commit(), b.Target.state()
	}
	return r
}

type gPull struct {
	Number         int       `json:"number"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	URL            string    `json:"url"`
	State          string    `json:"state"`
	IsDraft        bool      `json:"isDraft"`
	Author         *actor    `json:"author"`
	BaseRefName    string    `json:"baseRefName"`
	HeadRefName    string    `json:"headRefName"`
	HeadRefOid     string    `json:"headRefOid"`
	Additions      int       `json:"additions"`
	Deletions      int       `json:"deletions"`
	ChangedFiles   int       `json:"changedFiles"`
	Mergeable      string    `json:"mergeable"`
	ReviewDecision string    `json:"reviewDecision"`
	Fork           bool      `json:"isCrossRepository"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	ClosedAt       time.Time `json:"closedAt"` // also when it was merged
	Comments       count     `json:"comments"`
	Labels         labels    `json:"labels"`
	Commits        struct {
		TotalCount int `json:"totalCount"`
		Nodes      []struct {
			Commit gCommit `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

const pullFields = `number title url state isDraft isCrossRepository author{login} baseRefName headRefName headRefOid
 additions deletions changedFiles mergeable reviewDecision createdAt updatedAt closedAt
 comments{totalCount} labels(first:8){nodes{name color}}`

func (g gPull) pull(ref forge.Ref) forge.Pull {
	p := forge.Pull{
		Ref: ref, Number: g.Number, Title: g.Title, Body: g.Body, URL: g.URL, Author: g.Author.name(),
		Base: g.BaseRefName, Head: g.HeadRefName, HeadSHA: g.HeadRefOid,
		Additions: g.Additions, Deletions: g.Deletions, ChangedFiles: g.ChangedFiles,
		Comments: g.Comments.TotalCount, Labels: g.Labels.list(),
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt, EndedAt: g.ClosedAt, Conflicts: g.Mergeable == "CONFLICTING",
		Fork: g.Fork, Unclear: g.Mergeable == "UNKNOWN" && g.State == "OPEN",
	}
	switch {
	case g.State == "MERGED":
		p.State = forge.Merged
	case g.State == "CLOSED":
		p.State = forge.Closed
	case g.IsDraft:
		p.State = forge.Draft
	}
	switch g.ReviewDecision {
	case "APPROVED":
		p.Review = forge.Approved
	case "CHANGES_REQUESTED":
		p.Review = forge.ChangesRequested
	case "REVIEW_REQUIRED":
		p.Review = forge.ReviewNeeded
	}
	if n := len(g.Commits.Nodes); n > 0 {
		p.CI = g.Commits.Nodes[n-1].Commit.state()
	}
	return p
}

type gComment struct {
	Author    *actor    `json:"author"`
	Body      string    `json:"body"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
	Comments  count     `json:"comments"` // on lines, if this is a review
}

func (g gComment) comment() forge.Comment {
	return forge.Comment{Author: g.Author.name(), Body: g.Body, At: g.CreatedAt}
}

type gIssue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	URL       string    `json:"url"`
	State     string    `json:"state"`
	Author    *actor    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Labels    labels    `json:"labels"`
	Assignees struct {
		Nodes []actor `json:"nodes"`
	} `json:"assignees"`
	Comments struct {
		TotalCount int        `json:"totalCount"`
		Nodes      []gComment `json:"nodes"`
	} `json:"comments"`
}

const issueFields = `number title body url state author{login} createdAt updatedAt
 labels(first:8){nodes{name color}} assignees(first:5){nodes{login}}`

func (g gIssue) issue(ref forge.Ref) forge.Issue {
	i := forge.Issue{
		Ref: ref, Number: g.Number, Title: g.Title, Body: g.Body, URL: g.URL, Author: g.Author.name(),
		Open: g.State == "OPEN", Labels: g.Labels.list(), Count: g.Comments.TotalCount,
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
	for _, a := range g.Assignees.Nodes {
		i.Assignees = append(i.Assignees, a.Login)
	}
	for _, c := range g.Comments.Nodes {
		i.Comments = append(i.Comments, c.comment())
	}
	return i
}

// stateOf reads the words that GraphQL (upper case) and REST (lower case) use for a
// status and, once completed, its conclusion.
func stateOf(status, conclusion string) forge.State {
	word := strings.ToUpper(status)
	if word == "COMPLETED" {
		word = strings.ToUpper(conclusion)
	}
	switch word {
	case "SUCCESS", "NEUTRAL":
		return forge.Passed
	case "FAILURE", "ERROR", "TIMED_OUT", "STARTUP_FAILURE", "ACTION_REQUIRED":
		return forge.Failed
	case "CANCELLED", "STALE":
		return forge.Cancelled
	case "SKIPPED":
		return forge.Skipped
	case "IN_PROGRESS":
		return forge.Running
	case "QUEUED", "PENDING", "WAITING", "REQUESTED", "EXPECTED":
		return forge.Queued
	}
	return forge.NoChecks
}
