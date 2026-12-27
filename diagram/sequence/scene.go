package sequence

import (
	"fmt"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

func rect(x across, y down, width across, height down) diagram.Rect {
	return diagram.Rect{X: int(x), Y: int(y), Width: int(width), Height: int(height)}
}

func point(x across, y down) diagram.Point { return diagram.Point{X: int(x), Y: int(y)} }

// The layers above the frames and lifelines.
const (
	messageLayer = iota + 1 // and activations, which messages cross, over the tabs of frames
	nodeLayer
)

// scene draws from the settled columns, and then moves everything so that it starts at 0.
func (l *layout) scene() diagram.Scene {
	var s diagram.Scene
	id := l.namer()
	frameIDs := make([]string, len(l.frames))
	var headers []diagram.Rect
	var dividers []diagram.Line
	for i, f := range l.frames {
		frameIDs[i] = id(frameWords[f.kind])
		b := diagram.Box{ID: frameIDs[i], Shape: diagram.Container, Rect: rect(f.left, f.top, f.right-f.left, f.bottom-f.top)}
		if f.parent != noFrame {
			b.Parent = frameIDs[f.parent]
		}
		s.Boxes = append(s.Boxes, b)
		put := func(x across, y down, t block, role diagram.TextRole) {
			if len(t.lines) == 0 {
				return
			}
			s.Texts = append(s.Texts, t.text(b.ID, x, y, role))
			headers = append(headers, rect(x, y, t.width, t.height))
		}
		if l.space.tab > 0 {
			tab := diagram.Box{
				ID: id(b.ID + " word"), Parent: b.ID, Layer: messageLayer, Shape: diagram.Tab,
				Rect: rect(f.left, f.top, f.tabRight-f.left, f.word.height+l.space.tabAbove+l.space.tabUnder),
			}
			s.Boxes = append(s.Boxes, tab)
			s.Texts = append(s.Texts, f.word.text(tab.ID, f.wordX, f.sections[0].y, diagram.NameText))
		} else {
			put(f.wordX, f.sections[0].y, f.word, diagram.NameText)
		}
		for k, part := range f.sections {
			y := part.y
			if k > 0 {
				dividers = append(dividers, diagram.Line{
					Points: []diagram.Point{point(f.left, y), point(f.right-across(l.space.cell), y)}, Stroke: diagram.Dashed, Role: diagram.GuideLine,
				})
				y += l.space.border
			}
			put(part.labelX, y, part.label, diagram.LabelText)
		}
	}
	bottom := l.y
	l.participants(&s, 0)
	for c := range l.columns {
		l.lifeline(&s, l.x[c], l.row, bottom, headers)
		for _, b := range l.bars[c] {
			s.Boxes = append(s.Boxes, diagram.Box{
				ID: id(l.columns[c].ID + " active"), Layer: messageLayer, Shape: diagram.Activation,
				Rect: rect(l.barX(columnIndex(c), b), b.top, l.space.barWidth, b.bottom-b.top),
			})
		}
	}
	s.Lines = append(s.Lines, dividers...)
	for _, m := range l.messages {
		l.drawMessage(&s, m)
	}
	for _, n := range l.notes {
		r := rect(l.noteX(n), n.y, l.noteWidth(n), n.text.height)
		b := diagram.Box{ID: id("note"), Layer: nodeLayer, Shape: diagram.Note, Rect: r}
		if n.in != noFrame {
			b.Parent = frameIDs[n.in]
		}
		s.Boxes = append(s.Boxes, b)
		s.Texts = append(s.Texts, l.within(b, n.text, diagram.MemberText))
	}
	if l.d.Rows == TopAndBottom {
		l.participants(&s, bottom)
		bottom += l.row
	}
	fit(&s, bottom)
	return s
}

// namer returns a function that makes IDs which no participant and no message has.
func (l *layout) namer() func(base string) string {
	count := map[string]int{}
	taken := make(map[string]bool, len(l.messageIDs))
	for _, id := range l.messageIDs {
		taken[id] = true
	}
	return func(base string) string {
		for {
			count[base]++
			name := fmt.Sprintf("%s %d", base, count[base])
			if _, participant := l.byID[name]; !participant && !taken[name] {
				return name
			}
		}
	}
}

// within places the text of a box, whose block includes the padding.
func (l *layout) within(b diagram.Box, t block, role diagram.TextRole) diagram.Text {
	width, height := t.width-2*across(l.m.Padding.Width), t.height-2*down(l.m.Padding.Height)
	return diagram.Text{Owner: b.ID, Lines: t.lines, Role: role, Rect: diagram.Rect{
		X: b.Rect.X + (b.Rect.Width-int(width))/2, Y: b.Rect.Y + (b.Rect.Height-int(height))/2,
		Width: int(width), Height: int(height),
	}}
}

func (l *layout) participants(s *diagram.Scene, y down) {
	for i, p := range l.columns {
		b := diagram.Box{ID: p.ID, Layer: nodeLayer, Rect: rect(l.x[i]-l.names[i].width/2, y, l.names[i].width, l.row)}
		s.Boxes = append(s.Boxes, b)
		s.Texts = append(s.Texts, l.within(b, l.names[i], diagram.LabelText))
	}
}

// lifeline draws a line that leaves out the texts of frames.
func (l *layout) lifeline(s *diagram.Scene, x across, top, bottom down, headers []diagram.Rect) {
	var hidden []diagram.Rect
	for _, r := range headers {
		if r.X-1 <= int(x) && int(x) <= r.X+r.Width {
			hidden = append(hidden, r)
		}
	}
	slices.SortFunc(hidden, func(a, b diagram.Rect) int { return a.Y - b.Y })
	add := func(from, to down) {
		if to -= down(l.space.cell); from < to {
			s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{point(x, from), point(x, to)}, Role: diagram.GuideLine})
		}
	}
	for _, r := range hidden {
		add(top, down(r.Y))
		top = down(r.Y + r.Height)
	}
	add(top, bottom)
}

