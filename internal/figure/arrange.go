package figure

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/layout"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/textwrap"
)

// arranger prepares a figure for one medium, with one limit for the width of labels.
type arranger struct {
	f     *Figure
	m     lines.Medium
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
	texts    []lines.Text
	dividers []int // heights
	bands    []lines.Band
	size     graph.Size
}

// Arrange places the figure for a medium. When the natural drawing is wider than the medium, the boxes are placed
// closer together, then labels are wrapped, then the flow is turned. A figure that still does not fit keeps its
// natural size.
func (f *Figure) Arrange(ctx context.Context, m lines.Medium, o lines.Options) (lines.Scene, error) {
	if err := ctx.Err(); err != nil {
		return lines.Scene{}, err
	}
	if err := CheckMedium(m); err != nil {
		return lines.Scene{}, err
	}
	if m.Gap.Width < 2 || m.Gap.Height < 2 {
		return lines.Scene{}, &lines.InvalidError{Reason: fmt.Sprintf("a medium with a gap of %d by %d leaves no room for lines between boxes", m.Gap.Width, m.Gap.Height)}
	}
	index, edges, err := f.check(o)
	if err != nil {
		return lines.Scene{}, err
	}
	a := arranger{f: f, m: m, index: index, edges: edges}
	p, texts := a.problem()
	d, naturalErr := layout.Arrange(ctx, p, o.Seeds)
	var natural lines.Scene
	if naturalErr == nil {
		natural = a.scene(p, d, texts)
	}
	if m.MaxWidth <= 0 || naturalErr == nil && d.Size.Width <= m.MaxWidth {
		return natural, naturalErr
	}
	limits := append([]int{0}, textwrap.Limits(a.labels(), a.width)...)
	turns := []turning{asGiven, allDownward}
	if f.runsDownward() {
		turns = turns[:1]
	}
	for _, a.turn = range turns {
		for _, a.limit = range limits {
			p, texts := a.problem()
			d, ok, err := layout.Fit(ctx, p, o.Seeds, m.MaxWidth)
			if err != nil {
				return lines.Scene{}, err
			}
			if ok {
				return a.scene(p, d, texts), nil
			}
		}
	}
	return natural, naturalErr
}

// runsDownward reports whether turning the figure down would change nothing.
func (f *Figure) runsDownward() bool {
	return f.Direction == lines.Down && !slices.ContainsFunc(f.Boxes, func(b Box) bool {
		return b.Turning == Turnable && b.Direction != lines.Free && b.Direction != lines.Down
	})
}

func (a *arranger) width(s string) int { return a.m.Measure(s, lines.LabelText).Width }

