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
//
// A strip above 0 puts the headings of the open containers in a strip of that width along their left sides. Lines keep
// clear of it. Without a strip, headings stand at the top.
type Placement func(p *graph.Problem, sizes []graph.Size) (rects []graph.Rect, strip int)

// ArrangeAt draws the figure for a medium with the boxes where place puts them. When the drawing is wider than the
// medium, labels are wrapped and the boxes placed again. A figure that still does not fit keeps its natural size.
func (f *Figure) ArrangeAt(ctx context.Context, m diagram.Medium, o diagram.Options, place Placement) (diagram.Scene, error) {
	a, err := f.arranger(ctx, m, o)
	if err != nil {
		return diagram.Scene{}, err
	}
	draw := func(p *graph.Problem, texts [][]diagram.Text, rects []graph.Rect, strip int) (diagram.Scene, error) {
		if strip > 0 {
			reserveStrip(p, rects, strip)
		}
		d, err := layout.Route(ctx, p, rects)
		if err != nil {
			return diagram.Scene{}, err
		}
		s := a.scene(p, d, texts)
		if strip > 0 {
			a.headStrip(&s, strip)
		}
		return s, nil
	}
	p, texts := a.problem()
	rects, strip := place(p, layout.Sizes(p))
	natural, naturalErr := draw(p, texts, rects, strip)
	if m.MaxWidth <= 0 || naturalErr == nil && natural.Size.Width <= m.MaxWidth {
		return natural, naturalErr
	}
	for _, a.limit = range lettering.Limits(a.labels(), a.width) {
		p, texts := a.problem()
		rects, strip := place(p, layout.Sizes(p))
		if layout.Width(rects) > m.MaxWidth {
			continue
		}
		if s, err := draw(p, texts, rects, strip); err == nil && s.Size.Width <= m.MaxWidth {
			return s, nil
		}
	}
	return natural, cmp.Or(ctx.Err(), naturalErr)
}

// reserveStrip makes the heading of each open container as high as the container, so that lines keep clear of the strip.
func reserveStrip(p *graph.Problem, rects []graph.Rect, strip int) {
	for i, it := range p.Items {
		if it.Open {
			p.Items[i].Heading = graph.Size{Width: strip - 2*graph.Grid(p.Gap).X, Height: rects[i].Height}
		}
	}
}

// headStrip centres the headings of the open containers in the strip and draws the line beside it.
func (a *arranger) headStrip(s *diagram.Scene, strip int) {
	open := make(map[string]diagram.Rect)
	var all graph.Rect
	nodes := s.Nodes()
	for _, b := range a.f.Boxes {
		if !b.Open {
			continue
		}
		r := nodes[b.ID]
		if len(open) == 0 {
			all = graph.Rect(r)
		}
		open[b.ID], all = r, all.Union(graph.Rect(r))
	}
	for i, t := range s.Texts {
		if r, ok := open[t.Owner]; ok && t.Role != diagram.EdgeText {
			s.Texts[i].Rect.X = r.X + (strip-t.Rect.Width)/2
			s.Texts[i].Rect.Y = r.Y + (r.Height-t.Rect.Height)/2
		}
	}
	x := all.X + strip
	s.Lines = append(s.Lines, diagram.Line{Role: diagram.DividerLine, Points: []diagram.Point{{X: x, Y: all.Y}, {X: x, Y: all.Bottom()}}})
}
