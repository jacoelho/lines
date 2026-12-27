// Package sequence describes sequence diagrams: participants side by side and what they exchange in time order.
package sequence

import "github.com/jacoelho/lines/diagram"

// Diagram lists its steps in time order. A participant that is only used in a step is added when first used.
type Diagram struct {
	Title        string
	Accessible   diagram.Accessible
	Numbering    Numbering
	Rows         Rows
	Participants []Participant
	Groups       []Group
	Steps        []Step
}

// Numbering says whether messages are counted from 1. A Number among the steps changes that for the messages after it.
type Numbering int

// The ways to number messages.
const (
	Unnumbered Numbering = iota
	Numbered
)

// Rows says where participants are drawn.
type Rows int

// The places for participants.
const (
	TopOnly Rows = iota
	TopAndBottom
)

// Participant is one column of the diagram.
type Participant struct {
	ID    string
	Label string // empty shows the ID
	Kind  ParticipantKind
}

// ParticipantKind is what a participant stands for. An image shows it as a symbol, and a terminal as a sign before the
// label.
type ParticipantKind int

// The kinds of participant.
const (
	Plain ParticipantKind = iota
	Actor
	Boundary
	Control
	Entity
	Database
	Collections
	Queue
)

// Group is a box around participants that stand side by side. A participant is in one group at most.
type Group struct {
	Label        string
	Participants []string
	Fill         diagram.Color
	Transparency int // of the fill, as a percentage
}

// Step is a Message, Note, Activation, Frame, Region or Number.
type Step interface{ step() }

// Message goes from one participant to another, or to itself. An empty ID becomes "from->to", then
// "from->to#2" for the next one.
type Message struct {
	ID       string
	From, To string
	Text     string
	Line     Line
	Tail     Tail
	Head     Head
	Creates  bool // To appears with this message, and no earlier step uses it
	Destroys Destroyed
}

// Destroyed says which participant of a message ends with it. No later step uses that one, except to end an activation.
type Destroyed int

// The participants that can end.
const (
	NoParticipant Destroyed = iota
	Receiver
	Sender
)

// Line is the pattern of a message line.
type Line int

// The lines.
const (
	Solid Line = iota
	Dotted
)

// Head is the sign at the receiving end of a message.
type Head int

// The heads.
const (
	HeadArrow Head = iota
	HeadNone
	HeadCross
	HeadOpen
)

// Tail is the sign at the sending end of a message.
type Tail int

// The tails.
const (
	TailNone Tail = iota
	TailArrow
)

// Note is a remark beside or over participants.
type Note struct {
	Over []string // one participant, or the first and last of a range
	Side Side
	Text string
}

// Side says where a note stands.
type Side int

// The sides.
const (
	Over Side = iota
	LeftOf
	RightOf
)

// Activation starts the active time of a participant or ends it.
type Activation struct {
	Participant string
	Change      Change
}

// Change says what happens to an activation.
type Change int

// The changes.
const (
	Start Change = iota
	End
)

// Frame encloses steps. Alt, Par and Critical may have several sections, the others have one.
type Frame struct {
	Kind     FrameKind
	Sections []Section
}

// Section is one labelled part of a frame.
type Section struct {
	Label string
	Steps []Step
}

// FrameKind is the meaning of a frame.
type FrameKind int

// The kinds of frame.
const (
	Loop FrameKind = iota
	Alt
	Opt
	Par
	Critical
	Break
)

// Region is a coloured ground behind steps.
type Region struct {
	Fill         diagram.Color
	Transparency int // of the fill, as a percentage
	Steps        []Step
}

// Number counts the messages after it from Start, with Step between two of them. The zero value ends the numbers.
type Number struct{ Start, Step int }

func (Message) step()    {}
func (Note) step()       {}
func (Activation) step() {}
func (Frame) step()      {}
func (Region) step()     {}
func (Number) step()     {}
