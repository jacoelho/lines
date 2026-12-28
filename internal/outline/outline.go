// Package outline turns a scene into curves and texts with colours, once for SVG and PNG, so that both show the
// same picture.
package outline

import (
	"cmp"
	"context"
	"math"
	"slices"

	"golang.org/x/image/math/fixed"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/typeface"
)

// Margin is the empty space around a drawing.
const Margin = 20

// Gap is the least space between boxes in an image.
var Gap = diagram.Size{Width: 24, Height: 24}

const lineWidth = 1.5

// Name is that of a colour of the theme.
type Name string

// The colours of the theme.
const (
	Background      Name = "background"
	NodeFill        Name = "node-fill"
	NodeStroke      Name = "node-stroke"
	ContainerFill   Name = "container-fill"
	ContainerStroke Name = "container-stroke"
	HeaderFill      Name = "header-fill"
	RowFill         Name = "row-fill"
	NoteFill        Name = "note-fill"
	LineColor       Name = "line"
	TextColor       Name = "text"
	MutedText       Name = "text-muted"
)

// Series holds the names of the colours that tell series of data apart, in the order of their index.
var Series = [diagram.SeriesColors]Name{"series-1", "series-2", "series-3", "series-4", "series-5", "series-6", "series-7", "series-8", "series-9"}

var tints = [diagram.SeriesColors]Name{"tint-1", "tint-2", "tint-3", "tint-4", "tint-5", "tint-6", "tint-7", "tint-8", "tint-9"}

// Paint is a colour of the theme by name, a fixed colour, or nothing. With both, the fixed one is the value of the
// name in this place.
type Paint struct {
	Theme Name
	Fixed diagram.Color

	Transparency int // as a percentage
}

// Colors holds the value of each colour of the theme.
type Colors map[Name]diagram.Color

func theme(name Name) Paint { return Paint{Theme: name} }

// seriesDefaults suit a light background. Colours beside each other stay apart for a reader who cannot tell red from
// green.
var seriesDefaults = [diagram.SeriesColors]diagram.Color{
	diagram.RGB(0x25, 0x7d, 0xe0), diagram.RGB(0xf4, 0x72, 0x30), diagram.RGB(0x00, 0xb8, 0x94), diagram.RGB(0xf2, 0xa6, 0x00),
	diagram.RGB(0xee, 0x7f, 0xac), diagram.RGB(0x00, 0x8a, 0x17), diagram.RGB(0x6a, 0x4c, 0xe2), diagram.RGB(0xec, 0x46, 0x47),
	diagram.RGB(0x7d, 0x87, 0x98),
}

var labelledSeries = [diagram.SeriesColors]diagram.Color{
	diagram.RGB(0x20, 0x68, 0xc0), diagram.RGB(0xbb, 0x4d, 0x10), diagram.RGB(0x00, 0x80, 0x69), diagram.RGB(0x99, 0x67, 0x00),
	diagram.RGB(0xb7, 0x36, 0x70), diagram.RGB(0x2b, 0x79, 0x15), diagram.RGB(0x6a, 0x4c, 0xe2), diagram.RGB(0xc5, 0x32, 0x40),
	diagram.RGB(0x60, 0x6c, 0x80),
}

