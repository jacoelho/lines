package figure

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/validate"
)

// arranger prepares a figure for one medium, with one limit for the width of labels.
type arranger struct {
	f     *Figure
	m     diagram.Medium
	index map[string]graph.ItemIndex
	edges []Edge
	limit int // width of a line of a label, 0 for no limit
	turn  turning
	boxes []boxText
}

type turning int

const (
	asGiven     turning = iota
	allDownward         // containers too
)

// boxText is the content of a box after wrapping, relative to the corner of the box.
type boxText struct {
	icon     *diagram.Icon
	texts    []diagram.Text
	dividers []int // heights
	bands    []diagram.Band
	size     graph.Size
	parts    []diagram.Rect // of a symbol with its text below it: the symbol and the text, nil for any other box
}

// Arrange places the figure for a medium. When the natural drawing is wider than the medium, the boxes are placed
// closer together, then labels are wrapped, then the flow is turned. A figure that still does not fit keeps its
// natural size.
func (f *Figure) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	a, err := f.arranger(ctx, m, o)
	if err != nil {
		return diagram.Scene{}, err
	}
	p, texts := a.problem()
	d, naturalErr := layout.Arrange(ctx, p, o.Seeds)
	var natural diagram.Scene
	if naturalErr == nil {
		natural = a.scene(p, d, texts)
	}
	if m.MaxWidth <= 0 || naturalErr == nil && d.Size.Width <= m.MaxWidth {
		return natural, naturalErr
	}
	limits := append([]int{0}, lettering.Limits(a.labels(), a.width)...)
	turns := []turning{asGiven, allDownward}
	if f.runsDownward() {
		turns = turns[:1]
	}
	for _, a.turn = range turns {
		for _, a.limit = range limits {
			p, texts := a.problem()
			d, ok, err := layout.Fit(ctx, p, o.Seeds, m.MaxWidth)
			if err != nil {
				return diagram.Scene{}, err
			}
			if ok {
				return a.scene(p, d, texts), nil
			}
		}
	}
	return natural, naturalErr
}

// arranger checks the figure and the medium.
func (f *Figure) arranger(ctx context.Context, m diagram.Medium, o diagram.Options) (*arranger, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validate.Medium(m); err != nil {
		return nil, err
	}
	if m.Gap.Width < 2 || m.Gap.Height < 2 {
		return nil, &diagram.InvalidError{Reason: fmt.Sprintf("a medium with a gap of %d by %d leaves no room for lines between boxes", m.Gap.Width, m.Gap.Height)}
	}
	index, edges, err := f.check(o)
	if err != nil {
		return nil, err
	}
	return &arranger{f: f, m: m, index: index, edges: edges}, nil
}

// runsDownward reports whether turning the figure down would change nothing.
func (f *Figure) runsDownward() bool {
	return f.Direction == diagram.Down && !slices.ContainsFunc(f.Boxes, func(b Box) bool {
		return b.Turning == Turnable && b.Direction != diagram.Free && b.Direction != diagram.Down
	})
}

func (a *arranger) width(s string) int { return a.m.Measure(s, diagram.LabelText).Width }

func (a *arranger) labels() []string {
	var all []string
	for _, b := range a.f.Boxes {
		for _, s := range b.Sections {
			for _, r := range s {
				if len(r.Cells) == 1 {
					all = append(all, a.wrapRow(r)...)
				}
			}
		}
	}
	for _, e := range a.edges {
		for _, t := range e.Texts {
			all = append(all, t.Text)
		}
	}
	return all
}

func (a *arranger) wrap(text string) []string { return lettering.Wrap(text, a.limit, a.width) }

func (a *arranger) wrapRow(r Row) []string {
	if r.Letters == 0 {
		return a.wrap(r.Cells[0].Text)
	}
	limit := r.Letters * a.width("x")
	if a.limit > 0 {
		limit = min(limit, a.limit)
	}
	return lettering.Wrap(r.Cells[0].Text, limit, a.width)
}

func (a *arranger) measure(text []string, role diagram.TextRole) graph.Size {
	return graph.Size(lettering.Measure(a.m, text, role))
}

// rigid holds the shapes that look wrong when they are stretched.
var rigid = []diagram.Shape{
	diagram.Circle, diagram.Diamond, diagram.StartDot, diagram.EndDot, diagram.DoubleCircle, diagram.Triangle, diagram.FlippedTriangle,
	diagram.Hourglass, diagram.Bolt, diagram.CrossedCircle,
}

