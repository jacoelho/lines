// Package class describes class diagrams: classes in namespaces, joined by relations.
package class

import (
	"cmp"
	"context"
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a class diagram. No two classes have the same ID, and no two namespaces.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction
	Classes    []Class
	Namespaces []Namespace
	Relations  []Relation
}

// Class shows its annotation and label, then its attributes, then its methods. Attributes and methods have a
// part of the box each, also when there are none.
type Class struct {
	ID         string
	Label      string // empty shows the ID
	Annotation string
	Attributes []string
	Methods    []string
	Style      diagram.Style
}

// Namespace holds classes and further namespaces. When a class has its ID, its box in the scene has "namespace " before
// the ID.
type Namespace struct {
	ID         string
	Label      string // empty shows the ID
	Classes    []Class
	Namespaces []Namespace
}

// Relation joins two classes, and From comes first along the direction of the diagram. Mermaid "Animal <|-- Cat" is a
// relation from Animal to Cat with ParentEnd at From. An empty ID becomes "from->to", then
// "from->to#2" for the next one.
type Relation struct {
	ID                               string
	From, To                         string
	Line                             Line
	FromEnd, ToEnd                   End
	Label                            string
	FromMultiplicity, ToMultiplicity string
}

// Line is the pattern of a relation.
type Line int

// The lines.
const (
	Solid  Line = iota
	Dotted      // of a realisation or a dependency
)

// End says what the class at one end of a relation is to the other class, which sets the sign there.
type End int

// The ends.
const (
	PlainEnd     End = iota // no sign
	UsedEnd                 // arrow, at the class that the other one knows
	ParentEnd               // triangle, at the parent class or the interface
	CompositeEnd            // filled diamond, at the whole that owns its parts
	AggregateEnd            // open diamond, at the whole whose parts can be without it
)

var (
	strokes = map[Line]diagram.Stroke{Solid: diagram.Solid, Dotted: diagram.Dotted}
	signs   = map[End]diagram.Marker{
		PlainEnd: diagram.NoMarker, UsedEnd: diagram.ArrowMarker, ParentEnd: diagram.TriangleMarker,
		CompositeEnd: diagram.FilledDiamondMarker, AggregateEnd: diagram.OpenDiamondMarker,
	}
)

// Arrange places the class diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	addContent(&f, graph.NoItem, d.Classes, d.Namespaces)
	isClass := separateIDs(f.Boxes)
	for _, r := range d.Relations {
		name := validate.EdgeName(r.ID, r.From, r.To)
		stroke, err := validate.Lookup(strokes, r.Line, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		tail, err := validate.Lookup(signs, r.FromEnd, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		head, err := validate.Lookup(signs, r.ToEnd, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		for _, end := range []string{r.From, r.To} {
			if !isClass[end] {
				return diagram.Scene{}, &diagram.InvalidError{ID: name, Reason: fmt.Sprintf("no class has the ID %q", end)}
			}
		}
		f.Edges = append(f.Edges, figure.Edge{
			ID: r.ID, From: r.From, To: r.To, Stroke: stroke, Tail: tail, Head: head,
			Texts: []figure.Text{
				{Text: r.Label},
				{Text: r.FromMultiplicity, At: graph.NearFrom},
				{Text: r.ToMultiplicity, At: graph.NearTo},
			},
		})
	}
	return f.Arrange(ctx, m, o)
}

func addContent(f *figure.Figure, parent graph.ItemIndex, classes []Class, namespaces []Namespace) {
	for _, c := range classes {
		f.Add(figure.Box{ID: c.ID, Parent: parent, Style: c.Style, Sections: sections(c)})
	}
	for _, n := range namespaces {
		self := f.Add(figure.Box{
			ID: n.ID, Parent: parent, Kind: graph.Container, Shape: diagram.Container,
			Sections: figure.Label(cmp.Or(n.Label, n.ID)),
		})
		addContent(f, self, n.Classes, n.Namespaces)
	}
}

// separateIDs gives a namespace with the ID of a class another one, and returns which IDs are those of classes. Two
// namespaces with one ID keep one.
func separateIDs(boxes []figure.Box) map[string]bool {
	isClass := make(map[string]bool, len(boxes))
	for _, b := range boxes {
		isClass[b.ID] = isClass[b.ID] || b.Kind != graph.Container
	}
	for i := range boxes {
		b := &boxes[i]
		if b.Kind != graph.Container || !isClass[b.ID] {
			continue
		}
		for taken := true; taken; _, taken = isClass[b.ID] {
			b.ID = "namespace " + b.ID
		}
	}
	return isClass
}

func sections(c Class) []figure.Section {
	var heading figure.Section
	if c.Annotation != "" {
		heading = append(heading, figure.Line("«"+c.Annotation+"»", diagram.MutedText))
	}
	all := []figure.Section{append(heading, figure.Line(cmp.Or(c.Label, c.ID), diagram.NameText))}
	for _, members := range [][]string{c.Attributes, c.Methods} {
		var part figure.Section
		for _, text := range members {
			part = append(part, figure.Line(text, diagram.MemberText))
		}
		all = append(all, part)
	}
	return all
}
