// Package forge is the cockpit's vocabulary for a code host: repositories, pull
// requests, issues and continuous integration.
//
// Contract: plain values and pure functions only. Nothing here knows about GitHub's
// wire format, the network or the screen.
package forge

import (
	"errors"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
)

// Ref names a repository.
type Ref struct{ Owner, Name string }

// String is the owner/name form.
func (r Ref) String() string {
	if r.IsZero() {
		return ""
	}
	return r.Owner + "/" + r.Name
}

// IsZero reports whether the reference names nothing.
func (r Ref) IsZero() bool { return r.Owner == "" || r.Name == "" }

// ErrBadRef says that a string is not of the form owner/name.
var ErrBadRef = errors.New("a repository is written owner/name")

// ParseRef reads owner/name, or a github.com address.
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://", "www.", "github.com/", "git@github.com:"} {
		s = strings.TrimPrefix(s, p)
	}
	owner, name, ok := strings.Cut(strings.Trim(s, "/"), "/")
	name, _, _ = strings.Cut(name, "/")
	name = strings.TrimSuffix(name, ".git")
	if !ok || !clean(owner) || !clean(name) {
		return Ref{}, ErrBadRef
	}
	return Ref{Owner: owner, Name: name}, nil
}

// clean accepts only the characters GitHub allows, so that a name is safe in a URL.
func clean(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		ok := r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return false
		}
	}
	return true
}

// User is an account.
type User struct {
	Login, Name string
}

// State is the outcome of a check, a job or a whole pipeline.
type State uint8

// Outcomes, in no order. Worst decides which matters more.
const (
	NoChecks State = iota
	Unread         // not asked for yet; never show it as an outcome
	Queued
	Running
	Passed
	Failed
	Cancelled
	Skipped
)

// String is the word shown for a state. A state is never shown by colour alone.
func (s State) String() string {
	return [...]string{"NO CI", "NOT READ", "QUEUED", "RUNNING", "PASSING", "FAILING", "CANCELLED", "SKIPPED"}[s]
}

// Live reports whether the state can still change by itself.
func (s State) Live() bool { return s == Queued || s == Running }

// Worst folds many outcomes into one: failure, then unfinished work, then success.
func Worst(states ...State) State {
	rank := [...]int{NoChecks: 0, Unread: 0, Skipped: 1, Passed: 2, Cancelled: 3, Queued: 4, Running: 5, Failed: 6}
	out := NoChecks
	for _, s := range states {
		if rank[s] > rank[out] {
			out = s
		}
	}
	return out
}

// Commit is one commit, as shown in lists.
type Commit struct {
	SHA, Subject, Author string
	At                   time.Time
}

// Short is the abbreviated hash.
func (c Commit) Short() string { return c.SHA[:min(7, len(c.SHA))] }

// Repo is a repository and its standing.
type Repo struct {
	Ref           Ref
	Description   string
	Language      string
	DefaultBranch string
	Private       bool
	Fork          bool
	Archived      bool
	Stars         int
	OpenPulls     int
	OpenIssues    int
	PushedAt      time.Time
	Head          Commit
	CI            State
	URL           string
}

// PullState is where a pull request is in its life.
type PullState uint8

// Pull request states.
const (
	Open PullState = iota
	Draft
	Merged
	Closed
)

// String is the word shown for the state.
func (s PullState) String() string { return [...]string{"OPEN", "DRAFT", "MERGED", "CLOSED"}[s] }

// Verdict is what reviewers have decided.
type Verdict uint8

// Review verdicts.
const (
	NoReview Verdict = iota
	ReviewNeeded
	Commented
	ChangesRequested
	Approved
	Dismissed
)

// String is the word shown for the verdict.
func (v Verdict) String() string {
	return [...]string{"NO REVIEW", "REVIEW NEEDED", "COMMENTED", "CHANGES ASKED", "APPROVED", "DISMISSED"}[v]
}

// Label is a coloured tag. Color is 0xRRGGBB.
type Label struct {
	Name  string
	Color uint32
}

// Pull is a pull request as shown in lists.
type Pull struct {
	Ref          Ref
	Number       int
	Title        string
	Body         string
	Author       string
	State        PullState
	Base, Head   string
	HeadSHA      string
	Additions    int
	Deletions    int
	ChangedFiles int
	Comments     int
	Review       Verdict
	CI           State
	Conflicts    bool
	Unclear      bool // whether it conflicts is not known yet
	Fork         bool // the branch is in another repository, so its name says little
	Labels       []Label
	CreatedAt    time.Time
	UpdatedAt    time.Time
	EndedAt      time.Time // merged or closed; zero while it is open
	URL          string
}

// Check is one check on a commit.
type Check struct {
	Name, Workflow, URL string
	State               State
	Took                time.Duration
	Run, Job            int64 // where its log is, or 0 if another service made it
}

// Review is one reviewer's verdict.
type Review struct {
	Author, Body string
	Inline       int // comments on lines of the diff
	Verdict      Verdict
	At           time.Time
}

// Comment is one message in a conversation.
type Comment struct {
	Author, Body string
	At           time.Time
}

// How many of each kind are read at once. A full list may have more behind it, so it says
// that these are the latest.
const (
	ReposMax    = 40
	PullsMax    = 30
	IssuesMax   = 50
	RunsMax     = 50
	CommentsMax = 50
)

// PullDetail is everything about a pull request except its diff. Checks and commits may be
// cut off: the counts say how many there are.
type PullDetail struct {
	Pull
	CheckCount  int
	CommitCount int
	Checks      []Check
	Reviews     []Review
	Comments    []Comment
	Commits     []Commit
	Threads     []diff.Thread // on lines of the change
	ThreadCount int           // there may be more than were read
}

// Issue is an issue. Comments is only filled when one issue is read by itself.
type Issue struct {
	Ref       Ref
	Number    int
	Title     string
	Body      string
	Author    string
	Open      bool
	Labels    []Label
	Assignees []string
	Count     int // comments
	Comments  []Comment
	CreatedAt time.Time
	UpdatedAt time.Time
	URL       string
}

// Run is one run of a workflow.
type Run struct {
	Ref       Ref
	ID        int64
	Number    int
	Workflow  string
	Title     string
	Branch    string
	Event     string
	Actor     string
	SHA       string
	State     State
	StartedAt time.Time
	UpdatedAt time.Time
	URL       string
}

// Took is how long the run has lasted, up to now if it is still going.
func (r Run) Took(now time.Time) time.Duration {
	if r.StartedAt.IsZero() {
		return 0
	}
	if r.State.Live() {
		return max(0, now.Sub(r.StartedAt))
	}
	return max(0, r.UpdatedAt.Sub(r.StartedAt))
}

// Job is one job of a run.
type Job struct {
	ID        int64
	URL       string
	Name      string
	State     State
	StartedAt time.Time
	EndedAt   time.Time
	Steps     []Step
}

// Step is one step of a job.
type Step struct {
	Name               string
	State              State
	StartedAt, EndedAt time.Time
}

// Quota is what is left of the hourly request allowance.
type Quota struct {
	Limit, Left int
	Resets      time.Time
}
