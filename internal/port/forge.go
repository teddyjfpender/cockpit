// Package port is the border between the cockpit and everything outside it.
//
// Contract: the UI only ever talks to the interfaces here. Adapters implement them and
// never import the UI. Swapping sample data for a live service changes one line in
// internal/app, and nothing on either side of this package.
package port

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// Errors a forge can answer with. Adapters wrap them, so test with errors.Is.
var (
	ErrSignedOut   = errors.New("not signed in, or the sign-in is no longer valid")
	ErrForbidden   = errors.New("this sign-in is not allowed to do that")
	ErrNotFound    = errors.New("not found, or this sign-in can't see it")
	ErrRateLimited = errors.New("the hourly request limit is used up")
	ErrOffline     = errors.New("the server can't be reached")
	// ErrNoAnswer is for changes only: the request left, and nobody knows if it arrived.
	ErrNoAnswer = errors.New("no answer came, so it may have worked: look before you try again")
)

// PullFilter chooses which pull requests or issues to list.
type PullFilter uint8

// Filters.
const (
	OnlyOpen PullFilter = iota
	OnlyClosed
	AnyState
)

// Forge reads a code host. Every call may block on the network, so call it from a
// tea.Cmd. Implementations are safe for concurrent use.
type Forge interface {
	// Live reports whether answers come from a real service. False means sample data.
	Live() bool
	Viewer(ctx context.Context) (forge.User, error)
	// Repos lists the repositories the viewer can reach, most recently pushed first.
	Repos(ctx context.Context) ([]forge.Repo, error)
	// Repo reads one repository with its standing.
	Repo(ctx context.Context, ref forge.Ref) (forge.Repo, error)
	Pulls(ctx context.Context, ref forge.Ref, f PullFilter) ([]forge.Pull, error)
	Pull(ctx context.Context, ref forge.Ref, number int) (forge.PullDetail, error)
	// Files reads one page of a pull request's files, from page 1.
	Files(ctx context.Context, ref forge.Ref, number, page int) (FilePage, error)
	// Merged counts the pull requests that were merged in each of the last n stretches of 24
	// hours before now, the latest last.
	Merged(ctx context.Context, ref forge.Ref, now time.Time, n int) ([]int, error)
	Issues(ctx context.Context, ref forge.Ref, f PullFilter) ([]forge.Issue, error)
	Issue(ctx context.Context, ref forge.Ref, number int) (forge.Issue, error)
	Runs(ctx context.Context, ref forge.Ref) ([]forge.Run, error)
	Jobs(ctx context.Context, ref forge.Ref, run int64) ([]forge.Job, error)
	// Log reads what a job has printed. There is none before the job has ended.
	Log(ctx context.Context, ref forge.Ref, job int64) (forge.Log, error)
	// History reads a file as each of the latest n commits that changed it left it, the
	// newest first. An empty branch means the default one.
	History(ctx context.Context, ref forge.Ref, branch, path string, n int) ([]forge.Version, error)
	// Artifacts reads one file out of each of the latest n artifacts of that name that CI
	// has stored, the newest first.
	Artifacts(ctx context.Context, ref forge.Ref, name, path string, n int) ([]forge.Version, error)
	// Inbox lists what involves the viewer, over all repositories.
	Inbox(ctx context.Context) (forge.Inbox, error)
	Quota() forge.Quota

	ForgeWriter
}

// FilePage is a page of a pull request's files.
type FilePage struct {
	Files []diff.File
	Head  string // the commit that the files are from, or empty if that isn't known
	Next  int    // the next page, or 0
}

// ForgeWriter changes things other people can see. The UI must ask before each call.
type ForgeWriter interface {
	Comment(ctx context.Context, ref forge.Ref, number int, body string) error
	// Review is about the commit sha, also if there are newer ones by now.
	Review(ctx context.Context, ref forge.Ref, number int, v forge.Verdict, sha, body string) error
	// Merge merges only if the head is still sha.
	Merge(ctx context.Context, ref forge.Ref, number int, sha string) error
	RerunFailed(ctx context.Context, ref forge.Ref, run int64) error
}

// DeviceCode is what a user types into the browser to sign in.
type DeviceCode struct {
	UserCode, URL string
	Secret        string // identifies this attempt to the server; never show it
	Every         int    // seconds between polls
	Expires       int    // seconds until the code is useless
}

// SignInMethod is a way of signing in.
type SignInMethod string

// Sign-in methods.
const (
	ViaCLI    SignInMethod = "gh"     // the GitHub CLI's own login
	ViaEnv    SignInMethod = "env"    // GH_TOKEN or GITHUB_TOKEN
	ViaDevice SignInMethod = "device" // a code typed into the browser
	ViaToken  SignInMethod = "token"  // a pasted access token
)

// Keyring hands out access to a Forge. Tokens never leave the adapter.
type Keyring interface {
	// Available says which methods can work on this computer, and why not if they can't.
	Available(ctx context.Context) map[SignInMethod]error
	// Resume signs in the way the user last chose, or returns ErrSignedOut.
	Resume(ctx context.Context) (Forge, error)
	// SignIn uses the GitHub CLI's login or the environment.
	SignIn(ctx context.Context, m SignInMethod) (Forge, error)
	// SignInToken checks a pasted token and keeps it in the system's credential store.
	SignInToken(ctx context.Context, token string) (Forge, error)
	StartDevice(ctx context.Context) (DeviceCode, error)
	// PollDevice asks once. It returns ErrPending until the user has approved.
	PollDevice(ctx context.Context, dc DeviceCode) (Forge, error)
	SignOut(ctx context.Context) error
}

// Answers to PollDevice while the user has not approved the code yet. ErrSlowDown is
// also an ErrPending, and asks for five more seconds between polls from now on.
var (
	ErrPending  = errors.New("waiting for approval in the browser")
	ErrSlowDown = fmt.Errorf("%w (asked too often)", ErrPending)
)