func colorsOf(s diagram.Scene, boxes placedBoxes) Colors {
	t := s.Theme
	colors := Colors{
		Background:      cmp.Or(t.Background, diagram.RGB(0xff, 0xff, 0xff)),
		NodeFill:        cmp.Or(t.NodeFill, diagram.RGB(0xf4, 0xf6, 0xfb)),
		NodeStroke:      cmp.Or(t.NodeStroke, diagram.RGB(0x4a, 0x5a, 0x7a)),
		ContainerFill:   cmp.Or(t.ContainerFill, diagram.RGB(0xfb, 0xfb, 0xfd)),
		ContainerStroke: cmp.Or(t.ContainerStroke, diagram.RGB(0xb4, 0xbd, 0xcf)),
		HeaderFill:      cmp.Or(t.HeaderFill, diagram.RGB(0xe2, 0xe8, 0xf4)),
		RowFill:         cmp.Or(t.RowFill, diagram.RGB(0xff, 0xff, 0xff)),
		NoteFill:        cmp.Or(t.NoteFill, diagram.RGB(0xff, 0xf8, 0xdc)),
		LineColor:       cmp.Or(t.Line, diagram.RGB(0x4a, 0x5a, 0x7a)),
		TextColor:       cmp.Or(t.Text, dark),
		MutedText:       cmp.Or(t.MutedText, diagram.RGB(0x55, 0x60, 0x75)),
	}
	defaults := seriesDefaults
	for _, text := range s.Texts {
		if text.Owner == "" || text.Style.Text != (diagram.Color{}) || ownerOf(text).line {
			continue
		}
		i := boxes.around(text.Owner, Place(text.Rect))
		if i < 0 {
			continue
		}
		b := s.Boxes[i]
		series, ok := b.Style.SeriesColor()
		if !ok || b.Transparency != 0 || boxFill(b).Theme != Series[series] {
			continue
		}
		if b.Shape == diagram.AreaLabel {
			defaults = labelledSeries
			break
		}
		if series == 0 {
			defaults[0] = labelledSeries[0]
		}
	}
	for i, name := range Series {
		colors[name] = cmp.Or(t.Series[i], defaults[i])
	}
	for _, b := range s.Boxes {
		colors.addTint(b.Style)
	}
	for _, a := range s.Areas {
		colors.addTint(a.Style)
	}
	return colors
}

func (c Colors) addTint(style diagram.Style) {
	if i, ok := style.SeriesColor(); ok && style.Tint && c[tints[i]] == (diagram.Color{}) {
		c[tints[i]] = c.over(theme(Background), Paint{Theme: Series[i], Transparency: 83}).Fixed
	}
}

// None reports whether p paints nothing.
func (p Paint) None() bool {
	_, _, _, fixed := p.Fixed.RGB()
	return p.Theme == "" && !fixed
}

// or returns the paint of c, or p when c leaves the colour to the theme.
func (p Paint) or(c diagram.Color) Paint {
	if _, _, _, ok := c.RGB(); ok {
		return Paint{Fixed: c}
	}
	return p
}

// fillOf returns the paint of an element that has the named colour without a style.
func fillOf(name Name, s diagram.Style) Paint {
	if i, ok := s.SeriesColor(); ok && s.Tint {
		return theme(tints[i]).or(s.Fill)
	}
	return styled(name, s, s.Fill)
}

// strokeOf is fillOf for a line.
func strokeOf(name Name, s diagram.Style) Paint { return styled(name, s, s.Stroke) }

func styled(name Name, s diagram.Style, own diagram.Color) Paint {
	if i, ok := s.SeriesColor(); ok {
		name = Series[i]
	}
	return theme(name).or(own)
}

// Color returns the colour with which p is drawn.
func (p Paint) Color(c Colors) diagram.Color { return cmp.Or(p.Fixed, c[p.Theme]) }

// Mark is one filled and stroked outline. A rectangle has Rect set and no path.
type Mark struct {
	Path   Path
	Rect   *diagram.Rect
	Fill   Paint
	Stroke Paint
	Width  float64
	Dash   []float64
}

// Line is one line of text. X and Baseline are its start.
type Line struct {
	Text        string
	X, Baseline float64
	Width       fixed.Int26_6
	Size        int
	Weight      typeface.Weight
	Paint       Paint
}

// Element is all that belongs to one ID.
type Element struct {
	ID    string
	Marks []Mark
	Texts []Line
}

// Picture is a scene ready to be written, with the margin around it.
type Picture struct {
	Size     diagram.Size
	Colors   Colors
	Elements []Element
}

// Drawing keeps the scene and the fonts that determined its geometry with the finished picture.
type Drawing struct {
	Scene   diagram.Scene
	Face    *typeface.Typeface
	Picture Picture
}

// Arrange prepares one image for SVG or PNG with the same fonts for measurement and drawing.
func Arrange(ctx context.Context, d diagram.Diagram, fonts [][]byte, layout diagram.Options) (Drawing, error) {
	face, err := typeface.Load(fonts)
	if err != nil {
		return Drawing{}, err
	}
	scene, err := d.Arrange(ctx, Medium(face), layout)
	if err != nil {
		return Drawing{}, err
	}
	return Drawing{Scene: scene, Face: face, Picture: Draw(scene, face)}, nil
}

// Defects returns a *diagram.DefectsError with the defects of the scene, or nil when there are none.
func (d Drawing) Defects() error {
	if len(d.Scene.Defects) == 0 {
		return nil
	}
	return &diagram.DefectsError{Defects: d.Scene.Defects}
}

