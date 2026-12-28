package c4

import (
	"context"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/tracks"
)

// plan holds the boxes of the elements and boundaries, and how many of them a row holds.
type plan struct {
	medium               diagram.Medium
	f                    figure.Figure
	places               []place // by graph.ItemIndex
	elements, boundaries int
	letters              int // in a line of a text
	spread               int // more room around the elements, for a drawing whose lines and texts collide
}

type place struct {
	index    int // among the elements or boundaries beside it
	boundary bool
	below    int  // elements above a boundary
	queue    bool // its round ends grow with its height
}

func (p *plan) rects(problem *graph.Problem, sizes []graph.Size) ([]graph.Rect, int) {
	cells := make([]tracks.Cell, len(p.places))
	for i, at := range p.places {
		if at.boundary {
			above := (at.below + p.elements - 1) / p.elements
			cells[i] = tracks.Cell{Band: 1, Row: above + at.index/p.boundaries, Column: at.index % p.boundaries, Span: 1}
			continue
		}
		cells[i] = tracks.Cell{Row: at.index / p.elements, Column: at.index % p.elements, Span: 1, KeepHeight: at.queue}
	}
	return tracks.Table(problem, sizes, cells, p.gap(problem), false), 0
}

// gap leaves room for the lines of several relations between two elements.
func (p *plan) gap(problem *graph.Problem) graph.Size {
	if len(p.f.Edges) == 0 {
		return problem.Gap
	}
	grid := graph.Grid(problem.Gap)
	return graph.Size{
		Width:  problem.Gap.Width + (2+2*p.spread)*grid.X,
		Height: problem.Gap.Height + (2+4*p.spread)*grid.Y,
	}
}

// narrow looks for a drawing that fits the medium: first with fewer elements and boundaries in a row, then with narrow
// texts. The title does not count, because it is wrapped.
func (p *plan) narrow(ctx context.Context, d Diagram, o diagram.Options) error {
	m := p.medium
	m.MaxWidth = 0
	column := m.Measure(strings.Repeat("n", p.letters), diagram.LabelText).Width
	for next := 1; ; {
		s, err := p.f.ArrangeAt(ctx, m, o, p.rects)
		switch {
		case err != nil:
			return err
		case s.Size.Width <= p.medium.MaxWidth:
			return nil
		case p.boundaries > 1:
			p.boundaries /= 2
		case p.elements > 1:
			p.elements = max(1, min(p.elements*3/4, p.medium.MaxWidth/column))
		case next == len(textLetters):
			return nil
		default:
			if err := p.build(d, textLetters[next]); err != nil {
				return err
			}
			next++
		}
	}
}