// problem returns the graph with the sizes of its boxes and texts, and the texts of each edge.
func (a *arranger) problem() (*graph.Problem, [][]diagram.Text) {
	p := &graph.Problem{Direction: a.direction(a.f.Direction), Gap: graph.Size(a.m.Gap)}
	a.boxes = make([]boxText, len(a.f.Boxes))
	for i, b := range a.f.Boxes {
		a.boxes[i] = a.content(b)
		p.Items = append(p.Items, a.item(b, a.boxes[i]))
	}
	texts := make([][]diagram.Text, len(a.edges))
	for i, e := range a.edges {
		l := graph.Link{ID: e.ID, From: a.index[e.From], To: a.index[e.To], Hidden: e.Hidden}
		l.FromDock = graph.Dock{Side: e.FromDock.Side, Beside: a.index[e.FromDock.Beside]}
		l.ToDock = graph.Dock{Side: e.ToDock.Side, Beside: a.index[e.ToDock.Beside]}
		if a.m.MarkerSize != nil && !e.Hidden {
			l.TailSize, l.HeadSize = graph.Size(a.m.MarkerSize(e.Tail)), graph.Size(a.m.MarkerSize(e.Head))
		}
		for _, t := range e.Texts {
			if t.Text == "" || e.Hidden {
				continue
			}
			wrapped := a.wrap(t.Text)
			l.Labels = append(l.Labels, graph.Tag{Size: a.measure(wrapped, diagram.EdgeText), At: t.At})
			texts[i] = append(texts[i], diagram.Text{Owner: e.ID, Lines: wrapped, Role: diagram.EdgeText, Style: e.Style})
		}
		if !e.Hidden && a.f.Boxes[l.From].Shape == diagram.Diamond {
			if p.Branches == nil {
				p.Branches = make(map[graph.ItemIndex][]graph.ItemIndex)
			}
			p.Branches[l.From] = append(p.Branches[l.From], l.To)
		}
		p.Links = append(p.Links, l)
	}
	return p, texts
}

func (a *arranger) item(b Box, content boxText) graph.Item {
	it := graph.Item{ID: b.ID, Parent: b.Parent, Kind: b.Kind, Parts: b.Parts, Open: b.Open}
	if b.Kind == graph.Leaf {
		it.Size = content.size
		it.LongSides = b.Shape == diagram.Bar
		it.Rigid = len(b.Sections) > 1 || slices.Contains(rigid, b.Shape) || content.parts != nil
		if content.parts != nil {
			it.Slants = content.misses
		} else if a.m.Slants != nil {
			it.Slants = func(s graph.Size, p graph.Point) bool { return a.m.Slants(b.Shape, diagram.Size(s), diagram.Point(p)) }
		}
		if lettering.InCells(a.m) {
			it.Rules = content.rules()
		}
	} else {
		it.Heading = content.size
		it.Direction = b.Direction
		if b.Turning == Turnable {
			it.Direction = a.direction(b.Direction)
		}
	}
	return it
}

func (a *arranger) direction(d diagram.Direction) diagram.Direction {
	if a.turn == allDownward {
		return diagram.Down
	}
	return d
}

// sign is the text that stands for the shape of a box where the medium cannot draw it.
func (a *arranger) sign(s diagram.Shape) string {
	if a.m.Sign == nil {
		return ""
	}
	return a.m.Sign(s)
}

// content returns the wrapped texts of a box with their positions, its dividers and the size that they need.
func (a *arranger) content(b Box) boxText {
	if len(b.Sections) == 0 {
		if a.sign(b.Shape) == "" {
			return boxText{size: a.symbolSize(b)}
		}
		b.Sections = Label("")
	}
	pad := graph.Size(a.m.Padding)
	if b.Kind != graph.Leaf {
		pad = graph.Size{}
	}
	rowPad := 0
	if b.Look == Table && !lettering.InCells(a.m) {
		rowPad = pad.Height / 2
	}
	rows := a.measureRows(b, pad)
	var t boxText
	y := t.placeRows(b, rows, pad, rowPad, lettering.InCells(a.m))
	last := len(b.Sections) - 1
	switch {
	case lettering.InCells(a.m):
		y += pad.Height
	case last > 0 && b.Look == Table:
	case last > 0 && len(b.Sections[last]) == 0:
		y += pad.Height / 2
	default:
		y += pad.Height
	}
	t.size = graph.Size{Width: rows.width + 2*pad.Width, Height: y}
	if b.Kind == graph.Leaf && !lettering.InCells(a.m) && last == 0 {
		t.grow(b, graph.Size{Width: rows.width, Height: y - 2*pad.Height}, pad, a.m.Gap.Height)
	}
	t.addIcon(b, a.m.IconSize, pad)
	return t
}