func (l *layout) drawMessage(s *diagram.Scene, m message) {
	line := diagram.Line{ID: m.id, Layer: messageLayer, From: l.columns[m.from].ID, To: l.columns[m.to].ID, Stroke: m.stroke, Head: m.head}
	var x across
	if m.from == m.to {
		first, last := l.edge(m.from, m.first, rightwards), l.edge(m.to, m.last, rightwards)
		from := max(first, last)
		far := from + l.space.loop
		line.Points = []diagram.Point{point(first, m.first), point(far, m.first), point(far, m.last), point(last, m.last)}
		x = l.loopText(from)
	} else {
		start, end := rightwards, leftwards
		if m.from > m.to {
			start, end = leftwards, rightwards
		}
		a, b := l.edge(m.from, m.first, start), l.edge(m.to, m.last, end)
		line.Points = []diagram.Point{point(a, m.first), point(b, m.last)}
		x = min(a, b) + (max(a, b)-min(a, b)+across(l.space.cell)-m.label.width)/2
	}
	s.Lines = append(s.Lines, line)
	if len(m.number.lines) > 0 {
		s.Texts = append(s.Texts, m.number.text(m.id, x, m.labelY, diagram.NumberText))
	}
	if len(m.text.lines) > 0 {
		s.Texts = append(s.Texts, m.text.text(m.id, x+m.label.width-m.text.width, m.labelY, diagram.MessageText))
	}
}

// fit moves a scene to the left edge and sets its size.
func fit(s *diagram.Scene, height down) {
	if len(s.Boxes) == 0 {
		return
	}
	left, right := s.Boxes[0].Rect.X, 0
	for _, b := range s.Boxes {
		left = min(left, b.Rect.X)
	}
	for _, t := range s.Texts {
		left = min(left, t.Rect.X)
	}
	for i := range s.Boxes {
		r := &s.Boxes[i].Rect
		r.X -= left
		right = max(right, r.X+r.Width)
	}
	for i := range s.Texts {
		r := &s.Texts[i].Rect
		r.X -= left
		right = max(right, r.X+r.Width)
	}
	for _, line := range s.Lines {
		for i := range line.Points {
			line.Points[i].X -= left
			right = max(right, line.Points[i].X+1)
		}
	}
	s.Size = diagram.Size{Width: right, Height: int(height)}
}
