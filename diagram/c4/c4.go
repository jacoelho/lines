// Package c4 describes the people, systems, containers and components of software in the notation of the C4 model, in
// boundaries and joined by relations.
package c4

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a C4 diagram. IDs are unique over elements and boundaries. The elements and boundaries fill rows in their
// order, and the boundaries stand below the elements beside them.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Numbered   bool // the relations show their number in the order of Relations, as steps
	Elements   []Element
	Boundaries []Boundary
	Relations  []Relation

	ElementsInRow   int // at most, 0 is 4
	BoundariesInRow int // at most, 0 is 2
}

// Element is a part of the software, or somebody or something that uses it.
type Element struct {
	ID          string
	Label       string // empty shows the ID
	Technology  string
	Description string
	Kind        Kind
	Form        Form
	External    bool // outside of what the diagram is about
	Style       diagram.Style
}

// Boundary holds elements and further boundaries. It is a border around a system, a place where software runs, or
// something else that Type names.
type Boundary struct {
	ID          string
	Label       string // empty shows the ID
	Type        string // empty shows none
	Description string
	Elements    []Element
	Boundaries  []Boundary
	Style       diagram.Style
}

// Relation joins two elements or boundaries. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Relation struct {
	ID          string
	From, To    string
	Label       string
	Technology  string
	Description string
	Arrows      Arrows
	Style       diagram.Style
}

// Kind is the kind of an element.
type Kind int

// The kinds.
const (
	Person Kind = iota
	System
	Container
	Component
)

// Form tells stores and queues from other elements. A Person is a Box.
type Form int

// The forms.
const (
	Box Form = iota
	Database
	Queue
)

// Arrows says which ends of a relation have an arrow.
type Arrows int

// The ways to put arrows.
const (
	Forward  Arrows = iota // at To
	Backward               // at From
	Both
)

// MaxLevels is how many boundaries can be inside each other.
const MaxLevels = 100

// textLetters are the widths of the text of an element. The narrow ones are for a medium that does not have room for
// the first one.
var textLetters = []int{24, 18, 12}

var (
	kindWords = map[Kind]string{Person: "person", System: "system", Container: "container", Component: "component"}
	formWords = map[Form]string{Box: "", Database: " database", Queue: " queue"}
	shapes    = map[Form]diagram.Shape{
		Box: diagram.Rectangle, Database: diagram.Cylinder, Queue: diagram.HorizontalCylinder,
	}
	arrowMarkers = map[Arrows][2]diagram.Marker{
		Forward:  {diagram.NoMarker, diagram.ArrowMarker},
		Backward: {diagram.ArrowMarker, diagram.NoMarker},
		Both:     {diagram.ArrowMarker, diagram.ArrowMarker},
	}
)

// Arrange places the C4 diagram for a medium. In one with a width, the rows hold fewer elements when they would not
// fit.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := limit.Edges(len(d.Relations), o.MaxEdges); err != nil {
		return diagram.Scene{}, err
	}
	if d.ElementsInRow < 0 || d.BoundariesInRow < 0 {
		return diagram.Scene{}, &diagram.InvalidError{Reason: "a row holds less than nothing"}
	}
	p := plan{medium: m, elements: cmp.Or(d.ElementsInRow, 4), boundaries: cmp.Or(d.BoundariesInRow, 2)}
	if err := p.build(d, textLetters[0]); err != nil {
		return diagram.Scene{}, err
	}
	count := max(1, len(p.places))
	p.elements, p.boundaries = min(p.elements, count), min(p.boundaries, count)
	if m.MaxWidth > 0 {
		if err := p.narrow(ctx, d, o); err != nil {
			return diagram.Scene{}, err
		}
	}
	p.f.Title, p.f.Accessible = d.Title, d.Accessible
	s, err := p.f.ArrangeAt(ctx, m, o, p.rects)
	for p.spread = 1; err == nil && len(s.Defects) > 0 && p.spread <= 3; p.spread++ {
		wider, spreadErr := p.f.ArrangeAt(ctx, m, o, p.rects)
		if spreadErr != nil {
			return diagram.Scene{}, spreadErr
		}
		if len(wider.Defects) < len(s.Defects) && wider.Size.Width <= max(s.Size.Width, m.MaxWidth) {
			s = wider
		}
	}
	return s, err
}

// build makes the figure without its title, with texts that are at most some letters wide.
func (p *plan) build(d Diagram, letters int) error {
	p.letters, p.f, p.places = letters, figure.Figure{}, nil
	if err := p.add(graph.NoItem, d.Elements, d.Boundaries, 0); err != nil {
		return err
	}
	for i, r := range d.Relations {
		number := 0
		if d.Numbered {
			number = i + 1
		}
		if err := p.relate(r, number); err != nil {
			return err
		}
	}
	return nil
}