type measuredRow struct {
	text  []string
	size  graph.Size
	cells []graph.Size
}

type measuredRows struct {
	sections   [][]measuredRow
	columns    []int
	gap, width int
}

func (a *arranger) measureRows(b Box, pad graph.Size) measuredRows {
	rows := measuredRows{sections: make([][]measuredRow, len(b.Sections))}
	for i, section := range b.Sections {
		for k, r := range section {
			var l measuredRow
			if len(r.Cells) == 1 {
				l.text = a.wrapRow(r)
				if sign := a.sign(b.Shape); i == 0 && k == 0 && sign != "" {
					l.text[0] = strings.TrimSpace(sign + " " + l.text[0])
				}
				l.size = a.measure(l.text, r.Cells[0].Role)
				rows.width = max(rows.width, l.size.Width)
			} else {
				for n, c := range r.Cells {
					size := a.measure(c.lines(), c.Role)
					l.cells = append(l.cells, size)
					l.size.Height = max(l.size.Height, size.Height)
					if n == len(rows.columns) {
						rows.columns = append(rows.columns, 0)
					}
					rows.columns[n] = max(rows.columns[n], size.Width)
				}
			}
			rows.sections[i] = append(rows.sections[i], l)
		}
	}
	rows.gap = max(a.m.Measure("  ", diagram.MemberText).Width, pad.Width)
	inner := 0
	for i, width := range rows.columns {
		if i > 0 {
			inner += rows.gap
		}
		inner += width
	}
	rows.width = max(rows.width, inner)
	return rows
}

func (t *boxText) placeRows(b Box, rows measuredRows, pad graph.Size, rowPad int, inCells bool) int {
	y := pad.Height
	for i, section := range b.Sections {
		if i > 0 {
			y = t.divide(b.Look, y, pad.Height, inCells)
		}
		if len(section) == 0 && inCells {
			y++
		}
		for k := range section {
			l, top := rows.sections[i][k], y
			y += rowPad * min(i, 1)
			t.placeRow(b, rows, i, k, pad.Width, y)
			y += l.size.Height + rowPad*min(i, 1)
			if b.Look == Table && i > 0 && k%2 == 1 {
				t.bands = append(t.bands, diagram.Band{Kind: diagram.StripeBand, Top: top, Height: y - top})
			}
		}
	}
	return y
}

func (t *boxText) placeRow(b Box, rows measuredRows, i, k, x, y int) {
	r, l := b.Sections[i][k], rows.sections[i][k]
	if len(r.Cells) == 1 {
		if r.Cells[0].Role != diagram.MemberText && b.Kind == graph.Leaf {
			x += (rows.width - l.size.Width) / 2
		}
		t.texts = append(t.texts, diagram.Text{
			Owner: b.ID, Lines: l.text, Role: r.Cells[0].Role, Style: b.Style,
			Rect: diagram.Rect{X: x, Y: y, Width: l.size.Width, Height: l.size.Height},
		})
	} else {
		for n, c := range r.Cells {
			if c.Text != "" {
				size := l.cells[n]
				t.texts = append(t.texts, diagram.Text{
					Owner: b.ID, Lines: c.lines(), Role: c.Role, Style: b.Style,
					Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height},
				})
			}
			x += rows.columns[n] + rows.gap
		}
	}
}

func (t *boxText) addIcon(b Box, size int, pad graph.Size) {
	if b.Icon == 0 {
		return
	}
	icon := &diagram.Icon{Kind: b.Icon, Size: size}
	if b.Kind == graph.Container {
		width, height := size+size/3, max(size, t.size.Height)
		t.shift(width, (height-t.size.Height)/2)
		icon.At.Y = (height - size) / 2
		t.size.Width += width
		t.size.Height = height
	} else {
		width, height := max(t.size.Width, size+2*pad.Width), size+size/6
		t.shift((width-t.size.Width)/2, height)
		icon.At = diagram.Point{X: (width - size) / 2, Y: pad.Height}
		t.size.Width = width
		t.size.Height += height
	}
	t.icon = icon
}

