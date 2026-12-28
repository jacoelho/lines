package sequence

import "github.com/jacoelho/lines/diagram"

var shapes = map[ParticipantKind]diagram.Shape{
	Plain: diagram.Rectangle, Actor: diagram.Person, Boundary: diagram.Boundary, Control: diagram.Control, Entity: diagram.Entity,
	Database: diagram.Cylinder, Collections: diagram.StackedRectangle, Queue: diagram.HorizontalCylinder,
}

// header is what stands for a participant at an end of its lifeline: a box with the label in it, or a symbol with the
// label below it.
type header struct {
	label  block
	shape  diagram.Shape
	symbol extent // 0 when the label is in the box
	lid    down   // part of the box above the label
	end    across // part of the box to the right of the label
	width  across
	height down
}

func (l *layout) header(p Participant) header {
	h := header{shape: shapes[p.Kind]}
	sign := ""
	if l.m.Sign != nil {
		sign = l.m.Sign(h.shape)
	}
	if sign != "" {
		h.label = l.block(sign+" "+p.Label, diagram.LabelText)
	} else {
		h.label = l.block(p.Label, diagram.LabelText)
		switch p.Kind {
		case Actor, Boundary, Control, Entity:
			h.symbol = extent{across(l.m.Gap.Width * 5 / 3), down(l.m.Gap.Height * 3 / 2)}
			h.width, h.height = max(h.symbol.width, h.label.width), h.symbol.height+l.space.underText+h.label.height
			return h
		case Database:
			h.lid = 2 * l.space.border
		case Collections: // the sheets behind the front one stand out by this much
			h.lid, h.end = 10, 10
		case Queue: // the round end takes this much more than the other one
			h.end = 8
		}
	}
	box := l.boxed(h.label)
	h.width, h.height = box.width+h.end, box.height+h.lid
	return h
}

// heads measures the participants and their groups, and starts the steps below them.
func (l *layout) heads() {
	l.apart = make([][]apart, len(l.columns))
	l.before, l.after = make([]across, len(l.columns)), make([]across, len(l.columns))
	for i, p := range l.columns {
		h := l.header(p)
		l.names = append(l.names, h)
		l.row = max(l.row, h.height)
		l.before[i], l.after[i] = h.width/2, h.width-h.width/2
		if i > 0 {
			l.want(columnIndex(i-1), columnIndex(i), l.after[i-1]+across(l.m.Gap.Width)+h.width/2)
		}
	}
	for _, g := range l.d.Groups {
		label := l.block(g.Label, diagram.LabelText)
		l.labels = append(l.labels, label)
		l.top = max(l.top, l.space.border)
		if label.height > 0 {
			l.top = max(l.top, 2*l.space.border+label.height-down(l.space.cell))
		}
	}
	l.y = l.top + l.row
	l.mark = l.y
	l.born, l.ended = make([]down, len(l.columns)), make([]down, len(l.columns))
	for i := range l.columns {
		l.born[i] = l.y
	}
}

// place adds the header of a column. A label below a symbol stands at the lifeline when the lifeline is below it.
func (l *layout) place(s *diagram.Scene, c columnIndex, y down, lifeline side) {
	h := l.names[c]
	b := diagram.Box{ID: l.columns[c].ID, Layer: nodeLayer, Shape: h.shape, Rect: rect(l.x[c]-h.width/2, y, h.width, l.row)}
	labelY := y + h.lid + (l.row-h.lid-h.label.height)/2
	if h.symbol.height > 0 {
		if lifeline == below {
			y += l.row - h.height
		}
		b.Rect = rect(l.x[c]-h.symbol.width/2, y, h.symbol.width, h.symbol.height)
		labelY = y + h.height - h.label.height
	}
	s.Boxes = append(s.Boxes, b)
	s.Texts = append(s.Texts, h.label.text(b.ID, l.x[c]-h.width/2+(h.width-h.end-h.label.width)/2, labelY, diagram.LabelText))
}

// side is where the lifeline of a header is.
type side int

const (
	below side = iota
	above
)