func (p *plan) add(parent graph.ItemIndex, elements []Element, boundaries []Boundary, level int) error {
	if err := limit.Check(diagram.Levels, level, MaxLevels); err != nil {
		return err
	}
	for i, e := range elements {
		b, err := p.box(e)
		if err != nil {
			return err
		}
		b.Parent = parent
		if err := p.put(b, place{index: i, queue: e.Form == Queue}); err != nil {
			return err
		}
	}
	for i, b := range boundaries {
		self := graph.ItemIndex(len(p.f.Boxes))
		text := p.lines(cmp.Or(b.Label, b.ID), diagram.NameText)
		if b.Type != "" {
			text = append(text, p.lines("["+b.Type+"]", diagram.MutedText)...)
		}
		if b.Description != "" {
			text = append(text, p.lines(b.Description, diagram.LabelText)...)
		}
		err := p.put(figure.Box{
			ID: b.ID, Parent: parent, Kind: graph.Container, Shape: diagram.Container, Style: b.Style,
			Sections: []figure.Section{text},
		}, place{index: i, boundary: true, below: len(elements)})
		if err != nil {
			return err
		}
		if err := p.add(self, b.Elements, b.Boundaries, level+1); err != nil {
			return err
		}
	}
	return nil
}

func (p *plan) put(b figure.Box, at place) error {
	p.f.Add(b)
	p.places = append(p.places, at)
	return limit.Elements(len(p.f.Boxes))
}

func (p *plan) box(e Element) (figure.Box, error) {
	kind, err := validate.Lookup(kindWords, e.Kind, e.ID)
	if err != nil {
		return figure.Box{}, err
	}
	form, err := validate.Lookup(formWords, e.Form, e.ID)
	if err != nil {
		return figure.Box{}, err
	}
	shape := shapes[e.Form]
	if e.Kind == Person {
		if e.Form != Box {
			return figure.Box{}, &diagram.InvalidError{ID: e.ID, Reason: "a person is no database or queue"}
		}
		shape = diagram.Rounded
		if !lettering.InCells(p.medium) {
			shape = diagram.C4Person
			if e.Style.Series == 0 && e.Style.Fill == (diagram.Color{}) && e.Style.Stroke == (diagram.Color{}) {
				e.Style.Series, e.Style.Tint = 1, true
			}
		}
	}
	if e.External {
		kind = "external " + kind
		if !lettering.InCells(p.medium) {
			e.Style.Dash = cmp.Or(e.Style.Dash, diagram.LongDash)
		}
	}
	text := figure.Section{p.row("«"+kind+form+"»", diagram.MutedText), p.row(cmp.Or(e.Label, e.ID), diagram.NameText)}
	if e.Technology != "" {
		text = append(text, p.row("["+e.Technology+"]", diagram.MutedText))
	}
	if e.Description != "" {
		text = append(text, p.row(e.Description, diagram.LabelText))
	}
	return figure.Box{ID: e.ID, Shape: shape, Style: e.Style, Sections: []figure.Section{text}}, nil
}

// lines returns a text of a boundary with a row for each of its lines, because those are not centred.
func (p *plan) lines(text string, role diagram.TextRole) figure.Section {
	var rows figure.Section
	for line := range strings.SplitSeq(p.wrap(text, p.letters, role), "\n") {
		rows = append(rows, figure.Line(line, role))
	}
	return rows
}

func (p *plan) row(text string, role diagram.TextRole) figure.Row {
	return figure.Line(p.wrap(text, p.letters, role), role)
}

func (p *plan) wrap(text string, letters int, role diagram.TextRole) string {
	width := func(text string) int { return p.medium.Measure(text, role).Width }
	return strings.Join(lettering.Wrap(text, width(strings.Repeat("n", letters)), width), "\n")
}

// relate adds a relation, with its number when it is above 0.
func (p *plan) relate(r Relation, number int) error {
	markers, err := validate.Lookup(arrowMarkers, r.Arrows, validate.EdgeName(r.ID, r.From, r.To))
	if err != nil {
		return err
	}
	var text []string
	if r.Label != "" {
		text = append(text, r.Label)
	}
	if r.Technology != "" {
		text = append(text, "["+r.Technology+"]")
	}
	if r.Description != "" {
		text = append(text, r.Description)
	}
	label := strings.Join(text, "\n")
	if number > 0 {
		label = strings.TrimSpace(fmt.Sprintf("%d: %s", number, label))
	}
	p.f.Edges = append(p.f.Edges, figure.Edge{
		ID: r.ID, From: r.From, To: r.To, Stroke: diagram.Solid, Tail: markers[0], Head: markers[1], Style: r.Style,
		Texts: []figure.Text{{Text: p.wrap(label, p.letters*5/6, diagram.EdgeText)}},
	})
	return nil
}
