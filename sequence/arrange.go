package sequence

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/textwrap"
)

// Lengths and places across the drawing and down it.
type (
	across int
	down   int
)

// spacing holds the distances of one medium. In a terminal a line covers a whole cell, and in an image it
// has no thickness, so cell is 1 or 0.
type spacing struct {
	cell      int
	beside    across // from a lifeline to what stands beside it
	inset     across // from the border of a frame to what it holds
	loop      across
	barWidth  across
	barShift  across // between nested activations
	row       down   // between steps
	border    down   // of a frame
	underText down
	loopDepth down
}

func spacingFor(m lines.Medium) spacing {
	wide, high := across(m.Gap.Width), down(m.Gap.Height)
	s := spacing{
		beside: wide / 2, inset: max(1, wide/4), loop: wide, barWidth: 10, barShift: 5,
		row: max(1, high/2), border: max(1, high/4), underText: high / 6, loopDepth: max(2, high*2/3),
	}
	if figure.InCells(m) {
		s.cell, s.barWidth, s.barShift = 1, 1, 1
	}
	return s
}

// Arrange places the sequence diagram for a medium. The seeds have no effect.
func (d Diagram) Arrange(ctx context.Context, m lines.Medium, o lines.Options) (lines.Scene, error) {
	if err := ctx.Err(); err != nil {
		return lines.Scene{}, err
	}
	if err := figure.CheckMedium(m); err != nil {
		return lines.Scene{}, err
	}
	c, err := d.cast(o)
	if err != nil {
		return lines.Scene{}, err
	}
	s, err := d.fitted(ctx, m, c)
	if err != nil {
		return lines.Scene{}, err
	}
	figure.AddTitle(&s, d.Title, m)
	return s, nil
}

// fitted returns the natural arrangement when that is within the width of the medium or when none is, and
// otherwise the one with the longest lines of text that is.
func (d Diagram) fitted(ctx context.Context, m lines.Medium, c cast) (lines.Scene, error) {
	natural, err := d.arrange(ctx, m, c, 0)
	if err != nil || m.MaxWidth <= 0 || natural.Size.Width <= m.MaxWidth {
		return natural, err
	}
	width := func(s string) int { return m.Measure(s, lines.LabelText).Width }
	for _, limit := range textwrap.Limits(c.texts, width) {
		s, err := d.arrange(ctx, m, c, limit)
		if err != nil {
			return lines.Scene{}, err
		}
		if s.Size.Width <= m.MaxWidth {
			return s, nil
		}
	}
	return natural, nil
}

func (d Diagram) arrange(ctx context.Context, m lines.Medium, c cast, limit int) (lines.Scene, error) {
	l := layout{ctx: ctx, m: m, d: d, cast: c, limit: limit, space: spacingFor(m), bars: make([][]bar, len(c.columns))}
	l.heads()
	l.lead = l.space.row
	if err := l.steps(d.Steps, noFrame); err != nil {
		return lines.Scene{}, err
	}
	l.y += l.space.row
	l.settle()
	return l.scene(), nil
}

// block is a wrapped text with its size.
type block struct {
	lines  []string
	width  across
	height down
}

type frameIndex int

const noFrame frameIndex = -1

type (
	message struct {
		id          string
		from, to    columnIndex
		text        block
		textY       down
		first, last down // of the line, which differ for a loop
		stroke      lines.Stroke
		head        lines.Marker
		in          frameIndex
	}
	note struct {
		first, last columnIndex
		side        Side
		text        block
		y           down
		in          frameIndex
	}
	bar struct {
		depth       across
		top, bottom down
	}
	section struct {
		label  block
		labelX across
		y      down
	}
	frame struct {
		parent      frameIndex
		word        block
		wordX       across
		kind        FrameKind
		sections    []section
		top, bottom down
		left, right across
		filled      filling
	}
	// apart asks for a distance between the lifelines of two columns.
	apart struct {
		from columnIndex
		by   across
	}
)

// filling says whether the sides of a frame are known from something it holds.
type filling int

const (
	empty filling = iota
	occupied
)

// layout first runs through the steps to find all heights and the distances they need, then settles the
// columns, and then draws.
type layout struct {
	cast
	ctx   context.Context
	m     lines.Medium
	d     Diagram
	limit int
	space spacing

	names    []block // of the columns
	row      down    // height of a participant
	y        down    // end of what stands so far
	lead     down    // space before the next step
	mark     down    // where an activation starts or ends
	messages []message
	notes    []note
	frames   []frame
	bars     [][]bar  // by columnIndex
	open     []opened // activations without an end
	apart    [][]apart
	x        []across // of the lifelines
}

type opened struct {
	column columnIndex
	bar    int
}

