// Package pie describes pie charts: the shares of a whole.
package pie

import (
	"context"
	"math"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a pie chart. Its slices follow each other clockwise from the top. In a terminal it is a table with a bar
// for each slice.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Values     Values
	Slices     []Slice
}

// Values says whether the drawing shows the value of each slice beside its share.
type Values int

// The ways to treat values.
const (
	ValuesHidden Values = iota
	ValuesShown
)

// Slice is one share. Labels are unique, and are the IDs of the slices.
type Slice struct {
	Label    string
	Value    float64 // from 0 to MaxValue; the sum of all slices is above 0
	Emphasis Emphasis
}

// Emphasis says whether a slice stands out.
type Emphasis int

// The emphases.
const (
	Plain Emphasis = iota
	Highlighted
)

// MaxValue is the largest value of a slice.
const MaxValue = 1e15

// Arrange places the pie chart for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	total, err := d.validTotal()
	if err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	if lettering.InCells(m) {
		s = d.table(m, total)
	} else {
		s = d.circle(m, total)
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// validTotal returns the sum of the values of a valid diagram.
func (d Diagram) validTotal() (float64, error) {
	if err := limit.Elements(len(d.Slices)); err != nil {
		return 0, err
	}
	if err := validate.Known(d.Values, "", ValuesHidden, ValuesShown); err != nil {
		return 0, err
	}
	total := 0.0
	seen := make(map[string]struct{}, len(d.Slices))
	for _, s := range d.Slices {
		if s.Label == "" {
			return 0, &diagram.InvalidError{Reason: "a slice has no label"}
		}
		if _, twice := seen[s.Label]; twice {
			return 0, &diagram.InvalidError{ID: s.Label, Reason: "label is used for two slices"}
		}
		seen[s.Label] = struct{}{}
		if !(s.Value >= 0 && s.Value <= MaxValue) {
			return 0, &diagram.InvalidError{ID: s.Label, Reason: "value is not a number from 0 to " + strconv.FormatFloat(MaxValue, 'f', -1, 64)}
		}
		if err := validate.Known(s.Emphasis, s.Label, Plain, Highlighted); err != nil {
			return 0, err
		}
		total += s.Value
	}
	if total == 0 {
		return 0, &diagram.InvalidError{Reason: "a pie chart needs a slice with a value above 0"}
	}
	return total, nil
}

// part returns the share of a value in units, where the whole has the given number of units.
func part(value, whole float64, units int) int {
	return int(math.Round(value / whole * float64(units)))
}
