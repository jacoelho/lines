// Package flowchart describes flowcharts: nodes in containers, joined by edges.
package flowchart

import (
	"cmp"
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a flowchart. IDs are unique over nodes and containers.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction
	Nodes      []Node
	Containers []Container
	Edges      []Edge
}

// Arrange places the flowchart for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	if err := addContent(&f, graph.NoItem, d.Nodes, d.Containers); err != nil {
		return diagram.Scene{}, err
	}
	for _, e := range d.Edges {
		name := validate.EdgeName(e.ID, e.From, e.To)
		stroke, err := validate.Lookup(strokes, e.Line, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		tail, err := validate.Lookup(tails, e.Tail, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		head, err := validate.Lookup(heads, e.Head, name)
		if err != nil {
			return diagram.Scene{}, err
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
			ID: c.ID, Parent: parent, Kind: graph.Container, Shape: diagram.Container, Style: c.Style,
			Sections: figure.Label(cmp.Or(c.Label, c.ID)), Direction: c.Direction,
		})
		if err := addContent(f, self, c.Nodes, c.Containers); err != nil {
			return err
		}
	}
	return nil
}

var shapes = map[Shape]diagram.Shape{
	Rectangle: diagram.Rectangle, Rounded: diagram.Rounded, Stadium: diagram.Stadium, Subroutine: diagram.Subroutine,
	Cylinder: diagram.Cylinder, Circle: diagram.Circle, Diamond: diagram.Diamond, Hexagon: diagram.Hexagon,
	Parallelogram: diagram.Parallelogram,
}

var strokes = map[Line]diagram.Stroke{Solid: diagram.Solid, Dotted: diagram.Dotted, Thick: diagram.Thick}

var heads = map[Head]diagram.Marker{
	HeadArrow: diagram.ArrowMarker, HeadCircle: diagram.CircleMarker, HeadCross: diagram.CrossMarker, HeadNone: diagram.NoMarker,
}

var tails = map[Tail]diagram.Marker{
	TailNone: diagram.NoMarker, TailArrow: diagram.ArrowMarker, TailCircle: diagram.CircleMarker, TailCross: diagram.CrossMarker,
}

// Node is a labelled shape.
type Node struct {
	ID    string
	Label string // empty shows the ID
	Shape Shape
	Style diagram.Style
}

// Container holds nodes and further containers, so that a box has one parent and no cycle can be written.
type Container struct {
	ID         string
	Label      string
	Direction  diagram.Direction // Free takes that of the parent
	Nodes      []Node
	Containers []Container
	Style      diagram.Style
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
