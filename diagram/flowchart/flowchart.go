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
	f, err := d.Figure()
	if err != nil {
		return diagram.Scene{}, err
	}
	return f.Arrange(ctx, m, o)
}

// Figure returns the boxes and edges of the flowchart, for a kind of diagram that gives them other places. The boxes
// are the nodes and then the containers, each before what it holds.
func (d Diagram) Figure() (figure.Figure, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	if err := addContent(&f, graph.NoItem, d.Nodes, d.Containers); err != nil {
		return figure.Figure{}, err
	}
	for _, e := range d.Edges {
		name := validate.EdgeName(e.ID, e.From, e.To)
		stroke, err := validate.Lookup(strokes, e.Line, name)
		if err != nil {
			return figure.Figure{}, err
		}
		tail, err := validate.Lookup(tails, e.Tail, name)
		if err != nil {
			return figure.Figure{}, err
		}
		head, err := validate.Lookup(heads, e.Head, name)
		if err != nil {
			return figure.Figure{}, err
		}
		if e.Line == Hidden && e.Label != "" {
			return figure.Figure{}, &diagram.InvalidError{ID: name, Reason: "a hidden edge has no place for a label"}
		}
		f.Edges = append(f.Edges, figure.Edge{
			ID: e.ID, From: e.From, To: e.To, Stroke: stroke, Tail: tail, Head: head,
			Texts: []figure.Text{{Text: e.Label}}, Style: e.Style, Hidden: e.Line == Hidden,
		})
	}
	return f, nil
}

func addContent(f *figure.Figure, parent graph.ItemIndex, nodes []Node, containers []Container) error {
	for _, n := range nodes {
		shape, err := validate.Lookup(shapes, n.Shape, n.ID)
		if err != nil {
			return err
		}
		box := figure.Box{ID: n.ID, Parent: parent, Shape: shape, Style: n.Style}
		switch {
		case !n.Shape.Symbol():
			box.Sections = figure.Label(cmp.Or(n.Label, n.ID))
		case n.Label != "":
			return &diagram.InvalidError{ID: n.ID, Reason: "a symbol has no room for a label"}
		}
		f.Add(box)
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
	Parallelogram:      diagram.Parallelogram,
	LeanLeft:           diagram.LeanLeft,
	Trapezoid:          diagram.Trapezoid,
	InvertedTrapezoid:  diagram.InvertedTrapezoid,
	DoubleCircle:       diagram.DoubleCircle,
	Asymmetric:         diagram.Asymmetric,
	Ellipse:            diagram.Ellipse,
	Document:           diagram.Document,
	Documents:          diagram.Documents,
	StackedRectangle:   diagram.StackedRectangle,
	Triangle:           diagram.Triangle,
	FlippedTriangle:    diagram.FlippedTriangle,
	SlopedRectangle:    diagram.SlopedRectangle,
	Delay:              diagram.Delay,
	HorizontalCylinder: diagram.HorizontalCylinder,
	LinedCylinder:      diagram.LinedCylinder,
	DataStore:          diagram.DataStore,
	PlainText:          diagram.PlainText,
	Card:               diagram.Card,
	LinedRectangle:     diagram.LinedRectangle,
	DividedRectangle:   diagram.DividedRectangle,
	WindowPane:         diagram.WindowPane,
	LinedDocument:      diagram.LinedDocument,
	TaggedDocument:     diagram.TaggedDocument,
	TaggedRectangle:    diagram.TaggedRectangle,
	PaperTape:          diagram.PaperTape,
	StoredData:         diagram.StoredData,
	Display:            diagram.Display,
	LoopLimit:          diagram.LoopLimit,
	LeftBrace:          diagram.LeftBrace,
	RightBrace:         diagram.RightBrace,
	Braces:             diagram.Braces,
	Cloud:              diagram.Cloud,
	Bang:               diagram.Bang,
	Hourglass:          diagram.Hourglass,
	Bolt:               diagram.Bolt,
	CrossedCircle:      diagram.CrossedCircle,
	Bar:                diagram.Bar, StartDot: diagram.StartDot, EndDot: diagram.EndDot,
}

// Symbol reports whether a shape has no room for a text.
func (s Shape) Symbol() bool {
	switch s {
	case Hourglass, Bolt, CrossedCircle, Bar, StartDot, EndDot:
		return true
	}
	return false
}

var strokes = map[Line]diagram.Stroke{Solid: diagram.Solid, Dotted: diagram.Dotted, Thick: diagram.Thick, Hidden: diagram.Solid}

var heads = map[Head]diagram.Marker{
	HeadArrow: diagram.ArrowMarker, HeadCircle: diagram.CircleMarker, HeadCross: diagram.CrossMarker, HeadNone: diagram.NoMarker,
}

var tails = map[Tail]diagram.Marker{
	TailNone: diagram.NoMarker, TailArrow: diagram.ArrowMarker, TailCircle: diagram.CircleMarker, TailCross: diagram.CrossMarker,
}

// Node is a labelled shape.
type Node struct {
	ID    string
	Label string // empty shows the ID, and a symbol has none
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
	Style    diagram.Style // of the line and its label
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
	LeanLeft          // parallelogram that leans to the left
	Trapezoid         // the bottom is the wide side
	InvertedTrapezoid // the top is the wide side
	DoubleCircle
	Asymmetric // rectangle with a notch in its left side
	Ellipse
	Document  // rectangle with a wave below
	Documents // stack of them
	StackedRectangle
	Triangle
	FlippedTriangle
	SlopedRectangle // rectangle with a slope above
	Delay           // rectangle with a round right side
	HorizontalCylinder
	LinedCylinder
	DataStore        // lines above and below
	PlainText        // text without an outline
	Card             // rectangle without its top left corner
	LinedRectangle   // a line beside its left side
	DividedRectangle // a line below its top
	WindowPane       // both lines
	LinedDocument
	TaggedDocument // a line across its bottom right corner
	TaggedRectangle
	PaperTape  // waves above and below
	StoredData // both sides bend to the left
	Display    // pointed left side and round right side
	LoopLimit  // rectangle without its top corners
	LeftBrace
	RightBrace
	Braces
	Cloud
	Bang      // star with many short points
	Hourglass // symbol without a text, like the ones after it
	Bolt
	CrossedCircle
	Bar      // symbol of a fork or a join
	StartDot // filled circle
	EndDot   // ringed circle
)

// Line is the pattern of an edge.
type Line int

// The lines.
const (
	Solid Line = iota
	Dotted
	Thick
	Hidden // takes part in the arrangement and is not drawn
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