func (l *layout) block(text string, role lines.TextRole) block {
	if text == "" {
		return block{}
	}
	width := func(s string) int { return l.m.Measure(s, role).Width }
	b := block{lines: textwrap.Wrap(text, l.limit, width)}
	size := figure.Measure(l.m, b.lines, role)
	b.width, b.height = across(size.Width), down(size.Height)
	return b
}

func (l *layout) boxed(b block) block {
	b.width += 2 * across(l.m.Padding.Width)
	b.height += 2 * down(l.m.Padding.Height)
	return b
}

func (l *layout) heads() {
	l.apart = make([][]apart, len(l.columns))
	for i, p := range l.columns {
		b := l.boxed(l.block(p.Label, lines.LabelText))
		l.names = append(l.names, b)
		l.row = max(l.row, b.height)
		if i > 0 {
			before := l.names[i-1].width
			l.want(columnIndex(i-1), columnIndex(i), before-before/2+across(l.m.Gap.Width)+b.width/2)
		}
	}
	l.y, l.mark = l.row, l.row
}

func (l *layout) want(from, to columnIndex, by across) {
	if int(to) < len(l.columns) {
		l.apart[to] = append(l.apart[to], apart{from, by})
	}
}

func (l *layout) steps(steps []Step, in frameIndex) error {
	for _, s := range steps {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		switch s := s.(type) {
		case Message:
			l.message(s, in)
		case Note:
			l.note(s, in)
		case Activation:
			l.activation(s)
		case Frame:
			if err := l.frame(s, in); err != nil {
				return err
			}
		}
	}
	return nil
}

// advance goes down to the place of the next step.
func (l *layout) advance() {
	l.y += l.lead
	l.lead = l.space.row
}

var (
	strokes = map[Line]lines.Stroke{Solid: lines.Solid, Dotted: lines.Dotted}
	heads   = map[Head]lines.Marker{HeadArrow: lines.ArrowMarker, HeadNone: lines.NoMarker, HeadCross: lines.CrossMarker}
)

func (l *layout) message(s Message, in frameIndex) {
	l.advance()
	text := s.Text
	if l.d.Numbering == Numbered {
		text = strconv.Itoa(len(l.messages)+1) + " " + text
	}
	m := message{
		id: l.messageIDs[len(l.messages)], from: l.byID[s.From], to: l.byID[s.To], text: l.block(text, lines.EdgeText),
		stroke: strokes[s.Line], head: heads[s.Head], in: in,
	}
	thick := down(l.space.cell)
	if m.from == m.to {
		high := max(m.text.height, l.space.loopDepth+thick)
		m.first = l.y + (high-l.space.loopDepth-thick)/2
		m.last = m.first + l.space.loopDepth
		m.textY = l.y + (high-m.text.height)/2
		l.y += high
	} else {
		m.textY = l.y
		m.first = l.y + m.text.height
		if m.text.height > 0 {
			m.first += l.space.underText
		}
		m.last = m.first
		l.y = m.last + thick
	}
	l.mark = m.last
	l.messages = append(l.messages, m)
}

// loopText is where the text of a message to oneself starts, when the message leaves its lifeline at from.
func (l *layout) loopText(from across) across {
	return from + l.space.loop + l.space.inset + across(l.space.cell)
}

func (l *layout) note(s Note, in frameIndex) {
	l.advance()
	n := note{first: l.byID[s.Over[0]], side: s.Side, text: l.boxed(l.block(s.Text, lines.MemberText)), y: l.y, in: in}
	n.last = n.first
	for _, id := range s.Over {
		n.first, n.last = min(n.first, l.byID[id]), max(n.last, l.byID[id])
	}
	l.y += n.text.height
	l.mark = l.y
	l.notes = append(l.notes, n)
}

func (l *layout) activation(s Activation) {
	column := l.byID[s.Participant]
	if s.Change == Start {
		depth := across(0)
		for _, o := range l.open {
			if o.column == column {
				depth++
			}
		}
		l.open = append(l.open, opened{column, len(l.bars[column])})
		l.bars[column] = append(l.bars[column], bar{depth: depth, top: l.mark})
		return
	}
	for i, o := range slices.Backward(l.open) {
		if o.column == column {
			l.finish(o)
			l.open = slices.Delete(l.open, i, i+1)
			return
		}
	}
}

func (l *layout) finish(o opened) {
	b := &l.bars[o.column][o.bar]
	b.bottom = max(b.top+2, l.mark+max(l.space.underText, down(l.space.cell)))
	l.y = max(l.y, b.bottom)
}

