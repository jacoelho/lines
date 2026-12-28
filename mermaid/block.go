package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/block"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/limit"
)

var blockGrammar = grammar{read: readBlock, section: "block", looks: []string{"padding"}}

var (
	blockColumns = regexp.MustCompile(`^columns\s+(auto|\d+)(?:\s+|$)`)
	blockSpace   = regexp.MustCompile(`^space(?::(\d+))?(?:\s+|$)`)
	blockNamed   = regexp.MustCompile(`^block:`)
	blockSpan    = regexp.MustCompile(`^:(\d+)`)
	blockRefused = regexp.MustCompile(`^(?:linkStyle|title|direction|click)\s`)
	blockOpening = regexp.MustCompile(`^[\[({>]`)
	blockShape   = regexp.MustCompile(`^[\[({>]+[/\\]?\s*"`)
	blockSide    = regexp.MustCompile(`^\s*(right|left|up|down|x|y)\s*`)
)

// blockElement is a block, an arrow or a group. The table of the whole diagram is one without an ID.
type blockElement struct {
	label   string
	shape   flowchart.Shape
	arrow   *block.Arrow // nil for a block that is no arrow
	group   bool
	columns int
	span    int
	spanAt  cursor
	placed  bool
	cells   []blockCell
}

// blockCell is an element, or some empty cells.
type blockCell struct {
	element boxIndex
	spaces  int
}

type blockReader struct {
	doc     *document
	nest    nest[blockElement]
	top     blockElement
	unnamed int // groups
	edges   []flowchart.Edge
}

func takeBlockID(c *cursor) string {
	start := c.at
	id := c.takeWhile(isIDRune)
	if id == "end" {
		c.at = start
		return ""
	}
	return id
}

func readBlock(doc document) (diagram.Diagram, error) {
	r := blockReader{doc: &doc, nest: newNest[blockElement](doc, takeBlockID, "")}
	header := doc.afterKind
	for line := &header; line != nil; line = doc.next() {
		for line.skipSpace(); !line.done(); line.skipSpace() {
			if err := r.statement(line); err != nil {
				return nil, err
			}
		}
	}
	if err := r.nest.expectClosed(0); err != nil {
		return nil, err
	}
	if err := r.checkSpans(&r.top); err != nil {
		return nil, err
	}
	return block.Diagram{Title: doc.title, Columns: r.top.columns, Cells: r.cells(&r.top), Edges: r.edges}, nil
}

// table returns the element whose cells the text gives at the moment. It is valid until the next element is added.
func (r *blockReader) table() *blockElement {
	if self := r.nest.current(); self != topLevel {
		return r.nest.content(self)
	}
	return &r.top
}

