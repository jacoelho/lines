package cynefin

import (
	"context"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// usualLetters is about how many letters of an item stand on one line when the medium has the width for them. A line of
// a label has two thirds of that.
const usualLetters = 30

// arrange tries ever narrower lines until the drawing fits the width of the medium. When none does, the drawing keeps
// its natural size.
func (d Diagram) arrange(ctx context.Context, m diagram.Medium, ids []string) (diagram.Scene, error) {
	var texts []string
	for i, about := range domains {
		texts = append(texts, d.items(Domain(i))...)
		if d.Descriptions == DescriptionsShown {
			texts = append(texts, about.descriptions...)
		}
	}
	for _, t := range d.Transitions {
		texts = append(texts, t.Label)
	}
	var natural diagram.Scene
	for i, limit := range lettering.WrapWidths(m, texts, usualLetters, diagram.LabelText) {
		if err := ctx.Err(); err != nil {
			return diagram.Scene{}, err
		}
		p := placing{Diagram: d, m: m, spacing: spacingOf(m)}
		for i := range domains {
			p.contents[i] = p.write(Domain(i), limit)
		}
		for i, t := range d.Transitions {
			p.add(transition{Transition: t, id: ids[i]}, limit)
		}
		s := p.scene()
		if m.MaxWidth == 0 || s.Size.Width <= m.MaxWidth {
			return s, nil
		}
		if i == 0 {
			natural = s
		}
	}
	return natural, nil
}

// spacing has the distances that differ between a terminal and an image.
type spacing struct {
	lane   int // between lines beside each other
	band   int // between the domains above each other
	under  int // from a label to the line below it
	after  int // from a line to what is below it
	beside int // from the edge of a box to the first cell before it
	bullet string
}

func spacingOf(m diagram.Medium) spacing {
	if lettering.InCells(m) {
		return spacing{lane: 3, band: 2, after: 2, beside: 1, bullet: "- "}
	}
	return spacing{lane: 16, band: m.Gap.Height, under: 5, after: 14, bullet: "• "}
}

// content is the text of a domain in rows from the corner of its box.
type content struct {
	rows  []diagram.Text
	items []diagram.Rect
	list  int          // width of the items with bullets
	size  diagram.Size // of the box around it
}

func (p *placing) write(of Domain, limit int) content {
	var c content
	pad := p.m.Padding
	cells := lettering.InCells(p.m)
	if !cells && of != Confusion {
		pad.Height += p.after
	}
	y, width := pad.Height, 0
	add := func(text, before string, role diagram.TextRole) diagram.Rect {
		indent := p.m.Measure(before, role).Width
		lines, _ := lettering.WrapToSize(p.m, text, limit-indent, role)
		top, reach := y, 0
		for i, line := range lines {
			x := pad.Width + indent
			if i == 0 {
				line, x = before+line, pad.Width
			}
			size := p.m.Measure(line, role)
			c.rows = append(c.rows, diagram.Text{Owner: domains[of].id, Lines: []string{line}, Role: role, Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height}})
			y += size.Height
			reach = max(reach, x-pad.Width+size.Width)
		}
		width = max(width, reach)
		return diagram.Rect{Y: top, Width: reach, Height: y - top}
	}
	add(domains[of].name, "", diagram.NameText)
	if p.Descriptions == DescriptionsShown {
		for _, text := range domains[of].descriptions {
			if cells { // plain ASCII has no arrow
				text = strings.ReplaceAll(text, "→", "->")
			}
			add(text, "", diagram.MutedText)
		}
	}
	items := p.items(of)
	if len(items) > 0 {
		y += p.after / 2
	}
	for _, item := range items {
		if !cells && of != Confusion {
			y += p.after
			c.items = append(c.items, add(item, "", diagram.LabelText))
			continue
		}
		c.list = max(c.list, add(item, p.bullet, diagram.LabelText).Width)
	}
	c.size = diagram.Size{Width: width + 2*pad.Width, Height: y + pad.Height}
	return c
}

type transition struct {
	Transition
	id    string
	lines []string
	label diagram.Size
}

