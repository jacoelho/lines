package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines"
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

func (a arms) step(p lines.Point) lines.Point {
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
	stroke     lines.Stroke
	corner     corner
	text       string
	cover      cover
	ink, paper lines.Color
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
	size  lines.Size
	cells []cell
	o     Options
}

func newCanvas(size lines.Size, o Options) *canvas {
	return &canvas{size: size, cells: make([]cell, size.Width*size.Height), o: o}
}

func (c *canvas) at(p lines.Point) *cell {
	return &c.cells[p.Y*c.size.Width+p.X]
}

func (c *canvas) scene(s lines.Scene) {
	boxes := make(map[string]lines.Box, len(s.Boxes))
	for _, b := range s.Boxes {
		boxes[b.ID] = b
		if b.Shape == lines.Container {
			c.box(b)
		}
	}
	// A solid line without ends divides a box, so it is drawn over it.
	divides := func(l lines.Line) bool { return l.From == "" && l.To == "" && l.Stroke == lines.Solid }
	for _, l := range s.Lines {
		if !divides(l) {
			c.run(path(l.Points), l)
		}
	}
	for _, b := range s.Boxes {
		if b.Shape != lines.Container {
			c.box(b)
		}
	}
	for _, l := range s.Lines {
		if divides(l) {
			c.run(path(l.Points), l)
			continue
		}
		cells := path(l.Points)
		if b, ok := boxes[l.From]; ok {
			c.end(cells, b, l.Tail, l)
		}
		if b, ok := boxes[l.To]; ok {
			slices.Reverse(cells)
			c.end(cells, b, l.Head, l)
		}
	}
	for _, t := range s.Texts {
		c.text(t)
	}
}

// path lists every cell between the points of a line.
func path(points []lines.Point) []lines.Point {
	cells := []lines.Point{points[0]}
	for _, p := range points[1:] {
		for last := cells[len(cells)-1]; last != p; last = cells[len(cells)-1] {
			cells = append(cells, toward(last, p).step(last))
		}
	}
	return cells
}

func toward(from, to lines.Point) arms {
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

func (c *canvas) join(p lines.Point, a arms, l lines.Line) {
	cell := c.at(p)
	if cell.arms == 0 {
		cell.stroke = l.Stroke
		cell.ink = l.Style.Stroke
	} else if cell.stroke != l.Stroke {
		cell.stroke = lines.Solid
	}
	cell.arms |= a
}

func (c *canvas) run(cells []lines.Point, l lines.Line) {
	for i, p := range cells[1:] {
		a := toward(cells[i], p)
		c.join(cells[i], a, l)
		c.join(p, a.opposite(), l)
	}
}

func onBorder(p lines.Point, r lines.Rect) bool {
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	return p.X >= r.X && p.X <= right && p.Y >= r.Y && p.Y <= bottom &&
		(p.X == r.X || p.X == right || p.Y == r.Y || p.Y == bottom)
}

// end draws the sign of the line that starts at cells[0], in the cell beside the border of its box. A line
// without a sign is joined to the border.
func (c *canvas) end(cells []lines.Point, b lines.Box, m lines.Marker, l lines.Line) {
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
		*c.at(p) = cell{text: sign, ink: l.Style.Stroke, paper: c.at(p).paper}
		return
	}
	c.join(p, heading, l)
	if border := heading.step(p); c.at(border).arms != 0 {
		c.at(border).arms |= heading.opposite()
	}
}

func (c *canvas) marker(m lines.Marker, heading arms) string {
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

func (c *canvas) box(b lines.Box) {
	r := b.Rect
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			*c.at(lines.Point{X: x, Y: y}) = cell{paper: b.Style.Fill}
		}
	}
	unicode := c.o.Characters == Unicode
	middle := lines.Point{X: r.X + (r.Width-1)/2, Y: r.Y + (r.Height-1)/2}
	switch b.Shape {
	case lines.StartDot, lines.EndDot:
		sign := map[lines.Shape]string{lines.StartDot: "*", lines.EndDot: "@"}[b.Shape]
		if unicode {
			sign = map[lines.Shape]string{lines.StartDot: "●", lines.EndDot: "◉"}[b.Shape]
		}
		c.at(middle).text = sign
		return
	case lines.Bar:
		for y := r.Y; y < r.Y+r.Height; y++ {
			for x := r.X; x < r.X+r.Width; x++ {
				sign := "#"
				if unicode {
					sign = "█"
				}
				c.at(lines.Point{X: x, Y: y}).text = sign
			}
		}
		return
	}
	if r.Width < 2 || r.Height < 2 {
		return
	}
	border := lines.Line{Style: b.Style}
	x1, y1 := r.X+r.Width-1, r.Y+r.Height-1
	c.run(path([]lines.Point{{X: r.X, Y: r.Y}, {X: x1, Y: r.Y}, {X: x1, Y: y1}, {X: r.X, Y: y1}, {X: r.X, Y: r.Y}}), border)
	if b.Shape == lines.Rounded || b.Shape == lines.Stadium || b.Shape == lines.Circle {
		for _, p := range []lines.Point{{X: r.X, Y: r.Y}, {X: x1, Y: r.Y}, {X: x1, Y: y1}, {X: r.X, Y: y1}} {
			c.at(p).corner = soft
		}
	}
	for _, band := range b.Bands {
		if y := r.Y + band.Top + band.Height - 1; band.Kind == lines.HeaderBand {
			c.run(path([]lines.Point{{X: r.X, Y: y}, {X: x1, Y: y}}), border)
		}
	}
}

func (c *canvas) text(t lines.Text) {
	for i, line := range t.Lines {
		line = c.o.printable(line)
		x := t.Rect.X
		if t.Role != lines.MemberText {
			x += (t.Rect.Width - c.o.width(line)) / 2
		}
		for _, cluster := range clusters(line) {
			n := c.o.TextWidth(cluster)
			for k := range n {
				p := c.at(lines.Point{X: x + k, Y: t.Rect.Y + i})
				*p = cell{text: cluster, ink: t.Style.Text, paper: p.paper}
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
		var ink, paper lines.Color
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
		if ink != (lines.Color{}) || paper != (lines.Color{}) {
			b.WriteString("\x1b[0m")
		}
		rows[y] = b.String()
	}
	return rows
}

func code(kind int, color lines.Color) string {
	r, g, b, ok := color.RGB()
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
			return map[lines.Stroke]string{lines.Solid: "-", lines.Dotted: ".", lines.Dashed: "-", lines.Thick: "="}[cell.stroke]
		case steep:
			return map[lines.Stroke]string{lines.Solid: "|", lines.Dotted: ":", lines.Dashed: ":", lines.Thick: "#"}[cell.stroke]
		}
		return "+"
	}
	switch {
	case cell.stroke == lines.Thick:
		return pick(heavy, cell.arms)
	case cell.stroke == lines.Dotted && flat:
		return "┄"
	case cell.stroke == lines.Dotted && steep:
		return "┆"
	case cell.stroke == lines.Dashed && flat:
		return "╌"
	case cell.stroke == lines.Dashed && steep:
		return "╎"
	case cell.corner == soft:
		return pick(curved, cell.arms)
	}
	return pick(light, cell.arms)
}

func pick(signs string, a arms) string { return string([]rune(signs)[a]) }
