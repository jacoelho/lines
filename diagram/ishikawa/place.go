package ishikawa

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// About how many letters of a text stand on one line when the medium has the width for them.
const (
	causeLetters  = 24
	effectLetters = 20
)

// arrange tries ever narrower lines until the drawing fits the width of the medium. When none does, the drawing keeps
// its natural size.
func (f fish) arrange(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	texts := []string{f.effect}
	for _, c := range f.causes {
		texts = append(texts, c.text)
	}
	widest := m.Measure("n", diagram.NameText).Width * effectLetters
	var natural diagram.Scene
	for i, limit := range lettering.WrapWidths(m, texts, causeLetters, diagram.LabelText) {
		p := placing{fish: f, m: m, cells: lettering.InCells(m), step: m.Gap.Width}
		if p.cells {
			p.step, p.beside = 3, 1
		} else {
			p.m.Padding.Width = 3 * m.Padding.Width / 4
			p.m.Padding.Height = 3 * m.Padding.Height / 4
			p.step = 3 * m.Gap.Width / 4
		}
		p.head = p.write(f.effect, min(limit, widest), diagram.NameText)
		for _, c := range f.causes {
			if err := ctx.Err(); err != nil {
				return diagram.Scene{}, err
			}
			role := diagram.MemberText
			if c.depth == 1 {
				role = diagram.LabelText
			}
			p.written = append(p.written, p.write(c.text, limit, role))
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

type written struct {
	lines []string
	role  diagram.TextRole
	size  diagram.Size
}

type placing struct {
	fish
	m       diagram.Medium
	head    written
	written []written // of each cause
	cells   bool
	step    int // between the line that holds a cause and the one that holds its own causes
	beside  int // from the edge of a box to the first cell before it
}

func (p placing) write(text string, limit int, role diagram.TextRole) written {
	lines, size := lettering.WrapToSize(p.m, text, limit, role)
	return written{lines, role, size}
}

func (p placing) framed(w written) diagram.Size {
	return diagram.Size{Width: w.size.Width + 2*p.m.Padding.Width, Height: w.size.Height + 2*p.m.Padding.Height}
}

// between returns the space between two causes, which is none for two of one row in a terminal.
func (p placing) between(a, b int) int {
	if p.cells && p.written[a].size.Height == 1 && p.written[b].size.Height == 1 {
		return 0
	}
	return p.m.Gap.Height / 3
}

// around is the space at the spine and at the box of a bone.
func (p placing) around() int {
	if p.cells {
		return 0
	}
	return p.m.Gap.Height / 3
}

// extent is the room of a bone beside its line and from the spine to its outer end.
type extent struct{ left, right, height int }

func (p placing) extent(b bone) extent {
	box := p.framed(p.written[b.first])
	e := extent{left: box.Width / 2, right: box.Width - box.Width/2, height: box.Height + 2*p.around()}
	for i := b.first + 1; i < b.end; i++ {
		e.left = max(e.left, p.reach(i)+p.written[i].size.Width+p.m.Padding.Width)
		e.height += p.written[i].size.Height
		if i > b.first+1 {
			e.height += p.between(i-1, i)
		}
	}
	if p.cells && b.end == b.first+1 {
		e.height++ // for the line between the box and the spine
	}
	return e
}

// reach returns how far a cause ends from the line of its bone.
func (p placing) reach(i int) int {
	steps := p.causes[i].depth - 1
	if p.causes[i].holds {
		steps++
	}
	return steps*p.step - p.beside
}

func (p placing) scene() diagram.Scene {
	extents := make([]extent, len(p.bones))
	head := p.framed(p.head)
	above, below := head.Height/2, head.Height-head.Height/2
	for i, b := range p.bones {
		extents[i] = p.extent(b)
		if i%2 == 0 {
			above = max(above, extents[i].height)
		} else {
			below = max(below, extents[i].height+p.beside)
		}
	}
	s := diagram.Scene{Size: diagram.Size{Height: above + below}}
	x := 0
	for i := 0; i < len(p.bones); i += 2 {
		pair := extents[i]
		if i+1 < len(p.bones) {
			pair.left, pair.right = max(pair.left, extents[i+1].left), max(pair.right, extents[i+1].right)
		}
		lean := 0
		if !p.cells {
			lean = min(pair.right, 2*p.m.Gap.Width, min(above, below)/2)
		}
		p.addBone(&s, p.bones[i], x+pair.left, above, 0, lean)
		if i+1 < len(p.bones) {
			p.addBone(&s, p.bones[i+1], x+pair.left, above, s.Size.Height, lean)
		}
		x += pair.left + pair.right + p.m.Gap.Width
	}
	x = max(x, 3*p.m.Gap.Width)
	s.Lines = append(s.Lines, diagram.Line{
		ID: "spine", To: effectID, Points: []diagram.Point{{Y: above}, {X: x - p.beside, Y: above}},
		Stroke: diagram.Thick, Head: diagram.ArrowMarker,
	})
	box := diagram.Rect{X: x, Y: above - head.Height/2, Width: head.Width, Height: head.Height}
	s.Boxes = append(s.Boxes, diagram.Box{ID: effectID, Shape: diagram.Rounded, Rect: box})
	s.Texts = append(s.Texts, inside(effectID, p.head, box))
	s.Size.Width = x + head.Width
	return s
}

func inside(owner string, w written, box diagram.Rect) diagram.Text {
	return diagram.Text{Owner: owner, Lines: w.lines, Role: w.role, Rect: diagram.Rect{
		X: box.X + (box.Width-w.size.Width)/2, Y: box.Y + (box.Height-w.size.Height)/2, Width: w.size.Width, Height: w.size.Height,
	}}
}

// addBone draws a bone from its outer end at the top or the bottom of the drawing to the spine. Its causes are next to
// its box, and in the order of reading on both sides of the spine.
func (p placing) addBone(s *diagram.Scene, b bone, x, spine, outer, lean int) {
	first := p.causes[b.first]
	size := p.framed(p.written[b.first])
	box := diagram.Rect{X: x - size.Width/2, Y: outer, Width: size.Width, Height: size.Height}
	y, start := box.Height+p.around(), box.Height
	if outer > 0 {
		box.Y = outer - box.Height
		y, start = outer-p.extent(b).height+p.around(), box.Y-p.beside
	}
	style := diagram.Style{Series: first.series}
	s.Boxes = append(s.Boxes, diagram.Box{ID: first.id, Rect: box, Style: diagram.Style{Series: first.series, Tint: true}})
	s.Texts = append(s.Texts, inside(first.id, p.written[b.first], box))
	s.Lines = append(s.Lines, diagram.Line{
		ID: first.id + "->spine", From: first.id, Points: []diagram.Point{{X: x, Y: start}, {X: x + lean, Y: spine}}, Style: style,
	})
	middles := make([]int, b.end-b.first)
	for i := b.first + 1; i < b.end; i++ {
		c, w := p.causes[i], p.written[i]
		if i > b.first+1 {
			y += p.between(i-1, i)
		}
		pad := p.m.Padding.Width
		rect := diagram.Rect{X: x - p.reach(i) - w.size.Width - pad, Y: y, Width: w.size.Width + pad, Height: w.size.Height}
		s.Boxes = append(s.Boxes, diagram.Box{ID: c.id, Shape: diagram.PlainText, Rect: rect})
		s.Texts = append(s.Texts, p.beforeLine(c.id, w, rect)...)
		middle := y + w.size.Height/2
		middles[i-b.first] = middle
		holder := x - (c.depth-2)*p.step
		if c.depth == 2 && lean > 0 {
			holder += int(float64(lean)*float64(middle-start)/float64(spine-start) + 0.5)
		}
		points := []diagram.Point{{X: rect.X + rect.Width, Y: middle}, {X: holder, Y: middle}}
		id := first.id
		if c.depth > 2 {
			id = p.causes[c.parent].id
			points = append(points, diagram.Point{X: holder, Y: middles[c.parent-b.first]})
		}
		s.Lines = append(s.Lines, diagram.Line{ID: c.id + "->" + id, From: c.id, Points: points, Style: style})
		y += w.size.Height
	}
}

// beforeLine aligns every line of a text at the right, where the line of the cause starts.
func (p placing) beforeLine(owner string, w written, box diagram.Rect) []diagram.Text {
	texts := make([]diagram.Text, len(w.lines))
	y, right := box.Y, box.X+box.Width-p.m.Padding.Width/2
	for i, line := range w.lines {
		size := p.m.Measure(line, w.role)
		texts[i] = diagram.Text{Owner: owner, Lines: []string{line}, Role: w.role, Rect: diagram.Rect{X: right - size.Width, Y: y, Width: size.Width, Height: size.Height}}
		y += size.Height
	}
	return texts
}
