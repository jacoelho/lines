package sequence

import (
	"context"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/validate"
)

// Arrange places the sequence diagram for a medium. The seeds have no effect.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	c, err := d.cast(o)
	if err != nil {
		return diagram.Scene{}, err
	}
	s, err := d.fitted(ctx, m, c)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// fitted returns the natural arrangement when that is within the width of the medium or when none is, and
// otherwise the one with the longest lines of text that is.
func (d Diagram) fitted(ctx context.Context, m diagram.Medium, c cast) (diagram.Scene, error) {
	natural, err := d.arrange(ctx, m, c, 0)
	if err != nil || m.MaxWidth <= 0 || natural.Size.Width <= m.MaxWidth {
		return natural, err
	}
	width := func(s string) int { return m.Measure(s, diagram.LabelText).Width }
	for _, limit := range lettering.Limits(c.texts, width) {
		s, err := d.arrange(ctx, m, c, limit)
		if err != nil {
			return diagram.Scene{}, err
		}
		if s.Size.Width <= m.MaxWidth {
			return s, nil
		}
	}
	return natural, nil
}

func (d Diagram) arrange(ctx context.Context, m diagram.Medium, c cast, limit int) (diagram.Scene, error) {
	l := layout{ctx: ctx, m: m, d: d, cast: c, limit: limit, space: spacingFor(m), bars: make([][]bar, len(c.columns))}
	l.heads()
	l.lead = l.space.row
	if d.Numbering == Numbered {
		l.count = Number{Start: 1, Step: 1}
	}
	if err := l.steps(d.Steps, noFrame); err != nil {
		return diagram.Scene{}, err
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

func (b block) text(owner string, x across, y down, role diagram.TextRole) diagram.Text {
	return diagram.Text{Owner: owner, Lines: b.lines, Role: role, Rect: rect(x, y, b.width, b.height)}
}

type extent struct {
	width  across
	height down
}

type frameIndex int

const noFrame frameIndex = -1

type (
	message struct {
		id          string
		from, to    columnIndex
		number      block
		text        block
		label       extent // of the number and the text beside it
		labelY      down
		first, last down // of the line, which differ for a loop
		stroke      diagram.Stroke
		tail, head  diagram.Marker
		creates     bool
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
		tabRight    across
		kind        FrameKind
		sections    []section // none for a region
		region      Region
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
	m     diagram.Medium
	d     Diagram
	limit int
	space spacing

	names    []header // of the columns
	labels   []block  // of the groups
	top      down     // of the participants
	row      down     // height of a participant
	born     []down   // where the lifeline of each column starts
	ended    []down   // where that of a destroyed participant ends, 0 for the others
	before   []across // what each column needs on its left
	after    []across // and on its right
	count    Number   // of the next message, and the step to the one after it
	y        down     // end of what stands so far
	lead     down     // space before the next step
	mark     down     // where an activation starts or ends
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

func (l *layout) block(text string, role diagram.TextRole) block {
	if text == "" {
		return block{}
	}
	width := func(s string) int { return l.m.Measure(s, role).Width }
	return l.measured(lettering.Wrap(text, l.limit, width), role)
}

func (l *layout) measured(lines []string, role diagram.TextRole) block {
	size := lettering.Measure(l.m, lines, role)
	return block{lines: lines, width: across(size.Width), height: down(size.Height)}
}

func (l *layout) boxed(b block) block {
	b.width += 2 * across(l.m.Padding.Width)
	b.height += 2 * down(l.m.Padding.Height)
	return b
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
		case Region:
			if err := l.region(s, in); err != nil {
				return err
			}
		case Number:
			l.count = s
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
	strokes = map[Line]diagram.Stroke{Solid: diagram.Solid, Dotted: diagram.Dotted}
	heads   = map[Head]diagram.Marker{
		HeadArrow: diagram.ArrowMarker, HeadNone: diagram.NoMarker, HeadCross: diagram.CrossMarker, HeadOpen: diagram.OpenArrowMarker,
	}
	tails = map[Tail]diagram.Marker{TailNone: diagram.NoMarker, TailArrow: diagram.ArrowMarker}
)

func (l *layout) message(s Message, in frameIndex) {
	l.advance()
	m := message{
		id: l.messageIDs[len(l.messages)], from: l.byID[s.From], to: l.byID[s.To], text: l.block(s.Text, diagram.MessageText),
		stroke: strokes[s.Line], tail: tails[s.Tail], head: heads[s.Head], creates: s.Creates, in: in,
	}
	m.label = extent{m.text.width, m.text.height}
	if l.count.Step > 0 {
		number := strconv.Itoa(l.count.Start)
		l.count.Start += l.count.Step
		if len(m.text.lines) > 0 {
			number += " " // the space of the number covers a lifeline between it and the text
		}
		m.number = l.measured([]string{number}, diagram.NumberText)
		m.label = extent{m.number.width + m.text.width, max(m.number.height, m.text.height)}
	}
	thick := down(l.space.cell)
	if m.from == m.to {
		high := max(m.label.height, l.space.loopDepth+thick)
		m.first = l.y + (high-l.space.loopDepth-thick)/2
		m.last = m.first + l.space.loopDepth
		m.labelY = l.y + (high-m.label.height)/2
		l.y += high
	} else {
		over := m.label.height
		if over > 0 {
			over += l.space.underText
		}
		m.first = l.y + over
		if m.creates {
			m.first = max(m.first, l.y+l.row/2)
			l.born[m.to] = m.first - l.row/2 + l.row
		}
		m.labelY = m.first - over
		m.last = m.first
		l.y = max(m.last+thick, l.born[m.to])
	}
	l.mark = m.last
	l.messages = append(l.messages, m)
	switch s.Destroys {
	case Receiver:
		l.end(m.to)
	case Sender:
		l.end(m.from)
	}
}

// end finishes a lifeline and what is active on it.
func (l *layout) end(c columnIndex) {
	l.open = slices.DeleteFunc(l.open, func(o opened) bool {
		if o.column == c {
			l.finish(o)
		}
		return o.column == c
	})
	l.y += l.space.loopDepth
	l.ended[c] = l.y
}

// loopText is where the text of a message to oneself starts, when the message leaves its lifeline at from.
func (l *layout) loopText(from across) across {
	return from + l.space.loop + l.space.inset + across(l.space.cell)
}

func (l *layout) note(s Note, in frameIndex) {
	l.advance()
	n := note{first: l.byID[s.Over[0]], side: s.Side, text: l.boxed(l.block(s.Text, diagram.MemberText)), y: l.y, in: in}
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
		l.bars[column] = append(l.bars[column], bar{depth: depth, top: max(l.mark, l.born[column])})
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

func (l *layout) region(s Region, in frameIndex) error {
	l.advance()
	self := frameIndex(len(l.frames))
	l.frames = append(l.frames, frame{parent: in, region: s, top: l.y})
	l.y += l.space.border
	l.mark, l.lead = l.y, l.space.row/2
	if err := l.steps(s.Steps, self); err != nil {
		return err
	}
	l.leave(self)
	return nil
}

func (l *layout) leave(f frameIndex) {
	l.y += l.space.row/2 + l.space.border
	l.frames[f].bottom, l.mark, l.lead = l.y, l.y, l.space.row
}

func (l *layout) frame(s Frame, in frameIndex) error {
	l.advance()
	self := frameIndex(len(l.frames))
	l.frames = append(l.frames, frame{parent: in, kind: s.Kind, top: l.y, word: l.block(frameWords[s.Kind], diagram.NameText)})
	l.y += l.space.tabAbove
	for i, part := range s.Sections {
		text := part.Label
		if text != "" {
			text = "[" + text + "]"
		}
		sec := section{label: l.block(text, diagram.LabelText), y: l.y}
		height := sec.label.height
		if i == 0 {
			height = max(height, l.frames[self].word.height) + l.space.tabUnder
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
	l.leave(self)
	return nil
}
