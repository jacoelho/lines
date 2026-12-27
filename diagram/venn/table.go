package venn

import (
	"math"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const indent = 2

// table has a row for each region, with its items below it. The sizes stand beside them when the diagram states one.
func table(m diagram.Medium, regions []region) diagram.Scene {
	gap, numbers, largest := m.Padding.Width, 0, 0.0
	sizes := make([]string, len(regions))
	for i, r := range regions {
		largest = max(largest, r.size)
		if r.stated {
			sizes[i] = strconv.FormatFloat(r.size, 'f', -1, 64)
			numbers = max(numbers, gap+m.Measure(sizes[i], diagram.MutedText).Width)
		}
	}
	beside := 0
	if numbers > 0 {
		beside = gap + lettering.FewestBars + numbers
	}
	var s diagram.Scene
	names := 0
	write := func(owner, text string, in, beside int, style diagram.Style) {
		limit := 0
		if m.MaxWidth > 0 {
			limit = max(1, m.MaxWidth-in-beside)
		}
		lines, size := lettering.WrapToSize(m, text, limit, diagram.MemberText)
		for i, line := range lines {
			s.Texts = append(s.Texts, diagram.Text{
				Owner: owner, Lines: []string{line}, Role: diagram.MemberText, Style: style,
				Rect: diagram.Rect{X: in, Y: s.Size.Height + i, Width: m.Measure(line, diagram.MemberText).Width, Height: 1},
			})
		}
		names = max(names, in+size.Width)
		s.Size.Height += size.Height
	}
	tops := make([]int, len(regions))
	for i, r := range regions {
		tops[i] = s.Size.Height
		name := r.names
		if r.label != "" && r.label != name {
			name += ": " + r.label
		}
		write(r.id, name, 0, beside, r.style)
		for _, item := range r.items {
			write(r.id, item.Label, indent, beside, diagram.Style{Text: item.Color})
		}
	}
	s.Size.Width = names
	if numbers == 0 {
		return s
	}
	bars := lettering.Bars(m, names+gap+numbers)
	s.Size.Width += gap + bars + numbers
	for i, r := range regions {
		s.Boxes = append(s.Boxes, diagram.Box{
			ID: r.id, Shape: diagram.Bar, Style: r.style,
			Rect: diagram.Rect{X: names + gap, Y: tops[i], Width: max(1, int(math.Round(r.size/largest*float64(bars)))), Height: 1},
		})
		if r.stated {
			width := m.Measure(sizes[i], diagram.MutedText).Width
			s.Texts = append(s.Texts, diagram.Text{
				Owner: r.id, Lines: sizes[i : i+1], Role: diagram.MutedText,
				Rect: diagram.Rect{X: s.Size.Width - width, Y: tops[i], Width: width, Height: 1},
			})
		}
	}
	return s
}
