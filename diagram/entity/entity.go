// Package entity describes entity-relationship diagrams: tables of attributes, joined by relations, in containers.
package entity

import (
	"cmp"
	"context"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is an entity-relationship diagram. IDs are unique over entities and containers.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction
	Entities   []Entity
	Containers []Container
	Relations  []Relation
}

// Entity is a table with a row for each attribute.
type Entity struct {
	ID         string
	Label      string // empty shows the ID
	Attributes []Attribute
	Style      diagram.Style
}

// Container holds entities and further containers, so that a box has one parent and no cycle can be written.
type Container struct {
	ID         string
	Label      string            // empty shows the ID
	Direction  diagram.Direction // Free takes that of the parent
	Entities   []Entity
	Containers []Container
	Style      diagram.Style
}

// Attribute is one row of an entity.
type Attribute struct {
	Type, Name string
	Keys       []Key
	Comment    string
}

// Key marks an attribute that identifies a row.
type Key int

// The keys.
const (
	PrimaryKey Key = iota + 1
	ForeignKey
	UniqueKey
)

// Relation joins two entities or containers. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Relation struct {
	ID                             string
	From, To                       string
	FromCardinality, ToCardinality Cardinality
	Kind                           Kind
	Label                          string
}

// Kind says whether the relation is part of the identity of its entities.
type Kind int

// The kinds of relation.
const (
	Identifying Kind = iota
	NonIdentifying
)

// Cardinality is the number of rows at one end that belong to a row at the other.
type Cardinality int

// The cardinalities.
const (
	ExactlyOne Cardinality = iota
	ZeroOrOne
	OneOrMore
	ZeroOrMore
)

var keyNames = map[Key]string{PrimaryKey: "PK", ForeignKey: "FK", UniqueKey: "UK"}

var strokes = map[Kind]diagram.Stroke{Identifying: diagram.Solid, NonIdentifying: diagram.Dashed}

var signs = map[Cardinality]struct {
	marker  diagram.Marker
	written string
}{
	ExactlyOne: {diagram.OneMarker, "1"},
	ZeroOrOne:  {diagram.ZeroOrOneMarker, "0..1"},
	OneOrMore:  {diagram.OneOrMoreMarker, "1..*"},
	ZeroOrMore: {diagram.ZeroOrMoreMarker, "0..*"},
}

// Arrange places the entity diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	if err := addContent(&f, graph.NoItem, d.Entities, d.Containers); err != nil {
		return diagram.Scene{}, err
	}
	for _, r := range d.Relations {
		name := validate.EdgeName(r.ID, r.From, r.To)
		stroke, err := validate.Lookup(strokes, r.Kind, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		from, err := validate.Lookup(signs, r.FromCardinality, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		to, err := validate.Lookup(signs, r.ToCardinality, name)
		if err != nil {
			return diagram.Scene{}, err
		}
		edge := figure.Edge{ID: r.ID, From: r.From, To: r.To, Stroke: stroke, Texts: []figure.Text{{Text: r.Label}}}
		if m.Cardinality == diagram.Written {
			edge.Texts = append(edge.Texts,
				figure.Text{Text: from.written, At: graph.NearFrom}, figure.Text{Text: to.written, At: graph.NearTo})
		} else {
			edge.Tail, edge.Head = from.marker, to.marker
		}
		f.Edges = append(f.Edges, edge)
	}
	return f.Arrange(ctx, m, o)
}

func addContent(f *figure.Figure, parent graph.ItemIndex, entities []Entity, containers []Container) error {
	for _, e := range entities {
		content, err := sections(e)
		if err != nil {
			return err
		}
		f.Add(figure.Box{ID: e.ID, Parent: parent, Style: e.Style, Sections: content, Look: figure.Table})
	}
	for _, c := range containers {
		self := f.Add(figure.Box{
			ID: c.ID, Parent: parent, Kind: graph.Container, Shape: diagram.Container, Style: c.Style,
			Sections: figure.Label(cmp.Or(c.Label, c.ID)), Direction: c.Direction,
		})
		if err := addContent(f, self, c.Entities, c.Containers); err != nil {
			return err
		}
	}
	return nil
}

func sections(e Entity) ([]figure.Section, error) {
	header := figure.Label(cmp.Or(e.Label, e.ID))
	if len(e.Attributes) == 0 {
		return header, nil
	}
	var keyed, commented bool
	for _, a := range e.Attributes {
		keyed = keyed || len(a.Keys) > 0
		commented = commented || a.Comment != ""
	}
	var body figure.Section
	for _, a := range e.Attributes {
		cells := []figure.Cell{{Text: a.Type, Role: diagram.MutedText}, {Text: a.Name, Role: diagram.MemberText}}
		if keyed {
			names := make([]string, len(a.Keys))
			for i, key := range a.Keys {
				name, err := validate.Lookup(keyNames, key, e.ID)
				if err != nil {
					return nil, err
				}
				names[i] = name
			}
			cells = append(cells, figure.Cell{Text: strings.Join(names, ", "), Role: diagram.MutedText})
		}
		if commented {
			cells = append(cells, figure.Cell{Text: a.Comment, Role: diagram.MutedText})
		}
		body = append(body, figure.Row{Cells: cells})
	}
	return append(header, body), nil
}
