package xychart

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	longSide     = 600
	shortSide    = 360
	widestPlace  = 120 // of a category, before it takes several lines
	thinnestBar  = 4
	dot          = 8
	beside       = 6 // between a mark and its text
	besideGrid   = 3 // between a text and the ends of a grid line that would cross it
	swatch       = 12
	betweenTexts = 8
)

// Layers of the plot area.
const (
	gridLayer = iota
	barLayer
	axisLayer
	lineLayer
	dotLayer
)

// drawing holds a chart while its parts are placed. A position in the plot area is a distance along the X axis and a
// height above the X axis, whatever the orientation.
type drawing struct {
	d             Diagram
	m             diagram.Medium
	along, height int
	slots         int
	barsBefore    []int // plots of bars before each plot, and after the last the number of them
	scale         Range
	marks         []diagram.Rect    // texts beside the marks
	paths         []diagram.Line    // of the plots of lines
	pathOf        map[string]string // IDs of the lines, by the points that they join
	s             diagram.Scene
}

func (d Diagram) plotArea(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	c := &drawing{d: d, m: m, along: longSide, height: shortSide, slots: d.slots(), barsBefore: []int{0}, pathOf: map[string]string{}}
	bars := 0
	for _, p := range d.Plots {
		if p.Kind == Bar {
			bars++
		}
		c.barsBefore = append(c.barsBefore, bars)
	}
	if d.Orientation == Horizontal {
		c.along, c.height = shortSide, longSide
	}
	c.scale = d.measured(bars > 0)
	c.widen()
	c.bars()
	c.lines()
	for _, write := range []func(context.Context) error{c.values, c.remarks, c.names} {
		if err := write(ctx); err != nil {
			return diagram.Scene{}, err
		}
	}
	c.grid()
	c.places()
	c.titles()
	c.legend()
	c.fit()
	return c.s, nil
}

// point returns the place in the scene of a position in the plot area, whose top left corner is at (0,0).
func (c *drawing) point(along, height int) diagram.Point {
	if c.d.Orientation == Horizontal {
		return diagram.Point{X: height, Y: along}
	}
	return diagram.Point{X: along, Y: c.height - height}
}

func (c *drawing) rect(along, height, alongEnd, heightEnd int) diagram.Rect {
	a, b := c.point(along, height), c.point(alongEnd, heightEnd)
	return diagram.Rect{X: min(a.X, b.X), Y: min(a.Y, b.Y), Width: max(a.X, b.X) - min(a.X, b.X), Height: max(a.Y, b.Y) - min(a.Y, b.Y)}
}

// span is the inverse of rect.
func (c *drawing) span(r diagram.Rect) (along, alongEnd, height, heightEnd int) {
	if c.d.Orientation == Horizontal {
		return r.Y, r.Y + r.Height, r.X, r.X + r.Width
	}
	return r.X, r.X + r.Width, c.height - r.Y - r.Height, c.height - r.Y
}

func (c *drawing) text(owner string, lines []string, role diagram.TextRole, r diagram.Rect) {
	c.s.Texts = append(c.s.Texts, diagram.Text{Owner: owner, Lines: lines, Role: role, Rect: r})
}

func (c *drawing) line(layer int, role diagram.LineRole, a, b diagram.Point) {
	c.s.Lines = append(c.s.Lines, diagram.Line{Layer: layer, Role: role, Points: []diagram.Point{a, b}})
}

// slot returns where a place on the X axis starts. The places share the axis equally.
func (c *drawing) slot(i int) int { return c.along * i / c.slots }

func (c *drawing) middle(i int) int { return (c.slot(i) + c.slot(i+1)) / 2 }

func (c *drawing) barPlots() int { return c.barsBefore[len(c.d.Plots)] }

