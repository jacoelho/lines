package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
)

// arms is the set of sides on which a line leaves a cell.
type arms uint8

const (
	up arms = 1 << iota
	down
	left
	right
)

func (a arms) opposite() arms {
	switch a {
	case up:
		return down
	case down:
		return up
	case left:
		return right
	}
	return left
}

func (a arms) step(p diagram.Point) diagram.Point {
	switch a {
	case up:
		p.Y--
	case down:
		p.Y++
	case left:
		p.X--
	case right:
		p.X++
	}
	return p
}

// cell holds a line, a text or nothing. The cells that a wide character covers after its first one are hidden.
type cell struct {
	arms       arms
	stroke     diagram.Stroke
	corner     corner
	text       string
	cover      cover
	ink, paper tint
}

// tint is a fixed colour, that of a series of data or, as the zero value, the one the terminal has.
type tint struct {
	fixed  diagram.Color
	series uint8 // from 1, 0 for none
}

func tintOf(s diagram.Style, own diagram.Color) tint {
	if i, ok := s.SeriesColor(); ok && !s.Tint && own == (diagram.Color{}) {
		return tint{series: uint8(i + 1)}
	}
	return tint{fixed: own}
}

type corner int

const (
	sharp corner = iota
	soft
)

type cover int

const (
	shown cover = iota
	hidden
)

type canvas struct {
	size      diagram.Size
	cells     []cell
	pathCells []diagram.Point
	o         Options
}

func newCanvas(size diagram.Size, o Options) *canvas {
	return &canvas{size: size, cells: make([]cell, size.Width*size.Height), o: o}
}

func (c *canvas) at(p diagram.Point) *cell {
	return &c.cells[p.Y*c.size.Width+p.X]
}

func (c *canvas) scene(s diagram.Scene) {
	boxes := make(map[string]diagram.Box, len(s.Boxes))
	var layers []int
	for _, b := range s.Boxes {
		if b.ID != "" {
			boxes[b.ID] = b
		}
		layers = append(layers, b.Layer)
	}
	for _, l := range s.Lines {
		layers = append(layers, l.Layer)
	}
	slices.Sort(layers)
	for _, layer := range slices.Compact(layers) {
		for _, b := range s.Boxes {
			if b.Layer == layer {
				c.box(b)
			}
		}
		for _, l := range s.Lines {
			if l.Layer == layer {
				c.run(c.path(l.Points), drawn(l))
			}
		}
	}
	for _, l := range s.Lines {
		l = drawn(l)
		cells := c.path(l.Points)
		if b, ok := boxes[l.From]; ok || l.Tail != diagram.NoMarker {
			c.end(cells, b, l.Tail, l)
		}
		if b, ok := boxes[l.To]; ok || l.Head != diagram.NoMarker {
			slices.Reverse(cells)
			c.end(cells, b, l.Head, l)
		}
	}
	for _, t := range s.Texts {
		c.text(t)
	}
}

// drawn returns a line with the stroke of its style. Cells show a pattern or a weight, not both.
func drawn(l diagram.Line) diagram.Line {
	switch {
	case l.Style.Dash == diagram.ShortDash:
		l.Stroke = diagram.Dotted
	case l.Style.Dash == diagram.LongDash:
		l.Stroke = diagram.Dashed
	case l.Style.Weight == diagram.ThickWeight && (l.Stroke == diagram.Solid || l.Style.Dash == diagram.NoDash):
		l.Stroke = diagram.Thick
	case l.Style.Dash == diagram.NoDash && l.Stroke != diagram.Thick, l.Style.Weight != 0 && l.Stroke == diagram.Thick:
		l.Stroke = diagram.Solid
	}
	return l
}

// The returned cells belong to the canvas until the next path.
func (c *canvas) path(points []diagram.Point) []diagram.Point {
	cells := c.pathCells[:0]
	cells = append(cells, points[0])
	for _, p := range points[1:] {
		for last := cells[len(cells)-1]; last != p; last = cells[len(cells)-1] {
			cells = append(cells, toward(last, p).step(last))
		}
	}
	c.pathCells = cells
	return cells
}

