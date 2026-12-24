// Package flowchart describes flowcharts: nodes in containers, joined by edges.
package flowchart

import (
	"cmp"
	"context"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a flowchart. IDs are unique over nodes and containers.
type Diagram struct {
	Title      string
	Direction  lines.Direction
	Nodes      []Node
	Containers []Container
	Edges      []Edge
}

// Arrange places the flowchart for a medium.
func (d Diagram) Arrange(ctx context.Context, m lines.Medium, o lines.Options) (lines.Scene, error) {
	f := figure.Figure{Title: d.Title, Direction: d.Direction}
	if err := addContent(&f, graph.NoItem, d.Nodes, d.Containers); err != nil {
		return lines.Scene{}, err
	}
	for _, e := range d.Edges {
		name := validate.EdgeName(e.ID, e.From, e.To)
		stroke, err := validate.Lookup(strokes, e.Line, name)
		if err != nil {
			return lines.Scene{}, err
		}
		tail, err := validate.Lookup(tails, e.Tail, name)
		if err != nil {
			return lines.Scene{}, err
		}
		head, err := validate.Lookup(heads, e.Head, name)
		if err != nil {
			return lines.Scene{}, err
		}
		f.Edges = append(f.Edges, figure.Edge{
			ID: e.ID, From: e.From, To: e.To, Stroke: stroke, Tail: tail, Head: head,
			Texts: []figure.Text{{Text: e.Label}},
		})
	}
	return f.Arrange(ctx, m, o)
}

func addContent(f *figure.Figure, parent graph.ItemIndex, nodes []Node, containers []Container) error {
	for _, n := range nodes {
		shape, err := validate.Lookup(shapes, n.Shape, n.ID)
		if err != nil {
			return err
		}
		f.Add(figure.Box{
			ID: n.ID, Parent: parent, Shape: shape, Style: n.Style,
			Sections: figure.Label(cmp.Or(n.Label, n.ID)),
		})
	}
	for _, c := range containers {
		self := f.Add(figure.Box{
			ID: c.ID, Parent: parent, Kind: graph.Container, Shape: lines.Container, Style: c.Style,
			Sections: figure.Label(cmp.Or(c.Label, c.ID)), Direction: c.Direction,
		})
		if err := addContent(f, self, c.Nodes, c.Containers); err != nil {
			return err
		}
	}
	return nil
}

var shapes = map[Shape]lines.Shape{
	Rectangle: lines.Rectangle, Rounded: lines.Rounded, Stadium: lines.Stadium, Subroutine: lines.Subroutine,
	Cylinder: lines.Cylinder, Circle: lines.Circle, Diamond: lines.Diamond, Hexagon: lines.Hexagon,
	Parallelogram: lines.Parallelogram,
}

var strokes = map[Line]lines.Stroke{Solid: lines.Solid, Dotted: lines.Dotted, Thick: lines.Thick}

var heads = map[Head]lines.Marker{
	HeadArrow: lines.ArrowMarker, HeadCircle: lines.CircleMarker, HeadCross: lines.CrossMarker, HeadNone: lines.NoMarker,
}

var tails = map[Tail]lines.Marker{
	TailNone: lines.NoMarker, TailArrow: lines.ArrowMarker, TailCircle: lines.CircleMarker, TailCross: lines.CrossMarker,
}

// Node is a labelled shape.
type Node struct {
	ID    string
	Label string // empty shows the ID
	Shape Shape
	Style lines.Style
}

// Container holds nodes and further containers, so that a box has one parent and no cycle can be written.
type Container struct {
	ID         string
	Label      string
	Direction  lines.Direction // Free takes that of the parent
	Nodes      []Node
	Containers []Container
	Style      lines.Style
}

// Edge joins two nodes or containers. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Edge struct {
	ID       string
	From, To string
	Label    string
	Line     Line
	Tail     Tail
	Head     Head
}

// Shape is the outline of a node.
type Shape int

// The shapes.
const (
	Rectangle Shape = iota
	Rounded
	Stadium
	Subroutine
	Cylinder
	Circle
	Diamond
	Hexagon
	Parallelogram
)

// Line is the pattern of an edge.
type Line int

// The lines.
const (
	Solid Line = iota
	Dotted
	Thick
)

// Head is the sign at the To end of an edge.
type Head int

// The heads.
const (
	HeadArrow Head = iota
	HeadCircle
	HeadCross
	HeadNone
)

// Tail is the sign at the From end of an edge.
type Tail int

// The tails.
const (
	TailNone Tail = iota
	TailArrow
	TailCircle
	TailCross
)
