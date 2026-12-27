// Package limit refuses work above a size.
package limit

import (
	"cmp"
	"math"

	"github.com/jacoelho/lines/diagram"
)

const (
	defaultMaxEdges = 5_000
	maxElements     = 5_000
)

// Elements refuses more parts of a diagram without edges than an output can show.
func Elements(got int) error { return Check(diagram.Elements, got, maxElements) }

// Edges refuses more edges than most, where zero means the default.
func Edges(got, most int) error {
	return Check(diagram.Edges, got, cmp.Or(most, defaultMaxEdges))
}

// Check refuses an amount above the most that is allowed.
func Check(q diagram.Quantity, got, most int) error {
	if got > most {
		return &diagram.LimitError{Quantity: q, Got: got, Max: most}
	}
	return nil
}

// CheckArea refuses a rectangle that holds more than the most that is allowed. It refuses an area above the largest
// int whatever the limit is, and reports it as the largest int.
func CheckArea(q diagram.Quantity, width, height, most int) error {
	if height != 0 && width > math.MaxInt/height {
		return &diagram.LimitError{Quantity: q, Got: math.MaxInt, Max: most}
	}
	return Check(q, width*height, most)
}
