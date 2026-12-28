// Package requirement describes requirement diagrams: requirements and the elements that relate to them.
package requirement

import (
	"cmp"
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a requirement diagram. IDs are unique over requirements and elements.
type Diagram struct {
	Title        string
	Accessible   diagram.Accessible
	Direction    diagram.Direction
	Requirements []Requirement
	Elements     []Element
	Relations    []Relation
}

// Requirement is what a system must do or be. An empty field is not drawn.
type Requirement struct {
	ID     string
	Label  string // empty shows the ID
	Kind   Kind
	Number string // the identifier that readers see, such as 1.2.1
	Text   string
	Risk   Risk
	Method Method
	Style  diagram.Style
}

// Element is a part of the system or of its documents. An empty field is not drawn.
type Element struct {
	ID        string
	Label     string // empty shows the ID
	Type      string
	Reference string // where its document is
	Style     diagram.Style
}

// Relation joins two requirements or elements. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Relation struct {
	ID       string
	From, To string
	Kind     RelationKind
}

// Kind is the kind of a requirement.
type Kind int

// The kinds of requirement.
const (
	General Kind = iota
	Functional
	Interface
	Performance
	Physical
	DesignConstraint
)

// Risk says how likely it is that a requirement is not met.
type Risk int

// The risks.
const (
	NoRisk Risk = iota // not stated
	Low
	Medium
	High
)

// Method is the way to verify a requirement.
type Method int

// The methods.
const (
	NoMethod Method = iota // not stated
	Analysis
	Demonstration
	Inspection
	Test
)

// RelationKind says what the source of a relation does with its target.
type RelationKind int

// The kinds of relation.
const (
	Contains RelationKind = iota
	Copies
	Derives
	Satisfies
	Verifies
	Refines
	Traces
)

var (
	kindNames = map[Kind]string{
		General: "Requirement", Functional: "Functional Requirement", Interface: "Interface Requirement",
		Performance: "Performance Requirement", Physical: "Physical Requirement", DesignConstraint: "Design Constraint",
	}
	riskNames   = map[Risk]string{NoRisk: "", Low: "Low", Medium: "Medium", High: "High"}
	methodNames = map[Method]string{
		NoMethod: "", Analysis: "Analysis", Demonstration: "Demonstration", Inspection: "Inspection", Test: "Test",
	}
	relationNames = map[RelationKind]string{
		Contains: "contains", Copies: "copies", Derives: "derives", Satisfies: "satisfies", Verifies: "verifies",
		Refines: "refines", Traces: "traces",
	}
)

// Arrange places the requirement diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction}
	for _, r := range d.Requirements {
		kind, err := validate.Lookup(kindNames, r.Kind, r.ID)
		if err != nil {
			return diagram.Scene{}, err
		}
		risk, err := validate.Lookup(riskNames, r.Risk, r.ID)
		if err != nil {
			return diagram.Scene{}, err
		}
		method, err := validate.Lookup(methodNames, r.Method, r.ID)
		if err != nil {
			return diagram.Scene{}, err
		}
		fields := []field{{"ID", r.Number}, {"Text", r.Text}, {"Risk", risk}, {"Verification", method}}
		f.Add(box(r.ID, r.Label, kind, r.Style, fields))
	}
	for _, e := range d.Elements {
		f.Add(box(e.ID, e.Label, "Element", e.Style, []field{{"Type", e.Type}, {"Doc Ref", e.Reference}}))
	}
	for _, r := range d.Relations {
		name, err := validate.Lookup(relationNames, r.Kind, validate.EdgeName(r.ID, r.From, r.To))
		if err != nil {
			return diagram.Scene{}, err
		}
		edge := figure.Edge{
			ID: r.ID, From: r.From, To: r.To, Stroke: diagram.Dashed, Head: diagram.ArrowMarker,
			Texts: []figure.Text{{Text: quoted(name)}},
		}
		if r.Kind == Contains {
			edge.Stroke, edge.Tail, edge.Head = diagram.Solid, diagram.OpenDiamondMarker, diagram.NoMarker
		}
		f.Edges = append(f.Edges, edge)
	}
	return f.Arrange(ctx, m, o)
}

type field struct{ name, value string }

func quoted(name string) string { return "«" + name + "»" }

// fieldLetters is the width of a long field, so that a text of several sentences does not become one line.
const fieldLetters = 40

func box(id, label, kind string, style diagram.Style, fields []field) figure.Box {
	sections := []figure.Section{{
		figure.Line(quoted(kind), diagram.MutedText), figure.Line(cmp.Or(label, id), diagram.NameText),
	}}
	var body figure.Section
	for _, f := range fields {
		if f.value != "" {
			row := figure.Line(f.name+": "+f.value, diagram.MemberText)
			row.Letters = fieldLetters
			body = append(body, row)
		}
	}
	if len(body) > 0 {
		sections = append(sections, body)
	}
	return figure.Box{ID: id, Parent: graph.NoItem, Style: style, Look: figure.Header, Sections: sections}
}
