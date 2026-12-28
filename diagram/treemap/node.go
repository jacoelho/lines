package treemap

import (
	"cmp"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

// node is a node of a valid diagram with its sum. The largest child is the first one.
type node struct {
	id, label string
	amount    float64
	place     int // among the nodes beside it, from 1
	style     diagram.Style
	children  []*node
}

// paint gives every leaf the colour of its branch. The branches are the first nodes beside each other.
func paint(nodes []*node, branch int) {
	for _, n := range nodes {
		series := branch
		if series == 0 && len(nodes) > 1 {
			series = n.place
		}
		if len(n.children) == 0 {
			n.style.Series = cmp.Or(n.style.Series, series, 1)
		}
		paint(n.children, series)
	}
}

func order(nodes []*node) {
	slices.SortStableFunc(nodes, func(a, b *node) int { return cmp.Compare(b.amount, a.amount) })
	for _, n := range nodes {
		order(n.children)
	}
}
