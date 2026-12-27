package quadrant

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	leastSide      = 500
	mostSide       = 2_000 // to which the square grows for labels that would cover each other
	widestQuadrant = 210   // of its text, before that takes several lines
	widestLabel    = 120
	normalRadius   = 5
	beside         = 4 // between a point and its label
	margin         = 10
	steps          = 4 // places for a label in each direction from its point
)

// What a place for a label costs, in the order of how much it harms.
const (
	stepCost    = 3
	crossCost   = 2
	outsideCost = 4
	overlapCost = 100
)

const (
	squareLayer = iota
	pointLayer
)

func (d Diagram) picture(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	for side := d.sideForTexts(m); ; side += side / 2 {
		s, readable, err := d.square(ctx, m, side)
		if err != nil || readable {
			return s, err
		}
		if side+side/2 > mostSide {
			s.Defects = covered(s.Texts)
			return s, nil
		}
	}
}

// covered names each label that covers an earlier one, with the first of those.
func covered(texts []diagram.Text) []diagram.Defect {
	var defects []diagram.Defect
	for i, t := range texts {
		under := slices.IndexFunc(texts[:i], func(other diagram.Text) bool { return overlap(other.Rect, t.Rect, diagram.Size{}) })
		if under >= 0 {
			defects = append(defects, diagram.Defect{Kind: diagram.LabelsOverlap, IDs: []string{texts[under].Owner, t.Owner}})
		}
	}
	return defects
}

// sideForTexts returns the least even side of a square whose quadrants have room for their texts and those of the axes.
func (d Diagram) sideForTexts(m diagram.Medium) int {
	half := leastSide / 2
	for _, q := range d.quadrants() {
		_, size := lettering.WrapToSize(m, q.text, widestQuadrant, diagram.NameText)
		half = max(half, size.Width+2*margin, size.Height+2*margin)
	}
	for _, text := range []string{d.X.Low, d.X.High} {
		_, size := lettering.WrapToSize(m, text, widestQuadrant, diagram.LabelText)
		half = max(half, size.Width+2*margin)
	}
	for _, text := range []string{d.Y.Low, d.Y.High} {
		_, size := lettering.WrapToSize(m, text, widestLabel, diagram.LabelText)
		half = max(half, size.Height+2*margin)
	}
	return 2 * half
}

// square draws the chart with a square of some side, and reports whether no text covers another one or a point.
func (d Diagram) square(ctx context.Context, m diagram.Medium, side int) (s diagram.Scene, readable bool, err error) {
	half := side / 2
	dots := make([]diagram.Rect, len(d.Points))
	for i, p := range d.Points {
		r := cmp.Or(p.Radius, normalRadius)
		x, y := int(math.Round(p.X*float64(side))), side-int(math.Round(p.Y*float64(side)))
		dots[i] = diagram.Rect{X: x - r, Y: y - r, Width: 2 * r, Height: 2 * r}
		s.Boxes = append(s.Boxes, diagram.Box{ID: pointID(i), Layer: pointLayer, Shape: diagram.StartDot, Rect: dots[i], Style: p.Style})
	}
	slices.SortStableFunc(s.Boxes, func(a, b diagram.Box) int { return cmp.Compare(b.Rect.Width, a.Rect.Width) })
	readable = true
	var written []diagram.Rect
	for _, q := range d.quadrants() {
		area := diagram.Rect{X: q.column * half, Y: q.row * half, Width: half, Height: half}
		s.Boxes = append(s.Boxes, diagram.Box{ID: q.id, Layer: squareLayer, Shape: diagram.Container, Rect: area})
		if q.text == "" {
			continue
		}
		lines, size := lettering.WrapToSize(m, q.text, widestQuadrant, diagram.NameText)
		at := diagram.Rect{X: area.X + (half-size.Width)/2, Y: area.Y + (half-size.Height)/2, Width: size.Width, Height: size.Height}
		if len(dots) > 0 {
			top, bottom := at, at
			top.Y, bottom.Y = area.Y+margin, area.Y+half-margin-size.Height
			middle := at
			at = top
			for _, place := range []diagram.Rect{bottom, middle} {
				if count(dots, place, diagram.Size{}) < count(dots, at, diagram.Size{}) {
					at = place
				}
			}
			readable = readable && count(dots, at, diagram.Size{}) == 0
		}
		written = append(written, at)
		s.Texts = append(s.Texts, diagram.Text{Owner: q.id, Lines: lines, Role: diagram.NameText, Rect: at})
	}
	for i, p := range d.Points {
		if err := ctx.Err(); err != nil {
			return diagram.Scene{}, false, err
		}
		lines, size := lettering.WrapToSize(m, p.Label, widestLabel, diagram.LabelText)
		at, free := labelPlace(dots[i], size, side, dots, written)
		readable = readable && free
		written = append(written, at)
		s.Texts = append(s.Texts, diagram.Text{
			Owner: pointID(i), Lines: lines, Role: diagram.LabelText, Rect: at, Style: diagram.Style{Text: p.Style.Text},
		})
	}
	d.axes(&s, m, side, append(written, dots...))
	return s, readable, nil
}

