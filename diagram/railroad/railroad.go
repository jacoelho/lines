// Package railroad describes railroad diagrams: the rules of a grammar as tracks to follow from left to right.
package railroad

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a grammar. Its rules stand below each other in their order.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Rules      []Rule
}

// Rule gives an expression a name. Two rules can have the same name. The scene names the start of a rule by its index in
// Diagram.Rules, such as "2", and its end "2/end". The expression is "2/0", and what is inside that "2/0/0", "2/0/1" and
// so on.
type Rule struct {
	Name string
	Expr Expression
}

// Expression is one of the types of this package: Terminal, Nonterminal, Special, Sequence, Choice or Repeat.
type Expression interface{ expression() }

// Terminal is text that stands in the input as it is. A terminal output shows it in quotes, and an image only where it
// could not be seen without them.
type Terminal struct{ Text string }

// Nonterminal is a reference to a rule, which need not be in the diagram.
type Nonterminal struct{ Name string }

// Special says in words, or in signs of the notation, what stands in the input.
type Special struct{ Text string }

// Sequence is one or more expressions after each other. One that is wider than the output goes on in a further row, unless
// its rule does not fit even so.
type Sequence []Expression

// Choice is one or more expressions of which the input has one. They stand below each other.
type Choice []Expression

// Repeat is an expression that the input has from Min to Max times. A Max of 0 means no limit, so the zero value of both
// is any number of times. With a Min of 0 a line above passes the expression. Unless Max is 1, a line below leads back to
// its start, with the count that the lines do not show.
type Repeat struct {
	Expr     Expression
	Min, Max int
}

func (Terminal) expression()    {}
func (Nonterminal) expression() {}
func (Special) expression()     {}
func (Sequence) expression()    {}
func (Choice) expression()      {}
func (Repeat) expression()      {}

// MaxLevels is how many expressions can be inside each other.
const MaxLevels = 200

// Arrange places the diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if len(d.Rules) == 0 {
		return diagram.Scene{}, &diagram.InvalidError{Reason: "a railroad diagram needs a rule"}
	}
	a := arranger{m: m, spacing: imageSpacing}
	if lettering.InCells(m) {
		a.spacing = cellSpacing
	}
	for i, r := range d.Rules {
		if err := ctx.Err(); err != nil {
			return diagram.Scene{}, err
		}
		if err := a.rule(i, r); err != nil {
			return diagram.Scene{}, err
		}
	}
	a.scene.Accessible = d.Accessible
	lettering.AddTitle(&a.scene, d.Title, m)
	return a.scene, nil
}