// grow makes room for the shape around a box with one section. In a box with a header and no rows, that section is the header.
func (t *boxText) grow(b Box, text, pad graph.Size, gap int) {
	if b.Shape == diagram.Person {
		t.addSymbol(text, pad, gap)
		return
	}
	grown, nudge := RoomFor(b.Shape, text, pad)
	t.shift((grown.Width-t.size.Width)/2+nudge.X, (grown.Height-t.size.Height)/2+nudge.Y)
	t.size = grown
	if b.Look == Table || b.Look == Header {
		t.bands = append(t.bands, diagram.Band{Kind: diagram.HeaderBand, Height: grown.Height})
	}
}

// addSymbol makes room for a symbol above the text.
func (t *boxText) addSymbol(text, pad graph.Size, gap int) {
	symbol := graph.Size{Width: gap, Height: gap * 3 / 2}
	below := graph.Size{Width: text.Width + pad.Width, Height: text.Height + pad.Height}
	t.size = graph.Size{Width: max(symbol.Width, below.Width), Height: symbol.Height + below.Height}
	t.shift((t.size.Width-text.Width)/2-pad.Width, symbol.Height-pad.Height/2)
	t.parts = []diagram.Rect{
		{X: (t.size.Width - symbol.Width) / 2, Width: symbol.Width, Height: symbol.Height},
		{X: (t.size.Width-text.Width)/2 - pad.Width/4, Y: symbol.Height + pad.Height/2, Width: text.Width + pad.Width/2, Height: text.Height},
	}
}

// misses reports whether a level line to a point at the side of the box passes between its parts.
func (t *boxText) misses(s graph.Size, p graph.Point) bool {
	if p.X != 0 && p.X != s.Width {
		return false
	}
	y := p.Y - (s.Height-t.size.Height)/2
	return !slices.ContainsFunc(t.parts, func(r diagram.Rect) bool { return r.Y <= y && y <= r.Y+r.Height })
}

// meet returns the end of a line that comes from a point, moved on to the first of the parts that it meets.
func meet(parts []diagram.Rect, from, end diagram.Point) diagram.Point {
	if from.Y > end.Y {
		parts = slices.Clone(parts)
		slices.Reverse(parts)
	}
	for _, p := range parts {
		switch {
		case from.Y == end.Y && p.Y <= end.Y && end.Y <= p.Y+p.Height:
			if from.X < end.X {
				return diagram.Point{X: p.X, Y: end.Y}
			}
			return diagram.Point{X: p.X + p.Width, Y: end.Y}
		case from.X == end.X && p.X <= end.X && end.X <= p.X+p.Width:
			if from.Y < end.Y {
				return diagram.Point{X: end.X, Y: p.Y}
			}
			return diagram.Point{X: end.X, Y: p.Y + p.Height}
		}
	}
	return end
}

func (c Cell) lines() []string { return strings.Split(c.Text, "\n") }

// divide ends a section at height y and returns where the next one starts.
func (t *boxText) divide(look Look, y, pad int, inCells bool) int {
	line, next := y+pad/2, y+pad
	if inCells {
		line, next = y, y+1
	}
	if look == Table || look == Header {
		t.bands = append(t.bands, diagram.Band{Kind: diagram.HeaderBand, Height: next})
	} else {
		t.dividers = append(t.dividers, line)
	}
	return next
}

// rules returns the heights at which a terminal draws a line across the box.
func (t *boxText) rules() []int {
	rules := slices.Clone(t.dividers)
	for _, b := range t.bands {
		if b.Kind == diagram.HeaderBand {
			rules = append(rules, b.Top+b.Height-1)
		}
	}
	return rules
}

func (t *boxText) shift(dx, dy int) {
	if t.icon != nil {
		t.icon.At.X += dx
		t.icon.At.Y += dy
	}
	for i := range t.texts {
		t.texts[i].Rect.X += dx
		t.texts[i].Rect.Y += dy
	}
	for i := range t.dividers {
		t.dividers[i] += dy
	}
}

// insets is the room between the edge of a shape and the rectangle for its text.
type insets struct{ left, top, right, bottom int }

var shapeInsets = map[diagram.Shape]insets{
	diagram.C4Person:           {top: diagram.C4HeadDiameter},
	diagram.Asymmetric:         {left: 10},
	diagram.Document:           {bottom: 10},
	diagram.Documents:          {top: 10, right: 10, bottom: 10},
	diagram.StackedRectangle:   {top: 10, right: 10},
	diagram.SlopedRectangle:    {top: 10},
	diagram.HorizontalCylinder: {left: 8, right: 16},
	diagram.LinedCylinder:      {top: 20, bottom: 8},
	diagram.LinedRectangle:     {left: 8},
	diagram.DividedRectangle:   {top: 8},
	diagram.WindowPane:         {left: 8, top: 8},
	diagram.LinedDocument:      {left: 8, bottom: 10},
	diagram.TaggedDocument:     {bottom: 10},
	diagram.PaperTape:          {top: 10, bottom: 10},
	diagram.StoredData:         {left: 10, right: 10},
}

