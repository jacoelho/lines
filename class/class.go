// Package class describes class diagrams: classes in namespaces, joined by relations.
package class

import (
	"cmp"
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Diagram is a class diagram. IDs are unique over classes and namespaces.
type Diagram struct {
	Title      string
	Direction  lines.Direction
	Classes    []Class
	Namespaces []Namespace
	Relations  []Relation
}

// Class shows its annotation and label, then its attributes, then its methods. Attributes and methods have a
// part of the box each, also when there are none. Text between tildes is drawn between angle brackets, so "List~int~" becomes "List<int>".
type Class struct {
	ID         string
	Label      string // empty shows the ID
	Annotation string
	Attributes []string
	Methods    []string
	Style      lines.Style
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
	stroke lines.Stroke
	sign   lines.Marker
	flow   graph.Flow
}

// looks puts the parent and the whole before the other class.
var looks = map[Kind]look{
	Association: {lines.Solid, lines.ArrowMarker, graph.Downstream},
	Inheritance: {lines.Solid, lines.TriangleMarker, graph.Upstream},
	Composition: {lines.Solid, lines.FilledDiamondMarker, graph.Upstream},
	Aggregation: {lines.Solid, lines.OpenDiamondMarker, graph.Upstream},
	Dependency:  {lines.Dotted, lines.ArrowMarker, graph.Downstream},
	Realisation: {lines.Dotted, lines.TriangleMarker, graph.Upstream},
	Link:        {lines.Solid, lines.NoMarker, graph.Downstream},
	DottedLink:  {lines.Dotted, lines.NoMarker, graph.Downstream},
}

// Arrange places the class diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m lines.Medium, o lines.Options) (lines.Scene, error) {
	f := figure.Figure{Title: d.Title, Direction: d.Direction}
	addContent(&f, graph.NoItem, d.Classes, d.Namespaces)
	for _, r := range d.Relations {
		look, err := figure.Lookup(looks, r.Kind, figure.EdgeName(r.ID, r.From, r.To))
		if err != nil {
			return lines.Scene{}, err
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
			ID: n.ID, Parent: parent, Kind: graph.Container, Shape: lines.Container,
			Sections: figure.Label(n.ID),
		})
		addContent(f, self, n.Classes, n.Namespaces)
	}
}

func sections(c Class) []figure.Section {
	var heading figure.Section
	if c.Annotation != "" {
		heading = append(heading, figure.Line("«"+c.Annotation+"»", lines.MutedText))
	}
	all := []figure.Section{append(heading, figure.Line(generic(cmp.Or(c.Label, c.ID)), lines.NameText))}
	for _, members := range [][]string{c.Attributes, c.Methods} {
		var part figure.Section
		for _, text := range members {
			part = append(part, figure.Line(generic(text), lines.MemberText))
		}
		all = append(all, part)
	}
	return all
}

// generic turns the tildes around type arguments into angle brackets. A tilde between two parts of names
// opens, and any other one closes. Text whose tildes make no pairs stays as it is, such as "~Order()".
func generic(text string) string {
	var out strings.Builder
	depth := 0
	before := ' '
	for i, r := range text {
		if r != '~' {
			out.WriteRune(r)
			before = r
			continue
		}
		after, _ := utf8.DecodeRuneInString(text[i+1:])
		switch {
		case isWord(before) && isWord(after):
			out.WriteByte('<')
			depth++
		case depth > 0:
			out.WriteByte('>')
			depth--
		default:
			return text
		}
		before = r
	}
	if depth != 0 {
		return text
	}
	return out.String()
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
