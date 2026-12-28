package pie

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	radius         = 140
	highlightShift = 12
	swatch         = 12
	leastNamed     = 0.01  // of the turn: beside a thinner slice one could not see which text is for it
	thinnest       = 0.007 // of the turn: a gap at both sides would hide most of a thinner slice
)

func (d Diagram) circle(m diagram.Medium, total float64) diagram.Scene {
	var s diagram.Scene
	var labels []outsideLabel
	outside := radius + m.Padding.Height/2
	if slices.ContainsFunc(d.Slices, func(s Slice) bool { return s.Emphasis == Highlighted }) {
		outside += highlightShift
	}
	before := 0.0
	for i, slice := range d.Slices {
		share := slice.Value / total
		from, to := before/total, (before+slice.Value)/total
		before += slice.Value
		middle := (from + to) / 2
		if slice.Value == 0 {
			continue
		}
		at := diagram.Point{}
		if slice.Emphasis == Highlighted {
			at = around(at, middle, highlightShift)
		}
		area := diagram.Area{ID: slice.Label, Start: at, Finish: diagram.Gapped, Style: diagram.Style{Series: i + 1}}
		if share >= leastNamed {
			label := d.sliceLabel(i, total, m, i+1 >= diagram.SeriesColors)
			if r, fits := inside(at, middle, share, label.Rect); fits {
				label.Rect = r
				s.Texts = append(s.Texts, label)
				s.Boxes = append(s.Boxes, diagram.Box{ID: slice.Label, Rect: r, Shape: diagram.AreaLabel, Style: area.Style})
			} else {
				label = d.sliceLabel(i, total, m, true)
				label.Rect = beside(middle, outside, label.Rect, labels)
				labels = append(labels, outsideLabel{label, i})
			}
		}
		rim := radius
		if share < thinnest {
			area.Layer, area.Finish = 1, diagram.Stroked
			rim -= 2 // the stroke would stand out of the circle
		}
		start, half, end := around(at, from, rim), around(at, middle, rim), around(at, to, rim)
		if slice.Value == total {
			area.Start = start
		} else {
			area.Edges = append(area.Edges, diagram.AreaEdge{To: start})
		}
		if share > 0.5 { // the two ends of a large slice can be one point
			area.Edges = append(area.Edges, diagram.AreaEdge{To: half, Bend: diagram.Clockwise, Centre: at})
		}
		area.Edges = append(area.Edges, diagram.AreaEdge{To: end, Bend: diagram.Clockwise, Centre: at})
		s.Areas = append(s.Areas, area)
	}
	across, down := radius+highlightShift, radius+highlightShift
	for _, label := range d.apart(labels) {
		s.Texts = append(s.Texts, label.Text)
		across = max(across, -label.Rect.X, label.Rect.X+label.Rect.Width)
		down = max(down, -label.Rect.Y, label.Rect.Y+label.Rect.Height)
	}
	s.Size = diagram.Size{Width: 2 * across, Height: 2 * down}
	lettering.Move(&s, across, down)
	table := d.table(m, total)
	lettering.Move(&table, s.Size.Width+m.Gap.Width, max(0, (s.Size.Height-table.Size.Height)/2))
	s.Boxes, s.Texts = append(table.Boxes, s.Boxes...), append(s.Texts, table.Texts...)
	s.Size.Width += m.Gap.Width + table.Size.Width
	s.Size.Height = max(s.Size.Height, table.Size.Height)
	return s
}

type outsideLabel struct {
	diagram.Text
	slice int
}

func (d Diagram) sliceLabel(i int, total float64, m diagram.Medium, named bool) diagram.Text {
	slice := d.Slices[i]
	label := diagram.Text{Owner: slice.Label, Lines: []string{percent(slice.Value, total)}, Role: slice.role()}
	size := m.Measure(label.Lines[0], label.Role)
	if named && len(d.Slices) > diagram.SeriesColors {
		share := label.Lines[0]
		label.Lines = []string{slice.Label + ": " + share}
		if size = lettering.Measure(m, label.Lines, label.Role); size.Width > radius || strings.Contains(slice.Label, "\n") {
			name, _ := lettering.WrapToSize(m, slice.Label, radius, label.Role)
			name = append(name, share)
			label.Lines = name
			size = lettering.Measure(m, label.Lines, label.Role)
		}
	}
	label.Rect.Width, label.Rect.Height = size.Width, size.Height
	return label
}

