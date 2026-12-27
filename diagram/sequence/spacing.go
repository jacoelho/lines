package sequence

import (
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// Lengths and places across the drawing and down it.
type (
	across int
	down   int
)

// spacing holds the distances of one medium. In a terminal a line covers a whole cell, and in an image it
// has no thickness, so cell is 1 or 0.
type spacing struct {
	cell      int
	beside    across // from a lifeline to what stands beside it
	inset     across // from the border of a frame to what it holds
	loop      across
	barWidth  across
	barShift  across // between nested activations
	row       down   // between steps
	border    down   // of a frame
	underText down
	loopDepth down
	tab       across // from the word of a frame to the sides of its tab, 0 where the word has no tab
	tabAbove  down
	tabUnder  down
}

func spacingFor(m diagram.Medium) spacing {
	wide, high := across(m.Gap.Width), down(m.Gap.Height)
	s := spacing{
		beside: wide / 2, inset: max(1, wide/4), loop: wide, barWidth: 10, barShift: 5,
		row: max(1, high/2), border: max(1, high/4), underText: high / 6, loopDepth: max(2, high*2/3),
		tab: wide / 3, tabAbove: high / 8, tabUnder: high / 8,
	}
	if lettering.InCells(m) {
		s.cell, s.barWidth, s.barShift = 1, 1, 1
		s.tab, s.tabAbove, s.tabUnder = 0, s.border, 0
	}
	return s
}
