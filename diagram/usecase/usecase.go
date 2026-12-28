// Package usecase describes use case diagrams: actors and use cases, the boundaries of systems, and the relations
// between them.
package usecase

import (
	"cmp"
	"context"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a use case diagram. IDs are unique over actors, use cases, boundaries and tables.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction
	Actors     []Actor
	UseCases   []UseCase
	Boundaries []Boundary
	Tables     []Table
	Notes      []Note
	Relations  []Relation
}

// Actor is a person or a system that takes part in use cases.
type Actor struct {
	ID         string
	Label      string // empty shows the ID
	Stereotype string // empty for none
	Business   bool
	Style      diagram.Style
}

// UseCase is something that a system does for an actor.
type UseCase struct {
	ID         string
	Label      string // empty shows the ID
	Stereotype string // empty for none
	Form       Form
	Business   bool
	Style      diagram.Style
}

// Form is the outline of a use case.
type Form int

// The forms.
const (
	Ellipse Form = iota
	Rectangle
)

// Boundary holds the actors and use cases of one system.
type Boundary struct {
	ID       string
	Label    string // empty shows the ID
	Package  bool
	Actors   []Actor
	UseCases []UseCase
	Style    diagram.Style
}

// Table lists data under its ID.
type Table struct {
	ID    string
	Rows  []Row
	Style diagram.Style
}

// Row is a value and the path to it. An empty path is that of the row above.
type Row struct{ Path, Value string }

// Note is a remark about the actor or the use case with the ID For.
type Note struct{ For, Text string }

// Relation joins two actors, use cases or tables. An empty ID becomes "from->to", then "from->to#2" for the next one.
// Only an Association has a label and ends of its own.
type Relation struct {
	ID         string
	From, To   string
	Kind       Kind
	Label      string
	Tail, Head End // at From and at To
	Style      diagram.Style
}

// Kind says what a relation means.
type Kind int

// The kinds of relation.
const (
	Association    Kind = iota
	Include             // the use case From includes the use case To
	Extend              // the use case From extends the use case To
	Generalization      // From is a special case of To, and both are actors or both are use cases
)

// End is the sign at an end of an association.
type End int

// The ends. A table takes only PlainEnd and ArrowEnd.
const (
	PlainEnd End = iota
	ArrowEnd
	CircleEnd
	CrossEnd
)

type element int

const (
	unknown element = iota
	actor
	useCase
	boundary
	table
)

var (
	shapes  = map[Form]diagram.Shape{Ellipse: diagram.Ellipse, Rectangle: diagram.Rectangle}
	markers = map[End]diagram.Marker{
		PlainEnd: diagram.NoMarker, ArrowEnd: diagram.ArrowMarker,
		CircleEnd: diagram.CircleMarker, CrossEnd: diagram.CrossMarker,
	}
	fixedEdges = map[Kind]figure.Edge{
		Association:    {},
		Include:        {Stroke: diagram.Dashed, Head: diagram.OpenArrowMarker, Texts: []figure.Text{{Text: "«include»"}}},
		Extend:         {Stroke: diagram.Dashed, Head: diagram.OpenArrowMarker, Texts: []figure.Text{{Text: "«extend»"}}},
		Generalization: {Head: diagram.TriangleMarker},
	}
)

// drawing is a figure with what its boxes stand for.
type drawing struct {
	figure   figure.Figure
	elements map[string]element
	names    figure.Names
}

// Arrange places the use case diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	g := drawing{
		figure:   figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction},
		elements: map[string]element{}, names: figure.Names{},
	}
	g.addActors(graph.NoItem, d.Actors)
	for _, b := range d.Boundaries {
		heading := figure.Section{figure.Line(cmp.Or(b.Label, b.ID), diagram.LabelText)}
		if b.Package {
			heading = append(figure.Section{figure.Line("«package»", diagram.MutedText)}, heading...)
		}
		self := g.add(boundary, figure.Box{
			ID: b.ID, Parent: graph.NoItem, Kind: graph.Container, Shape: diagram.Container, Style: b.Style,
			Sections: []figure.Section{heading},
		})
		g.addActors(self, b.Actors)
		if err := g.addUseCases(self, b.UseCases); err != nil {
			return diagram.Scene{}, err
		}
	}
	if err := g.addUseCases(graph.NoItem, d.UseCases); err != nil {
		return diagram.Scene{}, err
	}
	for _, t := range d.Tables {
		g.add(table, figure.Box{ID: t.ID, Parent: graph.NoItem, Style: t.Style, Look: figure.Table, Sections: rows(t)})
	}
	for _, r := range d.Relations {
		if err := g.relate(r); err != nil {
			return diagram.Scene{}, err
		}
	}
	for _, n := range d.Notes {
		if e := g.elements[n.For]; e != actor && e != useCase {
			return diagram.Scene{}, &diagram.InvalidError{ID: n.For, Reason: "a note needs an actor or a use case with this ID"}
		}
		id := g.names.Unused(n.For + " note")
		g.figure.AddNote(graph.NoItem, id, n.Text)
		g.figure.Edges = append(g.figure.Edges, figure.Edge{From: n.For, To: id, Stroke: diagram.Dotted})
	}
	return g.figure.Arrange(ctx, m, o)
}