// Medium describes an image to the arrangement of a diagram.
func Medium(t *typeface.Typeface) diagram.Medium {
	return diagram.Medium{
		IconSize:   18,
		MarkerSize: func(m diagram.Marker) diagram.Size { return markerSizes[m] },
		Slants:     slants,
		Measure: func(text string, role diagram.TextRole) diagram.Size {
			style := typeface.StyleOf(role)
			return diagram.Size{Width: t.Width(text, style).Ceil(), Height: style.Line}
		},
		Gap:     Gap,
		Padding: diagram.Size{Width: 16, Height: 10},
	}
}

// Draw gives every element of a scene its outlines, in the order in which they cover each other.
func Draw(s diagram.Scene, t *typeface.Typeface) Picture {
	boxes := placeBoxes(s.Boxes)
	p := Picture{Size: diagram.Size{Width: s.Size.Width + 2*Margin, Height: s.Size.Height + 2*Margin}, Colors: colorsOf(s, boxes)}
	inside := make([][]Line, len(s.Boxes))
	others := map[owner][]Line{}
	covers := map[string][]Mark{}
	p.Colors.resolveTexts(s, boxes, func(text diagram.Text, box int, under []Paint, _ written, paint Paint) {
		holder := ownerOf(text)
		written := textLines(text, t, paint)
		if box >= 0 {
			inside[box] = append(inside[box], written...)
		} else {
			others[holder] = append(others[holder], written...)
		}
		if holder.line {
			covers[text.Owner] = append(covers[text.Owner], cover(under, Place(text.Rect))...)
		}
	})
	take := func(from owner) []Line {
		found := others[from]
		delete(others, from)
		return found
	}
	elements := make([]placedElement, 0, len(s.Areas)+len(s.Boxes)+len(s.Lines))
	var labelled []placedElement
	for _, a := range s.Areas {
		elements = append(elements, placedElement{a.Layer, Element{ID: a.ID, Marks: []Mark{areaMark(a)}}})
	}
	for i, b := range boxes.placed {
		e := Element{ID: b.ID, Marks: boxMarks(b), Texts: inside[i]}
		elements = append(elements, placedElement{b.Layer, e})
	}
	for _, l := range s.Lines {
		e := Element{ID: l.ID, Marks: lineMarks(l, boxes)}
		if l.ID != "" {
			e.Marks = append(e.Marks, covers[l.ID]...)
			e.Texts = take(owner{l.ID, true})
		}
		if len(e.Texts) > 0 {
			labelled = append(labelled, placedElement{l.Layer, e})
			continue
		}
		elements = append(elements, placedElement{l.Layer, e})
	}
	elements = append(elements, labelled...)
	slices.SortStableFunc(elements, func(a, b placedElement) int { return cmp.Compare(a.layer, b.layer) })
	p.Elements = slices.Grow(p.Elements, len(elements))
	for _, e := range elements {
		p.Elements = append(p.Elements, e.Element)
	}
	for _, text := range s.Texts {
		if rest := take(ownerOf(text)); len(rest) > 0 {
			p.Elements = append(p.Elements, Element{ID: text.Owner, Texts: rest})
		}
	}
	return p
}

// owner tells a line from a box, because the two can have the same ID.
type owner struct {
	id   string
	line bool
}

func ownerOf(t diagram.Text) owner {
	line := t.Role == diagram.EdgeText || t.Role == diagram.MessageText || t.Role == diagram.NumberText
	return owner{t.Owner, line}
}

type placedElement struct {
	layer int
	Element
}

// placedBoxes finds boxes by their ID, which several can have, as in a sequence diagram.
type placedBoxes struct {
	placed []diagram.Box
	last   map[string]int
	before []int // the previous box with the same ID, or -1
}

func placeBoxes(boxes []diagram.Box) placedBoxes {
	p := placedBoxes{slices.Clone(boxes), make(map[string]int, len(boxes)), make([]int, len(boxes))}
	for i := range p.placed {
		b := &p.placed[i]
		b.Rect = Place(b.Rect)
		p.before[i] = -1
		if other, found := p.last[b.ID]; found {
			p.before[i] = other
		}
		p.last[b.ID] = i
	}
	return p
}

