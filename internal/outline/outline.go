// Package outline turns a scene into curves and texts with colours, once for SVG and PNG, so that both show the
// same picture. An output can replace the colours of the theme.
package outline

import (
	"cmp"
	"fmt"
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

// Paint is a colour of the theme by name, a fixed colour, or nothing.
type Paint struct {
	Theme Name
	Fixed diagram.Color
}

// Theme holds the built-in value of each colour of the theme.
var Theme = map[Name]diagram.Color{
	Background:      diagram.RGB(0xff, 0xff, 0xff),
	NodeFill:        diagram.RGB(0xf4, 0xf6, 0xfb),
	NodeStroke:      diagram.RGB(0x4a, 0x5a, 0x7a),
	ContainerFill:   diagram.RGB(0xfb, 0xfb, 0xfd),
	ContainerStroke: diagram.RGB(0xb4, 0xbd, 0xcf),
	HeaderFill:      diagram.RGB(0xe2, 0xe8, 0xf4),
	RowFill:         diagram.RGB(0xff, 0xff, 0xff),
	NoteFill:        diagram.RGB(0xff, 0xf8, 0xdc),
	LineColor:       diagram.RGB(0x4a, 0x5a, 0x7a),
	TextColor:       diagram.RGB(0x1c, 0x23, 0x33),
	MutedText:       diagram.RGB(0x55, 0x60, 0x75),
}

func theme(name Name) Paint { return Paint{Theme: name} }

// None reports whether p paints nothing.
func (p Paint) None() bool {
	_, _, _, fixed := p.Fixed.RGB()
	return p.Theme == "" && !fixed
}

// or returns the fixed colour c, or p when c is that of the theme.
func (p Paint) or(c diagram.Color) Paint {
	if _, _, _, ok := c.RGB(); ok {
		return Paint{Fixed: c}
	}
	return p
}

// Color returns the colour with which p is drawn. A colour that theme sets replaces the built-in one of that name.
func (p Paint) Color(theme map[Name]diagram.Color) diagram.Color {
	if p.Theme == "" {
		return p.Fixed
	}
	return cmp.Or(theme[p.Theme], Theme[p.Theme])
}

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
	Elements []Element
}

// Medium describes an image to the arrangement of a diagram.
func Medium(t *typeface.Typeface) diagram.Medium {
	return diagram.Medium{
		MarkerSize: func(m diagram.Marker) diagram.Size { return markerSizes[m] },
		Slants:     slants,
		Measure: func(text string, role diagram.TextRole) diagram.Size {
			style := typeface.StyleOf(role)
			width, err := t.Width(text, style)
			if err != nil {
				return diagram.Size{Height: style.Line}
			}
			return diagram.Size{Width: width.Ceil(), Height: style.Line}
		},
		Gap:     Gap,
		Padding: diagram.Size{Width: 16, Height: 10},
	}
}