func (g *drawing) add(e element, b figure.Box) graph.ItemIndex {
	g.elements[b.ID] = e
	g.names.Add(b.ID)
	return g.figure.Add(b)
}

func (g *drawing) addActors(parent graph.ItemIndex, actors []Actor) {
	for _, a := range actors {
		g.add(actor, figure.Box{
			ID: a.ID, Parent: parent, Shape: diagram.Person, Style: a.Style,
			Sections: label(cmp.Or(a.Label, a.ID), a.Stereotype, a.Business),
		})
	}
}

func (g *drawing) addUseCases(parent graph.ItemIndex, cases []UseCase) error {
	for _, u := range cases {
		shape, err := validate.Lookup(shapes, u.Form, u.ID)
		if err != nil {
			return err
		}
		g.add(useCase, figure.Box{
			ID: u.ID, Parent: parent, Shape: shape, Style: u.Style,
			Sections: label(cmp.Or(u.Label, u.ID), u.Stereotype, u.Business),
		})
	}
	return nil
}

// label returns a text with what the element is above it.
func label(text, stereotype string, business bool) []figure.Section {
	var is []string
	if business {
		is = append(is, "business")
	}
	if stereotype != "" {
		is = append(is, stereotype)
	}
	section := figure.Section{figure.Line(text, diagram.LabelText)}
	if len(is) > 0 {
		section = append(figure.Section{figure.Line("«"+strings.Join(is, ", ")+"»", diagram.MutedText)}, section...)
	}
	return []figure.Section{section}
}

func rows(t Table) []figure.Section {
	header := figure.Label(t.ID)
	if len(t.Rows) == 0 {
		return header
	}
	body := make(figure.Section, len(t.Rows))
	for i, r := range t.Rows {
		path, value := figure.Cell{Text: r.Path, Role: diagram.MutedText}, figure.Cell{Text: r.Value, Role: diagram.MemberText}
		body[i] = figure.Row{Cells: []figure.Cell{path, value}}
	}
	return append(header, body)
}

func (g *drawing) relate(r Relation) error {
	name := validate.EdgeName(r.ID, r.From, r.To)
	edge, err := validate.Lookup(fixedEdges, r.Kind, name)
	if err != nil {
		return err
	}
	tail, err := validate.Lookup(markers, r.Tail, name)
	if err != nil {
		return err
	}
	head, err := validate.Lookup(markers, r.Head, name)
	if err != nil {
		return err
	}
	if reason := g.refusal(r); reason != "" {
		return &diagram.InvalidError{ID: name, Reason: reason}
	}
	edge.ID, edge.From, edge.To, edge.Style = r.ID, r.From, r.To, r.Style
	if r.Kind == Association {
		edge.Tail, edge.Head, edge.Texts = tail, head, []figure.Text{{Text: r.Label}}
	}
	g.figure.Edges = append(g.figure.Edges, edge)
	return nil
}

// refusal says why a relation cannot join its ends, or nothing when it can. The figure refuses an end without an
// element.
func (g *drawing) refusal(r Relation) string {
	from, to := g.elements[r.From], g.elements[r.To]
	switch {
	case from == unknown || to == unknown:
		return ""
	case from == boundary || to == boundary:
		return "a relation cannot end at a boundary"
	case r.Kind == Association:
		if (from == table || to == table) && max(r.Tail, r.Head) > ArrowEnd {
			return "a relation of a table has a circle or a cross"
		}
		return ""
	case r.Label != "" || r.Tail != PlainEnd || r.Head != PlainEnd:
		return "only an association has a label and ends of its own"
	case r.Kind == Generalization && from == to && from != table, from == useCase && to == useCase:
		return ""
	case r.Kind == Generalization:
		return "a generalization needs two actors or two use cases"
	}
	return "include and extend need two use cases"
}