// around returns the index of the box with an ID that has the middle of a rectangle, or -1.
func (p placedBoxes) around(id string, r diagram.Rect) int {
	i, found := p.last[id]
	if !found {
		return -1
	}
	for i >= 0 && !hasMiddle(p.placed[i].Rect, r) {
		i = p.before[i]
	}
	return i
}

func sheerCircle(b diagram.Box) bool { return b.Shape == diagram.Circle && b.Transparency > 0 }

// ground returns what is behind a rectangle, which is the fill of the last solid box around it, and one transparent paint
// for all boxes over that one. A circle is behind it when it holds the middle.
func (c Colors) ground(boxes []diagram.Box, r diagram.Rect) []Paint {
	nothing := Paint{Transparency: 100}
	solid, sheer := theme(Background), nothing
	for _, b := range boxes {
		switch fill := boxFill(b); {
		case b.Shape == diagram.Circle && !inCircle(b.Rect, r), b.Shape != diagram.Circle && !holds(b.Rect, r):
		case fill.Transparency == 0:
			solid, sheer = fill, nothing
		default:
			sheer = c.over(sheer, fill)
		}
	}
	if sheer.Transparency == 100 {
		return []Paint{solid}
	}
	return []Paint{solid, sheer}
}

// cover hides what the text of a line is above. A text at the border of a container has one ground, because it has one
// colour.
func cover(ground []Paint, r diagram.Rect) []Mark {
	r.X, r.Width = r.X-3, r.Width+6
	marks := make([]Mark, len(ground))
	for i, paint := range ground {
		marks[i] = Mark{Path: roundedRect(r, 3), Fill: paint}
	}
	return marks
}

func holds(around, r diagram.Rect) bool {
	return around.X <= r.X && r.X+r.Width <= around.X+around.Width && around.Y <= r.Y && r.Y+r.Height <= around.Y+around.Height
}

func inCircle(around, r diagram.Rect) bool {
	from := centre(r).minus(centre(around))
	return math.Hypot(from.X/float64(around.Width), from.Y/float64(around.Height)) <= 0.5
}

func hasMiddle(around, r diagram.Rect) bool {
	x, y := r.X+r.Width/2, r.Y+r.Height/2
	return around.X <= x && x <= around.X+around.Width && around.Y <= y && y <= around.Y+around.Height
}

// Place returns where a rectangle of a scene is in the picture of that scene.
func Place(r diagram.Rect) diagram.Rect {
	r.X += Margin
	r.Y += Margin
	return r
}

func textLines(text diagram.Text, t *typeface.Typeface, paint Paint) []Line {
	style := typeface.StyleOf(text.Role)
	r := Place(text.Rect)
	var written []Line
	for i, content := range text.Lines {
		width := t.Width(content, style)
		x := float64(r.X)
		if text.Role != diagram.MemberText {
			x += (float64(r.Width) - float64(width)/64) / 2
		}
		written = append(written, Line{
			Text: content, X: x, Width: width, Size: style.Size, Weight: style.Weight, Paint: paint,
			Baseline: float64(r.Y+i*style.Line) + float64(style.Line)/2 + 0.35*float64(style.Size),
		})
	}
	return written
}

func placePoint(p diagram.Point) Point { return Point{float64(p.X + Margin), float64(p.Y + Margin)} }

func areaMark(a diagram.Area) Mark {
	path := Path{{MoveTo, []Point{placePoint(a.Start)}}}
	for _, e := range a.Edges {
		switch e.Bend {
		case diagram.Straight:
			path = append(path, Segment{LineTo, []Point{placePoint(e.To)}})
		case diagram.Clockwise:
			path = path.arc(placePoint(e.Centre), placePoint(e.To))
		case diagram.Wave:
			path = path.wave(placePoint(e.To))
		}
	}
	path = append(path, Segment{Verb: Close})
	mark := Mark{Path: path, Width: 2, Fill: fillOf(NodeFill, a.Style)}
	switch a.Finish {
	case diagram.Stroked:
		mark.Stroke = strokeOf(NodeStroke, a.Style)
		mark.Width, mark.Dash = pen(mark.Width, nil, a.Style)
	case diagram.Gapped:
		mark.Stroke = theme(Background)
	case diagram.Sheer:
		mark.Fill.Transparency = 60
	case diagram.Wash:
		mark.Fill.Transparency = diagram.WashTransparency
	case diagram.Hollow:
		mark.Fill, mark.Stroke, mark.Width = Paint{}, strokeOf(ContainerStroke, a.Style), 1
	}
	return mark
}

