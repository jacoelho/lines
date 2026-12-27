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
	Steps        []Step
}

// Numbering says whether messages are counted from 1.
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
}

// Step is a Message, Note, Activation or Frame.
type Step interface{ step() }

// Message goes from one participant to another, or to itself. An empty ID becomes "from->to", then
// "from->to#2" for the next one.
type Message struct {
	ID       string
	From, To string
	Text     string
	Line     Line
	Head     Head
}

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

func (Message) step()    {}
func (Note) step()       {}
func (Activation) step() {}
func (Frame) step()      {}
