package sankey

import (
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const indent = 2

// table has a row for each node in the order of the columns, and below it a row for each flow out of that node. A bar and
// a number show each amount.
func (f flow) table(m diagram.Medium) diagram.Scene {
	type row struct {
		id, name, value string
		indent          int
		style           diagram.Style
		amount          float64
		lines           []string
		size            diagram.Size
	}
	var rows []row
	add := func(r row) {
		r.value = f.written(r.amount)
		rows = append(rows, r)
	}
	for _, i := range slices.Concat(f.columns...) {
		n := f.nodes[i]
		add(row{id: n.name, name: n.name, style: f.style(i), amount: n.amount})
		for _, l := range n.out {
			add(row{name: f.Links[l].To, indent: indent, style: f.style(i), amount: f.Links[l].Value})
		}
	}
	gap, numbers, largest := m.Padding.Width, 0, 0.0
	for _, r := range rows {
		if r.value != "" {
			numbers = max(numbers, gap+m.Measure(r.value, diagram.MutedText).Width)
		}
		largest = max(largest, r.amount)
	}
	names := 0
	for i := range rows {
		r, limit := &rows[i], 0
		if m.MaxWidth > 0 {
			limit = max(1, m.MaxWidth-r.indent-gap-lettering.FewestBars-numbers)
		}
		r.lines, r.size = lettering.WrapToSize(m, r.name, limit, diagram.MemberText)
		names = max(names, r.indent+r.size.Width)
	}
	bars := lettering.Bars(m, names+gap+numbers)
	s := diagram.Scene{Size: diagram.Size{Width: names + gap + bars + numbers}}
	for _, r := range rows {
		y := s.Size.Height
		if r.amount > 0 {
			s.Boxes = append(s.Boxes, diagram.Box{
				ID: r.id, Shape: diagram.Bar, Style: r.style,
				Rect: diagram.Rect{X: names + gap, Y: y, Width: max(1, length(r.amount/largest, float64(bars))), Height: 1},
			})
		}
		write := func(line string, x, y int, role diagram.TextRole) {
			s.Texts = append(s.Texts, diagram.Text{
				Owner: r.id, Lines: []string{line}, Role: role,
				Rect: diagram.Rect{X: x, Y: y, Width: m.Measure(line, role).Width, Height: 1},
			})
		}
		for i, line := range r.lines {
			write(line, r.indent, y+i, diagram.MemberText)
		}
		if r.value != "" {
			write(r.value, s.Size.Width-m.Measure(r.value, diagram.MutedText).Width, y, diagram.MutedText)
		}
		s.Size.Height += r.size.Height
	}
	return s
}
