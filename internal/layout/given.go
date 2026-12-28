package layout

import (
	"context"
	"slices"

	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
	"github.com/jacoelho/lines/internal/layout/route"
	"github.com/jacoelho/lines/internal/layout/score"
)

// Sizes returns the size with which each leaf stands on the grid, by ItemIndex. Containers and groups have none.
func Sizes(p *graph.Problem) []graph.Size {
	looped := make([]bool, len(p.Items))
	for _, l := range p.Links {
		looped[l.From] = looped[l.From] || l.From == l.To
	}
	sizes := make([]graph.Size, len(p.Items))
	for i, it := range p.Items {
		if it.Kind == graph.Leaf {
			sizes[i] = place.LeafSize(it.Size, graph.Grid(p.Gap), looped[i])
		}
	}
	return sizes
}

// Route draws the links of a graph whose boxes have their places. It moves no box, but moves the whole drawing so that
// its top left corner is the origin. The result depends only on the arguments.
//
// The caller gives a rectangle for each item, by ItemIndex, and keeps to these rules:
//
//   - The corners and the sizes are whole steps of graph.Grid from each other, and a leaf is at least as large as Sizes
//     says.
//   - A container holds its items with the room of graph.Problem.Frame, and only its own.
//   - Boxes beside each other are the Gap of the problem apart, and further where a text or many lines stand between
//     them. Two steps of the grid are the least.
//
// Links go around boxes that are not theirs, meet the side that their Dock asks for, and share a gap when they have
// to. A link that other boxes shut in crosses them, and the drawing has the defect. Boxes that lie over each other are
// a defect as well. Boxes that cover too many squares of the grid are a *diagram.LimitError.
func Route(ctx context.Context, p *graph.Problem, rects []graph.Rect) (Drawing, error) {
	routed, err := route.Route(ctx, p, rects, flows(p))
	if err != nil {
		return Drawing{}, err
	}
	d := trim(p, slices.Clone(rects), routed)
	g := named(p, d)
	d.Defects = distinct(append(score.Defects(g), score.Overlaps(g)...))
	return d, nil
}
