package place_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
)

func TestUnequalChildrenLeaveEqualWhitespaceWhenGridCentresTie(t *testing.T) {
	for _, widths := range [][2]int{{60, 48}, {48, 60}} {
		p := graph.Problem{Direction: diagram.Down, Gap: graph.Size{Width: 24, Height: 24},
			Links: []graph.Link{{From: 0, To: 1}, {From: 0, To: 2}}}
		for _, w := range []int{48, widths[0], widths[1]} {
			p.Items = append(p.Items, graph.Item{Parent: graph.NoItem, Size: graph.Size{Width: w, Height: 48}})
		}
		placed, err := place.Place(t.Context(), &p, place.Attempt{Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		parent, a, b := placed.Rects[0], placed.Rects[1], placed.Rects[2]
		if a.X > b.X {
			a, b = b, a
		}
		mid := parent.X + parent.Width/2
		if mid-a.Right() != b.X-mid {
			t.Errorf("unequal whitespace around x=%d between %v and %v", mid, a, b)
		}
	}
}