// widen makes the X axis long enough for its texts, and for bars with their numbers.
func (c *drawing) widen() {
	across := func(s diagram.Size) int {
		if c.d.Orientation == Horizontal {
			return s.Height
		}
		return s.Width + betweenTexts
	}
	slot := 0
	for _, category := range c.d.X.Categories {
		_, size := lettering.WrapToSize(c.m, category, widestPlace, diagram.LabelText)
		slot = max(slot, across(size))
	}
	bar := thinnestBar
	if c.d.Values == ValuesShown {
		for _, p := range c.d.Plots {
			for _, point := range p.Points {
				if p.Kind == Bar {
					bar = max(bar, across(c.m.Measure(number(point.Value), diagram.MutedText)))
				}
			}
		}
	}
	slot = max(slot, (c.barPlots()*bar*4+2)/3)
	for _, p := range c.d.Plots {
		role := diagram.LabelText
		if p.Kind == Line {
			role = diagram.EdgeText
		}
		before, half := -1, 0
		for i, point := range p.Points {
			if point.Label == "" {
				continue
			}
			_, size := lettering.WrapToSize(c.m, point.Label, widestPlace, role)
			if before >= 0 {
				slot = max(slot, (half+across(size)/2)/(i-before)+1)
			}
			before, half = i, across(size)/2
		}
	}
	c.along = max(c.along, slot*c.slots)
}

// ticks returns the round numbers of an axis that is that long, as many as have room beside each other. Those of a count
// are whole.
func (c *drawing) ticks(r Range, length int, side side, count bool, parts int) []tick {
	for ; ; parts-- {
		between := stepOf(r, parts)
		if count && between.exponent < 0 {
			between = step{digit: 1}
		}
		ticks := r.ticks(between)
		taken := 0
		for _, t := range ticks {
			size := c.m.Measure(t.text, diagram.MutedText)
			if side == left {
				taken = max(taken, size.Height+betweenTexts)
			} else {
				taken = max(taken, size.Width+3*betweenTexts)
			}
		}
		if parts == 1 || taken*len(ticks) <= length {
			return ticks
		}
	}
}

type side int

const (
	left side = iota
	bottom
)

func (c *drawing) sides() (x, y side) {
	if c.d.Orientation == Horizontal {
		return left, bottom
	}
	return bottom, left
}

// mark writes the text of a place on an axis outside the plot area. A text below the axis is clear of a number at the
// left of the end of the axis, half of which is below it.
func (c *drawing) mark(at diagram.Point, side side, lines []string, role diagram.TextRole) {
	size := lettering.Measure(c.m, lines, role)
	r := diagram.Rect{X: at.X - size.Width/2, Y: at.Y + max(beside, c.m.Measure("0", diagram.MutedText).Height/2), Width: size.Width, Height: size.Height}
	if side == left {
		r.X, r.Y = at.X-beside-size.Width, at.Y-size.Height/2
	}
	c.text("", lines, role, r)
}

func (c *drawing) grid() {
	_, side := c.sides()
	along, alongEnd, _ := c.outside()
	parts := usualSteps
	span := c.scale.To - c.scale.From
	if c.barPlots() > 0 && span > usualSteps && span <= 10 && math.Trunc(span) == span && math.Trunc(c.scale.From) == c.scale.From {
		parts = int(span)
	}
	for _, t := range c.ticks(c.scale, c.height, side, false, parts) {
		height := c.scale.at(t.value, c.height)
		c.across(height, gridLayer, diagram.GuideLine)
		at := c.point(along, height)
		if side == bottom {
			at = c.point(alongEnd, height)
		}
		c.mark(at, side, []string{t.text}, diagram.MutedText)
	}
	c.s.Lines = append(c.s.Lines, c.paths...)
	c.across(c.scale.at(0, c.height), axisLayer, diagram.DividerLine)
}

// outside returns how far the texts beside the marks reach out of the plot area, for the texts of the axes.
func (c *drawing) outside() (along, alongEnd, low int) {
	alongEnd = c.along
	for _, r := range c.marks {
		from, to, bottom, _ := c.span(r)
		along, alongEnd, low = min(along, from), max(alongEnd, to), min(low, bottom)
	}
	return along, alongEnd, low
}