func (r *blockReader) statement(c *cursor) error {
	start := *c
	if m := c.takeMatch(blockColumns); m != nil {
		columns, err := strconv.Atoi(m[1])
		if m[1] != "auto" && (err != nil || columns == 0) {
			return start.unexpected()
		}
		r.table().columns = columns
		return nil
	}
	if m := c.takeMatch(blockSpace); m != nil {
		spaces, err := strconv.Atoi(cmp.Or(m[1], "1"))
		if err != nil || spaces == 0 {
			return start.unexpected()
		}
		table := r.table()
		table.cells = append(table.cells, blockCell{spaces: spaces})
		return nil
	}
	switch {
	case blockRefused.MatchString(c.rest()):
		return c.unsupported()
	case c.takeWord("end"):
		return r.closeGroup(start)
	case c.takeWord("block"):
		r.unnamed++
		return r.openGroup(start, r.nest.find("group "+strconv.Itoa(r.unnamed)))
	case c.takeMatch(blockNamed) != nil:
		at := *c
		id := takeBlockID(c)
		if _, taken := r.nest.byID[id]; id == "" || taken {
			return at.unexpected()
		}
		if strings.HasPrefix(c.rest(), "<[") {
			return c.unexpected()
		}
		i := r.nest.find(id)
		if err := r.shape(c, i); err != nil {
			return err
		}
		if err := r.span(c, i); err != nil {
			return err
		}
		return r.openGroup(start, i)
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	return r.chain(c)
}

func (r *blockReader) openGroup(start cursor, i boxIndex) error {
	if err := limit.Check(diagram.Levels, len(r.nest.open)+1, block.MaxLevels); err != nil {
		return err
	}
	r.put(i)
	r.nest.content(i).group = true
	start.start = start.at
	r.nest.enter(i, start)
	return nil
}

func (r *blockReader) closeGroup(end cursor) error {
	if len(r.nest.open) == 0 || len(r.table().cells) == 0 {
		return end.unexpected()
	}
	if err := r.checkSpans(r.table()); err != nil {
		return err
	}
	r.nest.leave()
	return nil
}

// checkSpans refuses an element that is wider than its table, whose number of columns can follow the element.
func (r *blockReader) checkSpans(table *blockElement) error {
	for _, c := range table.cells {
		if c.spaces > 0 {
			continue
		}
		if e := r.nest.content(c.element); table.columns > 0 && e.span > table.columns {
			return e.spanAt.unexpected()
		}
	}
	return nil
}

// put gives an element the next cell of the open table, unless it has one.
func (r *blockReader) put(i boxIndex) {
	if e := r.nest.content(i); !e.placed {
		e.placed = true
		table := r.table()
		table.cells = append(table.cells, blockCell{element: i})
	}
}

// chain reads "a", "a:2" or "a --> b -- "text" --> c".
func (r *blockReader) chain(c *cursor) error {
	from, err := r.node(c)
	if err != nil {
		return err
	}
	if err := r.span(c, from); err != nil {
		return err
	}
	for {
		c.skipSpace()
		if !linkStart.MatchString(c.rest()) && !hiddenLink.MatchString(c.rest()) {
			return nil
		}
		edge, err := readBlockLink(c)
		if err != nil {
			return err
		}
		c.skipSpace()
		to, err := r.node(c)
		if err != nil {
			return err
		}
		if err := r.doc.edges.add(); err != nil {
			return err
		}
		edge.From, edge.To = r.nest.boxes[from].id, r.nest.boxes[to].id
		r.edges = append(r.edges, edge)
		from = to
	}
}

// readBlockLink reads a link of a flowchart whose text can only stand between quotes in its middle.
func readBlockLink(c *cursor) (flowchart.Edge, error) {
	text := *c
	if text.takeMatch(wholeLink) == nil && text.takeMatch(hiddenLink) == nil {
		text.takeMatch(linkStart)
		if text.skipSpace(); !strings.HasPrefix(text.rest(), `"`) {
			return flowchart.Edge{}, text.unexpected()
		}
	} else if text.skipSpace(); strings.HasPrefix(text.rest(), "|") {
		return flowchart.Edge{}, text.unexpected()
	}
	edge, err := readLink(c)
	edge.Label = blockLabel(edge.Label)
	return edge, err
}

const noBreakSpace = '\xa0'

func blockLabel(text string) string { return strings.ReplaceAll(text, "&nbsp;", string(noBreakSpace)) }

func (r *blockReader) node(c *cursor) (boxIndex, error) {
	i, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	if err := r.shape(c, i); err != nil {
		return 0, err
	}
	r.put(i)
	return i, nil
}

// shape reads the label of an element with its brackets, when there is one.
func (r *blockReader) shape(c *cursor, i boxIndex) error {
	e := r.nest.content(i)
	if c.take("<[") {
		arrow, err := readBlockArrow(c)
		if err != nil {
			return err
		}
		e.arrow = &arrow
		return nil
	}
	if !blockOpening.MatchString(c.rest()) {
		return nil
	}
	if blockShape.FindString(c.rest()) == "" {
		return c.unexpected()
	}
	text, shape, _, err := takeShape(c)
	if err != nil {
		return err
	}
	e.label, e.shape, e.arrow = blockLabel(text), shape, nil
	return nil
}

// readBlockArrow reads the label and the sides of an arrow after its first bracket.
func readBlockArrow(c *cursor) (block.Arrow, error) {
	c.skipSpace()
	start := *c
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return block.Arrow{}, err
	}
	if !quoted {
		return block.Arrow{}, start.unexpected()
	}
	c.skipSpace()
	if !c.take("]>(") {
		return block.Arrow{}, c.unexpected()
	}
	a := block.Arrow{Label: strings.TrimSpace(blockLabel(text))}
	for {
		side := c.takeMatch(blockSide)
		if side == nil {
			return block.Arrow{}, c.unexpected()
		}
		a.Left = a.Left || side[1] == "left" || side[1] == "x"
		a.Right = a.Right || side[1] == "right" || side[1] == "x"
		a.Up = a.Up || side[1] == "up" || side[1] == "y"
		a.Down = a.Down || side[1] == "down" || side[1] == "y"
		if c.take(")") {
			return a, nil
		}
		if !c.take(",") {
			return block.Arrow{}, c.unexpected()
		}
	}
}

// span reads the number of columns of an element, which its first mention sets.
func (r *blockReader) span(c *cursor, i boxIndex) error {
	start := *c
	m := c.takeMatch(blockSpan)
	if m == nil {
		return nil
	}
	span, err := strconv.Atoi(m[1])
	if err != nil || span == 0 {
		return start.unexpected()
	}
	if e := r.nest.content(i); e.span == 0 {
		e.span, e.spanAt = span, start
	}
	return nil
}

func (r *blockReader) cells(table *blockElement) []block.Cell {
	var all []block.Cell
	for _, c := range table.cells {
		if c.spaces > 0 {
			all = append(all, block.Space{Cells: c.spaces})
			continue
		}
		id, e, style := r.nest.boxes[c.element].id, r.nest.content(c.element), r.nest.styleOf(c.element)
		switch {
		case e.group:
			all = append(all, block.Group{
				ID: id, Label: e.label, Columns: e.columns, Span: e.span, Cells: r.cells(e), Style: style,
			})
		case e.arrow != nil:
			a := *e.arrow
			a.ID, a.Span, a.Style = id, e.span, style
			all = append(all, a)
		default:
			all = append(all, block.Block{
				ID: id, Label: e.label, Shape: e.shape, Style: style, Span: e.span,
			})
		}
	}
	return slices.Clip(all)
}