func (l *layout) frame(s Frame, in frameIndex) error {
	l.advance()
	self := frameIndex(len(l.frames))
	l.frames = append(l.frames, frame{parent: in, kind: s.Kind, top: l.y, word: l.block(frameWords[s.Kind], lines.NameText)})
	l.y += l.space.border
	for i, part := range s.Sections {
		text := part.Label
		if text != "" {
			text = "[" + text + "]"
		}
		sec := section{label: l.block(text, lines.LabelText), y: l.y}
		height := sec.label.height
		if i == 0 {
			height = max(height, l.frames[self].word.height)
		} else {
			l.y += l.space.row - down(l.space.cell)
			sec.y = l.y
			height += l.space.border
		}
		l.frames[self].sections = append(l.frames[self].sections, sec)
		l.y += height
		l.mark, l.lead = l.y, l.space.row/2
		if err := l.steps(part.Steps, self); err != nil {
			return err
		}
	}
	l.y += l.space.row/2 + l.space.border
	l.frames[self].bottom, l.mark, l.lead = l.y, l.y, l.space.row
	return nil
}

// wantRoom asks for the distances that steps need, which depend on the activations beside them.
func (l *layout) wantRoom() {
	for c, bars := range l.bars {
		if len(bars) > 0 {
			c := columnIndex(c)
			l.want(c, c+1, l.reach(c, 0, l.y, rightwards)+l.space.beside)
		}
	}
	for _, m := range l.messages {
		if m.from == m.to {
			from := max(l.space.barWidth, l.reach(m.from, m.first, m.last, rightwards))
			l.want(m.from, m.from+1, l.loopText(from)+m.text.width+l.space.beside)
			continue
		}
		left, right := min(m.from, m.to), max(m.from, m.to)
		bars := l.reach(left, m.first, m.last, rightwards) + l.reach(right, m.first, m.last, leftwards)
		l.want(left, right, max(m.text.width, l.space.beside)+max(2*l.space.beside, bars))
	}
	for _, n := range l.notes {
		bottom := n.y + n.text.height
		wantBefore := func(left across) {
			if n.first > 0 {
				l.want(n.first-1, n.first, l.besideColumn(n.first-1, n.y, bottom)+left)
			}
		}
		switch {
		case n.side == LeftOf:
			wantBefore(n.text.width + l.space.beside)
		case n.side == RightOf:
			l.want(n.last, n.last+1, l.besideColumn(n.last, n.y, bottom)+n.text.width+l.space.beside)
		case n.first == n.last:
			wantBefore(n.text.width / 2)
			l.want(n.last, n.last+1, n.text.width/2+l.space.beside)
		default:
			wantBefore(l.space.beside)
			l.want(n.first, n.last, n.text.width-2*l.space.beside)
		}
	}
}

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
			l.widen(m.in, l.x[m.from]-l.space.beside, l.loopText(x)+m.text.width+l.space.inset)
			continue
		}
		left, right := min(m.from, m.to), max(m.from, m.to)
		l.widen(m.in, l.x[left]-l.space.beside, l.x[right]+l.besideColumn(right, m.first, m.last))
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
		f.wordX = l.besideBars(f.left+2*l.space.inset, f.sections[0].y, f.word)
		for k, s := range f.sections {
			x := f.left + 2*l.space.inset
			if k == 0 {
				x = f.wordX + f.word.width + max(1, l.space.inset)
				f.right = max(f.right, x+l.space.inset)
			} else {
				s.y += l.space.border
			}
			x = l.besideBars(x, s.y, s.label)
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
func (l *layout) besideBars(x across, y down, t block) across {
	if len(t.lines) == 0 {
		return x
	}
	for c := range l.columns {
		for _, b := range l.bars[c] {
			left := l.barX(columnIndex(c), b)
			right := left + l.space.barWidth
			if b.top < y+t.height && y < b.bottom && left < x+t.width && x < right+1 {
				x = right + max(1, l.space.inset)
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

func rect(x across, y down, width across, height down) lines.Rect {
	return lines.Rect{X: int(x), Y: int(y), Width: int(width), Height: int(height)}
}

func point(x across, y down) lines.Point { return lines.Point{X: int(x), Y: int(y)} }

// scene draws from the settled columns, and then moves everything so that it starts at 0.
func (l *layout) scene() lines.Scene {
	var s lines.Scene
	id := l.namer()
	frameIDs := make([]string, len(l.frames))
	var headers []lines.Rect
	var dividers []lines.Line
	for i, f := range l.frames {
		frameIDs[i] = id(frameWords[f.kind])
		b := lines.Box{ID: frameIDs[i], Shape: lines.Container, Rect: rect(f.left, f.top, f.right-f.left, f.bottom-f.top)}
		if f.parent != noFrame {
			b.Parent = frameIDs[f.parent]
		}
		s.Boxes = append(s.Boxes, b)
		put := func(x across, y down, t block, role lines.TextRole) {
			if len(t.lines) == 0 {
				return
			}
			r := rect(x, y, t.width, t.height)
			s.Texts = append(s.Texts, lines.Text{Owner: b.ID, Lines: t.lines, Rect: r, Role: role})
			headers = append(headers, r)
		}
		for k, part := range f.sections {
			y := part.y
			if k == 0 {
				put(f.wordX, y, f.word, lines.NameText)
			} else {
				dividers = append(dividers, lines.Line{
					Points: []lines.Point{point(f.left, y), point(f.right-across(l.space.cell), y)}, Stroke: lines.Dashed,
				})
				y += l.space.border
			}
			put(part.labelX, y, part.label, lines.LabelText)
		}
	}
	bottom := l.y
	l.participants(&s, 0)
	for c := range l.columns {
		l.lifeline(&s, l.x[c], l.row, bottom, headers)
		for _, b := range l.bars[c] {
			s.Boxes = append(s.Boxes, lines.Box{
				ID: id(l.columns[c].ID + " active"), Shape: lines.Bar,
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
		b := lines.Box{ID: id("note"), Shape: lines.Note, Rect: r}
		if n.in != noFrame {
			b.Parent = frameIDs[n.in]
		}
		s.Boxes = append(s.Boxes, b)
		s.Texts = append(s.Texts, l.within(b, n.text, lines.MemberText))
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
func (l *layout) within(b lines.Box, t block, role lines.TextRole) lines.Text {
	width, height := t.width-2*across(l.m.Padding.Width), t.height-2*down(l.m.Padding.Height)
	return lines.Text{Owner: b.ID, Lines: t.lines, Role: role, Rect: lines.Rect{
		X: b.Rect.X + (b.Rect.Width-int(width))/2, Y: b.Rect.Y + (b.Rect.Height-int(height))/2,
		Width: int(width), Height: int(height),
	}}
}

func (l *layout) participants(s *lines.Scene, y down) {
	for i, p := range l.columns {
		b := lines.Box{ID: p.ID, Rect: rect(l.x[i]-l.names[i].width/2, y, l.names[i].width, l.row)}
		s.Boxes = append(s.Boxes, b)
		s.Texts = append(s.Texts, l.within(b, l.names[i], lines.LabelText))
	}
}

// lifeline draws a dashed line that leaves out the texts of frames.
func (l *layout) lifeline(s *lines.Scene, x across, top, bottom down, headers []lines.Rect) {
	var hidden []lines.Rect
	for _, r := range headers {
		if r.X-1 <= int(x) && int(x) <= r.X+r.Width {
			hidden = append(hidden, r)
		}
	}
	slices.SortFunc(hidden, func(a, b lines.Rect) int { return a.Y - b.Y })
	add := func(from, to down) {
		if to -= down(l.space.cell); from < to {
			s.Lines = append(s.Lines, lines.Line{Points: []lines.Point{point(x, from), point(x, to)}, Stroke: lines.Dashed})
		}
	}
	for _, r := range hidden {
		add(top, down(r.Y))
		top = down(r.Y + r.Height)
	}
	add(top, bottom)
}

func (l *layout) drawMessage(s *lines.Scene, m message) {
	line := lines.Line{ID: m.id, From: l.columns[m.from].ID, To: l.columns[m.to].ID, Stroke: m.stroke, Head: m.head}
	var textX across
	if m.from == m.to {
		first, last := l.edge(m.from, m.first, rightwards), l.edge(m.to, m.last, rightwards)
		from := max(first, last)
		far := from + l.space.loop
		line.Points = []lines.Point{point(first, m.first), point(far, m.first), point(far, m.last), point(last, m.last)}
		textX = l.loopText(from)
	} else {
		start, end := rightwards, leftwards
		if m.from > m.to {
			start, end = leftwards, rightwards
		}
		a, b := l.edge(m.from, m.first, start), l.edge(m.to, m.last, end)
		line.Points = []lines.Point{point(a, m.first), point(b, m.last)}
		textX = min(a, b) + (max(a, b)-min(a, b)+across(l.space.cell)-m.text.width)/2
	}
	s.Lines = append(s.Lines, line)
	if len(m.text.lines) > 0 {
		s.Texts = append(s.Texts, lines.Text{
			Owner: m.id, Lines: m.text.lines, Rect: rect(textX, m.textY, m.text.width, m.text.height), Role: lines.EdgeText,
		})
	}
}

// fit moves a scene to the left edge and sets its size.
func fit(s *lines.Scene, height down) {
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
	s.Size = lines.Size{Width: right, Height: int(height)}
}
