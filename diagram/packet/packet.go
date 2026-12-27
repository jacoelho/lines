// Package packet describes packet diagrams: the fields of a packet or a register, bit by bit.
package packet

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a packet. Its fields follow each other from bit 0 without a gap, in rows of equally many bits. A field
// that does not end in the row where it starts has a part with its label in each row. Its boxes are the rows, with the IDs
// row-1, row-2 and so on. A field has no box.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Fields     []Field
	BitsPerRow int // at most MaxBitsPerRow; zero means DefaultBitsPerRow
	Order      Order
	Numbers    Numbers
}

// Field is a run of bits with one meaning.
type Field struct {
	Label string
	Bits  int // at least 1
}

// The number of bits in a row.
const (
	DefaultBitsPerRow = 32
	MaxBitsPerRow     = 4096
)

// Order says on which side of a row its lowest bit stands.
type Order int

// The orders.
const (
	Ascending  Order = iota // the lowest bit on the left, as for the headers of a protocol
	Descending              // the lowest bit on the right, as for a register
)

// Numbers says whether the drawing shows the first and the last bit of each field.
type Numbers int

// The ways to treat the numbers of bits.
const (
	NumbersShown Numbers = iota
	NumbersHidden
)

// piece is the part of a field in one row. Its columns count from the lowest bit of the row, and to is after the last one.
type piece struct {
	label    string
	row      int
	from, to int
}

