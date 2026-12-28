package figure

import (
	"cmp"
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/lettering"
)

// Placement gives every box of a figure its rectangle, by graph.ItemIndex. The problem holds the headings of containers
// and the texts of edges with their sizes, and sizes those of all leaves. The rectangles keep to the rules of
// layout.Route: the placement leaves room for lines and texts, because nothing moves a box after it.
// A placement may enlarge the heading of a container in the problem, and lines then keep clear of that area.
type Placement func(p *graph.Problem, sizes []graph.Size) []graph.Rect

// ArrangeAt draws the figure for a medium with the boxes where place puts them. When the drawing is wider than the
// medium, labels are wrapped and the boxes placed again. A figure that still does not fit keeps its natural size.
func (f *Figure) ArrangeAt(ctx context.Context, m diagram.Medium, o diagram.Options, place Placement) (diagram.Scene, error) {
	a, err := f.arranger(ctx, m, o)
	if err != nil {
		return diagram.Scene{}, err
	}
	draw := func(p *graph.Problem, texts [][]diagram.Text, rects []graph.Rect) (diagram.Scene, error) {
		d, err := layout.Route(ctx, p, rects)
		if err != nil {
			return diagram.Scene{}, err
		}
		return a.scene(p, d, texts), nil
	}
	p, texts := a.problem()
	natural, naturalErr := draw(p, texts, place(p, layout.Sizes(p)))
	if m.MaxWidth <= 0 || naturalErr == nil && natural.Size.Width <= m.MaxWidth {
		return natural, naturalErr
	}
	for _, a.limit = range lettering.Limits(a.labels(), a.width) {
		p, texts := a.problem()
		rects := place(p, layout.Sizes(p))
		if layout.Width(rects) > m.MaxWidth {
			continue
		}
		if s, err := draw(p, texts, rects); err == nil && s.Size.Width <= m.MaxWidth {
			return s, nil
		}
	}
	return natural, cmp.Or(ctx.Err(), naturalErr)
}