func boxMarks(b diagram.Box) []Mark {
	marks := shapeMarks(b)
	for i := range marks {
		if m := &marks[i]; !m.Stroke.None() {
			m.Width, m.Dash = pen(m.Width, m.Dash, b.Style)
			if m.Rect != nil && len(m.Dash) > 0 {
				m.Path, m.Rect = rectangle(edges(*m.Rect)), nil
			}
		}
	}
	if b.Icon != nil {
		marks = append(marks, iconMarks(b)...)
	}
	return marks
}

const thickWidth = 3.5

var dashes = map[diagram.Dash][]float64{diagram.ShortDash: {3, 3}, diagram.LongDash: {8, 4}}

// pen returns the width and the pattern of a line, which a style can replace.
func pen(width float64, dash []float64, s diagram.Style) (float64, []float64) {
	switch s.Weight {
	case diagram.ThinWeight:
		width = 1
	case diagram.NormalWeight:
		width = lineWidth
	case diagram.ThickWeight:
		width = thickWidth
	}
	if s.Dash != 0 {
		dash = dashes[s.Dash]
	}
	return width, dash
}

func shapeMarks(b diagram.Box) []Mark {
	if len(b.Bands) > 0 {
		return table(b)
	}
	r := b.Rect
	x0, y0, x1, y1 := edges(r)
	w, h := x1-x0, y1-y0
	fill, stroke := boxFill(b), strokeOf(NodeStroke, b.Style)
	shape := func(p Path) []Mark { return []Mark{{Path: p, Fill: fill, Stroke: stroke, Width: lineWidth}} }
	switch b.Shape {
	case diagram.AreaLabel:
		return nil
	case diagram.Rounded:
		return shape(roundedRect(r, min(8, h/2, w/2)))
	case diagram.Stadium:
		return shape(roundedRect(r, min(h, w)/2))
	case diagram.Subroutine:
		in := inset
		return append([]Mark{{Rect: &r, Fill: fill, Stroke: stroke, Width: lineWidth}},
			Mark{Path: polyline(Point{x0 + in, y0}, Point{x0 + in, y1}), Stroke: stroke, Width: lineWidth},
			Mark{Path: polyline(Point{x1 - in, y0}, Point{x1 - in, y1}), Stroke: stroke, Width: lineWidth})
	case diagram.Cylinder:
		return cylinder(r, fill, stroke)
	case diagram.Circle:
		return shape(ellipse(centre(r), w/2, h/2))
	case diagram.Diamond:
		c := centre(r)
		return shape(polygon(Point{c.X, y0}, Point{x1, c.Y}, Point{c.X, y1}, Point{x0, c.Y}))
	case diagram.Hexagon:
		s := h / 4
		return shape(polygon(Point{x0 + s, y0}, Point{x1 - s, y0}, Point{x1, y0 + h/2}, Point{x1 - s, y1}, Point{x0 + s, y1}, Point{x0, y0 + h/2}))
	case diagram.Parallelogram:
		s := h / 4
		return shape(polygon(Point{x0 + s, y0}, Point{x1, y0}, Point{x1 - s, y1}, Point{x0, y1}))
	case diagram.Note, diagram.Tab, diagram.Container:
		return []Mark{{Rect: &r, Fill: fill, Stroke: strokeOf(ContainerStroke, b.Style), Width: 1}}
	case diagram.Bar:
		return []Mark{{Rect: &r, Fill: fillOf(NodeStroke, b.Style)}}
	case diagram.Activation:
		return []Mark{{Rect: &r, Fill: fill, Stroke: stroke, Width: 1}}
	case diagram.StartDot:
		return []Mark{{Path: ellipse(centre(r), w/2, h/2), Fill: fillOf(NodeStroke, b.Style), Stroke: Paint{Fixed: b.Style.Stroke}, Width: lineWidth}}
	case diagram.EndDot:
		return []Mark{
			{Path: ellipse(centre(r), w/2-1, h/2-1), Fill: theme(Background), Stroke: stroke, Width: lineWidth},
			{Path: ellipse(centre(r), w/4, h/4), Fill: stroke},
		}
	}
	if f, ok := figureOf(b.Shape, r); ok {
		return f.marks(fill, stroke)
	}
	return []Mark{{Rect: &r, Fill: fill, Stroke: stroke, Width: lineWidth}}
}