func (a *arranger) labels() []string {
	var all []string
	for _, b := range a.f.Boxes {
		for _, s := range b.Sections {
			for _, r := range s {
				if len(r.Cells) == 1 {
					all = append(all, r.Cells[0].Text)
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

func (a *arranger) wrap(text string) []string { return textwrap.Wrap(text, a.limit, a.width) }

func (a *arranger) measure(text []string, role lines.TextRole) graph.Size {
	return graph.Size(Measure(a.m, text, role))
}

// Measure returns the size of lines of text below each other.
func Measure(m lines.Medium, text []string, role lines.TextRole) lines.Size {
	var s lines.Size
	for _, line := range text {
		one := m.Measure(line, role)
		s.Width, s.Height = max(s.Width, one.Width), s.Height+one.Height
	}
	return s
}

// InCells reports whether the medium is a terminal, where a line of text is one unit high.
func InCells(m lines.Medium) bool { return m.Measure("x", lines.LabelText).Height <= 1 }

// problem returns the graph with the sizes of its boxes and texts, and the texts of each edge.
func (a *arranger) problem() (*graph.Problem, [][]lines.Text) {
	p := &graph.Problem{Direction: a.direction(a.f.Direction), Gap: graph.Size(a.m.Gap)}
	a.boxes = make([]boxText, len(a.f.Boxes))
	for i, b := range a.f.Boxes {
		a.boxes[i] = a.content(b)
		it := graph.Item{ID: b.ID, Parent: b.Parent, Kind: b.Kind, Parts: b.Parts}
		if b.Kind == graph.Leaf {
			it.Size = a.boxes[i].size
			it.LongSides = b.Shape == lines.Bar
			it.Rigid = len(b.Sections) > 1 || slices.Contains([]lines.Shape{lines.Circle, lines.Diamond, lines.StartDot, lines.EndDot}, b.Shape)
			if a.m.Slants != nil {
				it.Slants = func(s graph.Size, p graph.Point) bool { return a.m.Slants(b.Shape, lines.Size(s), lines.Point(p)) }
			}
			if InCells(a.m) {
				it.Rules = a.boxes[i].rules()
			}
		} else {
			it.Heading = a.boxes[i].size
			it.Direction = b.Direction
			if b.Turning == Turnable {
				it.Direction = a.direction(b.Direction)
			}
		}
		p.Items = append(p.Items, it)
	}
	texts := make([][]lines.Text, len(a.edges))
	for i, e := range a.edges {
		l := graph.Link{
			ID: e.ID, From: a.index[e.From], To: a.index[e.To], Flow: e.Flow,
		}
		if a.m.MarkerSize != nil {
			l.TailSize, l.HeadSize = graph.Size(a.m.MarkerSize(e.Tail)), graph.Size(a.m.MarkerSize(e.Head))
		}
		for _, t := range e.Texts {
			if t.Text == "" {
				continue
			}
			wrapped := a.wrap(t.Text)
			l.Labels = append(l.Labels, graph.Tag{Size: a.measure(wrapped, lines.EdgeText), At: t.At})
			texts[i] = append(texts[i], lines.Text{Owner: e.ID, Lines: wrapped, Role: lines.EdgeText})
		}
		p.Links = append(p.Links, l)
	}
	return p, texts
}

func (a *arranger) direction(d lines.Direction) lines.Direction {
	if a.turn == allDownward {
		return lines.Down
	}
	return d
}

// sign is the text that stands for the shape of a box where the medium cannot draw it.
func (a *arranger) sign(s lines.Shape) string {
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
	if b.Look == Table && !InCells(a.m) {
		rowPad = pad.Height / 2
	}
	columns, gap := a.columns(b, pad)
	inner := 0
	for i, width := range columns {
		if i > 0 {
			inner += gap
		}
		inner += width
	}
	type line struct {
		text  []string
		size  graph.Size
		cells []graph.Size
	}
	laid := make([][]line, len(b.Sections))
	for i, section := range b.Sections {
		for k, r := range section {
			var l line
			if len(r.Cells) == 1 {
				l.text = a.wrap(r.Cells[0].Text)
				if sign := a.sign(b.Shape); i == 0 && k == 0 && sign != "" {
					l.text[0] = strings.TrimSpace(sign + " " + l.text[0])
				}
				l.size = a.measure(l.text, r.Cells[0].Role)
				inner = max(inner, l.size.Width)
			} else {
				for _, c := range r.Cells {
					size := a.measure(c.lines(), c.Role)
					l.cells = append(l.cells, size)
					l.size.Height = max(l.size.Height, size.Height)
				}
			}
			laid[i] = append(laid[i], l)
		}
	}

	var t boxText
	y := pad.Height
	for i, section := range b.Sections {
		if i > 0 {
			y = t.divide(b.Look, y, pad.Height, InCells(a.m))
		}
		if len(section) == 0 && InCells(a.m) {
			y++
		}
		for k, r := range section {
			l, top := laid[i][k], y
			y += rowPad * min(i, 1)
			x := pad.Width
			if len(r.Cells) == 1 {
				if r.Cells[0].Role != lines.MemberText && b.Kind == graph.Leaf {
					x += (inner - l.size.Width) / 2
				}
				t.texts = append(t.texts, lines.Text{
					Owner: b.ID, Lines: l.text, Role: r.Cells[0].Role, Style: b.Style,
					Rect: lines.Rect{X: x, Y: y, Width: l.size.Width, Height: l.size.Height},
				})
			} else {
				for n, c := range r.Cells {
					if c.Text != "" {
						size := l.cells[n]
						t.texts = append(t.texts, lines.Text{
							Owner: b.ID, Lines: c.lines(), Role: c.Role, Style: b.Style,
							Rect: lines.Rect{X: x, Y: y, Width: size.Width, Height: size.Height},
						})
					}
					x += columns[n] + gap
				}
			}
			y += l.size.Height + rowPad*min(i, 1)
			if b.Look == Table && i > 0 && k%2 == 1 {
				t.bands = append(t.bands, lines.Band{Kind: lines.StripeBand, Top: top, Height: y - top})
			}
		}
	}
	last := len(b.Sections) - 1
	switch {
	case InCells(a.m):
		y += pad.Height
	case last > 0 && b.Look == Table:
	case last > 0 && len(b.Sections[last]) == 0:
		y += pad.Height / 2
	default:
		y += pad.Height
	}
	t.size = graph.Size{Width: inner + 2*pad.Width, Height: y}
	if b.Kind == graph.Leaf && !InCells(a.m) && last == 0 {
		grown := roomFor(b.Shape, graph.Size{Width: inner, Height: y - 2*pad.Height}, pad)
		t.shift((grown.Width-t.size.Width)/2, (grown.Height-t.size.Height)/2)
		t.size = grown
	}
	return t
}

func (c Cell) lines() []string { return strings.Split(c.Text, "\n") }

// columns returns the width of each column and the space between two of them.
func (a *arranger) columns(b Box, pad graph.Size) (widths []int, gap int) {
	for _, s := range b.Sections {
		for _, r := range s {
			if len(r.Cells) == 1 {
				continue
			}
			for i, c := range r.Cells {
				if i == len(widths) {
					widths = append(widths, 0)
				}
				widths[i] = max(widths[i], a.measure(c.lines(), c.Role).Width)
			}
		}
	}
	return widths, max(a.m.Measure("  ", lines.MemberText).Width, pad.Width)
}

// divide ends a section at height y and returns where the next one starts.
func (t *boxText) divide(look Look, y, pad int, inCells bool) int {
	line, next := y+pad/2, y+pad
	if inCells {
		line, next = y, y+1
	}
	if look == Table {
		t.bands = append(t.bands, lines.Band{Kind: lines.HeaderBand, Height: next})
	} else {
		t.dividers = append(t.dividers, line)
	}
	return next
}

// rules returns the heights at which a terminal draws a line across the box.
func (t *boxText) rules() []int {
	rules := slices.Clone(t.dividers)
	for _, b := range t.bands {
		if b.Kind == lines.HeaderBand {
			rules = append(rules, b.Top+b.Height-1)
		}
	}
	return rules
}

func (t *boxText) shift(dx, dy int) {
	for i := range t.texts {
		t.texts[i].Rect.X += dx
		t.texts[i].Rect.Y += dy
	}
	for i := range t.dividers {
		t.dividers[i] += dy
	}
}

// roomFor returns a size at which the outline of a shape encloses a text with some padding.
func roomFor(shape lines.Shape, text, pad graph.Size) graph.Size {
	s := graph.Size{Width: text.Width + 2*pad.Width, Height: text.Height + 2*pad.Height}
	switch shape {
	case lines.Diamond:
		s = graph.Size{Width: text.Width*3/2 + 2*pad.Width, Height: text.Height*2 + 2*pad.Height}
	case lines.Circle:
		side := 1
		for side*side < text.Width*text.Width+text.Height*text.Height {
			side++
		}
		s = graph.Size{Width: side + pad.Width, Height: side + pad.Width}
	case lines.Hexagon, lines.Parallelogram:
		s.Width += s.Height / 2
	case lines.Stadium:
		s.Width += s.Height / 3
	case lines.Cylinder:
		s.Height += pad.Height * 3 / 2
	case lines.Subroutine:
		s.Width += pad.Width
	}
	return s
}

// symbolSize returns the size of a leaf without a text, such as a start dot. Other kinds of box get no size
// here, because the layout sizes them around what they hold.
func (a *arranger) symbolSize(b Box) graph.Size {
	if b.Kind != graph.Leaf {
		return graph.Size{}
	}
	line := a.m.Measure("x", lines.LabelText)
	switch b.Shape {
	case lines.StartDot, lines.EndDot:
		return graph.Size{Width: line.Height, Height: line.Height}
	case lines.Bar:
		long, thick := graph.Size{Width: 3 * a.m.Gap.Width, Height: 3 * a.m.Gap.Height}, max(1, line.Height/3)
		if d := a.direction(a.f.Direction); d == lines.Right || d == lines.Left {
			return graph.Size{Width: thick, Height: long.Height}
		}
		return graph.Size{Width: long.Width, Height: thick}
	case lines.Diamond:
		return graph.Size{Width: 2 * line.Height, Height: 2 * line.Height}
	}
	return graph.Size{Width: a.m.Padding.Width * 2, Height: a.m.Padding.Height * 2}
}

func (a *arranger) scene(p *graph.Problem, d layout.Drawing, edgeTexts [][]lines.Text) lines.Scene {
	s := lines.Scene{Size: lines.Size(d.Size)}
	grid := graph.Grid(p.Gap)
	for i, b := range a.f.Boxes {
		if b.Kind == graph.Group {
			continue
		}
		r := lines.Rect(d.Rects[i])
		content := a.boxes[i]
		s.Boxes = append(s.Boxes, lines.Box{
			ID: b.ID, Parent: p.HolderID(graph.ItemIndex(i)), Rect: r, Shape: b.Shape, Style: b.Style,
			Bands: stretched(content, r.Height),
		})
		dx, dy := (r.Width-content.size.Width)/2, (r.Height-content.size.Height)/2
		if b.Kind == graph.Container {
			dx, dy = 2*grid.X, grid.Y
		}
		content.shift(dx, dy)
		for _, t := range content.texts {
			t.Rect.X += r.X
			t.Rect.Y += r.Y
			s.Texts = append(s.Texts, t)
		}
		for _, y := range content.dividers {
			right := r.X + r.Width
			if InCells(a.m) {
				right--
			}
			s.Lines = append(s.Lines, lines.Line{Points: []lines.Point{{X: r.X, Y: r.Y + y}, {X: right, Y: r.Y + y}}, Style: b.Style})
		}
		if b.Dividers != NoDividers {
			s.Lines = append(s.Lines, a.groupDividers(d, graph.ItemIndex(i), grid)...)
		}
	}
	for i, e := range a.edges {
		points := make([]lines.Point, len(d.Points[i]))
		for k, q := range d.Points[i] {
			points[k] = lines.Point(q)
		}
		s.Lines = append(s.Lines, lines.Line{
			ID: e.ID, From: e.From, To: e.To, Points: points, Stroke: e.Stroke, Tail: e.Tail, Head: e.Head,
		})
		for k, t := range edgeTexts[i] {
			t.Rect = lines.Rect(d.Texts[i][k])
			s.Texts = append(s.Texts, t)
		}
	}
	s.Warnings = d.Defects
	AddTitle(&s, a.f.Title, a.m)
	return s
}

// stretched returns the bands of a table for a box of the given height, which can be larger than its content.
// The first and the last band take the rest, so that no strip stays without a colour.
func stretched(content boxText, height int) []lines.Band {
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

func (a *arranger) groupDividers(d layout.Drawing, container graph.ItemIndex, grid graph.Pitch) []lines.Line {
	var placed []lines.Line
	box := d.Rects[container]
	last := graph.NoItem
	for i, b := range a.f.Boxes {
		if b.Parent != container || b.Kind != graph.Group {
			continue
		}
		if last != graph.NoItem {
			x := (d.Rects[last].Right() + d.Rects[i].X) / 2
			top := box.Y + grid.Y + a.boxes[container].size.Height
			placed = append(placed, lines.Line{
				Points: []lines.Point{{X: x, Y: top}, {X: x, Y: box.Bottom() - grid.Y}}, Stroke: lines.Dashed,
			})
		}
		last = graph.ItemIndex(i)
	}
	return placed
}

// AddTitle puts a title above everything in the scene. In a medium with a width, a title that is wider than
// both that and the scene is wrapped.
func AddTitle(s *lines.Scene, title string, m lines.Medium) {
	if title == "" {
		return
	}
	limit := 0
	if m.MaxWidth > 0 {
		limit = max(m.MaxWidth, s.Size.Width)
	}
	written := textwrap.Wrap(title, limit, func(text string) int { return m.Measure(text, lines.TitleText).Width })
	size := Measure(m, written, lines.TitleText)
	down := size.Height + m.Gap.Height/2
	right := max(0, (size.Width-s.Size.Width)/2)
	for i := range s.Boxes {
		s.Boxes[i].Rect.X += right
		s.Boxes[i].Rect.Y += down
	}
	for i := range s.Lines {
		for k := range s.Lines[i].Points {
			s.Lines[i].Points[k].X += right
			s.Lines[i].Points[k].Y += down
		}
	}
	for i := range s.Texts {
		s.Texts[i].Rect.X += right
		s.Texts[i].Rect.Y += down
	}
	s.Size = lines.Size{Width: max(s.Size.Width, size.Width), Height: s.Size.Height + down}
	s.Texts = append(s.Texts, lines.Text{
		Lines: written, Role: lines.TitleText,
		Rect: lines.Rect{X: (s.Size.Width - size.Width) / 2, Width: size.Width, Height: size.Height},
	})
}
