package block

import (
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/tracks"
)

func (p *plan) rects(g *graph.Problem, sizes []graph.Size) ([]graph.Rect, int) {
	grid := graph.Grid(g.Gap)
	sizes = slices.Clone(sizes)
	cells := make([]tracks.Cell, len(g.Items))
	for i, it := range g.Items {
		place := p.places[it.ID]
		c := tracks.Cell{
			Row: place.row, Column: place.column, Span: place.span, KeepWidth: it.Rigid, KeepHeight: it.Rigid || place.slanted,
		}
		if a, ok := p.arrows[it.ID]; ok {
			s := &sizes[i]
			across, along := a.Left || a.Right, a.Up || a.Down
			c.KeepWidth, c.KeepHeight = !across, !along
			if p.inCells {
				if across {
					s.Width += 2 * g.Gap.Width
				}
				if along {
					s.Height += 2 // the padding of the text is long enough for the rest of a shaft
				}
			} else {
				makeRoom(s, g.Gap, across, along)
			}
		}
		cells[i] = c
	}
	gap := g.Gap
	if p.close {
		gap = graph.Size{Width: 2 * grid.X, Height: 2 * grid.Y}
		if p.inCells {
			gap.Height = 0
		}
	}
	return tracks.Table(g, sizes, cells, gap, true), 0
}

// makeRoom adds the heads of an arrow in an image to the size of its text.
func makeRoom(s *graph.Size, gap graph.Size, across, along bool) {
	grid, out := graph.Grid(gap), barb(gap)
	switch {
	case !along:
		s.Width, s.Height = s.Width+2*gap.Width, s.Height+2*out.Y
	case !across:
		s.Width, s.Height = s.Width+2*out.X, s.Height+2*gap.Height
	default:
		s.Width, s.Height = max(s.Width, 6*out.X)+2*gap.Width, s.Height+4*out.Y+2*gap.Height
	}
	s.Width, s.Height = graph.EvenSteps(s.Width, grid.X), graph.EvenSteps(s.Height, grid.Y)
}

func at(x, y int) diagram.Point { return diagram.Point{X: x, Y: y} }

// barb is how far the head of an arrow stands out on both sides of its shaft.
func barb(gap graph.Size) graph.Point {
	grid := graph.Grid(gap)
	return graph.Point{X: 2 * grid.X, Y: 2 * grid.Y}
}

// drawArrows adds the outlines of arrows to an image, and their shafts to a drawing in cells.
func (p *plan) drawArrows(s *diagram.Scene, head graph.Size) {
	texts := map[string]diagram.Rect{}
	for _, t := range s.Texts {
		if a, ok := p.arrows[t.Owner]; ok && a.Label != "" {
			texts[t.Owner] = t.Rect
		}
	}
	for i, b := range s.Boxes {
		a, ok := p.arrows[b.ID]
		switch {
		case !ok:
		case p.inCells:
			s.Lines = append(s.Lines, a.shafts(b.Rect, texts[b.ID])...)
		default:
			s.Boxes[i].Shape, s.Boxes[i].Style = diagram.AreaLabel, a.Style
			s.Areas = append(s.Areas, a.outline(b.Rect, texts[b.ID], head, b.Layer))
		}
	}
}

// outline goes around an arrow from the top left corner of its body, which holds the text. An arrow that points both
// across and along the drawing has a body as tall as its text, with a shaft to each head above and below.
func (a Arrow) outline(r, text diagram.Rect, head graph.Size, layer int) diagram.Area {
	out, middle := barb(head), at(r.X+r.Width/2, r.Y+r.Height/2)
	left, top, right, bottom := r.X, r.Y, r.X+r.Width, r.Y+r.Height
	shaft := r.Width/2 - out.X // half its width
	switch {
	case !a.Left && !a.Right:
		left, right = middle.X-shaft, middle.X+shaft
		if a.Up {
			top += head.Height
		}
		if a.Down {
			bottom -= head.Height
		}
	case !a.Up && !a.Down:
		top, bottom = top+out.Y, bottom-out.Y
	default:
		shaft = out.X
		half := graph.Size{Width: max(text.Width/2+out.X, shaft), Height: text.Height/2 + out.Y}
		left, top, right, bottom = middle.X-half.Width, middle.Y-half.Height, middle.X+half.Width, middle.Y+half.Height
	}
	if a.Left {
		left = r.X + head.Width
	}
	if a.Right {
		right = r.X + r.Width - head.Width
	}
	points := []diagram.Point{at(left, top)}
	if a.Up {
		base := r.Y + head.Height
		points = append(points,
			at(middle.X-shaft, top), at(middle.X-shaft, base), at(middle.X-shaft-out.X, base),
			at(middle.X, r.Y),
			at(middle.X+shaft+out.X, base), at(middle.X+shaft, base), at(middle.X+shaft, top),
		)
	}
	points = append(points, at(right, top))
	if a.Right {
		points = append(points, at(right, top-out.Y), at(r.X+r.Width, middle.Y), at(right, bottom+out.Y))
	}
	points = append(points, at(right, bottom))
	if a.Down {
		base := r.Y + r.Height - head.Height
		points = append(points,
			at(middle.X+shaft, bottom), at(middle.X+shaft, base), at(middle.X+shaft+out.X, base),
			at(middle.X, r.Y+r.Height),
			at(middle.X-shaft-out.X, base), at(middle.X-shaft, base), at(middle.X-shaft, bottom),
		)
	}
	points = append(points, at(left, bottom))
	if a.Left {
		points = append(points, at(left, bottom+out.Y), at(r.X, middle.Y), at(left, top-out.Y))
	}
	points = slices.Compact(append(points, points[0]))
	area := diagram.Area{ID: a.ID, Layer: layer, Start: points[0], Style: a.Style}
	for _, to := range points[1:] {
		area.Edges = append(area.Edges, diagram.AreaEdge{To: to})
	}
	return area
}

// shafts are lines from the text of an arrow to the sides of its box, with a head where it points. Without a text they
// start in the middle.
func (a Arrow) shafts(r, text diagram.Rect) []diagram.Line {
	middle := at(r.X+(r.Width-1)/2, r.Y+(r.Height-1)/2)
	from := diagram.Rect{X: middle.X, Y: middle.Y, Width: 1, Height: 1}
	if text.Width > 0 {
		from = diagram.Rect{X: text.X - 2, Y: text.Y - 1, Width: text.Width + 4, Height: text.Height + 2}
	}
	across, along := a.Left || a.Right, a.Up || a.Down
	var all []diagram.Line
	for _, side := range []struct {
		points, tail bool
		start, end   diagram.Point
	}{
		{a.Left, a.Right && !along, at(from.X, middle.Y), at(r.X, middle.Y)},
		{a.Right, a.Left && !along, at(from.X+from.Width-1, middle.Y), at(r.X+r.Width-1, middle.Y)},
		{a.Up, a.Down && !across, at(middle.X, from.Y), at(middle.X, r.Y)},
		{a.Down, a.Up && !across, at(middle.X, from.Y+from.Height-1), at(middle.X, r.Y+r.Height-1)},
	} {
		if !side.points && !side.tail {
			continue
		}
		l := diagram.Line{Points: []diagram.Point{side.start, side.end}, Stroke: diagram.Thick, Style: a.Style, Layer: 1}
		if side.points {
			l.Head = diagram.ArrowMarker
		}
		all = append(all, l)
	}
	return all
}
