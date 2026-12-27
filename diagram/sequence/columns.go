package sequence

import (
	"cmp"
	"slices"
)

// wantRoom asks for the distances that steps need, which depend on the activations beside them.
func (l *layout) wantRoom() {
	before := func(c columnIndex, by across) { l.before[c] = max(l.before[c], by) }
	after := func(c columnIndex, by across) {
		l.after[c] = max(l.after[c], by)
		l.want(c, c+1, by+l.space.beside)
	}
	for c, bars := range l.bars {
		if len(bars) > 0 {
			after(columnIndex(c), l.reach(columnIndex(c), 0, l.y, rightwards))
		}
	}
	for _, m := range l.messages {
		if m.from == m.to {
			from := max(l.space.barWidth, l.reach(m.from, m.first, m.last, rightwards))
			after(m.from, l.loopText(from)+m.label.width)
			continue
		}
		left, right := min(m.from, m.to), max(m.from, m.to)
		bars := l.reach(left, m.first, m.last, rightwards) + l.reach(right, m.first, m.last, leftwards)
		by := max(m.label.width, l.space.beside) + max(2*l.space.beside, bars)
		if m.creates {
			by += l.names[m.to].width / 2
		}
		l.want(left, right, by)
	}
	for _, n := range l.notes {
		bottom := n.y + n.text.height
		wantBefore := func(left across) {
			before(n.first, left)
			if n.first > 0 {
				l.want(n.first-1, n.first, l.besideColumn(n.first-1, n.y, bottom)+left)
			}
		}
		switch {
		case n.side == LeftOf:
			wantBefore(n.text.width + l.space.beside)
		case n.side == RightOf:
			after(n.last, l.besideColumn(n.last, n.y, bottom)+n.text.width)
		case n.first == n.last:
			wantBefore(n.text.width / 2)
			after(n.last, n.text.width/2)
		default:
			wantBefore(l.space.beside)
			l.want(n.first, n.last, n.text.width-2*l.space.beside)
		}
	}
	l.separateGroups()
}

// separateGroups makes each group as wide as its label, and keeps what belongs to a group from what is beside it.
func (l *layout) separateGroups() {
	for i, g := range l.groups {
		wide := l.labels[i].width
		if g.first == g.last {
			l.before[g.first], l.after[g.first] = max(l.before[g.first], wide/2), max(l.after[g.first], wide-wide/2)
			continue
		}
		l.want(g.first, g.last, wide-l.before[g.first]-l.after[g.last])
	}
	for c := range columnIndex(max(0, len(l.columns)-1)) {
		left, right := l.groupOf[c], l.groupOf[c+1]
		if left == right {
			continue
		}
		by := l.after[c] + across(l.m.Gap.Width) + l.before[c+1]
		for _, g := range []groupIndex{left, right} {
			if g != noGroup {
				by += l.groupPadding()
			}
		}
		l.want(c, c+1, by)
	}
}

func (l *layout) groupPadding() across { return 2 * l.space.inset }

// besideColumn is the distance from a lifeline to what stands on its right, which leaves the activations free.
func (l *layout) besideColumn(c columnIndex, top, bottom down) across {
	return max(l.space.beside, l.reach(c, top, bottom, rightwards))
}