func toward(from, to diagram.Point) arms {
	switch {
	case to.X > from.X:
		return right
	case to.X < from.X:
		return left
	case to.Y > from.Y:
		return down
	}
	return up
}

func (c *canvas) join(p diagram.Point, a arms, l diagram.Line) {
	cell := c.at(p)
	if cell.arms == 0 {
		cell.stroke = l.Stroke
		if cell.text == "" {
			cell.ink = tintOf(l.Style, l.Style.Stroke)
		}
	} else if cell.stroke != l.Stroke {
		cell.stroke = diagram.Solid
	}
	cell.arms |= a
}

func (c *canvas) run(cells []diagram.Point, l diagram.Line) {
	for i, p := range cells[1:] {
		a := toward(cells[i], p)
		c.join(cells[i], a, l)
		c.join(p, a.opposite(), l)
	}
}

func onBorder(p diagram.Point, r diagram.Rect) bool {
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	return p.X >= r.X && p.X <= right && p.Y >= r.Y && p.Y <= bottom &&
		(p.X == r.X || p.X == right || p.Y == r.Y || p.Y == bottom)
}

// end draws the sign of the line that starts at cells[0], in the cell beside the border of its box. A line
// without a sign is joined to the border.
func (c *canvas) end(cells []diagram.Point, b diagram.Box, m diagram.Marker, l diagram.Line) {
	beside := 0
	for i, p := range cells[:min(len(cells), 3)] {
		if onBorder(p, b.Rect) {
			beside = i + 1
		}
	}
	p := cells[min(beside, len(cells)-1)]
	var heading arms // from the line to the box
	if beside > 0 {
		heading = toward(p, cells[beside-1])
	} else {
		heading = toward(cells[1], cells[0])
	}
	if sign := c.marker(m, heading); sign != "" {
		*c.at(p) = cell{text: sign, ink: tintOf(l.Style, l.Style.Stroke), paper: c.at(p).paper}
		return
	}
	c.join(p, heading, l)
	if border := heading.step(p); c.at(border).arms != 0 {
		c.at(border).arms |= heading.opposite()
	}
}

func (c *canvas) marker(m diagram.Marker, heading arms) string {
	signs := unicodeMarkers
	if c.o.Characters == ASCII {
		signs = asciiMarkers
	}
	found := []rune(signs[m])
	if len(found) < 4 {
		return string(found)
	}
	return string(found[map[arms]int{up: 0, down: 1, left: 2, right: 3}[heading]])
}

func (c *canvas) box(b diagram.Box) {
	r, unicode := b.Rect, c.o.Characters == Unicode
	filled := cell{paper: tintOf(b.Style, b.Style.Fill)}
	if b.Shape == diagram.Bar || b.Shape == diagram.Activation {
		filled = cell{text: "#", ink: filled.paper}
		if unicode {
			filled.text = "█"
		}
	}
	if b.Shape == diagram.StartDot || b.Shape == diagram.EndDot {
		filled = cell{ink: filled.paper}
	}
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			at := c.at(diagram.Point{X: x, Y: y})
			if b.Transparency > 0 {
				filled.paper = at.paper
			}
			*at = filled
		}
	}
	middle := diagram.Point{X: r.X + (r.Width-1)/2, Y: r.Y + (r.Height-1)/2}
	switch b.Shape {
	case diagram.StartDot, diagram.EndDot:
		sign := map[diagram.Shape]string{diagram.StartDot: "*", diagram.EndDot: "@"}[b.Shape]
		if unicode {
			sign = map[diagram.Shape]string{diagram.StartDot: "●", diagram.EndDot: "◉"}[b.Shape]
		}
		c.at(middle).text = sign
		return
	case diagram.Bar, diagram.Activation, diagram.PlainText:
		return
	}
	if r.Width < 2 || r.Height < 2 {
		return
	}
	border := drawn(diagram.Line{Style: b.Style})
	x1, y1 := r.X+r.Width-1, r.Y+r.Height-1
	c.run(c.path([]diagram.Point{{X: r.X, Y: r.Y}, {X: x1, Y: r.Y}, {X: x1, Y: y1}, {X: r.X, Y: y1}, {X: r.X, Y: r.Y}}), border)
	if slices.Contains(softCorners, b.Shape) {
		for _, p := range []diagram.Point{{X: r.X, Y: r.Y}, {X: x1, Y: r.Y}, {X: x1, Y: y1}, {X: r.X, Y: y1}} {
			c.at(p).corner = soft
		}
	}
	for _, band := range b.Bands {
		if y := r.Y + band.Top + band.Height - 1; band.Kind == diagram.HeaderBand {
			c.run(c.path([]diagram.Point{{X: r.X, Y: y}, {X: x1, Y: y}}), border)
		}
	}
}

