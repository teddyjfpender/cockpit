// Package model describes AI models, who provides them, and the runs of agents on them.
package model

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Model is one language model of a provider.
type Model struct {
	ID       string
	Name     string
	Context  int // tokens it can read at once; 0 if unknown
	Output   int // tokens it can write at once; 0 if unknown
	In, Out  float64
	Priced   bool // In and Out, in dollars for a million tokens, are known
	Thinks   bool
	Tools    bool
	Sees     bool // takes pictures
	Status   string
	Released string
}

// Provider offers models. A person can add providers of their own.
type Provider struct {
	ID     string
	Name   string
	Ready  bool   // it can be used now
	Source string // how it was set up: env, config, api or custom
	Env    []string
	Custom bool // the person added it, so it can be taken out again
	URL    string
	Models []Model // the newest first
	Ways   []Way   // how to sign in; empty means an API key
}

// Way is a way of signing in to a provider.
type Way struct {
	Index  int // its number for the provider
	Label  string
	Key    bool // it asks for an API key; otherwise it opens a page
	Fields []Field
}

// Field is something a way of signing in needs to know first.
type Field struct {
	Key, Label, Hint string
	Options          []Choice // empty means free text
	WhenKey, WhenIs  string   // only asked if another field has this value
	WhenNot          bool     // only asked if it does not
}

// Choice is one of several answers.
type Choice struct{ Value, Label, Hint string }

// Consent is a page that the person has to say yes on.
type Consent struct {
	URL, Text string
	Code      bool // the page shows a code, which has to be brought back
}

// Sort puts a provider's models in order: the newest first, those on their way out last.
func Sort(ms []Model) {
	slices.SortStableFunc(ms, func(a, b Model) int {
		if x, y := a.Status == "deprecated", b.Status == "deprecated"; x != y {
			if x {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(b.Released, a.Released), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
}

// Ref names a model of a provider.
type Ref struct{ Provider, Model string }

// IsZero reports whether no model is named.
func (r Ref) IsZero() bool { return r.Provider == "" || r.Model == "" }

// String is the usual way to write it.
func (r Ref) String() string {
	if r.IsZero() {
		return ""
	}
	return r.Provider + "/" + r.Model
}

// State is what a run is doing.
type State uint8

// States of a run.
const (
	Idle State = iota
	Working
	Retrying
	Failed
)

// String is the word shown for a state.
func (s State) String() string { return [...]string{"IDLE", "WORKING", "RETRYING", "FAILED"}[s] }

// Run is one conversation of an agent with a model, in a directory.
type Run struct {
	ID       string
	Title    string
	Dir      string
	Agent    string
	Model    Ref
	Parent   string // the run that started it, if another run did
	State    State
	Why      string // it retries or failed
	Cost     float64
	In, Out  int
	Files    int
	Adds     int
	Dels     int
	Started  time.Time
	Changed  time.Time
	Archived bool
}

// StepKind says what a step is.
type StepKind uint8

// Kinds of steps.
const (
	Said    StepKind = iota // the person
	Spoke                   // the agent
	Thought                 // the agent, to itself
	Used                    // a tool
	Broke                   // something went wrong
)

// Step is one thing that happened in a run.
type Step struct {
	ID    string
	Reply string // the message it belongs to
	Kind  StepKind
	Text  string
	Tool  string
	State string // of a tool: pending, running, completed or error
	At    time.Time
}

// Ask is something an agent waits for: leave to do a thing, or an answer.
type Ask struct {
	ID        string
	Run       string
	Dir       string
	Leave     bool // it asks for leave to use a tool
	Questions []Question
}

// Question is one question of an [Ask].
type Question struct {
	Text    string
	Detail  []string // for example the command it wants to run
	Options []Choice
	Several bool // more than one option may be chosen
	Free    bool // an answer of one's own is fine
}

// Answers to a request for leave.
const (
	Once   = "once"
	Always = "always"
	Reject = "reject"
)

// Task is work for a new run.
type Task struct {
	Dir   string
	Text  string
	Model Ref
	Agent string // empty means the program's usual one
}

// Program is the software that runs agents.
type Program struct {
	Name    string
	Path    string // empty if it is not on this computer
	Version string
	Server  string // the address of one that runs already, if the settings name it
}
