// Package mermaid reads Mermaid text into the diagrams of this module.
package mermaid

import (
	"cmp"
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/limit"
)

// DefaultMaxBytes is the most text that Parse reads when Options has no other limit.
const DefaultMaxBytes = 50_000

// Options limit the input. A zero field means the default: DefaultMaxBytes and 5,000 edges.
type Options struct{ MaxBytes, MaxEdges int }

// Reason says why text was refused.
type Reason int

// The reasons.
const (
	Syntax      Reason = iota + 1 // the text breaks the grammar
	Unsupported                   // the text is Mermaid that this package does not read
)

func (r Reason) String() string {
	switch r {
	case Syntax:
		return "syntax error"
	case Unsupported:
		return "not supported"
	}
	return fmt.Sprintf("Reason(%d)", int(r))
}

// Error reports text that is not a valid or supported diagram. Line and Column count from 1, Column in characters.
type Error struct {
	Reason       Reason
	Line, Column int
	Text         string // the statement or the unexpected text
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d, column %d: %v: %q", e.Line, e.Column, e.Reason, e.Text)
}

// grammar is what one kind of diagram makes of a document.
type grammar struct {
	read    func(document) (diagram.Diagram, error)
	section string             // of the settings, which holds those of the kind
	looks   []string           // settings of the section that have no effect
	accepts func(setting) bool // settings that change what the diagram says, nil for none
}

var grammars = map[string]grammar{
	"flowchart":       flowchartGrammar,
	"graph":           flowchartGrammar,
	"sequenceDiagram": sequenceGrammar,
	"classDiagram":    classGrammar,
	"classDiagram-v2": classGrammar,
	"stateDiagram":    stateGrammar,
	"stateDiagram-v2": stateGrammar,
	"erDiagram":       entityGrammar,
}

// Parse reads one diagram. Its dynamic type is flowchart.Diagram, sequence.Diagram, class.Diagram,
// state.Diagram or entity.Diagram. It returns an *Error for text that is not a valid or supported diagram, and a
// *diagram.LimitError for text above a limit of Options.
func Parse(text string, o Options) (diagram.Diagram, error) {
	src := source(text)
	if err := limit.Check(diagram.InputBytes, len(text), cmp.Or(o.MaxBytes, DefaultMaxBytes)); err != nil {
		return nil, err
	}
	doc, err := readDocument(src)
	if err != nil {
		return nil, err
	}
	kind, known := grammars[doc.kind]
	if err := doc.configure(kind); err != nil {
		return nil, err
	}
	doc.edges.most = o.MaxEdges
	if !known {
		return nil, src.fail(Unsupported, doc.afterKind.start, doc.kind)
	}
	return kind.read(doc)
}
