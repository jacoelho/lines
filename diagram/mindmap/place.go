package mindmap

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// usualLetters is about how many letters of a topic stand on one line when the medium has the width for them.
const usualLetters = 24

// sides says where the branches of the root stand.
type sides int

const (
	bothSides sides = iota
	rightSide
)

// arrange tries both sides and then the right side alone, with ever narrower lines, until the drawing fits the width of
// the medium. When none does, the drawing keeps its natural size.
func (t tree) arrange(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	texts := make([]string, len(t))
	for i, topic := range t {
		texts[i] = topic.text
	}
	var natural diagram.Scene
	for i, limit := range lettering.WrapWidths(m, texts, usualLetters, diagram.LabelText) {
		written, err := t.write(ctx, m, limit)
		if err != nil {
			return diagram.Scene{}, err
		}
		for _, where := range []sides{bothSides, rightSide} {
			s := t.place(m, written, where)
			if m.MaxWidth == 0 || s.Size.Width <= m.MaxWidth {
				return s, nil
			}
			if i == 0 && where == bothSides {
				natural = s
			}
		}
	}
	return natural, nil
}

// written is the text of a topic in lines, and the size of the box around them.
type written struct {
	lines     []string
	role      diagram.TextRole
	text, box diagram.Size
}

func (t tree) write(ctx context.Context, m diagram.Medium, limit int) ([]written, error) {
	all := make([]written, len(t))
	for i, topic := range t {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		w := written{role: diagram.LabelText}
		if i == 0 || topic.depth == 1 && len(topic.below) > 0 && !lettering.InCells(m) {
			w.role = diagram.NameText
		}
		text := topic.text
		if m.Sign != nil {
			if sign := m.Sign(topic.shape); sign != "" {
				text = sign + " " + text
			}
		}
		w.lines, w.text = lettering.WrapToSize(m, text, limit, w.role)
		w.box = room(topic.shape, w.text, m)
		all[i] = w
	}
	return all, nil
}

// room returns the size of a box that has a text inside its outline.
func room(shape diagram.Shape, text diagram.Size, m diagram.Medium) diagram.Size {
	pad := m.Padding
	if shape == diagram.PlainText {
		return diagram.Size{Width: text.Width + pad.Width, Height: text.Height}
	}
	box := diagram.Size{Width: text.Width + 2*pad.Width, Height: text.Height + 2*pad.Height}
	if lettering.InCells(m) {
		return box
	}
	switch shape {
	case diagram.Circle:
		side := max(text.Width, text.Height)
		for side*side < text.Width*text.Width+text.Height*text.Height {
			side++
		}
		return diagram.Size{Width: side + pad.Width, Height: side + pad.Width}
	case diagram.Hexagon:
		box.Width += box.Height / 2
	case diagram.Cloud, diagram.Bang:
		box.Width, box.Height = box.Width+pad.Width, box.Height+pad.Width
	}
	return box
}

// placed is where a topic stands. A topic with all below it takes the rows from above its middle to below it.
type placed struct {
	middle       int // from that of the topic that it branches out from, and then in the drawing
	above, below int
	port         int // vertical offset of the branch on its parent
	left         bool
}

type placing struct {
	tree
	m       diagram.Medium
	written []written
	at      []placed
	cells   bool
}

func (t tree) place(m diagram.Medium, all []written, where sides) diagram.Scene {
	p := placing{tree: t, m: m, written: all, at: make([]placed, len(t)), cells: lettering.InCells(m)}
	for i := len(t) - 1; i > 0; i-- {
		p.at[i].above, p.at[i].below = p.stack(i, t[i].below)
		p.enclose(i)
	}
	right, left := t[0].below, []int(nil)
	if where == bothSides {
		right, left = p.split(t[0].below)
	}
	rightAbove, rightBelow := p.stack(0, right)
	leftAbove, leftBelow := p.stack(0, left)
	p.at[0].above, p.at[0].below = max(rightAbove, leftAbove), max(rightBelow, leftBelow)
	p.enclose(0)
	p.at[0].middle = p.at[0].above
	for _, i := range left {
		p.at[i].left = true
	}
	for i := range t {
		for _, below := range t[i].below {
			p.at[below].middle += p.at[i].middle
			p.at[below].left = p.at[below].left || p.at[i].left
		}
	}
	return p.scene()
}

// enclose makes room for the box of a topic beside those below it.
func (p placing) enclose(i int) {
	height := p.written[i].box.Height
	p.at[i].above, p.at[i].below = max(p.at[i].above, height/2), max(p.at[i].below, height-height/2)
}

// stack puts topics below each other, and returns the rows that they take on both sides of the topic that they branch out
// from. That one stands at the middle between the first and the last one, or beside the one in the middle.
func (p placing) stack(parent int, topics []int) (above, below int) {
	if len(topics) == 0 {
		return 0, 0
	}
	y := 0
	for k, i := range topics {
		if k > 0 {
			y += p.between(topics[k-1], i)
		}
		p.at[i].middle = y + p.at[i].above
		y += p.at[i].above + p.at[i].below
	}
	middle := (p.at[topics[0]].middle + p.at[topics[len(topics)-1]].middle) / 2
	if centre := p.at[topics[len(topics)/2]].middle; len(topics)%2 == 1 && max(centre-middle, middle-centre) <= p.m.Gap.Height/2 {
		middle = centre // a straight line instead of one with a bend that is too small to see
	}
	for k, i := range topics {
		p.at[i].middle -= middle
		if !p.cells && len(topics) > 1 {
			spread := min(p.written[parent].box.Height/4, len(topics)*p.m.Gap.Height/8)
			p.at[i].port = (2*k - len(topics) + 1) * spread / (len(topics) - 1)
		}
	}
	return middle, y - middle
}

