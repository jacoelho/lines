// Package class describes class diagrams: classes in namespaces, joined by relations.
package class

import (
	"cmp"
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a class diagram. IDs are unique over classes and namespaces.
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

// Namespace holds classes and further namespaces.
type Namespace struct {
	ID         string
	Classes    []Class
	Namespaces []Namespace
}

// Relation is drawn from From to To. The sign of its kind stands at To, for example at the parent class,
// so Mermaid "Order *-- Line" is a relation from Line to Order. An empty ID becomes "from->to", then
// "from->to#2" for the next one.
type Relation struct {
	ID                               string
	From, To                         string
	Kind                             Kind
	Label                            string
	FromMultiplicity, ToMultiplicity string
}

// Kind is the meaning of a relation, which sets its sign and its line.
type Kind int

// The kinds of relation.
const (
	Association Kind = iota
	Inheritance
	Composition
	Aggregation
	Dependency
	Realisation
	Link       // no sign
	DottedLink // no sign
)

type look struct {
	stroke diagram.Stroke
	sign   diagram.Marker
	flow   graph.Flow
}

// looks puts the parent and the whole before the other class.
var looks = map[Kind]look{
	Association: {diagram.Solid, diagram.ArrowMarker, graph.Downstream},
	Inheritance: {diagram.Solid, diagram.TriangleMarker, graph.Upstream},
	Composition: {diagram.Solid, diagram.FilledDiamondMarker, graph.Upstream},
	Aggregation: {diagram.Solid, diagram.OpenDiamondMarker, graph.Upstream},
	Dependency:  {diagram.Dotted, diagram.ArrowMarker, graph.Downstream},
	Realisation: {diagram.Dotted, diagram.TriangleMarker, graph.Upstream},
	Link:        {diagram.Solid, diagram.NoMarker, graph.Downstream},
	DottedLink:  {diagram.Dotted, diagram.NoMarker, graph.Downstream},
}

// Arrange places the class diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	addContent(&f, graph.NoItem, d.Classes, d.Namespaces)
	for _, r := range d.Relations {
		look, err := validate.Lookup(looks, r.Kind, validate.EdgeName(r.ID, r.From, r.To))
		if err != nil {
			return diagram.Scene{}, err
		}
		f.Edges = append(f.Edges, figure.Edge{
			ID: r.ID, From: r.From, To: r.To, Flow: look.flow, Stroke: look.stroke, Head: look.sign,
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
			Sections: figure.Label(n.ID),
		})
		addContent(f, self, n.Classes, n.Namespaces)
	}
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