// The two radii bound a convex sector up to a half turn. For larger slices use its inner half turn.
func inside(centre diagram.Point, turn, share float64, text diagram.Rect) (diagram.Rect, bool) {
	const clearance = 4
	sin, cos := math.Sincos(2 * math.Pi * turn)
	side, forward := math.Sincos(math.Pi * min(share, 0.5))
	fits := func(x, y float64) bool {
		if x*x+y*y > (radius-clearance)*(radius-clearance) {
			return false
		}
		along, across := x*sin-y*cos, x*cos+y*sin
		return share == 1 || along*side-math.Abs(across)*forward >= clearance
	}
	distance := radius * 2 / 3
	if share == 1 {
		distance = 0
	}
	for ; distance < radius; distance++ {
		at := around(diagram.Point{}, turn, distance)
		x, y := float64(at.X-text.Width/2), float64(at.Y-text.Height/2)
		right, bottom := x+float64(text.Width), y+float64(text.Height)
		if fits(x, y) && fits(right, y) && fits(x, bottom) && fits(right, bottom) {
			text.X, text.Y = centre.X+int(x), centre.Y+int(y)
			return text, true
		}
	}
	return diagram.Rect{}, false
}

// apart returns the labels of the slices from some value up, the lowest one at which no two of them overlap.
func (d Diagram) apart(labels []outsideLabel) []outsideLabel {
	value := func(l outsideLabel) float64 { return d.Slices[l.slice].Value }
	slices.SortStableFunc(labels, func(a, b outsideLabel) int { return cmp.Compare(value(b), value(a)) })
	for i, label := range labels {
		if slices.ContainsFunc(labels[:i], func(o outsideLabel) bool { return overlap(label.Rect, o.Rect) }) {
			return labels[:slices.IndexFunc(labels, func(l outsideLabel) bool { return value(l) == value(label) })]
		}
	}
	return labels
}

// role returns the role of the texts of a slice in an image, where those of a highlighted slice are bold.
func (s Slice) role() diagram.TextRole {
	if s.Emphasis == Highlighted {
		return diagram.NameText
	}
	return diagram.LabelText
}

// around returns the point at a distance from the centre, at a share of the turn clockwise from the top.
func around(centre diagram.Point, turn float64, distance int) diagram.Point {
	sin, cos := math.Sincos(2 * math.Pi * turn)
	return diagram.Point{
		X: centre.X + int(math.Round(sin*float64(distance))),
		Y: centre.Y - int(math.Round(cos*float64(distance))),
	}
}

// beside moves a text outside the circle, at a share of the turn, until no part of it is closer to the centre than the
// distance, where the centre is at (0,0). It goes up to twice its height further out to stand apart from the others.
func beside(turn float64, distance int, text diagram.Rect, others []outsideLabel) diagram.Rect {
	sin, cos := math.Sincos(2 * math.Pi * turn)
	aside := max(-1, min(1, 4*sin)) // only a text near the top or the bottom is centred on its slice
	left, above := int(math.Round((aside-1)/2*float64(text.Width))), int(math.Round((cos+1)/2*float64(text.Height)))
	var closest diagram.Rect
	for away, last := distance, math.MaxInt; away <= last; away++ {
		at := around(diagram.Point{}, turn, away)
		text.X, text.Y = at.X+left, at.Y-above
		x := max(text.X, min(0, text.X+text.Width))
		y := max(text.Y, min(0, text.Y+text.Height))
		if x*x+y*y < distance*distance {
			continue
		}
		if !slices.ContainsFunc(others, func(o outsideLabel) bool { return overlap(text, o.Rect) }) {
			return text
		}
		if last == math.MaxInt {
			closest, last = text, away+2*text.Height
		}
	}
	return closest
}