func (c *canvas) text(t diagram.Text) {
	for i, line := range t.Lines {
		line = c.o.printable(line)
		x := t.Rect.X
		if t.Role != diagram.MemberText {
			x += (t.Rect.Width - c.o.width(line)) / 2
		}
		for cluster := range clusters(line) {
			n := c.o.TextWidth(cluster)
			for k := range n {
				p := c.at(diagram.Point{X: x + k, Y: t.Rect.Y + i})
				*p = cell{text: cluster, ink: tint{fixed: t.Style.Text}, paper: p.paper}
				if k > 0 {
					p.text, p.cover = "", hidden
				}
			}
			x += n
		}
	}
}

func (c *canvas) lines() []string {
	rows := make([]string, c.size.Height)
	for y := range rows {
		row := c.cells[y*c.size.Width : (y+1)*c.size.Width]
		last := len(row)
		for last > 0 && row[last-1].text == "" && row[last-1].arms == 0 && row[last-1].cover == shown {
			last--
		}
		var b strings.Builder
		var ink, paper tint
		for _, cell := range row[:last] {
			if cell.cover == hidden {
				continue
			}
			if c.o.Coloring == Colored && (cell.ink != ink || cell.paper != paper) {
				ink, paper = cell.ink, cell.paper
				b.WriteString("\x1b[0m" + code(38, ink) + code(48, paper))
			}
			b.WriteString(c.sign(cell))
		}
		if ink != (tint{}) || paper != (tint{}) {
			b.WriteString("\x1b[0m")
		}
		rows[y] = b.String()
	}
	return rows
}

// seriesCodes are the colours of the terminal for series of data. The terminal sets them, so they suit its background.
var seriesCodes = [diagram.SeriesColors]int{4, 3, 6, 11, 5, 2, 12, 1, 8}

func code(kind int, t tint) string {
	if t.series > 0 {
		return fmt.Sprintf("\x1b[%d;5;%dm", kind, seriesCodes[t.series-1])
	}
	r, g, b, ok := t.fixed.RGB()
	if !ok {
		return ""
	}
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", kind, r, g, b)
}

func (c *canvas) sign(cell cell) string {
	if cell.text != "" {
		return cell.text
	}
	if cell.arms == 0 {
		return " "
	}
	flat, steep := cell.arms&(up|down) == 0, cell.arms&(left|right) == 0
	if c.o.Characters == ASCII {
		switch {
		case flat:
			return map[diagram.Stroke]string{diagram.Solid: "-", diagram.Dotted: ".", diagram.Dashed: "-", diagram.Thick: "="}[cell.stroke]
		case steep:
			return map[diagram.Stroke]string{diagram.Solid: "|", diagram.Dotted: ":", diagram.Dashed: ":", diagram.Thick: "#"}[cell.stroke]
		}
		return "+"
	}
	switch {
	case cell.stroke == diagram.Thick:
		return pick(heavy, cell.arms)
	case cell.stroke == diagram.Dotted && flat:
		return "┄"
	case cell.stroke == diagram.Dotted && steep:
		return "┆"
	case cell.stroke == diagram.Dashed && flat:
		return "╌"
	case cell.stroke == diagram.Dashed && steep:
		return "╎"
	case cell.corner == soft:
		return pick(curved, cell.arms)
	}
	return pick(light, cell.arms)
}

func pick(signs string, a arms) string { return string([]rune(signs)[a]) }