func boxFill(b diagram.Box) Paint {
	name := NodeFill
	switch {
	case len(b.Bands) > 0:
		name = RowFill
	case b.Shape == diagram.Note:
		name = NoteFill
	case b.Shape == diagram.Container:
		name = ContainerFill
	case slices.Contains(bare, b.Shape):
		return Paint{Fixed: b.Style.Fill}
	}
	fill := fillOf(name, b.Style)
	fill.Transparency = b.Transparency
	return fill
}

func bandFill(b diagram.Box, band diagram.Band) Paint {
	name := NodeFill
	if band.Kind == diagram.HeaderBand {
		name = HeaderFill
	}
	return fillOf(name, b.Style)
}

// table draws the border last, so that no fill covers it. A fill of the caller covers the whole table, because the
// colour of its text was chosen for that fill.
func table(b diagram.Box) []Mark {
	r, stroke := b.Rect, strokeOf(NodeStroke, b.Style)
	filled := boxFill(b) != theme(RowFill)
	marks := []Mark{{Rect: &r, Fill: boxFill(b)}}
	for _, band := range b.Bands {
		if !filled {
			strip := diagram.Rect{X: r.X, Y: r.Y + band.Top, Width: r.Width, Height: min(band.Height, r.Height-band.Top)}
			marks = append(marks, Mark{Rect: &strip, Fill: bandFill(b, band)})
		}
		if below := band.Top + band.Height; band.Kind == diagram.HeaderBand && below < r.Height {
			x, y := float64(r.X), float64(r.Y+below)
			marks = append(marks, Mark{Path: polyline(Point{x, y}, Point{x + float64(r.Width), y}), Stroke: stroke, Width: 1})
		}
	}
	return append(marks, Mark{Rect: &r, Stroke: stroke, Width: lineWidth})
}

func capHeight(h float64) float64 { return min(8, h/4) }

func cylinder(r diagram.Rect, fill, stroke Paint) []Mark {
	x0, y0, x1, y1 := edges(r)
	ry := capHeight(y1 - y0)
	k, c := (x1-x0)/2*(1-quarterCircleControl), ry*(1-quarterCircleControl)
	body := Path{
		{MoveTo, []Point{{x0, y0 + ry}}},
		{CurveTo, []Point{{x0, y0 + c}, {x0 + k, y0}, {(x0 + x1) / 2, y0}}},
		{CurveTo, []Point{{x1 - k, y0}, {x1, y0 + c}, {x1, y0 + ry}}},
		{LineTo, []Point{{x1, y1 - ry}}},
		{CurveTo, []Point{{x1, y1 - c}, {x1 - k, y1}, {(x0 + x1) / 2, y1}}},
		{CurveTo, []Point{{x0 + k, y1}, {x0, y1 - c}, {x0, y1 - ry}}},
		{Verb: Close},
	}
	lid := Path{
		{MoveTo, []Point{{x0, y0 + ry}}},
		{CurveTo, []Point{{x0, y0 + 2*ry - c}, {x0 + k, y0 + 2*ry}, {(x0 + x1) / 2, y0 + 2*ry}}},
		{CurveTo, []Point{{x1 - k, y0 + 2*ry}, {x1, y0 + 2*ry - c}, {x1, y0 + ry}}},
	}
	return []Mark{
		{Path: body, Fill: fill, Stroke: stroke, Width: lineWidth},
		{Path: lid, Stroke: stroke, Width: lineWidth},
	}
}

// slants reports whether the outline of a shape leaves its rectangle at p, a point on that rectangle.
func slants(s diagram.Shape, size diagram.Size, p diagram.Point) bool {
	b := diagram.Box{Shape: s, Rect: diagram.Rect{Width: size.Width, Height: size.Height}}
	if s == diagram.C4Person {
		card, head, corner := personParts(b.Rect)
		switch p.Y {
		case 0:
			return 2*p.X != size.Width
		case size.Height:
			return float64(min(p.X, size.Width-p.X)) < corner
		}
		if float64(size.Width) == 2*head && float64(p.Y) == head {
			return false
		}
		return float64(min(p.Y-card.Y, size.Height-p.Y)) < corner
	}
	return reach(b, Point{float64(p.X), float64(p.Y)}) != 0
}

