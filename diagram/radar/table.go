package radar

import (
	"math"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// table has a row for each value: its axis, its curve, a bar and the number. A row below has the values at both ends of
// the bars.
func (d Diagram) table(m diagram.Medium) diagram.Scene {
	gap := m.Padding.Width
	least, most := number(d.Min), number(d.Max)
	numbers := 0
	for _, c := range d.Curves {
		for _, v := range c.Values {
			numbers = max(numbers, m.Measure(number(v), diagram.MutedText).Width)
		}
	}
	names := d.Legend == LegendShown && len(d.Curves) > 0
	ends := m.Measure(least, diagram.MutedText).Width + 1 + m.Measure(most, diagram.MutedText).Width
	columns := 1
	if names {
		columns = 2
	}
	wrap := 0
	if m.MaxWidth > 0 {
		wrap = max(1, (m.MaxWidth-max(lettering.FewestBars, ends)-gap-numbers-columns*gap)/columns)
	}
	axes, curves := 0, 0
	for _, label := range d.Axes {
		_, size := lettering.WrapToSize(m, label, wrap, diagram.MemberText)
		axes = max(axes, size.Width)
	}
	barsX := axes + gap
	if names {
		for _, c := range d.Curves {
			_, size := lettering.WrapToSize(m, c.Label, wrap, diagram.MemberText)
			curves = max(curves, size.Width)
		}
		barsX += curves + gap
	}
	bars := max(ends, lettering.Bars(m, barsX+gap+numbers))

	var s diagram.Scene
	y := 0
	write := func(x int, owner, text string, wrap int, role diagram.TextRole) (height int) {
		lines, size := lettering.WrapToSize(m, text, wrap, role)
		s.Texts = append(s.Texts, diagram.Text{Owner: owner, Lines: lines, Role: role, Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height}})
		s.Size = diagram.Size{Width: max(s.Size.Width, x+size.Width), Height: max(s.Size.Height, y+size.Height)}
		return size.Height
	}
	for i, label := range d.Axes {
		write(0, "", label, wrap, diagram.MemberText)
		for k, c := range d.Curves {
			id, value, row := "", c.Values[i], 1
			if length := int(math.Round(d.share(value) * float64(bars))); value > d.Min {
				id = valueID(k, i)
				s.Boxes = append(s.Boxes, diagram.Box{
					ID: id, Shape: diagram.Bar, Style: diagram.Style{Series: k + 1},
					Rect: diagram.Rect{X: barsX, Y: y, Width: max(1, length), Height: 1},
				})
			}
			if names {
				row = write(axes+gap, id, c.Label, wrap, diagram.MemberText)
			}
			text := number(value)
			write(barsX+bars+gap+numbers-m.Measure(text, diagram.MutedText).Width, id, text, 0, diagram.MutedText)
			y += row
		}
		y = s.Size.Height
	}
	write(barsX, "", least, 0, diagram.MutedText)
	write(barsX+bars-m.Measure(most, diagram.MutedText).Width, "", most, 0, diagram.MutedText)
	return s
}
