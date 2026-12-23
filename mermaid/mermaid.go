// Package mermaid reads Mermaid text into the diagrams of this module.
package mermaid

import (
	"cmp"
	"fmt"

	"github.com/jacoelho/lines"
)

const (
	defaultMaxBytes = 50_000
	defaultMaxEdges = 5_000
)

// Options limit the input. A zero field means the default: 50,000 bytes and 5,000 edges.
type Options struct{ MaxBytes, MaxEdges int }

// Reason says why text was refused.
type Reason int

// The reasons.
const (
	Syntax      Reason = iota + 1 // the text breaks the grammar
	Unsupported                   // the text is Mermaid that this package does not read
	TooLarge                      // the text passes a limit of Options
)

func (r Reason) String() string {
	switch r {
	case Syntax:
		return "syntax error"
	case Unsupported:
		return "not supported"
	case TooLarge:
		return "too large"
	}
	return fmt.Sprintf("Reason(%d)", int(r))
}

// Error reports text that was refused. Line and Column count from 1, Column in characters.
type Error struct {
	Reason       Reason
	Line, Column int
	Text         string // the statement or the unexpected text
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d, column %d: %v: %q", e.Line, e.Column, e.Reason, e.Text)
}

type kindReader func(document) (lines.Diagram, error)

var kinds = map[string]kindReader{
	"flowchart":       readFlowchart,
	"graph":           readFlowchart,
	sequenceKind:      readSequence,
	"classDiagram":    readClasses,
	"classDiagram-v2": readClasses,
	"stateDiagram":    readStates,
	"stateDiagram-v2": readStates,
	"erDiagram":       readEntities,
}

// Parse reads one diagram. Its dynamic type is flowchart.Diagram, sequence.Diagram, class.Diagram,
// state.Diagram or entity.Diagram. Every error about the text is an *Error.
func Parse(text string, o Options) (lines.Diagram, error) {
	src := source(text)
	if limit := cmp.Or(o.MaxBytes, defaultMaxBytes); len(text) > limit {
		return nil, src.fail(TooLarge, offset(max(limit, 0)), "")
	}
	doc, err := readDocument(src)
	if err != nil {
		return nil, err
	}
	doc.edges = edgesLeft(cmp.Or(o.MaxEdges, defaultMaxEdges))
	read, known := kinds[doc.kind]
	if !known {
		return nil, src.fail(Unsupported, doc.afterKind.start, doc.kind)
	}
	return read(doc)
}