// Draw gives every element of a scene its outlines, in the order in which they cover each other.
func Draw(s diagram.Scene, t *typeface.Typeface) (Picture, error) {
	p := Picture{Size: diagram.Size{Width: s.Size.Width + 2*Margin, Height: s.Size.Height + 2*Margin}}
	boxes := make(map[string]diagram.Box, len(s.Boxes))
	texts := map[string][]placedText{}
	covers := map[string][]Mark{}
	isLine := map[string]bool{}
	for _, l := range s.Lines {
		isLine[l.ID] = true
	}
	for _, text := range s.Texts {
		found, err := textLines(text, t)
		if err != nil {
			return Picture{}, err
		}
		texts[text.Owner] = append(texts[text.Owner], placedText{Place(text.Rect), found})
		if text.Role == diagram.EdgeText && isLine[text.Owner] {
			r := Place(text.Rect)
			covers[text.Owner] = append(covers[text.Owner], Mark{
				Path: roundedRect(diagram.Rect{X: r.X - 3, Y: r.Y, Width: r.Width + 6, Height: r.Height}, 3), Fill: ground(s.Boxes, text.Rect),
			})
		}
	}
	take := func(id string) []Line {
		var found []Line
		for _, text := range texts[id] {
			found = append(found, text.lines...)
		}
		delete(texts, id)
		return found
	}
	// Two boxes with one ID, as in a sequence diagram, each take their own text.
	takeInside := func(b diagram.Box) []Line {
		var found []Line
		texts[b.ID] = slices.DeleteFunc(texts[b.ID], func(text placedText) bool {
			own := text.rect.Y >= b.Rect.Y && text.rect.Y+text.rect.Height <= b.Rect.Y+b.Rect.Height
			if own {
				found = append(found, text.lines...)
			}
			return own
		})
		return found
	}
	var above []Element
	for _, b := range s.Boxes {
		b.Rect = Place(b.Rect)
		boxes[b.ID] = b
		e := Element{ID: b.ID, Marks: append(boxMarks(b), bandMarks(b)...), Texts: takeInside(b)}
		if b.Shape == diagram.Container || b.Shape == diagram.Bar {
			p.Elements = append(p.Elements, e)
		} else {
			above = append(above, e)
		}
	}
	var labels []Element
	for _, l := range s.Lines {
		e := Element{ID: l.ID, Marks: lineMarks(l, boxes)}
		if l.From == "" && l.To == "" && l.Stroke == diagram.Solid {
			above = append(above, e)
			continue
		}
		if l.ID != "" {
			e.Marks = append(e.Marks, covers[l.ID]...)
			e.Texts = take(l.ID)
		}
		if len(e.Texts) > 0 {
			labels = append(labels, e)
		} else {
			p.Elements = append(p.Elements, e)
		}
	}
	p.Elements = append(p.Elements, labels...)
	p.Elements = append(p.Elements, above...)
	if title := take(""); len(title) > 0 {
		p.Elements = append(p.Elements, Element{Texts: title})
	}
	return p, nil
}

// ground returns the colour behind a rectangle, which is that of the smallest container around it.
func ground(boxes []diagram.Box, r diagram.Rect) Paint {
	paint, least := theme(Background), math.MaxInt
	for _, b := range boxes {
		in := b.Rect.X <= r.X && r.X+r.Width <= b.Rect.X+b.Rect.Width && b.Rect.Y <= r.Y && r.Y+r.Height <= b.Rect.Y+b.Rect.Height
		if area := b.Rect.Width * b.Rect.Height; b.Shape == diagram.Container && in && area <= least {
			paint, least = theme(ContainerFill).or(b.Style.Fill), area
		}
	}
	return paint
}

type placedText struct {
	rect  diagram.Rect
	lines []Line
}

// Place returns where a rectangle of a scene is in the picture of that scene.
func Place(r diagram.Rect) diagram.Rect {
	r.X += Margin
	r.Y += Margin
	return r
}

func textLines(text diagram.Text, t *typeface.Typeface) ([]Line, error) {
	style := typeface.StyleOf(text.Role)
	r := Place(text.Rect)
	paint := theme(TextColor)
	if text.Role == diagram.EdgeText || text.Role == diagram.MutedText {
		paint = theme(MutedText)
	}
	var written []Line
	for i, content := range text.Lines {
		width, err := t.Width(content, style)
		if err != nil {
			return nil, fmt.Errorf("measure text of %q: %w", text.Owner, err)
		}
		x := float64(r.X)
		if text.Role != diagram.MemberText {
			x += (float64(r.Width) - float64(width)/64) / 2
		}
		written = append(written, Line{
			Text: content, X: x, Width: width, Size: style.Size, Weight: style.Weight, Paint: paint.or(text.Style.Text),
			Baseline: float64(r.Y+i*style.Line) + float64(style.Line)/2 + 0.35*float64(style.Size),
		})
	}
	return written, nil
}

