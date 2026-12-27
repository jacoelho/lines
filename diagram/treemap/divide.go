package treemap

import (
	"math"

	"github.com/jacoelho/lines/diagram"
)

// divide returns a rectangle for each node. Together they fill the area, each has its part of it, and none is flatter
// than it has to be. The largest node comes first. A node without an amount has a rectangle of no size.
func divide(nodes []*node, area diagram.Rect) []diagram.Rect {
	tiles := make([]diagram.Rect, len(nodes))
	left := 0.0
	for _, n := range nodes {
		left += n.amount
	}
	for first := 0; first < len(nodes) && nodes[first].amount > 0; {
		long, short := float64(max(area.Width, area.Height)), float64(min(area.Width, area.Height))
		sum, end := nodes[first].amount, first+1
		flat := flatness(nodes[first].amount, nodes[first].amount, sum, left, long, short)
		for ; end < len(nodes) && nodes[end].amount > 0; end++ {
			more := sum + nodes[end].amount
			next := flatness(nodes[first].amount, nodes[end].amount, more, left, long, short)
			if next > flat {
				break
			}
			sum, flat = more, next
		}
		if end == len(nodes) || nodes[end].amount == 0 {
			sum = left
		}
		area = strip(nodes[first:end], tiles[first:end], area, sum/left)
		left = math.Max(0, left-sum)
		if left == 0 {
			break
		}
		first = end
	}
	return tiles
}

// flatness returns the worst ratio of the sides in a strip across the short side of an area.
func flatness(largest, smallest, sum, left, long, short float64) float64 {
	thick := sum / left * long
	return max(largest/sum*short/thick, thick/(smallest/sum*short))
}

// strip gives the nodes a part of the area at its short side, and returns the rest of the area.
func strip(nodes []*node, tiles []diagram.Rect, area diagram.Rect, share float64) diagram.Rect {
	sum := 0.0
	for _, n := range nodes {
		sum += n.amount
	}
	upright := area.Width >= area.Height
	side, long := area.Height, area.Width
	if !upright {
		side, long = long, side
	}
	thick := part(share, long)
	before, from := 0.0, 0
	for i, n := range nodes {
		before += n.amount
		to := part(before/sum, side)
		if upright {
			tiles[i] = diagram.Rect{X: area.X, Y: area.Y + from, Width: thick, Height: to - from}
		} else {
			tiles[i] = diagram.Rect{X: area.X + from, Y: area.Y, Width: to - from, Height: thick}
		}
		from = to
	}
	if upright {
		area.X, area.Width = area.X+thick, area.Width-thick
	} else {
		area.Y, area.Height = area.Y+thick, area.Height-thick
	}
	return area
}

// part returns a share of a length.
func part(share float64, whole int) int { return min(whole, int(math.Round(share*float64(whole)))) }