// across draws a line at a height, with gaps for the texts beside marks.
func (c *drawing) across(height, layer int, role diagram.LineRole) {
	type gap struct{ from, to int }
	var gaps []gap
	for _, r := range c.marks {
		if from, to, low, high := c.span(r); low <= height && height <= high {
			gaps = append(gaps, gap{from - besideGrid, to + besideGrid})
		}
	}
	slices.SortFunc(gaps, func(a, b gap) int { return cmp.Compare(a.from, b.from) })
	from := 0
	for _, g := range append(gaps, gap{c.along, c.along}) {
		if g.from > from {
			c.line(layer, role, c.point(from, height), c.point(min(g.from, c.along), height))
		}
		from = max(from, g.to)
	}
}

// sideOf returns where the bar of a plot stands at a place. The bars of all plots stand beside each other and take
// three quarters of the place together.
func (c *drawing) sideOf(plot, place int) (from, to int) {
	n, k := c.barPlots(), c.barsBefore[plot]
	start, room := c.slot(place), c.slot(place+1)-c.slot(place)
	start += room / 8
	room = room * 3 / 4
	from, to = start+room*k/n, start+room*(k+1)/n
	if n > 1 && to-from > thinnestBar {
		to -= 2
	}
	return from, to
}

func (c *drawing) bars() {
	for i, p := range c.d.Plots {
		if p.Kind != Bar {
			continue
		}
		for j, point := range p.Points {
			if height, length := c.scale.bar(point.Value, c.height); length > 0 {
				from, to := c.sideOf(i, j)
				c.s.Boxes = append(c.s.Boxes, diagram.Box{
					ID: pointID(i, j), Layer: barLayer, Shape: diagram.Bar, Style: diagram.Style{Series: i + 1},
					Rect: c.rect(from, height, to, height+length),
				})
			}
		}
	}
}

// atBar returns a text without words beyond the end of a bar, or inside it.
func (c *drawing) atBar(plot, place int) remark {
	from, to := c.sideOf(plot, place)
	value := c.d.Plots[plot].Points[place].Value
	_, length := c.scale.bar(value, c.height)
	owner := ""
	if length > 0 {
		owner = pointID(plot, place)
	}
	return remark{owner: owner, along: (from + to) / 2, value: value, up: value >= 0, inside: length}
}

func (c *drawing) values(ctx context.Context) error {
	if c.d.Values != ValuesShown {
		return nil
	}
	for i, p := range c.d.Plots {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.Kind != Bar {
			continue
		}
		for j, point := range p.Points {
			r := c.atBar(i, j)
			r.lines, r.role = []string{number(point.Value)}, diagram.MutedText
			c.remark(r)
		}
	}
	return nil
}

// lines joins the values of each plot of lines, inside the range only.
func (c *drawing) lines() {
	for i, p := range c.d.Plots {
		if p.Kind != Line {
			continue
		}
		style := diagram.Style{Series: i + 1}
		for j, point := range p.Points {
			if j > 0 {
				if a, b, visible := c.cut(j-1, p.Points[j-1].Value, j, point.Value); visible {
					c.join(pointID(i, j-1), pointID(i, j), style, a, b)
				}
			}
			if !c.scale.holds(point.Value) {
				continue
			}
			at := c.point(c.middle(j), c.scale.at(point.Value, c.height))
			c.s.Boxes = append(c.s.Boxes, diagram.Box{
				ID: pointID(i, j), Layer: dotLayer, Shape: diagram.StartDot, Style: style,
				Rect: diagram.Rect{X: at.X - dot/2, Y: at.Y - dot/2, Width: dot, Height: dot},
			})
		}
	}
}

// join draws the line from one point to the next, as a part of the line that ends there when there is one.
func (c *drawing) join(from, to string, style diagram.Style, a, b diagram.Point) {
	id, joined := c.pathOf[from]
	if last := len(c.paths) - 1; joined && c.paths[last].Points[len(c.paths[last].Points)-1] == a {
		c.paths[last].Points = append(c.paths[last].Points, b)
	} else {
		id = from
		c.paths = append(c.paths, diagram.Line{ID: id, Layer: lineLayer, Style: style, Points: []diagram.Point{a, b}})
		if !joined {
			c.pathOf[from] = id
		}
	}
	c.pathOf[to] = id
}

