package port

import (
	"context"
	"errors"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
)

// Problems with the program that runs agents.
var (
	ErrNotInstalled = errors.New("it is not on this computer")
	ErrSample       = errors.New("this is sample data: connect to opencode to do that")
)

// Runner runs real agents on real models. Every method but Close may take a while, so it
// is called from a command, never from drawing code.
//
// Contract: no answer, event or error holds a key or another secret.
type Runner interface {
	// Live reports whether the answers are real. False means samples.
	Live() bool

	Providers(ctx context.Context) ([]model.Provider, error)
	// SetKey signs in with an API key.
	SetKey(ctx context.Context, provider, key string) error
	// Consent starts signing in on a web page, and Finish ends it. If the page gives no
	// code, Finish waits for the person.
	Consent(ctx context.Context, provider string, way int, fields map[string]string) (model.Consent, error)
	Finish(ctx context.Context, provider string, way int, code string) error
	// Reload makes a sign-in that Finish has ended count. It stops every run.
	Reload(ctx context.Context) error
	// Add adds a provider of the person's own.
	Add(ctx context.Context, c model.Custom) error
	// Remove forgets a provider's key. One of the person's own is also turned off.
	Remove(ctx context.Context, p model.Provider) error

	Runs(ctx context.Context) ([]model.Run, error)
	Steps(ctx context.Context, r model.Run) ([]model.Step, error)
	// Changes is what a run has done to files so far, reply by reply. A file that was
	// changed in two of them comes twice.
	Changes(ctx context.Context, r model.Run) ([]diff.File, error)
	Asks(ctx context.Context) ([]model.Ask, error)
	// Answer answers each question of an ask. No answers at all refuse it.
	Answer(ctx context.Context, a model.Ask, answers [][]string) error
	Start(ctx context.Context, t model.Task) (model.Run, error)
	Say(ctx context.Context, r model.Run, text string) error
	Stop(ctx context.Context, r model.Run) error

	// Events reports changes until the context ends or the connection breaks. Then it
	// closes the channel.
	Events(ctx context.Context) (<-chan RunEvent, error)
	Close() error
}

// RunEvent is a change to report. Only the fields that belong to the change are set.
type RunEvent struct {
	Run     *model.Run  // new or changed; its state is not set here
	Gone    string      // the run with this ID was deleted
	ID      string      // of the run that the fields below are about
	State   *StateEvent // of the run
	Step    *model.Step // new or changed
	Delta   *Delta      // text added to a step
	Ask     *model.Ask  // new
	Told    string      // the ask with this ID has been answered
	Changed bool        // it has changed files
	Models  bool        // providers or their models changed
}

// StateEvent is a run's new state.
type StateEvent struct {
	To  model.State
	Why string
}

// Delta is text added to a step.
type Delta struct{ Step, Text string }

// Runners finds the program that runs agents, and connects to it.
type Runners interface {
	// Find looks for the program without starting it.
	Find(ctx context.Context) (model.Program, error)
	// Connect starts it, or uses one that runs already.
	Connect(ctx context.Context) (Runner, error)
	// Probe asks a server of the person's own which models it has.
	Probe(ctx context.Context, c model.Custom) ([]model.Model, error)
}