func boxMarks(b diagram.Box) []Mark {
	r := b.Rect
	x0, y0, x1, y1 := edges(r)
	w, h := x1-x0, y1-y0
	fill, stroke := theme(NodeFill).or(b.Style.Fill), theme(NodeStroke).or(b.Style.Stroke)
	shape := func(p Path) []Mark { return []Mark{{Path: p, Fill: fill, Stroke: stroke, Width: lineWidth}} }
	switch b.Shape {
	case diagram.Rounded:
		return shape(roundedRect(r, min(8, h/2, w/2)))
	case diagram.Stadium:
		return shape(roundedRect(r, min(h, w)/2))
	case diagram.Subroutine:
		in := subroutineInset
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
	case diagram.Note:
		return []Mark{{Rect: &r, Fill: theme(NoteFill).or(b.Style.Fill), Stroke: theme(ContainerStroke).or(b.Style.Stroke), Width: 1}}
	case diagram.Container:
		m := Mark{Rect: &r, Fill: theme(ContainerFill).or(b.Style.Fill), Stroke: theme(ContainerStroke).or(b.Style.Stroke), Width: 1}
		return []Mark{m}
	case diagram.Bar:
		return []Mark{{Rect: &r, Fill: theme(NodeStroke).or(b.Style.Fill)}}
	case diagram.StartDot:
		return []Mark{{Path: ellipse(centre(r), w/2, h/2), Fill: theme(NodeStroke).or(b.Style.Fill)}}
	case diagram.EndDot:
		return []Mark{
			{Path: ellipse(centre(r), w/2-1, h/2-1), Fill: theme(Background), Stroke: stroke, Width: lineWidth},
			{Path: ellipse(centre(r), w/4, h/4), Fill: stroke},
		}
	}
	return []Mark{{Rect: &r, Fill: fill, Stroke: stroke, Width: lineWidth}}
}

// bandMarks draws a table inside the border of its box. A fill of the caller covers the whole table, because
// the colour of its text was chosen for that fill.
func bandMarks(b diagram.Box) []Mark {
	if len(b.Bands) == 0 {
		return nil
	}
	const inset = 1
	_, _, _, filled := b.Style.Fill.RGB()
	strip := func(top, height int, p Paint) Mark {
		return Mark{Rect: &diagram.Rect{X: b.Rect.X + inset, Y: b.Rect.Y + top, Width: b.Rect.Width - 2*inset, Height: height}, Fill: p}
	}
	var marks []Mark
	for _, band := range b.Bands {
		bottom := band.Top + band.Height
		switch band.Kind {
		case diagram.HeaderBand:
			if !filled {
				marks = append(marks,
					strip(inset, bottom-inset, theme(HeaderFill)),
					strip(bottom, b.Rect.Height-bottom-inset, theme(RowFill)))
			}
			y := float64(b.Rect.Y + bottom)
			marks = append(marks, Mark{
				Path:   polyline(Point{float64(b.Rect.X), y}, Point{float64(b.Rect.X + b.Rect.Width), y}),
				Stroke: theme(NodeStroke).or(b.Style.Stroke), Width: 1,
			})
		case diagram.StripeBand:
			if !filled {
				marks = append(marks, strip(band.Top, min(band.Height, b.Rect.Height-inset-band.Top), theme(NodeFill)))
			}
		}
	}
	return marks
}

const subroutineInset = 8.0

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
	}
	return 0
}

func lineMarks(l diagram.Line, boxes map[string]diagram.Box) []Mark {
	points := make([]Point, len(l.Points))
	for i, p := range l.Points {
		points[i] = Point{float64(p.X + Margin), float64(p.Y + Margin)}
	}
	last := len(points) - 1
	stroke := theme(LineColor).or(l.Style.Stroke)
	unit := func(from, to Point) Point {
		d := to.minus(from)
		if d.length() == 0 {
			return Point{1, 0}
		}
		return d.times(1 / d.length())
	}
	atTail, atHead := unit(points[1], points[0]), unit(points[last-1], points[last])
	if b, ok := boxes[l.From]; ok && l.ID != "" {
		points[0] = points[0].along(atTail, reach(b, points[0]))
	}
	if b, ok := boxes[l.To]; ok && l.ID != "" {
		points[last] = points[last].along(atHead, reach(b, points[last]))
	}
	tail, cutTail := markerMarks(l.Tail, points[0], atTail, stroke)
	head, cutHead := markerMarks(l.Head, points[last], atHead, stroke)
	points[0] = points[0].along(atTail, -cutTail)
	points[last] = points[last].along(atHead, -cutHead)

	m := Mark{Path: rounded(points, 6), Stroke: stroke, Width: lineWidth}
	switch l.Stroke {
	case diagram.Dotted:
		m.Dash = []float64{3, 3}
	case diagram.Dashed:
		m.Dash = []float64{8, 4}
	case diagram.Thick:
		m.Width = 3.5
	}
	if l.From == "" && l.To == "" {
		m.Width = 1
	}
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
	}
	return nil, 0
}