// settle ends the open activations and gives each column the leftmost place that keeps all distances.
func (l *layout) settle() {
	l.mark = l.y - l.space.row
	for _, o := range l.open {
		l.finish(o)
	}
	l.wantRoom()
	l.x = make([]across, len(l.columns))
	for i := range l.columns {
		for _, a := range l.apart[i] {
			l.x[i] = max(l.x[i], l.x[a.from]+a.by)
		}
	}
	for _, m := range l.messages {
		if m.from == m.to {
			x := max(l.edge(m.from, m.first, rightwards), l.edge(m.to, m.last, rightwards))
			l.widen(m.in, l.x[m.from]-l.space.beside, l.loopText(x)+m.label.width+l.space.inset)
			continue
		}
		left, right := min(m.from, m.to), max(m.from, m.to)
		l.widen(m.in, l.x[left]-l.space.beside, l.x[right]+l.besideColumn(right, m.first, m.last))
		if m.creates {
			width := l.names[m.to].width
			l.widen(m.in, l.x[m.to]-width/2, l.x[m.to]-width/2+width)
		}
	}
	for _, n := range l.notes {
		x := l.noteX(n)
		l.widen(n.in, x, x+l.noteWidth(n))
	}
	for i, f := range slices.Backward(l.frames) {
		if f.filled == empty && len(l.x) > 0 {
			f.left, f.right = l.x[0]-l.space.beside, l.x[len(l.x)-1]+l.space.beside
		}
		f.left, f.right = f.left-l.space.inset, f.right+l.space.inset
		if len(f.sections) == 0 {
			l.frames[i] = f
			l.widen(f.parent, f.left, f.right)
			continue
		}
		tab := extent{f.word.width + l.space.tab, f.word.height}
		f.wordX = l.besideBars(f.left+cmp.Or(l.space.tab, 2*l.space.inset), f.sections[0].y, tab)
		f.tabRight = f.wordX + tab.width
		for k, s := range f.sections {
			x := f.left + 2*l.space.inset
			if k == 0 {
				x = f.tabRight + max(1, l.space.inset)
				f.right = max(f.right, x+l.space.inset)
			} else {
				s.y += l.space.border
			}
			x = l.besideBars(x, s.y, extent{s.label.width, s.label.height})
			f.sections[k].labelX = x
			f.right = max(f.right, x+s.label.width+2*l.space.inset)
		}
		l.frames[i] = f
		l.widen(f.parent, f.left, f.right)
	}
}

func (l *layout) widen(i frameIndex, left, right across) {
	if i == noFrame {
		return
	}
	f := &l.frames[i]
	if f.filled == empty {
		f.left, f.right, f.filled = left, right, occupied
		return
	}
	f.left, f.right = min(f.left, left), max(f.right, right)
}

// besideBars moves a text to the right until no activation covers it.
func (l *layout) besideBars(x across, y down, t extent) across {
	if t.width == 0 {
		return x
	}
	gap := max(1, l.space.inset)
	for c := range l.columns {
		for _, b := range l.bars[c] {
			left := l.barX(columnIndex(c), b)
			right := left + l.space.barWidth
			if b.top < y+t.height && y < b.bottom && left < x+t.width && x < right+gap {
				x = right + gap
			}
		}
	}
	return x
}

func (l *layout) barX(c columnIndex, b bar) across {
	return l.x[c] - l.space.barWidth/2 + b.depth*l.space.barShift
}

type heading int

const (
	rightwards heading = iota
	leftwards
)

// edge is where a line meets a lifeline or the activation on it, seen from the side of the given heading.
func (l *layout) edge(c columnIndex, y down, side heading) across {
	if side == leftwards {
		return l.x[c] - l.reach(c, y, y, side)
	}
	return l.x[c] + l.reach(c, y, y, side)
}

// reach is the distance from a lifeline to where a line can meet the activations on it between two heights.
func (l *layout) reach(c columnIndex, top, bottom down, side heading) across {
	half := across(0)
	for _, b := range l.bars[c] {
		if b.top > bottom || b.bottom < top {
			continue
		}
		wide := l.space.barWidth / 2
		if side == rightwards {
			wide += b.depth * l.space.barShift
		}
		half = max(half, wide)
	}
	return half + across(l.space.cell)
}

func (l *layout) noteWidth(n note) across {
	return max(n.text.width, l.x[n.last]-l.x[n.first]+2*l.space.beside)
}

func (l *layout) noteX(n note) across {
	switch n.side {
	case LeftOf:
		return l.x[n.first] - l.space.beside - l.noteWidth(n)
	case RightOf:
		return l.x[n.last] + l.besideColumn(n.last, n.y, n.y+n.text.height)
	}
	return (l.x[n.first] + l.x[n.last] - l.noteWidth(n)) / 2
}
