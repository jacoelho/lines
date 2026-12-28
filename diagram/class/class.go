// Package class describes class diagrams: classes in namespaces, joined by relations, and notes.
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
	Notes      []Note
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
	Notes      []Note
}

// Note is a remark. One for a class stands beside that class, wherever the note is listed, and a dashed line joins the
// two. One without a class stands alone where it is listed.
type Note struct {
	Class string // an ID, empty for a note alone
	Text  string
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
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.direction(m)}
	b := newBuilder(&f, d)
	if err := b.add(graph.NoItem, d.Classes, d.Namespaces, d.Notes); err != nil {
		return diagram.Scene{}, err
	}
	b.renameNamespaces()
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
			if !b.isClass[end] {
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

func (d Diagram) direction(m diagram.Medium) diagram.Direction {
	const maxLayeredRelations = 5
	if d.Direction != diagram.Free || m.MaxWidth > 0 || len(d.Relations) < 2 || len(d.Relations) > maxLayeredRelations {
		return d.Direction
	}
	parentFirst := d.Relations[0].FromEnd == ParentEnd
	for _, r := range d.Relations {
		parent, child := r.FromEnd, r.ToEnd
		if !parentFirst {
			parent, child = child, parent
		}
		if parent != ParentEnd || child != PlainEnd {
			return diagram.Free
		}
	}
	if parentFirst {
		return diagram.Down
	}
	return diagram.Up
}

// builder adds the notes under IDs that no class and no namespace has.
type builder struct {
	*figure.Figure
	names   figure.Names
	isClass map[string]bool
	notes   map[string]figure.Notes // by class
}

func newBuilder(f *figure.Figure, d Diagram) builder {
	b := builder{Figure: f, names: figure.Names{}, isClass: map[string]bool{}, notes: map[string]figure.Notes{}}
	b.reserve(d.Classes, d.Namespaces, d.Notes)
	return b
}

func (b builder) reserve(classes []Class, namespaces []Namespace, notes []Note) {
	for _, c := range classes {
		b.names.Add(c.ID)
		b.isClass[c.ID] = true
	}
	for _, n := range notes {
		if n.Class != "" {
			b.notes[n.Class] = figure.Notes{Right: append(b.notes[n.Class].Right, n.Text)}
		}
	}
	for _, n := range namespaces {
		b.names.Add(n.ID)
		b.reserve(n.Classes, n.Namespaces, n.Notes)
	}
}

func (b builder) add(parent graph.ItemIndex, classes []Class, namespaces []Namespace, notes []Note) error {
	for _, c := range classes {
		add := func(place graph.ItemIndex) error {
			b.Add(figure.Box{ID: c.ID, Parent: place, Style: c.Style, Sections: sections(c)})
			return nil
		}
		if err := b.AddBetween(parent, c.ID, b.notes[c.ID], b.names, add); err != nil {
			return err
		}
	}
	for _, n := range notes {
		switch {
		case n.Class == "":
			b.AddNote(parent, b.names.Unused("note"), n.Text)
		case !b.isClass[n.Class]:
			return &diagram.InvalidError{ID: n.Class, Reason: fmt.Sprintf("no class has this ID, which the note %q names", n.Text)}
		}
	}
	for _, n := range namespaces {
		self := b.Add(figure.Box{
			ID: n.ID, Parent: parent, Kind: graph.Container, Shape: diagram.Container,
			Sections: figure.Label(cmp.Or(n.Label, n.ID)),
		})
		if err := b.add(self, n.Classes, n.Namespaces, n.Notes); err != nil {
			return err
		}
	}
	return nil
}

// renameNamespaces gives a namespace with the ID of a class another one. Two namespaces with one ID keep one.
func (b builder) renameNamespaces() {
	for i := range b.Boxes {
		box := &b.Boxes[i]
		if box.Kind != graph.Container || !b.isClass[box.ID] {
			continue
		}
		for taken := true; taken; _, taken = b.names[box.ID] {
			box.ID = "namespace " + box.ID
		}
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