// overlap reports whether two labels cover each other or read as one line.
func overlap(a, b diagram.Rect) bool {
	const space = 8
	return a.X < b.X+b.Width+space && b.X < a.X+a.Width+space && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func percent(value, total float64) string {
	share := part(value, total, 100)
	if share == 0 && value > 0 {
		return "<1%"
	}
	return strconv.Itoa(share) + "%"
}

// table has a row for each slice. In a terminal the colour of a slice is a bar as long as its share, and in an image it
// is a square. A slice with the value 0 has neither. In a medium with a width,
// a long name takes several lines when the shortest bars do not fit beside it.
func (d Diagram) table(m diagram.Medium, total float64) diagram.Scene {
	var s diagram.Scene
	bars := lettering.InCells(m)
	gap := m.Padding.Width
	type row struct {
		label        []string
		name, number diagram.TextRole
		size         diagram.Size
		share, value string
	}
	rows := make([]row, len(d.Slices))
	var names, shares, values int
	largest := 0.0
	for i, slice := range d.Slices {
		r := row{name: diagram.MemberText, number: diagram.MutedText, share: percent(slice.Value, total)}
		if slice.Emphasis == Highlighted && !bars {
			r.name, r.number = slice.role(), slice.role()
		}
		if d.Values == ValuesShown {
			r.value = strconv.FormatFloat(slice.Value, 'f', -1, 64)
		}
		shares = max(shares, m.Measure(r.share, r.number).Width)
		values = max(values, m.Measure(r.value, r.number).Width)
		largest = max(largest, slice.Value)
		rows[i] = r
	}
	numbers := gap + shares
	if values > 0 {
		numbers += gap + values
	}
	wrap := 0
	if bars && m.MaxWidth > 0 {
		wrap = max(1, m.MaxWidth-gap-lettering.FewestBars-numbers)
	}
	for i, slice := range d.Slices {
		r, label := &rows[i], slice.Label
		if slice.Emphasis == Highlighted && bars {
			label += " *"
		}
		r.label, r.size = lettering.WrapToSize(m, label, wrap, r.name)
		names = max(names, r.size.Width)
	}
	mark := swatch
	markX, nameX := 0, swatch+gap/2
	if bars {
		mark = lettering.Bars(m, names+gap+numbers)
		markX, nameX = names+gap, 0
	}
	sharesX := max(markX+mark, nameX+names) + gap
	y := 0
	for i, r := range rows {
		slice := d.Slices[i]
		line := m.Measure(r.share, r.number).Height
		b := diagram.Box{ID: slice.Label, Style: diagram.Style{Series: i + 1}}
		b.Rect = diagram.Rect{X: markX, Y: y + (line-swatch)/2, Width: swatch, Height: swatch}
		if bars {
			b.Shape = diagram.Bar
			b.Rect = diagram.Rect{X: markX, Y: y, Width: max(1, part(slice.Value, largest, mark)), Height: 1}
		}
		if slice.Value > 0 {
			s.Boxes = append(s.Boxes, b)
		}
		nameY := y
		for _, name := range r.label {
			size := m.Measure(name, r.name)
			s.Texts = append(s.Texts, diagram.Text{
				Owner: slice.Label, Lines: []string{name}, Role: r.name,
				Rect: diagram.Rect{X: nameX, Y: nameY, Width: size.Width, Height: size.Height},
			})
			nameY += size.Height
		}
		number := func(text string, right int) {
			if text != "" {
				size := m.Measure(text, r.number)
				s.Texts = append(s.Texts, diagram.Text{
					Owner: slice.Label, Lines: []string{text}, Role: r.number,
					Rect: diagram.Rect{X: right - size.Width, Y: y, Width: size.Width, Height: size.Height},
				})
			}
		}
		number(r.share, sharesX+shares)
		number(r.value, sharesX+shares+gap+values)
		y += max(r.size.Height, line)
	}
	s.Size = diagram.Size{Width: sharesX - gap + numbers, Height: y}
	return s
}
