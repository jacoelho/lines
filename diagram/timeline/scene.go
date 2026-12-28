package timeline

import (
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
)

const boxLayer = 1 // above the lines, which run behind the events

// style is that of a period, its section and the line to its events. Periods without sections each have their own.
func (d Diagram) style(m diagram.Medium, named bool, section, period int) diagram.Style {
	switch {
	case lettering.InCells(m): // a terminal has no text colour that suits every fill
		return diagram.Style{}
	case named:
		return diagram.Style{Series: section + 1}
	}
	return diagram.Style{Series: period + 1}
}

func eventStyle(period diagram.Style) diagram.Style {
	period.Tint = period.Series != 0
	return period
}

func addDot(s *diagram.Scene, style diagram.Style, x, y int) {
	if style.Series == 0 {
		return
	}
	const radius = 5
	s.Boxes = append(s.Boxes, diagram.Box{
		Layer: boxLayer, Shape: diagram.StartDot, Style: style,
		Rect: diagram.Rect{X: x - radius, Y: y - radius, Width: 2 * radius, Height: 2 * radius},
	})
	s.Size.Width = max(s.Size.Width, x+radius)
	s.Size.Height = max(s.Size.Height, y+radius)
}

// across has the periods beside each other above the axis, and the events of each below it.
func (d Diagram) across(m diagram.Medium) diagram.Scene {
	named := d.named()
	sections := make([]columns.Section, len(d.Sections))
	var events []string
	for i, section := range d.Sections {
		sections[i].Name = section.Name
		for _, period := range section.Periods {
			sections[i].Heads = append(sections[i].Heads, period.Name)
			events = append(events, period.Events...)
		}
	}
	tip, step := m.Gap.Width/2+1, m.Gap.Height/2
	heads := columns.Place(m, sections, events, tip, func(section, period int) diagram.Box {
		return diagram.Box{ID: periodID(section, period), Layer: boxLayer, Shape: diagram.Rounded, Style: d.style(m, named, section, period)}
	})
	s := heads.Scene
	from := s.Size.Height
	axis := from + step
	s.Size.Height = axis + 1
	for i, section := range d.Sections {
		for k, period := range section.Periods {
			head := heads.Rects[i][k]
			style := d.style(m, named, i, k)
			y, last := axis+step, axis
			for n, event := range period.Events {
				lines, size := lettering.WrapToSize(m, event, heads.Text, diagram.LabelText)
				r := diagram.Rect{X: head.X, Y: y, Width: head.Width, Height: size.Height + 2*m.Padding.Height}
				lettering.AddBox(&s, diagram.Box{ID: eventID(i, k, n), Layer: boxLayer, Style: eventStyle(style), Rect: r}, lines, size, diagram.LabelText)
				s.Size.Height = max(s.Size.Height, y+r.Height)
				last = y
				y += r.Height + m.Gap.Height/3
			}
			middle := head.X + head.Width/2
			addDot(&s, style, middle, axis)
			s.Lines = append(s.Lines, diagram.Line{
				Points: []diagram.Point{{X: middle, Y: from}, {X: middle, Y: last}},
				Stroke: diagram.Dotted, Style: style,
			})
		}
	}
	s.Lines = append(s.Lines, diagram.Line{
		ID: "axis", Points: []diagram.Point{{Y: axis}, {X: s.Size.Width + tip - 1, Y: axis}}, Head: diagram.ArrowMarker,
	})
	s.Size.Width += tip
	return s
}

// down has the periods below each other at the left of the axis, and the events of each at its right.
func (d Diagram) down(m diagram.Medium) diagram.Scene {
	named := d.named()
	gap, pad := m.Gap.Width/2, m.Padding
	count, around := 2, 2*gap+4*pad.Width
	if named {
		count, around = 3, around+gap+2*pad.Width
	}
	limit := lettering.Share(m, count, around)
	var names, periods, events int
	measure := func(widest *int, text string, role diagram.TextRole) {
		_, size := lettering.WrapToSize(m, text, limit, role)
		*widest = max(*widest, size.Width+2*pad.Width)
	}
	for _, section := range d.Sections {
		if section.Name != "" {
			measure(&names, section.Name, diagram.NameText)
		}
		for _, period := range section.Periods {
			measure(&periods, period.Name, diagram.LabelText)
			for _, event := range period.Events {
				measure(&events, event, diagram.LabelText)
			}
		}
	}
	left := 0
	if named {
		left = names + gap
	}
	axis := left + periods + gap
	right := axis + gap
	var s diagram.Scene
	add := func(b diagram.Box, text string, role diagram.TextRole) int {
		lines, size := lettering.WrapToSize(m, text, limit, role)
		b.Layer = boxLayer
		b.Rect.Height = max(b.Rect.Height, size.Height+2*pad.Height)
		lettering.AddBox(&s, b, lines, size, role)
		return b.Rect.Height
	}
	between, rows := m.Gap.Height/3, 2*m.Gap.Height/3
	y := 0
	for i, section := range d.Sections {
		top := y
		for k, period := range section.Periods {
			style := d.style(m, named, i, k)
			height := add(diagram.Box{
				ID: periodID(i, k), Shape: diagram.Rounded, Style: style, Rect: diagram.Rect{X: left, Y: y, Width: periods},
			}, period.Name, diagram.LabelText)
			first, last, below := height, y, y
			for n, event := range period.Events {
				last = below
				h := add(diagram.Box{ID: eventID(i, k, n), Style: eventStyle(style), Rect: diagram.Rect{X: right, Y: below, Width: events}}, event, diagram.LabelText)
				if n == 0 {
					first = min(height, h)
				}
				below += h + between
			}
			addDot(&s, style, axis, y+first/2)
			line := diagram.Line{Points: []diagram.Point{{X: left + periods, Y: y + first/2}}, Stroke: diagram.Dotted, Style: style}
			if len(period.Events) == 0 {
				line.Points = append(line.Points, diagram.Point{X: axis, Y: y + first/2})
			} else {
				middle := right + events/2
				line.Points = append(line.Points, diagram.Point{X: middle, Y: y + first/2}, diagram.Point{X: middle, Y: last + first/2})
			}
			s.Lines = append(s.Lines, line)
			y = max(y+height, below-between) + rows
		}
		if section.Name != "" {
			r := diagram.Rect{Y: top, Width: names, Height: y - rows - top}
			y = top + add(diagram.Box{ID: columns.SectionID(i), Style: d.style(m, named, i, 0), Rect: r}, section.Name, diagram.NameText) + rows
		}
	}
	end := y - rows + m.Gap.Height/2
	s.Lines = append(s.Lines, diagram.Line{
		ID: "axis", Points: []diagram.Point{{X: axis}, {X: axis, Y: end}}, Head: diagram.ArrowMarker,
	})
	s.Size.Width = max(s.Size.Width, axis+1, right+events)
	s.Size.Height = max(s.Size.Height, end+1)
	return s
}
