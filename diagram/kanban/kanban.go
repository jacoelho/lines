// Package kanban describes Kanban boards: cards in columns that stand for the stages of work.
package kanban

import (
	"context"
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Kanban board. Its boxes have the IDs column-1 and card-1-1, which count from the first column and in it.
// Columns that do not fit beside each other in the width of the medium continue in rows below.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Columns    []Column
}

// Column is a stage of the work.
type Column struct {
	Title string
	Cards []Card
}

// Card is a piece of work. An empty Ticket or Assignee is not shown.
type Card struct {
	Text             string
	Ticket, Assignee string
	Priority         Priority
}

// Priority says how urgent a card is.
type Priority int

// The priorities.
const (
	NoPriority Priority = iota
	VeryLow
	Low
	Medium
	High
	VeryHigh
)

var priorityTexts = map[Priority]string{
	NoPriority: "", VeryLow: "Very low priority", Low: "Low priority", Medium: "Medium priority", High: "High priority",
	VeryHigh: "Very high priority",
}

// Arrange places the board for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.check(); err != nil {
		return diagram.Scene{}, err
	}
	s := d.board(m)
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check() error {
	count := len(d.Columns)
	for _, column := range d.Columns {
		count += len(column.Cards)
	}
	if err := limit.Elements(count); err != nil {
		return err
	}
	for i, column := range d.Columns {
		if column.Title == "" {
			return &diagram.InvalidError{ID: columnID(i), Reason: "a column has no title"}
		}
		for k, card := range column.Cards {
			if card.Text == "" {
				return &diagram.InvalidError{ID: cardID(i, k), Reason: "a card has no text"}
			}
			if _, err := validate.Lookup(priorityTexts, card.Priority, cardID(i, k)); err != nil {
				return err
			}
		}
	}
	return nil
}

func columnID(column int) string     { return fmt.Sprintf("column-%d", column+1) }
func cardID(column, card int) string { return fmt.Sprintf("card-%d-%d", column+1, card+1) }