// RoomFor returns a size at which the outline of a shape encloses a text with some padding, and how far from the middle
// that text is.
func RoomFor(shape diagram.Shape, text, pad graph.Size) (graph.Size, graph.Point) {
	in := shapeInsets[shape]
	s := graph.Size{Width: text.Width + 2*pad.Width + in.left + in.right, Height: text.Height + 2*pad.Height + in.top + in.bottom}
	nudge := graph.Point{X: (in.left - in.right) / 2, Y: (in.top - in.bottom) / 2}
	switch shape {
	case diagram.Diamond:
		s = graph.Size{Width: text.Width*3/2 + 2*pad.Width, Height: text.Height*2 + 2*pad.Height}
	case diagram.Circle, diagram.DoubleCircle:
		side := 1
		for side*side < text.Width*text.Width+text.Height*text.Height {
			side++
		}
		if shape == diagram.DoubleCircle {
			side += 10
		}
		s = graph.Size{Width: side + pad.Width, Height: side + pad.Width}
	case diagram.Ellipse:
		s = graph.Size{Width: text.Width*3/2 + pad.Width, Height: text.Height*3/2 + pad.Height}
	case diagram.Triangle, diagram.FlippedTriangle:
		s = graph.Size{Width: 2 * (text.Width + pad.Width), Height: 2 * (text.Height + pad.Height)}
		nudge.Y = text.Height / 2
		if shape == diagram.FlippedTriangle {
			nudge.Y = -nudge.Y
		}
	case diagram.Delay:
		s.Width += s.Height / 4
		nudge.X = -s.Height / 8
	case diagram.Hexagon, diagram.Parallelogram, diagram.LeanLeft, diagram.Trapezoid, diagram.InvertedTrapezoid, diagram.Display:
		s.Width += s.Height / 2
	case diagram.Stadium:
		s.Width += s.Height / 3
	case diagram.Cylinder:
		s.Height += pad.Height * 3 / 2
	case diagram.Subroutine:
		s.Width += pad.Width
	case diagram.Cloud, diagram.Bang:
		s.Width, s.Height = s.Width+pad.Width, s.Height+pad.Width
	case diagram.PlainText: // less room where no outline is between the text and the end of a line
		s.Width -= pad.Width / 2 * 2
	case diagram.LeftBrace, diagram.RightBrace:
		s.Width -= pad.Width / 2
		nudge.X = pad.Width / 4
		if shape == diagram.RightBrace {
			nudge.X = -nudge.X
		}
	}
	return s, nudge
}

// symbolSize returns the size of a leaf without a text, such as a start dot. Other kinds of box get no size
// here, because the layout sizes them around what they hold.
func (a *arranger) symbolSize(b Box) graph.Size {
	if b.Kind != graph.Leaf {
		return graph.Size{}
	}
	line := a.m.Measure("x", diagram.LabelText)
	if b.Look == Small {
		grid := graph.Grid(graph.Size(a.m.Gap))
		return graph.Size{Width: min(line.Height, 2*grid.X), Height: min(line.Height, 2*grid.Y)}
	}
	switch b.Shape {
	case diagram.StartDot, diagram.EndDot:
		return graph.Size{Width: line.Height, Height: line.Height}
	case diagram.Bar:
		long, thick := graph.Size{Width: 3 * a.m.Gap.Width, Height: 3 * a.m.Gap.Height}, max(1, line.Height/3)
		if d := a.direction(a.f.Direction); d == diagram.Right || d == diagram.Left {
			return graph.Size{Width: thick, Height: long.Height}
		}
		return graph.Size{Width: long.Width, Height: thick}
	case diagram.Diamond, diagram.Hourglass, diagram.Bolt, diagram.CrossedCircle:
		return graph.Size{Width: 2 * line.Height, Height: 2 * line.Height}
	}
	return graph.Size{Width: a.m.Padding.Width * 2, Height: a.m.Padding.Height * 2}
}

// The layers of a scene. Edges run over containers and bars, and end below all other boxes.
const (
	edgeLayer = iota
	nodeLayer
)

