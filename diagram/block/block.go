// Package block describes block diagrams, whose author puts each block into a cell of a table.
package block

import (
	"cmp"
	"context"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
)

// Diagram is a block diagram. IDs are unique over blocks, arrows and groups.
type Diagram struct {
	Title   string
	Columns int // 0 puts all cells into one row
	Cells   []Cell
	Edges   []flowchart.Edge
}

// Cell is a Block, an Arrow, a Group or a Space. The cells fill the rows from left to right. A cell that is wider than
// the rest of its row starts the next one.
type Cell interface{ cell() }

// Block is a labelled shape.
type Block struct {
	flowchart.Node
	Span int // columns, 0 is 1
}

// Arrow is a block in the shape of an arrow. It points to at least one side.
type Arrow struct {
	ID                    string
	Label                 string // empty shows none
	Left, Right, Up, Down bool
	Span                  int // columns, 0 is 1
	Style                 diagram.Style
}

// Group is a block with a table of its own.
type Group struct {
	ID      string
	Label   string // empty shows none
	Columns int    // 0 puts all cells into one row
	Span    int    // columns, 0 is 1
	Cells   []Cell
	Style   diagram.Style
}

// Space leaves cells empty, one for 0.
type Space struct{ Cells int }

func (Block) cell() {}
func (Arrow) cell() {}
func (Group) cell() {}
func (Space) cell() {}

// MaxLevels is how many groups can be inside each other.
const MaxLevels = 100

// Arrange places the block diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := limit.Edges(len(d.Edges), o.MaxEdges); err != nil {
		return diagram.Scene{}, err
	}
	p := plan{places: map[string]place{}, arrows: map[string]Arrow{}, unlabelled: map[string]bool{}}
	nodes, groups, err := p.table(d.Columns, d.Cells, "", 0)
	if err != nil {
		return diagram.Scene{}, err
	}
	f, err := flowchart.Diagram{
		Title: d.Title, Direction: diagram.Right, Nodes: nodes, Containers: groups, Edges: d.Edges,
	}.Figure()
	if err != nil {
		return diagram.Scene{}, err
	}
	p.finish(&f)
	p.close = len(d.Edges) == 0
	p.inCells = lettering.InCells(m)
	s, err := f.ArrangeAt(ctx, m, o, p.rects)
	if err != nil {
		return diagram.Scene{}, err
	}
	p.drawArrows(&s, graph.Size(m.Gap))
	return s, nil
}

// plan collects the blocks of all tables.
type plan struct {
	places     map[string]place
	arrows     map[string]Arrow
	unlabelled map[string]bool // groups
	count      int             // of cells
	close      bool            // no line runs between the blocks
	inCells    bool
}

type place struct {
	row, column, span int
	slanted           bool // sides whose slant grows with the height
}

var slanted = []flowchart.Shape{
	flowchart.Stadium, flowchart.Hexagon, flowchart.Parallelogram, flowchart.LeanLeft, flowchart.Trapezoid,
	flowchart.InvertedTrapezoid, flowchart.Display,
}

// table gives the cells of a table their places.
func (p *plan) table(columns int, cells []Cell, id string, level int) ([]flowchart.Node, []flowchart.Container, error) {
	if err := limit.Check(diagram.Levels, level, MaxLevels); err != nil {
		return nil, nil, err
	}
	if columns < 0 {
		return nil, nil, &diagram.InvalidError{ID: id, Reason: "a table has less than no columns"}
	}
	var nodes []flowchart.Node
	var groups []flowchart.Container
	row, column := 0, 0
	take := func(id string, span int) error {
		span = cmp.Or(span, 1)
		if span < 0 || columns > 0 && span > columns {
			return &diagram.InvalidError{ID: id, Reason: "it is wider than its table"}
		}
		p.count += min(span, 1<<30)
		if err := limit.Elements(p.count); err != nil {
			return err
		}
		if columns > 0 && column+span > columns {
			row, column = row+1, 0
		}
		if id != "" {
			p.places[id] = place{row: row, column: column, span: span}
		}
		column += span
		return nil
	}
	for _, c := range cells {
		switch c := c.(type) {
		case Space:
			if c.Cells < 0 {
				return nil, nil, &diagram.InvalidError{ID: id, Reason: "a space has less than no cells"}
			}
			for range max(1, c.Cells) {
				if err := take("", 1); err != nil {
					return nil, nil, err
				}
			}
		case Block:
			if err := take(c.ID, c.Span); err != nil {
				return nil, nil, err
			}
			at := p.places[c.ID]
			at.slanted = slices.Contains(slanted, c.Shape)
			p.places[c.ID] = at
			nodes = append(nodes, c.Node)
		case Arrow:
			if err := take(c.ID, c.Span); err != nil {
				return nil, nil, err
			}
			if !c.Left && !c.Right && !c.Up && !c.Down {
				return nil, nil, &diagram.InvalidError{ID: c.ID, Reason: "an arrow points to no side"}
			}
			p.arrows[c.ID] = c
			nodes = append(nodes, flowchart.Node{ID: c.ID, Shape: flowchart.PlainText, Style: diagram.Style{Text: c.Style.Text}})
		case Group:
			if err := take(c.ID, c.Span); err != nil {
				return nil, nil, err
			}
			p.unlabelled[c.ID] = c.Label == ""
			inner := flowchart.Container{ID: c.ID, Label: c.Label, Style: c.Style}
			var err error
			if inner.Nodes, inner.Containers, err = p.table(c.Columns, c.Cells, c.ID, level+1); err != nil {
				return nil, nil, err
			}
			groups = append(groups, inner)
		default:
			return nil, nil, &diagram.InvalidError{ID: id, Reason: "a cell is nil"}
		}
	}
	return nodes, groups, nil
}

// finish corrects what differs from the boxes of a flowchart.
func (p *plan) finish(f *figure.Figure) {
	for i := range f.Boxes {
		b := &f.Boxes[i]
		if a, ok := p.arrows[b.ID]; ok {
			b.Sections = figure.Label(a.Label)
		}
		if p.unlabelled[b.ID] {
			b.Sections = nil
		}
	}
}