// between returns the space between two topics, which is none for two of one row in a terminal.
func (p placing) between(a, b int) int {
	row := func(i int) bool { return p.at[i].above+p.at[i].below == 1 }
	if row(a) && row(b) {
		return 0
	}
	return p.m.Gap.Height / 2
}

// split puts the middle branch on the left when it balances either side equally in an image.
func (p placing) split(branches []int) (right, left []int) {
	total := 0
	for _, i := range branches {
		total += p.at[i].above + p.at[i].below
	}
	taken := 0
	for k, i := range branches {
		height := p.at[i].above + p.at[i].below
		if 2*taken >= total || !p.cells && k > 0 && 2*taken+height == total {
			return branches[:k], branches[k:]
		}
		taken += height
	}
	return branches, nil
}

// scene gives each depth a column on each side of the root, as wide as its widest topic.
func (p placing) scene() diagram.Scene {
	last := 0
	for _, topic := range p.tree {
		last = max(last, topic.depth)
	}
	width := map[bool][]int{false: make([]int, last+1), true: make([]int, last+1)}
	for i, topic := range p.tree {
		column := &width[p.at[i].left][topic.depth]
		*column = max(*column, p.written[i].box.Width)
	}
	span := p.m.Gap.Width + p.m.Gap.Width/2
	if p.cells {
		span = p.m.Gap.Width
	}
	near := map[bool][]int{false: make([]int, last+1), true: make([]int, last+1)} // edges of the columns on the side of the root
	size := diagram.Size{Width: p.written[0].box.Width, Height: p.at[0].above + p.at[0].below}
	for depth := 1; depth <= last; depth++ {
		for _, left := range []bool{false, true} {
			before := width[left][depth-1]
			if depth == 1 {
				before = 0
			}
			near[left][depth] = near[left][depth-1] + before + span
			if width[left][depth] > 0 && !left {
				size.Width = max(size.Width, p.written[0].box.Width+near[left][depth]+width[left][depth])
			}
		}
	}
	root := 0
	for depth := 1; depth <= last; depth++ {
		if width[true][depth] > 0 {
			root = near[true][depth] + width[true][depth]
		}
	}
	size.Width += root
	s := diagram.Scene{Size: size}
	for i := range p.tree {
		s.Boxes = append(s.Boxes, p.box(i, root, near))
	}
	for i, topic := range p.tree {
		s.Texts = append(s.Texts, p.texts(i, s.Boxes[i].Rect)...)
		for _, below := range topic.below {
			s.Lines = append(s.Lines, p.branch(i, below, s.Boxes, span))
		}
	}
	return s
}

func (p placing) box(i, root int, near map[bool][]int) diagram.Box {
	topic, size, at := p.tree[i], p.written[i].box, p.at[i]
	b := diagram.Box{ID: topic.id, Shape: topic.shape}
	b.Rect = diagram.Rect{X: root, Y: at.middle - size.Height/2, Width: size.Width, Height: size.Height}
	switch {
	case i > 0 && at.left:
		b.Rect.X = root - near[true][topic.depth] - size.Width
	case i > 0:
		b.Rect.X = root + p.written[0].box.Width + near[false][topic.depth]
	}
	if !p.cells { // the terminal does not tell the colour of the text from that of the box
		b.Style.Series = topic.series
		b.Style.Tint = topic.series > 0 && topic.shape != diagram.PlainText
	}
	return b
}

// texts returns the text of a topic. The lines of one without an outline start or end where its branch does.
func (p placing) texts(i int, box diagram.Rect) []diagram.Text {
	w, id := p.written[i], p.tree[i].id
	rect := diagram.Rect{X: box.X + (box.Width-w.text.Width)/2, Y: box.Y + (box.Height-w.text.Height)/2, Width: w.text.Width, Height: w.text.Height}
	if i == 0 || p.tree[i].shape != diagram.PlainText {
		return []diagram.Text{{Owner: id, Lines: w.lines, Role: w.role, Rect: rect}}
	}
	texts := make([]diagram.Text, len(w.lines))
	for k, line := range w.lines {
		size := p.m.Measure(line, w.role)
		at := diagram.Rect{X: rect.X, Y: rect.Y, Width: size.Width, Height: size.Height}
		if p.at[i].left {
			at.X += rect.Width - size.Width
		}
		texts[k] = diagram.Text{Owner: id, Lines: []string{line}, Role: w.role, Rect: at}
		rect.Y += size.Height
	}
	return texts
}

// branch joins a topic to one below it.
func (p placing) branch(from, to int, boxes []diagram.Box, span int) diagram.Line {
	a, b := boxes[from].Rect, boxes[to].Rect
	outside := 0 // from the edge of a box to the first cell beside it, on its left
	if p.cells {
		outside = 1
	}
	start := diagram.Point{X: a.X + a.Width, Y: p.at[from].middle}
	end := diagram.Point{X: b.X - outside, Y: p.at[to].middle}
	turn := b.X - span/2
	if p.at[to].left {
		start.X, end.X = a.X-outside, b.X+b.Width
		turn = end.X + span/2 - outside
	}
	line := diagram.Line{
		ID: p.tree[from].id + "->" + p.tree[to].id, From: p.tree[from].id, To: p.tree[to].id,
		Style: diagram.Style{Series: p.tree[to].series},
	}
	if !p.cells {
		start.Y += p.at[to].port
		turn = (start.X + end.X) / 2
		line.Layer = -1
	}
	if start.Y == end.Y {
		line.Points = []diagram.Point{start, end}
	} else {
		line.Cubic = !p.cells
		line.Points = []diagram.Point{start, {X: turn, Y: start.Y}, {X: turn, Y: end.Y}, end}
	}
	return line
}
