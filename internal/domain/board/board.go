// Package board is the swarm's message board.
package board

import (
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/forge"
)

// Kind says what a message is for.
type Kind uint8

// Kinds of message.
const (
	Note     Kind = iota
	Claim         // someone takes a piece of work
	Finding       // a result, good or bad
	Question      // needs an answer from anyone
	Decision      // needs an answer from a lead or a person
	Handoff       // work passes to someone else
	Alert         // something is wrong
	Merge         // something landed
)

// String is the word shown for a kind.
func (k Kind) String() string {
	return [...]string{"NOTE", "CLAIM", "FINDING", "QUESTION", "DECISION", "HANDOFF", "ALERT", "MERGE"}[k]
}

// You is the author of messages written by the person at the cockpit.
const You = "you"

// Message is one post.
type Message struct {
	ID      int
	Kind    Kind
	Channel string
	From    string
	To      string // an agent, or empty for everyone
	Body    string // Markdown
	Reply   int    // the message it answers, or 0
	At      time.Duration
	Votes   int
	Voted   bool // by you
	Done    bool // a question or decision that has its answer

	Ref  forge.Ref // the real thing that it is about, if any
	Pull int
	Run  int64
}

// Channels lists the board's channels. The first one shows everything.
var Channels = []string{"all", "stack", "proofs", "speed", "releases", "decisions"}