func layerOf(s diagram.Shape) int {
	if s == diagram.Container || s == diagram.Bar {
		return edgeLayer
	}
	return nodeLayer
}

func (a *arranger) scene(p *graph.Problem, d layout.Drawing, edgeTexts [][]diagram.Text) diagram.Scene {
	s := diagram.Scene{Size: diagram.Size(d.Size), Accessible: a.f.Accessible}
	grid := graph.Grid(p.Gap)
	parts := map[string][]diagram.Rect{}
	for i, b := range a.f.Boxes {
		if b.Kind == graph.Group {
			continue
		}
		r := diagram.Rect(d.Rects[i])
		content := a.boxes[i]
		dx, dy := (r.Width-content.size.Width)/2, (r.Height-content.size.Height)/2
		if b.Kind == graph.Container {
			dx, dy = 2*grid.X, grid.Y
		}
		content.shift(dx, dy)
		s.Boxes = append(s.Boxes, diagram.Box{
			ID: b.ID, Parent: p.HolderID(graph.ItemIndex(i)), Layer: layerOf(b.Shape), Rect: r, Shape: b.Shape, Style: b.Style,
			Bands: stretched(content, r.Height), Icon: content.icon,
		})
		for _, part := range content.parts {
			part.X, part.Y = r.X+dx+part.X, r.Y+dy+part.Y
			parts[b.ID] = append(parts[b.ID], part)
		}
		if symbol := parts[b.ID]; symbol != nil {
			s.Boxes[len(s.Boxes)-1].Rect = symbol[0]
		}
		for _, t := range content.texts {
			t.Rect.X += r.X
			t.Rect.Y += r.Y
			s.Texts = append(s.Texts, t)
		}
		for _, y := range content.dividers {
			right := r.X + r.Width
			if lettering.InCells(a.m) {
				right--
			}
			s.Lines = append(s.Lines, diagram.Line{
				Layer: nodeLayer, Points: []diagram.Point{{X: r.X, Y: r.Y + y}, {X: right, Y: r.Y + y}}, Role: diagram.DividerLine, Style: b.Style,
			})
		}
		if b.Dividers != NoDividers {
			s.Lines = append(s.Lines, a.groupDividers(d, graph.ItemIndex(i), grid)...)
		}
	}
	for i, e := range a.edges {
		if e.Hidden {
			continue
		}
		points := make([]diagram.Point, len(d.Points[i]))
		for k, q := range d.Points[i] {
			points[k] = diagram.Point(q)
		}
		last := len(points) - 1
		points[0] = meet(parts[e.From], points[1], points[0])
		points[last] = meet(parts[e.To], points[last-1], points[last])
		s.Lines = append(s.Lines, diagram.Line{
			ID: e.ID, From: e.From, To: e.To, Points: points, Stroke: e.Stroke, Tail: e.Tail, Head: e.Head, Style: e.Style,
		})
		for k, t := range edgeTexts[i] {
			t.Rect = diagram.Rect(d.Texts[i][k])
			s.Texts = append(s.Texts, t)
		}
	}
	s.Defects = d.Defects
	lettering.AddTitle(&s, a.f.Title, a.m)
	return s
}

// stretched returns the bands of a table for a box of the given height, which can be larger than its content.
// The first and the last band take the rest, so that no strip stays without a colour.
func stretched(content boxText, height int) []diagram.Band {
	above := (height - content.size.Height) / 2
	bands := slices.Clone(content.bands)
	for i := range bands {
		b := &bands[i]
		bottom := b.Top + b.Height + above
		if b.Top > 0 {
			b.Top += above
		}
		if bottom-above == content.size.Height {
			bottom = height
		}
		b.Height = bottom - b.Top
	}
	return bands
}

func (a *arranger) groupDividers(d layout.Drawing, container graph.ItemIndex, grid graph.Pitch) []diagram.Line {
	var placed []diagram.Line
	box := d.Rects[container]
	last := graph.NoItem
	for i, b := range a.f.Boxes {
		if b.Parent != container || b.Kind != graph.Group {
			continue
		}
		if last != graph.NoItem {
			x := (d.Rects[last].Right() + d.Rects[i].X) / 2
			top := box.Y + grid.Y + a.boxes[container].size.Height
			placed = append(placed, diagram.Line{
				Points: []diagram.Point{{X: x, Y: top}, {X: x, Y: box.Bottom() - grid.Y}}, Stroke: diagram.Dashed, Role: diagram.GuideLine,
			})
		}
		last = graph.ItemIndex(i)
	}
	return placed
}
