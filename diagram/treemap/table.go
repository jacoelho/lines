package treemap

import (
	"math"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const indent = 2

// table has a row for each node below the section that holds it. A leaf has a bar, and a section only its sum.
func (d Diagram) table(m diagram.Medium, nodes []*node) diagram.Scene {
	type row struct {
		*node
		indent int
		value  string
		lines  []string
		size   diagram.Size
	}
	var rows []row
	gap, numbers, largest := m.Padding.Width, 0, 0.0
	var add func(nodes []*node, in int)
	add = func(nodes []*node, in int) {
		for _, n := range nodes {
			r := row{node: n, indent: in, value: d.written(n)}
			if r.value != "" {
				numbers = max(numbers, gap+m.Measure(r.value, diagram.MutedText).Width)
			}
			if len(n.children) == 0 {
				largest = max(largest, n.amount)
			}
			rows = append(rows, r)
			add(n.children, in+indent)
		}
	}
	add(nodes, 0)
	names := 0
	for i := range rows {
		r, limit := &rows[i], 0
		if m.MaxWidth > 0 {
			limit = max(1, m.MaxWidth-r.indent-gap-lettering.FewestBars-numbers)
		}
		r.lines, r.size = lettering.WrapToSize(m, r.label, limit, diagram.MemberText)
		names = max(names, r.indent+r.size.Width)
	}
	bars := lettering.Bars(m, names+gap+numbers)
	s := diagram.Scene{Size: diagram.Size{Width: names + gap + bars + numbers}}
	for _, r := range rows {
		y := s.Size.Height
		if len(r.children) == 0 && r.amount > 0 {
			s.Boxes = append(s.Boxes, diagram.Box{
				ID: r.id, Shape: diagram.Bar, Style: r.style,
				Rect: diagram.Rect{X: names + gap, Y: y, Width: max(1, int(math.Round(r.amount/largest*float64(bars)))), Height: 1},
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

// written returns the value of a node as text, and nothing when values are hidden.
func (d Diagram) written(n *node) string {
	if d.Values == ValuesHidden {
		return ""
	}
	return d.Format.write(n.amount)
}