// reach returns the length to add to a line that ends at p on the rectangle of a box, so that it touches the shape.
func reach(b diagram.Box, p Point) float64 {
	x0, y0, x1, y1 := edges(b.Rect)
	w, h := x1-x0, y1-y0
	onSide := p.X == x0 || p.X == x1
	half, deep, off := w/2, h/2, math.Abs(p.X-(x0+x1)/2)
	if onSide {
		half, deep, off = h/2, w/2, math.Abs(p.Y-(y0+y1)/2)
	}
	part := min(1, off/half)
	switch b.Shape {
	case diagram.Rectangle, diagram.Rounded, diagram.Subroutine:
		return 0
	case diagram.Diamond:
		return deep * part
	case diagram.Circle, diagram.StartDot, diagram.EndDot:
		return deep * (1 - math.Sqrt(1-part*part))
	case diagram.Stadium:
		radius := min(w, h) / 2
		if over := off - (half - radius); over > 0 {
			return radius - math.Sqrt(max(0, radius*radius-over*over))
		}
	case diagram.Hexagon:
		if onSide {
			return h / 4 * part
		}
		if over := off - (w/2 - h/4); over > 0 {
			return over * 2
		}
	case diagram.Parallelogram:
		switch {
		case p.X == x0:
			return h / 4 * (y1 - p.Y) / h
		case p.X == x1:
			return h / 4 * (p.Y - y0) / h
		case p.Y == y0:
			return max(0, x0+h/4-p.X) * 4
		default:
			return max(0, p.X-(x1-h/4)) * 4
		}
	case diagram.Cylinder:
		lid := capHeight(h)
		if !onSide {
			return lid * (1 - math.Sqrt(1-part*part))
		}
		if over := (off - (h/2 - lid)) / lid; over > 0 {
			return w / 2 * (1 - math.Sqrt(1-over*over))
		}
	default:
		if f, ok := figureOf(b.Shape, b.Rect); ok {
			switch {
			case p.X == x0:
				return f.depth(p, Point{1, 0})
			case p.X == x1:
				return f.depth(p, Point{-1, 0})
			case p.Y == y0:
				return f.depth(p, Point{0, 1})
			}
			return f.depth(p, Point{0, -1})
		}
	}
	return 0
}

func lineMarks(l diagram.Line, boxes placedBoxes) []Mark {
	points := make([]Point, len(l.Points))
	for i, p := range l.Points {
		points[i] = placePoint(p)
	}
	last := len(points) - 1
	color, width := LineColor, lineWidth
	if l.Stroke == diagram.Thick {
		width = thickWidth
	}
	switch l.Role {
	case diagram.DividerLine:
		width = 1
	case diagram.GuideLine:
		color, width = ContainerStroke, 1
	}
	stroke := strokeOf(color, l.Style)
	unit := func(from, to Point) Point {
		d := to.minus(from)
		if d.length() == 0 {
			return Point{1, 0}
		}
		return d.times(1 / d.length())
	}
	atTail, atHead := unit(points[1], points[0]), unit(points[last-1], points[last])
	touched := func(id string, p diagram.Point) int {
		if l.ID == "" {
			return -1
		}
		return boxes.around(id, Place(diagram.Rect{X: p.X, Y: p.Y}))
	}
	if i := touched(l.From, l.Points[0]); i >= 0 {
		points[0] = points[0].along(atTail, reach(boxes.placed[i], points[0]))
	}
	if i := touched(l.To, l.Points[last]); i >= 0 {
		points[last] = points[last].along(atHead, reach(boxes.placed[i], points[last]))
	}
	sign := strokeOf(LineColor, l.Style)
	tail, cutTail := markerMarks(l.Tail, points[0], atTail, sign)
	head, cutHead := markerMarks(l.Head, points[last], atHead, sign)
	points[0] = points[0].along(atTail, -cutTail)
	points[last] = points[last].along(atHead, -cutHead)

	m := Mark{Stroke: stroke, Width: width}
	if l.Cubic {
		m.Path = Path{{MoveTo, points[:1]}, {CurveTo, points[1:]}}
	} else {
		m.Path = rounded(points, 6)
	}
	switch l.Stroke {
	case diagram.Dotted:
		m.Dash = dashes[diagram.ShortDash]
	case diagram.Dashed:
		m.Dash = dashes[diagram.LongDash]
	}
	m.Width, m.Dash = pen(m.Width, m.Dash, l.Style)
	return append(append([]Mark{m}, tail...), head...)
}