// cut returns the part inside the range of the line between two values.
func (c *drawing) cut(i int, from float64, j int, to float64) (a, b diagram.Point, visible bool) {
	r := c.scale
	if max(from, to) < r.From || min(from, to) > r.To {
		return a, b, false
	}
	at := func(value float64) diagram.Point {
		inside := max(r.From, min(r.To, value))
		along := c.middle(i)
		if value == to {
			along = c.middle(j)
		}
		if inside != value {
			share := (inside - from) / (to - from)
			along = c.middle(i) + int(math.Round(share*float64(c.middle(j)-c.middle(i))))
		}
		return c.point(along, r.at(inside, c.height))
	}
	if from == to {
		height := r.at(from, c.height)
		return c.point(c.middle(i), height), c.point(c.middle(j), height), true
	}
	a, b = at(from), at(to)
	return a, b, a != b
}

// remarks writes the labels of the values. That of a point belongs to its line, so that it is readable on a bar.
func (c *drawing) remarks(ctx context.Context) error {
	for i, p := range c.d.Plots {
		if err := ctx.Err(); err != nil {
			return err
		}
		for j, point := range p.Points {
			if point.Label == "" {
				continue
			}
			var r remark
			if p.Kind == Bar {
				r = c.atBar(i, j)
			} else {
				r = remark{along: c.middle(j), value: point.Value, up: !valley(p.Points, j), inside: c.height}
				if c.scale.holds(point.Value) {
					r.owner = pointID(i, j)
				}
			}
			r.role = diagram.LabelText
			if path, joined := c.pathOf[pointID(i, j)]; joined {
				r.owner, r.role = path, diagram.EdgeText
			}
			r.lines, _ = lettering.WrapToSize(c.m, point.Label, widestPlace, r.role)
			c.remark(r)
		}
	}
	return nil
}

// names writes the names of the lines that share a colour after their last dots, the highest first. Bars of one colour
// stand in the order of the legend.
func (c *drawing) names(ctx context.Context) error {
	if len(c.d.Plots) <= diagram.SeriesColors {
		return nil
	}
	type end struct {
		plot, place int
		value       float64
	}
	var ends []end
	for i, p := range c.d.Plots {
		if i+1 < diagram.SeriesColors || p.Kind != Line || p.Name == "" {
			continue
		}
		for j, point := range slices.Backward(p.Points) {
			if c.scale.holds(point.Value) {
				ends = append(ends, end{i, j, point.Value})
				break
			}
		}
	}
	slices.SortStableFunc(ends, func(a, b end) int { return cmp.Compare(b.value, a.value) })
	for _, e := range ends {
		if err := ctx.Err(); err != nil {
			return err
		}
		lines, size := lettering.WrapToSize(c.m, c.d.Plots[e.plot].Name, widestPlace, diagram.LabelText)
		length, thickness := size.Width, size.Height
		if c.d.Orientation == Horizontal {
			length, thickness = thickness, length
		}
		along, low := c.middle(e.place)+dot/2+beside, c.scale.at(e.value, c.height)-thickness/2
		r := c.beyond(c.rect(along, low, along+length, low+thickness), false)
		c.marks = append(c.marks, r)
		c.text(pointID(e.plot, e.place), lines, diagram.LabelText, r)
	}
	return nil
}

// valley reports whether the line from a point to its neighbours goes up more than down.
func valley(points []Point, i int) bool {
	rise := 0.0
	if i > 0 {
		rise += points[i-1].Value - points[i].Value
	}
	if i+1 < len(points) {
		rise += points[i+1].Value - points[i].Value
	}
	return rise > 0
}

