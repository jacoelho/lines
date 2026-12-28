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
	l.drawGroups(&s, id)
	frameIDs, headers, dividers := l.drawFrames(&s, id)
	for c := range l.columns {
		c := columnIndex(c)
		l.place(&s, c, l.born[c]-l.row, below)
		l.lifeline(&s, c, headers)
		for _, b := range l.bars[c] {
			s.Boxes = append(s.Boxes, diagram.Box{
				ID: id(l.columns[c].ID + " active"), Layer: messageLayer, Shape: diagram.Activation,
				Rect: rect(l.barX(c, b), b.top, l.space.barWidth, b.bottom-b.top),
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
		for c := range l.columns {
			if l.ended[c] == 0 {
				l.place(&s, columnIndex(c), l.y, above)
			}
		}
	}
	fit(&s, l.bottom())
	return s
}

// bottom is where the drawing ends.
func (l *layout) bottom() down {
	bottom := l.y
	if l.d.Rows == TopAndBottom {
		bottom += l.row
	}
	if len(l.groups) > 0 {
		bottom += l.space.border
	}
	return bottom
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

// lifeline draws a line that leaves out the texts of frames, with a cross where a destroyed participant ends.
func (l *layout) lifeline(s *diagram.Scene, c columnIndex, headers []diagram.Rect) {
	x, top, bottom, end := l.x[c], l.born[c], l.y, diagram.NoMarker
	if l.ended[c] > 0 {
		bottom, end = l.ended[c], diagram.CrossMarker
	}
	var hidden []diagram.Rect
	for _, r := range headers {
		if r.X-1 <= int(x) && int(x) <= r.X+r.Width {
			hidden = append(hidden, r)
		}
	}
	slices.SortFunc(hidden, func(a, b diagram.Rect) int { return a.Y - b.Y })
	add := func(from, to down, end diagram.Marker) {
		if to -= down(l.space.cell); from < to {
			s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{point(x, from), point(x, to)}, Role: diagram.GuideLine, Head: end})
		}
	}
	for _, r := range hidden {
		if down(r.Y) >= bottom {
			break
		}
		if down(r.Y+r.Height) <= top {
			continue
		}
		add(top, down(r.Y), diagram.NoMarker)
		top = down(r.Y + r.Height)
	}
	add(top, bottom, end)
}

func (l *layout) drawMessage(s *diagram.Scene, m message) {
	line := diagram.Line{ID: m.id, Layer: messageLayer, From: l.columns[m.from].ID, To: l.columns[m.to].ID, Stroke: m.stroke, Tail: m.tail, Head: m.head}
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
		if h := l.names[m.to]; m.creates && m.from < m.to {
			b = l.x[m.to] - h.width/2 - across(l.space.cell)
		} else if m.creates {
			b = l.x[m.to] - h.width/2 + h.width
		}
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

func (l *layout) drawGroups(s *diagram.Scene, id func(string) string) {
	for i, g := range l.groups {
		left, right := l.x[g.first]-l.before[g.first]-l.groupPadding(), l.x[g.last]+l.after[g.last]+l.groupPadding()
		b := diagram.Box{
			ID: id("group"), Shape: diagram.Container, Rect: rect(left, 0, right-left, l.bottom()),
			Style: diagram.Style{Fill: l.d.Groups[i].Fill}, Transparency: l.d.Groups[i].Transparency,
		}
		s.Boxes = append(s.Boxes, b)
		if label := l.labels[i]; len(label.lines) > 0 {
			s.Texts = append(s.Texts, label.text(b.ID, left+(right-left-label.width)/2, l.space.border, diagram.LabelText))
		}
	}
}

func (l *layout) drawFrames(s *diagram.Scene, id func(string) string) ([]string, []diagram.Rect, []diagram.Line) {
	frameIDs := make([]string, len(l.frames))
	var headers []diagram.Rect
	var dividers []diagram.Line
	for i, f := range l.frames {
		word := frameWords[f.kind]
		if len(f.sections) == 0 {
			word = "region"
		}
		frameIDs[i] = id(word)
		b := diagram.Box{ID: frameIDs[i], Shape: diagram.Container, Rect: rect(f.left, f.top, f.right-f.left, f.bottom-f.top)}
		b.Style.Fill, b.Transparency = f.region.Fill, f.region.Transparency
		if f.parent != noFrame {
			b.Parent = frameIDs[f.parent]
		}
		s.Boxes = append(s.Boxes, b)
		if len(f.sections) == 0 {
			continue
		}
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
	return frameIDs, headers, dividers
}