// labelPlace returns the best place for a label below, above, right or left of its point, and reports whether it is free. A
// place beside another point is not, because the label would seem to belong to that one.
func labelPlace(dot diagram.Rect, size diagram.Size, side int, dots, written []diagram.Rect) (at diagram.Rect, free bool) {
	near := diagram.Size{Width: 3 * beside, Height: beside}
	var others, touching []diagram.Rect
	for _, other := range dots {
		if overlap(dot, other, diagram.Size{}) {
			touching = append(touching, other)
		} else {
			others = append(others, other)
		}
	}
	square := diagram.Rect{Width: side, Height: side}
	middles := []diagram.Rect{{X: side / 2, Height: side}, {Y: side / 2, Width: side}}
	lowest := math.MaxInt
	for step := range steps {
		if lowest <= step*stepCost {
			break
		}
		gap := beside + step*size.Height
		right, left := rightOf(dot, size, beside+2), leftOf(dot, size, beside+2)
		right.Y += step * size.Height
		left.Y -= step * size.Height
		for _, place := range []diagram.Rect{below(dot, size, gap), above(dot, size, gap), right, left} {
			cost := step*stepCost + crossCost*count(middles, place, diagram.Size{})
			cost += overlapCost * (count(written, place, diagram.Size{Width: beside}) + count(others, place, near) + count(touching, place, diagram.Size{}))
			if !inside(place, square) {
				cost += outsideCost
			}
			if cost < lowest {
				lowest, at = cost, place
			}
		}
	}
	return at, lowest < overlapCost
}

// axes writes the texts of the axes beside the halves of the square, and moves the drawing to where all positions are at
// least 0.
func (d Diagram) axes(s *diagram.Scene, m diagram.Medium, side int, taken []diagram.Rect) {
	x0, y0, x1, y1 := 0, 0, side, side
	around := func(r diagram.Rect) {
		x0, y0, x1, y1 = min(x0, r.X), min(y0, r.Y), max(x1, r.X+r.Width), max(y1, r.Y+r.Height)
	}
	for _, r := range taken {
		around(r)
	}
	first, second := side/4, side*3/4
	left, under := x0-margin, y1+margin
	for _, half := range []struct {
		text   string
		widest int
		place  func(diagram.Rect, diagram.Size, int) diagram.Rect
		beside diagram.Rect
	}{
		{d.Y.High, widestLabel, leftOf, diagram.Rect{X: left, Y: first}},
		{d.Y.Low, widestLabel, leftOf, diagram.Rect{X: left, Y: second}},
		{d.X.Low, widestQuadrant, below, diagram.Rect{X: first, Y: under}},
		{d.X.High, widestQuadrant, below, diagram.Rect{X: second, Y: under}},
	} {
		if half.text == "" {
			continue
		}
		lines, size := lettering.WrapToSize(m, half.text, half.widest, diagram.LabelText)
		at := half.place(half.beside, size, 0)
		around(at)
		s.Texts = append(s.Texts, diagram.Text{Lines: lines, Role: diagram.LabelText, Rect: at})
	}
	lettering.Move(s, -x0, -y0)
	s.Size = diagram.Size{Width: x1 - x0, Height: y1 - y0}
}
