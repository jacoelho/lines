package quadrant

import (
	"context"
	"math"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// Cells of a quadrant inside its border.
const (
	mostColumns   = 29
	fewestColumns = 11
	fewestRows    = 9
)

// apart is the space in cells between a text and what stands beside it, so that nobody reads both as one.
const apart = 2

// cells draws the square with borders of one cell that the quadrants share. The texts of the quadrants stand in rows of
// their own, above the points.
func (d Diagram) cells(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	var s diagram.Scene
	columns, sideWidth := mostColumns, widestLabel
	if m.MaxWidth > 0 {
		sideWidth = max(1, m.MaxWidth/4)
	}
	var sideTexts [2][]string // of the Y axis, from the top
	var sideSizes [2]diagram.Size
	rows, left := fewestRows, 0
	for i, text := range []string{d.Y.High, d.Y.Low} {
		if text != "" {
			sideTexts[i], sideSizes[i] = lettering.WrapToSize(m, text, sideWidth, diagram.LabelText)
			rows, left = max(rows, sideSizes[i].Height), max(left, sideSizes[i].Width+1)
		}
	}
	if m.MaxWidth > 0 {
		columns = max(fewestColumns, min(columns, (m.MaxWidth-left-3)/2))
	}
	wrap := columns
	var names [4][]string
	var headings [2]int // rows of the texts of the quadrants at the top and at the bottom
	for i, q := range d.quadrants() {
		if q.text == "" {
			continue
		}
		lines, size := lettering.WrapToSize(m, q.text, wrap, diagram.NameText)
		names[i] = lines
		columns, headings[q.row] = max(columns, size.Width), max(headings[q.row], size.Height)
	}
	for _, text := range []string{d.X.Low, d.X.High} {
		_, size := lettering.WrapToSize(m, text, wrap, diagram.LabelText)
		columns = max(columns, size.Width)
	}
	if len(d.Points) == 0 {
		rows, headings = max(rows, headings[0], headings[1]), [2]int{}
	}
	right := left + 2*columns + 2
	tops := [2]int{0, rows + headings[0] + 1}
	bottom := tops[1] + rows + headings[1] + 1

	area := func(q quadrant) diagram.Rect {
		return diagram.Rect{X: left + 1 + q.column*(columns+1), Y: tops[q.row] + 1, Width: columns, Height: rows + headings[q.row]}
	}
	for i, q := range d.quadrants() {
		r := area(q)
		s.Boxes = append(s.Boxes, diagram.Box{
			ID: q.id, Layer: squareLayer, Shape: diagram.Container,
			Rect: diagram.Rect{X: r.X - 1, Y: r.Y - 1, Width: r.Width + 2, Height: r.Height + 2},
		})
		if names[i] == nil {
			continue
		}
		size := lettering.Measure(m, names[i], diagram.NameText)
		at := diagram.Rect{X: r.X + (r.Width-size.Width)/2, Y: r.Y, Width: size.Width, Height: size.Height}
		if len(d.Points) == 0 {
			at.Y += (r.Height - size.Height) / 2
		}
		s.Texts = append(s.Texts, diagram.Text{Owner: q.id, Lines: names[i], Role: diagram.NameText, Rect: at})
	}
	for _, line := range [][]diagram.Point{
		{{X: left}, {X: right}, {X: right, Y: bottom}, {X: left, Y: bottom}, {X: left}},
		{{X: left + columns + 1}, {X: left + columns + 1, Y: bottom}},
		{{X: left, Y: tops[1]}, {X: right, Y: tops[1]}},
	} {
		s.Lines = append(s.Lines, diagram.Line{Layer: squareLayer, Points: line})
	}
	for i, lines := range sideTexts {
		if lines != nil {
			middle := diagram.Rect{X: left - 1, Y: tops[i], Height: rows + headings[i] + 2}
			s.Texts = append(s.Texts, diagram.Text{Lines: lines, Role: diagram.LabelText, Rect: leftOf(middle, sideSizes[i], 0)})
		}
	}
	s.Size = diagram.Size{Width: right + 1, Height: bottom + 1}
	for i, text := range []string{d.X.Low, d.X.High} {
		if text != "" {
			lines, size := lettering.WrapToSize(m, text, wrap, diagram.LabelText)
			at := below(diagram.Rect{X: left + 1 + i*(columns+1), Y: bottom, Width: columns, Height: 1}, size, 0)
			s.Texts = append(s.Texts, diagram.Text{Lines: lines, Role: diagram.LabelText, Rect: at})
			s.Size.Height = max(s.Size.Height, at.Y+at.Height)
		}
	}
	err := d.pointsInCells(ctx, m, &s, func(p Point) (dot, room diagram.Rect) {
		q := quadrant{row: 1}
		x, y := 2*p.X, 1-2*p.Y
		if p.X >= 0.5 {
			q.column, x = 1, x-1
		}
		if p.Y >= 0.5 {
			q.row, y = 0, y+1
		}
		room = area(q)
		room.Y += headings[q.row]
		room.Height = rows
		return diagram.Rect{
			X: room.X + int(math.Round(x*float64(columns-1))), Y: room.Y + int(math.Round(y*float64(rows-1))), Width: 1, Height: 1,
		}, room
	})
	return s, err
}

// pointsInCells draws each point with its label, or with its number when only that is free. The list below the chart has
// every point without its label.
func (d Diagram) pointsInCells(ctx context.Context, m diagram.Medium, s *diagram.Scene, place func(Point) (dot, room diagram.Rect)) error {
	dots, rooms := make([]diagram.Rect, len(d.Points)), make([]diagram.Rect, len(d.Points))
	for i, p := range d.Points {
		dots[i], rooms[i] = place(p)
		s.Boxes = append(s.Boxes, diagram.Box{ID: pointID(i), Layer: pointLayer, Shape: diagram.StartDot, Rect: dots[i], Style: p.Style})
	}
	var taken []diagram.Rect
	for _, dot := range dots {
		if !slices.Contains(taken, dot) {
			taken = append(taken, dot)
		}
	}
	write := func(i int, text string) bool {
		lines, size := lettering.WrapToSize(m, text, rooms[i].Width, diagram.LabelText)
		for _, at := range []diagram.Rect{rightOf(dots[i], size, 1), leftOf(dots[i], size, 1), below(dots[i], size, 0), above(dots[i], size, 0)} {
			own := count([]diagram.Rect{dots[i]}, at, diagram.Size{Width: apart})
			if inside(at, rooms[i]) && count(taken, at, diagram.Size{Width: apart}) == own {
				taken = append(taken, at)
				s.Texts = append(s.Texts, diagram.Text{Owner: pointID(i), Lines: lines, Role: diagram.LabelText, Rect: at})
				return true
			}
		}
		return false
	}
	var listed []int
	for i, p := range d.Points {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !write(i, p.Label) {
			listed = append(listed, i)
		}
	}
	if len(listed) == 0 {
		return nil
	}
	numbers := m.Measure(strconv.Itoa(listed[len(listed)-1]+1), diagram.LabelText).Width
	y := s.Size.Height + 1
	for _, i := range listed {
		number, p := strconv.Itoa(i+1), d.Points[i]
		write(i, number)
		width := m.Measure(number, diagram.LabelText).Width
		s.Texts = append(s.Texts, diagram.Text{
			Owner: pointID(i), Lines: []string{number}, Role: diagram.LabelText, Rect: diagram.Rect{X: numbers - width, Y: y, Width: width, Height: 1},
		})
		wrap := 0
		if m.MaxWidth > 0 {
			wrap = max(1, m.MaxWidth-numbers-1)
		}
		text := p.Label + " (" + strconv.FormatFloat(p.X, 'f', -1, 64) + ", " + strconv.FormatFloat(p.Y, 'f', -1, 64) + ")"
		lines, size := lettering.WrapToSize(m, text, wrap, diagram.MemberText)
		s.Texts = append(s.Texts, diagram.Text{
			Owner: pointID(i), Lines: lines, Role: diagram.MemberText, Rect: diagram.Rect{X: numbers + 1, Y: y, Width: size.Width, Height: size.Height},
		})
		s.Size.Width = max(s.Size.Width, numbers+1+size.Width)
		y += size.Height
	}
	s.Size.Height = y
	return nil
}