// remark is a text above or below the end of a mark.
type remark struct {
	owner  string
	lines  []string
	role   diagram.TextRole
	along  int
	value  float64
	up     bool
	inside int // room on the other side
}

// remark places a text, on the other side when only that one is free, and else beyond the texts and the dots there.
func (c *drawing) remark(t remark) {
	size := lettering.Measure(c.m, t.lines, t.role)
	at := c.point(t.along, c.scale.at(t.value, c.height))
	place := func(up bool) diagram.Rect {
		r := diagram.Rect{X: at.X - size.Width/2, Y: at.Y - beside - size.Height, Width: size.Width, Height: size.Height}
		switch {
		case c.d.Orientation == Vertical && !up:
			r.Y = at.Y + beside
		case c.d.Orientation == Horizontal:
			r.X, r.Y = at.X+beside, at.Y-size.Height/2
			if !up {
				r.X = at.X - beside - size.Width
			}
		}
		return r
	}
	crossed := func(r diagram.Rect) bool {
		return slices.ContainsFunc(c.paths, func(l diagram.Line) bool { return passes(l.Points, r) })
	}
	needed := size.Height
	if c.d.Orientation == Horizontal {
		needed = size.Width
	}
	near, other := place(t.up), place(!t.up)
	r := c.beyond(near, t.up)
	if t.inside >= needed+2*beside && (r != near || crossed(near)) && c.beyond(other, !t.up) == other && !crossed(other) {
		r = other
	}
	c.marks = append(c.marks, r)
	c.text(t.owner, t.lines, t.role, r)
}

// beyond moves a rectangle away from the end of its mark until it covers no text and no dot.
func (c *drawing) beyond(r diagram.Rect, up bool) diagram.Rect {
	along, alongEnd, low, high := c.span(r)
	gap := 0
	if c.d.Orientation == Horizontal {
		gap = betweenTexts
	}
	type band struct{ from, to int }
	outward := func(low, high int) band {
		if up {
			return band{low, high}
		}
		return band{-high, -low}
	}
	var taken []band
	take := func(o diagram.Rect, gap int) {
		if from, to, bottom, top := c.span(o); from < alongEnd && along < to {
			taken = append(taken, outward(bottom-gap, top+gap))
		}
	}
	for _, text := range c.marks {
		take(text, gap)
	}
	for _, b := range c.s.Boxes {
		if b.Layer == dotLayer {
			take(b.Rect, 0)
		}
	}
	slices.SortFunc(taken, func(a, b band) int { return cmp.Compare(a.from, b.from) })
	at := outward(low, high)
	free, size := at.from, at.to-at.from
	for _, t := range taken {
		if t.from < free+size && free < t.to {
			free = t.to
		}
	}
	if !up {
		free = -free - size
	}
	return c.rect(along, free, alongEnd, free+size)
}

// passes reports whether a line runs through a rectangle.
func passes(line []diagram.Point, r diagram.Rect) bool {
	for i, b := range line[1:] {
		a := line[i]
		if max(a.X, b.X) <= r.X || min(a.X, b.X) >= r.X+r.Width || max(a.Y, b.Y) <= r.Y || min(a.Y, b.Y) >= r.Y+r.Height {
			continue
		}
		above, below := false, false
		for _, corner := range []diagram.Point{{X: r.X, Y: r.Y}, {X: r.X + r.Width, Y: r.Y}, {X: r.X, Y: r.Y + r.Height}, {X: r.X + r.Width, Y: r.Y + r.Height}} {
			turn := (b.X-a.X)*(corner.Y-a.Y) - (b.Y-a.Y)*(corner.X-a.X)
			above, below = above || turn < 0, below || turn > 0
		}
		if above && below {
			return true
		}
	}
	return false
}