func rounded(points []Point, radius float64) Path {
	path := Path{{MoveTo, points[:1]}}
	for i := 1; i < len(points)-1; i++ {
		before, after := points[i-1].minus(points[i]), points[i+1].minus(points[i])
		r := min(radius, before.length()/2, after.length()/2)
		if r == 0 {
			continue
		}
		in, out := before.times(r/before.length()), after.times(r/after.length())
		path = append(path,
			Segment{LineTo, []Point{points[i].add(in)}},
			Segment{CurveTo, []Point{points[i].along(in, 1-quarterCircleControl), points[i].along(out, 1-quarterCircleControl), points[i].add(out)}})
	}
	return append(path, Segment{LineTo, points[len(points)-1:]})
}

// markerSizes holds the room that the marks of a marker take across the line and along it.
var markerSizes = map[diagram.Marker]diagram.Size{
	diagram.ArrowMarker:         {Width: 9, Height: 9},
	diagram.CircleMarker:        {Width: 10, Height: 10},
	diagram.CrossMarker:         {Width: 10, Height: 12},
	diagram.TriangleMarker:      {Width: 16, Height: 14},
	diagram.FilledDiamondMarker: {Width: 12, Height: 16},
	diagram.OpenDiamondMarker:   {Width: 12, Height: 17},
	diagram.OneMarker:           {Width: 14, Height: 11},
	diagram.ZeroOrOneMarker:     {Width: 14, Height: 19},
	diagram.OneOrMoreMarker:     {Width: 14, Height: 14},
	diagram.ZeroOrMoreMarker:    {Width: 14, Height: 19},
	diagram.OpenArrowMarker:     {Width: 12, Height: 10},
}

// markerMarks also returns the length to cut from the line, so that it does not show through the marker.
func markerMarks(m diagram.Marker, tip, d Point, stroke Paint) ([]Mark, float64) {
	across := Point{-d.Y, d.X}
	at := func(back, side float64) Point { return tip.along(d, -back).along(across, side) }
	open := func(p Path) Mark { return Mark{Path: p, Stroke: stroke, Width: lineWidth} }
	hollow := func(p Path) Mark {
		return Mark{Path: p, Fill: theme(Background), Stroke: stroke, Width: lineWidth}
	}
	bar := func(back float64) Mark { return open(polyline(at(back, -6), at(back, 6))) }
	foot := []Mark{open(polyline(at(0, -6), at(10, 0), at(0, 6)))}
	switch m {
	case diagram.ArrowMarker:
		return []Mark{{Path: polygon(at(0, 0), at(9, 4.5), at(9, -4.5)), Fill: stroke}}, 8
	case diagram.CircleMarker:
		return []Mark{hollow(ellipse(at(5, 0), 4, 4))}, 9
	case diagram.CrossMarker:
		return []Mark{open(polyline(at(3, -4), at(11, 4))), open(polyline(at(3, 4), at(11, -4)))}, 0
	case diagram.TriangleMarker:
		return []Mark{hollow(polygon(at(1, 0), at(13, 7), at(13, -7)))}, 13
	case diagram.FilledDiamondMarker:
		return []Mark{{Path: polygon(at(0, 0), at(8, 5), at(16, 0), at(8, -5)), Fill: stroke}}, 15
	case diagram.OpenDiamondMarker:
		return []Mark{hollow(polygon(at(1, 0), at(8.5, 5), at(16, 0), at(8.5, -5)))}, 16
	case diagram.OneMarker:
		return []Mark{bar(6), bar(10)}, 0
	case diagram.ZeroOrOneMarker:
		return []Mark{bar(6), hollow(ellipse(at(14, 0), 4, 4))}, 0
	case diagram.OneOrMoreMarker:
		return append(foot, bar(13)), 0
	case diagram.ZeroOrMoreMarker:
		return append(foot, hollow(ellipse(at(14, 0), 4, 4))), 0
	case diagram.OpenArrowMarker:
		return []Mark{open(polyline(at(9, 5), at(1, 0), at(9, -5)))}, 1
	}
	return nil, 0
}
