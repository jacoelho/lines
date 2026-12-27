package lettering

import "github.com/jacoelho/lines/diagram"

// FewestBars is the least width of the longest bar in a table for a terminal.
const FewestBars = 10

const mostBars = 40

// Bars returns the width of the longest bar in a table for a terminal whose other columns take some width.
func Bars(m diagram.Medium, others int) int {
	if m.MaxWidth == 0 {
		return mostBars
	}
	return min(mostBars, max(FewestBars, m.MaxWidth-others))
}