// places writes the categories or the numbers of the X axis.
func (c *drawing) places() {
	side, _ := c.sides()
	_, _, lowest := c.outside()
	at := func(along int) diagram.Point { return c.point(along, lowest) }
	if len(c.d.X.Categories) > 0 {
		for i, category := range c.d.X.Categories {
			lines, _ := lettering.WrapToSize(c.m, category, widestPlace, diagram.LabelText)
			c.mark(at(c.middle(i)), side, lines, diagram.LabelText)
		}
		return
	}
	last := c.slots - 1
	r := c.d.X.Range
	if r == (Range{}) {
		r = Range{1, float64(last + 1)}
	}
	first, length := c.middle(0), c.middle(last)-c.middle(0)
	if last == 0 {
		c.mark(at(first), side, []string{"1"}, diagram.MutedText)
		return
	}
	for _, t := range c.ticks(r, length, side, c.d.X.Range == (Range{}), usualSteps) {
		c.mark(at(first+r.at(t.value, length)), side, []string{t.text}, diagram.MutedText)
	}
}

// bounds returns the rectangle around everything placed so far.
func (c *drawing) bounds() (x0, y0, x1, y1 int) {
	area := c.rect(0, 0, c.along, c.height)
	x1, y1 = area.Width, area.Height
	around := func(r diagram.Rect) {
		x0, y0, x1, y1 = min(x0, r.X), min(y0, r.Y), max(x1, r.X+r.Width), max(y1, r.Y+r.Height)
	}
	for _, b := range c.s.Boxes {
		around(b.Rect)
	}
	for _, t := range c.s.Texts {
		around(t.Rect)
	}
	return x0, y0, x1, y1
}

// titles writes the title of the axis at the left above it, and that of the other axis below it.
func (c *drawing) titles() {
	area := c.rect(0, 0, c.along, c.height)
	above, below := c.d.Y.Title, c.d.X.Title
	if c.d.Orientation == Horizontal {
		above, below = below, above
	}
	x0, y0, _, y1 := c.bounds()
	if above != "" {
		lines, size := lettering.WrapToSize(c.m, above, area.Width, diagram.MutedText)
		c.text("", lines, diagram.MutedText, diagram.Rect{X: x0, Y: y0 - beside - size.Height, Width: size.Width, Height: size.Height})
	}
	if below != "" {
		lines, size := lettering.WrapToSize(c.m, below, area.Width, diagram.MutedText)
		c.text("", lines, diagram.MutedText, diagram.Rect{X: (area.Width - size.Width) / 2, Y: y1 + beside, Width: size.Width, Height: size.Height})
	}
}

// legend names the plots below the chart, in rows as wide as the plot area.
func (c *drawing) legend() {
	width := c.rect(0, 0, c.along, c.height).Width
	_, _, _, y := c.bounds()
	y += c.m.Gap.Height / 2
	x, tallest := 0, 0
	for i, p := range c.d.Plots {
		if p.Name == "" {
			continue
		}
		lines, size := lettering.WrapToSize(c.m, p.Name, width-swatch-beside, diagram.LabelText)
		if x > 0 && x+swatch+beside+size.Width > width {
			x, y, tallest = 0, y+tallest, 0
		}
		shape := diagram.Bar
		if p.Kind == Line {
			shape = diagram.StartDot
		}
		first := c.m.Measure(lines[0], diagram.LabelText).Height
		c.s.Boxes = append(c.s.Boxes, diagram.Box{
			ID: strconv.Itoa(i + 1), Shape: shape, Style: diagram.Style{Series: i + 1},
			Rect: diagram.Rect{X: x, Y: y + (first-swatch)/2, Width: swatch, Height: swatch},
		})
		c.text(strconv.Itoa(i+1), lines, diagram.LabelText, diagram.Rect{X: x + swatch + beside, Y: y, Width: size.Width, Height: size.Height})
		x += swatch + beside + size.Width + c.m.Gap.Width
		tallest = max(tallest, size.Height)
	}
}

// fit moves the drawing to where all positions are at least 0, and sets its size.
func (c *drawing) fit() {
	x0, y0, x1, y1 := c.bounds()
	lettering.Move(&c.s, -x0, -y0)
	c.s.Size = diagram.Size{Width: x1 - x0, Height: y1 - y0}
}