// placing sorts the transitions by the way that they take. Each has a lane that no other one uses.
type placing struct {
	Diagram
	spacing
	m        diagram.Medium
	contents [len(domains)]content
	across   [2][]transition    // between neighbours beside each other, in the upper and in the lower band
	along    [2][]transition    // between neighbours above each other, on the left and on the right
	centre   [2][2][]transition // between Confusion and a domain on the left or right, above or below
	corners  []transition       // between opposite corners
}

func index(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (p *placing) add(t transition, limit int) {
	if t.Label != "" {
		t.lines, t.label = lettering.WrapToSize(p.m, t.Label, limit*2/3, diagram.EdgeText)
	}
	from, to := domains[t.From], domains[t.To]
	if t.From == Confusion {
		from, to = to, from
	}
	var way *[]transition
	switch {
	case t.From == Confusion || t.To == Confusion:
		way = &p.centre[index(from.right)][index(from.lower)]
	case from.lower == to.lower:
		way = &p.across[index(from.lower)]
	case from.right == to.right:
		way = &p.along[index(from.right)]
	default:
		way = &p.corners
	}
	*way = append(*way, t)
}

// rows returns the height of lines below each other, with the label of each above it.
func (p *placing) rows(ways ...[]transition) int {
	height := 0
	for _, way := range ways {
		for _, t := range way {
			height += t.label.Height + p.under + p.after
		}
	}
	return height
}

func widest(ways ...[]transition) int {
	width := 0
	for _, way := range ways {
		for _, t := range way {
			width = max(width, t.label.Width)
		}
	}
	return width
}

// frame has the boxes, and where the lines between them run.
type frame struct {
	boxes  [len(domains)]diagram.Rect
	middle int // of the drawing, from its left edge
	inner  int // from the middle to the lanes of Confusion, which are the nearest ones
	corner int // from the middle to the lanes of the corners
	outer  int // from the middle to the lanes of the neighbours above each other
}

func (p *placing) frame() (frame, diagram.Size) {
	gap := 2 * p.m.Gap.Width
	if w := widest(p.across[0], p.across[1]); w > 0 {
		gap = w + 2*p.lane
	}
	centre := p.contents[Confusion].size
	if p.oval() {
		centre.Width += centre.Width / 2
		centre.Height += centre.Height / 2
	}
	centre.Height = max(centre.Height, p.after+max(p.rows(p.centre[0][0], p.centre[0][1]), p.rows(p.centre[1][0], p.centre[1][1])))
	f := frame{inner: centre.Width/2 + p.lane}
	if w := widest(p.centre[0][0], p.centre[0][1], p.centre[1][0], p.centre[1][1]); w > 0 {
		f.inner += w + p.lane
	}
	f.inner = max(f.inner, gap/2+p.lane, widest(p.corners)/2+p.lane)
	f.corner = f.inner
	for _, side := range p.centre {
		f.corner = max(f.corner, f.inner+max(len(side[0]), len(side[1]))*p.lane)
	}
	f.outer = f.corner + len(p.corners)*p.lane
	reach, tallest := f.outer, 0
	for _, side := range p.along {
		width := f.outer
		for _, t := range side {
			width += t.label.Width + 2*p.lane
			tallest = max(tallest, t.label.Height)
		}
		reach = max(reach, width)
	}
	quadrant, bands := reach-gap/2, [2]int{}
	for _, c := range p.contents[:Confusion] {
		quadrant = max(quadrant, c.size.Width)
	}
	for i, about := range domains[:Confusion] {
		p.contents[i] = p.write(Domain(i), quadrant-2*p.m.Padding.Width) // the lines beside Confusion can give more width
		band := &bands[index(about.lower)]
		*band = max(*band, p.contents[i].size.Height, p.after+p.rows(p.across[index(about.lower)]))
	}
	f.middle = quadrant + gap/2
	strip := p.rows(p.corners)
	between := max(2*p.band+strip+centre.Height, 2*p.band+tallest)
	for i, about := range domains[:Confusion] {
		f.boxes[i] = diagram.Rect{
			X: index(about.right) * (quadrant + gap), Y: index(about.lower) * (bands[0] + between),
			Width: quadrant, Height: bands[index(about.lower)],
		}
	}
	f.boxes[Confusion] = diagram.Rect{
		X: f.middle - centre.Width/2, Y: bands[0] + p.band + strip + (between-2*p.band-strip-centre.Height)/2,
		Width: centre.Width, Height: centre.Height,
	}
	return f, diagram.Size{Width: 2*quadrant + gap, Height: bands[0] + between + bands[1]}
}

func (p *placing) oval() bool {
	for _, side := range p.centre {
		if len(side[0])+len(side[1]) > 0 {
			return false
		}
	}
	return !lettering.InCells(p.m) && len(p.Confusion) == 0
}

func panel(left, top, right, bottom int) diagram.Area {
	return diagram.Area{Start: diagram.Point{X: left, Y: top}, Edges: []diagram.AreaEdge{
		{To: diagram.Point{X: right, Y: top}},
		{To: diagram.Point{X: right, Y: bottom}},
		{To: diagram.Point{X: left, Y: bottom}},
	}}
}

func (p *placing) scene() diagram.Scene {
	f, size := p.frame()
	s := diagram.Scene{Size: size}
	cells := lettering.InCells(p.m)
	centre := f.boxes[Confusion]
	for i, about := range domains {
		b := diagram.Box{ID: about.id, Shape: diagram.Container, Rect: f.boxes[i]}
		if Domain(i) == Confusion {
			b.Shape = diagram.Rounded
			if p.oval() {
				b.Shape = diagram.Ellipse
			}
		} else if !cells {
			b.Shape = diagram.AreaLabel
			top, bottom := 0, centre.Y+centre.Height/2
			if about.lower {
				top, bottom = bottom, size.Height
			}
			left, right := 0, f.middle
			if about.right {
				left, right = f.middle, size.Width
			}
			a := panel(left, top, right, bottom)
			a.Layer, a.Finish = -1, diagram.Wash
			a.Style.Series = [...]int{Complex: 1, Complicated: 4, Clear: 3, Chaotic: 8}[i]
			b.Style, b.Transparency = a.Style, diagram.WashTransparency
			s.Areas = append(s.Areas, a)
		}
		s.Boxes = append(s.Boxes, b)
		c := p.contents[i]
		top := b.Rect.Y + (b.Rect.Height-c.size.Height)/2
		for _, item := range c.items {
			x := b.Rect.X + (b.Rect.Width-item.Width)/2
			s.Boxes = append(s.Boxes, diagram.Box{ID: about.id, Style: diagram.Style{Weight: diagram.ThinWeight}, Rect: diagram.Rect{
				X: x - p.m.Padding.Width/2, Y: top + item.Y - p.under, Width: item.Width + p.m.Padding.Width, Height: item.Height + 2*p.under,
			}})
		}
		for _, row := range c.rows {
			switch {
			case cells:
				row.Rect.X, row.Rect.Y = row.Rect.X+b.Rect.X, row.Rect.Y+b.Rect.Y
			case c.list > 0 && row.Role == diagram.LabelText:
				row.Rect.X += b.Rect.X + (b.Rect.Width-c.list)/2 - p.m.Padding.Width
				row.Rect.Y += top
			default:
				row.Rect.X = b.Rect.X + (b.Rect.Width-row.Rect.Width)/2
				row.Rect.Y += top
			}
			s.Texts = append(s.Texts, row)
		}
	}
	cliff := f.boxes[Chaotic].Y
	if !cells {
		cliff = centre.Y + centre.Height
	}
	s.Lines = append(s.Lines, diagram.Line{ID: "cliff", Stroke: diagram.Thick, Points: []diagram.Point{
		{X: f.middle, Y: cliff}, {X: f.middle, Y: size.Height - p.beside},
	}})
	p.drawAcross(&s, f)
	p.drawAlong(&s, f)
	p.drawCentre(&s, f)
	p.drawCorners(&s, f)
	return s
}

// draw adds a transition whose points lead to the first of two domains from the second one, or the other way round.
func (p *placing) draw(s *diagram.Scene, t transition, first Domain, label diagram.Point, points ...diagram.Point) {
	if t.From != first {
		for i, k := 0, len(points)-1; i < k; i, k = i+1, k-1 {
			points[i], points[k] = points[k], points[i]
		}
	}
	s.Lines = append(s.Lines, diagram.Line{
		ID: t.id, From: domains[t.From].id, To: domains[t.To].id, Points: points, Head: diagram.ArrowMarker,
	})
	if len(t.lines) > 0 {
		s.Texts = append(s.Texts, diagram.Text{Owner: t.id, Lines: t.lines, Role: diagram.EdgeText, Rect: diagram.Rect{
			X: label.X, Y: label.Y, Width: t.label.Width, Height: t.label.Height,
		}})
	}
}

func (p *placing) drawAcross(s *diagram.Scene, f frame) {
	for i, left := range []Domain{Complex, Chaotic} {
		box := f.boxes[left]
		y := box.Y + (box.Height-p.rows(p.across[i])+p.after)/2
		for _, t := range p.across[i] {
			line := y + t.label.Height + p.under
			p.draw(s, t, left, diagram.Point{X: f.middle - t.label.Width/2, Y: y},
				diagram.Point{X: box.X + box.Width, Y: line}, diagram.Point{X: f.boxes[Clear].X - p.beside, Y: line})
			y = line + p.after
		}
	}
}

func (p *placing) drawAlong(s *diagram.Scene, f frame) {
	upper, lower := f.boxes[Complex].Height, f.boxes[Chaotic].Y
	for i, above := range []Domain{Complex, Complicated} {
		away := f.outer
		for _, t := range p.along[i] {
			x, label := f.middle-away, f.middle-away-p.lane/2-t.label.Width
			if i == 1 {
				x, label = f.middle+away, f.middle+away+(p.lane+1)/2
			}
			p.draw(s, t, above, diagram.Point{X: label, Y: (upper + lower - t.label.Height) / 2},
				diagram.Point{X: x, Y: upper}, diagram.Point{X: x, Y: lower - p.beside})
			away += t.label.Width + 2*p.lane
		}
	}
}

// drawCentre joins Confusion to the other domains. The lines to the domains above leave above those to the domains
// below, and the ones in the middle turn furthest away, so that none of them cross.
func (p *placing) drawCentre(s *diagram.Scene, f frame) {
	box := f.boxes[Confusion]
	for i, side := range p.centre {
		y := box.Y + (box.Height-p.rows(side[0], side[1])+p.after)/2
		for lower, way := range side {
			for k, t := range way {
				lane, end := k, f.boxes[Complex].Height
				if lower == 1 {
					lane, end = len(way)-1-k, f.boxes[Chaotic].Y-p.beside
				}
				x, from, label := f.middle-f.inner-lane*p.lane, box.X-p.beside, box.X-p.lane-t.label.Width
				if i == 1 {
					x, from, label = f.middle+f.inner+lane*p.lane, box.X+box.Width, box.X+box.Width+p.lane
				}
				line := y + t.label.Height + p.under
				p.draw(s, t, Confusion, diagram.Point{X: label, Y: y},
					diagram.Point{X: from, Y: line}, diagram.Point{X: x, Y: line}, diagram.Point{X: x, Y: end})
				y = line + p.after
			}
		}
	}
}

// drawCorners joins opposite corners on lanes above Confusion.
func (p *placing) drawCorners(s *diagram.Scene, f frame) {
	upper, lower := f.boxes[Complex].Height, f.boxes[Chaotic].Y-p.beside
	y := upper + p.band
	for k, t := range p.corners {
		away, above := f.corner+k*p.lane, Complex
		if t.From == Complicated || t.To == Complicated {
			away, above = -away, Complicated
		}
		line := y + t.label.Height + p.under
		p.draw(s, t, above, diagram.Point{X: f.middle - t.label.Width/2, Y: y},
			diagram.Point{X: f.middle - away, Y: upper}, diagram.Point{X: f.middle - away, Y: line},
			diagram.Point{X: f.middle + away, Y: line}, diagram.Point{X: f.middle + away, Y: lower})
		y = line + p.after
	}
}