// Arrange places the packet for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	perRow := cmp.Or(d.BitsPerRow, DefaultBitsPerRow)
	pieces, err := d.pieces(perRow)
	if err != nil {
		return diagram.Scene{}, err
	}
	t := d.table(m, pieces, perRow)
	var s diagram.Scene
	for start := 0; start < len(pieces); {
		if err := ctx.Err(); err != nil {
			return diagram.Scene{}, err
		}
		end := start
		for end < len(pieces) && pieces[end].row == pieces[start].row {
			end++
		}
		t.addRow(&s, pieces[start:end])
		start = end
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// pieces cuts the fields of a valid diagram at the ends of the rows.
func (d Diagram) pieces(perRow int) ([]piece, error) {
	if perRow < 1 || perRow > MaxBitsPerRow {
		return nil, &diagram.InvalidError{Reason: "bits per row are not from 1 to " + strconv.Itoa(MaxBitsPerRow)}
	}
	if err := validate.Known(d.Order, "", Ascending, Descending); err != nil {
		return nil, err
	}
	if err := validate.Known(d.Numbers, "", NumbersShown, NumbersHidden); err != nil {
		return nil, err
	}
	var pieces []piece
	bit := 0
	for i, f := range d.Fields {
		if f.Bits < 1 {
			return nil, &diagram.InvalidError{ID: cmp.Or(f.Label, "field "+strconv.Itoa(i+1)), Reason: "a field has at least 1 bit"}
		}
		if err := limit.Elements(f.Bits / perRow); err != nil {
			return nil, err
		}
		for end := bit + f.Bits; bit < end; {
			if err := limit.Elements(len(pieces) + 1); err != nil {
				return nil, err
			}
			row, from := bit/perRow, bit%perRow
			to := min(perRow, from+end-bit)
			pieces = append(pieces, piece{label: f.Label, row: row, from: from, to: to})
			bit += to - from
		}
	}
	return pieces, nil
}

// table is what the rows share. The bits of a column stand below each other.
type table struct {
	Diagram
	medium  diagram.Medium
	perRow  int
	columns []int // the left side of each column, and the right side of the last one, before the order of the bits counts
	padding int
	inset   int // between the border of a field and its numbers
}

func (d Diagram) table(m diagram.Medium, pieces []piece, perRow int) table {
	t := table{Diagram: d, medium: m, perRow: perRow, padding: max(1, m.Padding.Width/2), inset: m.Padding.Width / 4}
	used := 0
	for _, p := range pieces {
		used = max(used, p.to)
	}
	needs := t.needs(pieces)
	for width := t.bitWidth(); ; width-- {
		t.columns = columns(used, width, needs)
		if width == 0 || m.MaxWidth == 0 || t.columns[used] < m.MaxWidth {
			return t
		}
	}
}

// bitWidth is the least width of a column where there is room.
func (t table) bitWidth() int {
	if lettering.InCells(t.medium) {
		return 2
	}
	return t.medium.Padding.Width * 3 / 2
}

// need is the least width of some columns.
type need struct{ from, to, width int }

// needs lists what the words and the numbers of the pieces need, the pieces with the fewest bits first.
func (t table) needs(pieces []piece) []need {
	needs := make([]need, len(pieces))
	for i, p := range pieces {
		_, word := lettering.WrapToSize(t.medium, p.label, 1, diagram.LabelText)
		inner := word.Width + 2*t.padding
		if t.Numbers == NumbersShown {
			numbers := 2*t.inset + max(1, 2*t.inset)*(len(t.numbers(p))-1)
			for _, n := range t.numbers(p) {
				numbers += t.medium.Measure(n, diagram.MutedText).Width
			}
			inner = max(inner, numbers)
		}
		needs[i] = need{from: p.from, to: p.to, width: inner + 1}
	}
	slices.SortStableFunc(needs, func(a, b need) int { return cmp.Compare(a.to-a.from, b.to-b.from) })
	return needs
}

// columns returns the sides of columns that are at least width wide and together meet each need. The columns of a need
// share what is missing evenly.
func columns(count, width int, needs []need) []int {
	widths := make([]int, count)
	for i := range widths {
		widths[i] = width
	}
	for _, n := range needs {
		covered := widths[n.from:n.to]
		missing := n.width
		for _, w := range covered {
			missing -= w
		}
		for i := range covered {
			if share := missing / (len(covered) - i); share > 0 {
				covered[i] += share
				missing -= share
			}
		}
	}
	sides := make([]int, count+1)
	for i, w := range widths {
		sides[i+1] = sides[i] + w
	}
	return sides
}

// numbers lists the bits that stand above a piece, from left to right.
func (t table) numbers(p piece) []string {
	first := p.row * t.perRow
	numbers := []string{strconv.Itoa(first + p.from)}
	if p.to-p.from > 1 {
		numbers = append(numbers, strconv.Itoa(first+p.to-1))
	}
	if t.Order == Descending {
		slices.Reverse(numbers)
	}
	return numbers
}

// sides returns the borders of a piece.
func (t table) sides(p piece) (left, right int) {
	left, right = t.columns[p.from], t.columns[p.to]
	if t.Order == Descending {
		whole := t.columns[len(t.columns)-1]
		left, right = whole-right, whole-left
	}
	return left, right
}

func (t table) addRow(s *diagram.Scene, pieces []piece) {
	top := s.Size.Height
	if len(s.Boxes) > 0 {
		top += t.medium.Gap.Height / 4
	}
	if t.Numbers == NumbersShown {
		for _, p := range pieces {
			t.addNumbers(s, p, top)
		}
		top += t.medium.Measure("0", diagram.MutedText).Height
	}
	labels := make([]diagram.Text, len(pieces))
	height := 0
	id := fmt.Sprintf("row-%d", pieces[0].row+1)
	for i, p := range pieces {
		left, right := t.sides(p)
		lines, size := lettering.WrapToSize(t.medium, p.label, right-left-1-2*t.padding, diagram.LabelText)
		labels[i] = diagram.Text{Owner: id, Lines: lines, Role: diagram.LabelText, Rect: diagram.Rect{
			X: left + 1 + (right-left-1-size.Width)/2, Width: size.Width, Height: size.Height,
		}}
		height = max(height, size.Height)
	}
	height += 2 * t.medium.Padding.Height
	first, last := pieces[0], pieces[len(pieces)-1]
	left, right := t.sides(piece{from: first.from, to: last.to})
	row := diagram.Rect{X: left, Y: top, Width: right - left + 1, Height: height}
	s.Boxes = append(s.Boxes, diagram.Box{ID: id, Rect: row, Shape: diagram.Rectangle})
	for i, p := range pieces {
		if labels[i].Rect.Y = top + (height-labels[i].Rect.Height)/2; p.label != "" {
			s.Texts = append(s.Texts, labels[i])
		}
		if i == 0 {
			continue
		}
		x, end := t.sides(p)
		if t.Order == Descending {
			x = end
		}
		bottom := top + height
		if lettering.InCells(t.medium) {
			bottom--
		}
		s.Lines = append(s.Lines, diagram.Line{Role: diagram.DividerLine, Points: []diagram.Point{{X: x, Y: top}, {X: x, Y: bottom}}})
	}
	s.Size = diagram.Size{Width: max(s.Size.Width, right+1), Height: top + height}
}

func (t table) addNumbers(s *diagram.Scene, p piece, top int) {
	left, right := t.sides(p)
	numbers := t.numbers(p)
	for i, n := range numbers {
		size := t.medium.Measure(n, diagram.MutedText)
		x := left + 1 + t.inset
		switch {
		case len(numbers) == 1:
			x = left + 1 + (right-left-1-size.Width)/2
		case i == 1:
			x = right - t.inset - size.Width
		}
		s.Texts = append(s.Texts, diagram.Text{Lines: []string{n}, Role: diagram.MutedText, Rect: diagram.Rect{X: x, Y: top, Width: size.Width, Height: size.Height}})
	}
}
