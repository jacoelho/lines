package requirement_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/requirement"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) requirement.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if _, ignored := errors.AsType[*mermaid.IgnoredError](err); err != nil && !ignored {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(requirement.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a requirement.Diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d requirement.Diagram, width int) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d requirement.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func cover(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(outer, inner diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func inside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
	for _, b := range s.Boxes {
		if !holds(size, b.Rect) {
			t.Errorf("%q at %v is outside %v", b.ID, b.Rect, s.Size)
		}
	}
	for i, x := range s.Texts {
		if !holds(size, x.Rect) {
			t.Errorf("%q at %v is outside %v", x.Lines, x.Rect, s.Size)
		}
		for _, o := range s.Texts[i+1:] {
			if cover(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
				t.Errorf("the line %q goes to %v, outside %v", l.ID, p, s.Size)
			}
		}
	}
}

type refusal struct {
	text         string
	line, column int
	reason       mermaid.Reason
}

func expectRefusals(t *testing.T, cases map[string]refusal) {
	t.Helper()
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestSeveralCallersGetTheSameDrawing(t *testing.T) {
	d := read(t, everything)
	want := image(t, d, 600)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if !reflect.DeepEqual(image(t, d, 600), want) {
				t.Error("a drawing differs")
			}
		})
	}
	group.Wait()
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, everything), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

const everything = `---
title: Payments
---
requirementDiagram
  direction LR
  requirement Payment {
    id: 1
    text: Customers can pay without cash.
    risk: high
    verifymethod: demonstration
  }
  functionalRequirement "Card data" {
    id: 1.1
    text: "The terminal keeps no card data after the payment ends, and shows only the last four digits."
    risk: low
    verifymethod: inspection
  }
  element Terminal {
    type: device
    docref: docs/terminal.md
  }
  Payment - contains -> "Card data"
  Terminal - satisfies -> "Card data"
`

func TestTextBecomesRequirementsElementsAndRelations(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want requirement.Diagram
	}{
		"kinds": {"requirementDiagram\nrequirement a {\n}\nfunctionalRequirement b {\n}\ninterfaceRequirement c {\n}\n" +
			"performanceRequirement d {\n}\nphysicalRequirement e {\n}\ndesignConstraint f {\n}\nelement g {\n}\n", requirement.Diagram{
			Requirements: []requirement.Requirement{
				{ID: "a"}, {ID: "b", Kind: requirement.Functional}, {ID: "c", Kind: requirement.Interface},
				{ID: "d", Kind: requirement.Performance}, {ID: "e", Kind: requirement.Physical}, {ID: "f", Kind: requirement.DesignConstraint},
			},
			Elements: []requirement.Element{{ID: "g"}},
		}},
		"keywords in any case": {"requirementDiagram\nDIRECTION lr\nRequirement a {\n ID: 1\n Text: x y\n Risk: Medium\n verifyMethod: Analysis\n}\nElement b {\n Type: t\n docRef: r/s\n}\nb - Traces -> a\n", requirement.Diagram{
			Direction:    diagram.Right,
			Requirements: []requirement.Requirement{{ID: "a", Number: "1", Text: "x y", Risk: requirement.Medium, Method: requirement.Analysis}},
			Elements:     []requirement.Element{{ID: "b", Type: "t", Reference: "r/s"}},
			Relations:    []requirement.Relation{{From: "b", To: "a", Kind: requirement.Traces}},
		}},
		"both ways to write a relation": {"requirementDiagram\na - copies -> b\na<-refines-b\nrequirement a {\n}\nrequirement b {\n}\n", requirement.Diagram{
			Requirements: []requirement.Requirement{{ID: "a"}, {ID: "b"}},
			Relations:    []requirement.Relation{{From: "a", To: "b", Kind: requirement.Copies}, {From: "b", To: "a", Kind: requirement.Refines}},
		}},
		"first of two fields counts": {"requirementDiagram\nrequirement a {\n id: 1\n id: 2\n risk: low\n risk: high\n}\n", requirement.Diagram{
			Requirements: []requirement.Requirement{{ID: "a", Number: "1", Risk: requirement.Low}},
		}},
		"names of several words": {"requirementDiagram\nelement word doc {\n}\nelement \"a-b: c\" {\n}\nword doc - verifies -> \"a-b: c\"\n", requirement.Diagram{
			Elements:  []requirement.Element{{ID: "word doc"}, {ID: "a-b: c"}},
			Relations: []requirement.Relation{{From: "word doc", To: "a-b: c", Kind: requirement.Verifies}},
		}},
		"text on several lines": {"requirementDiagram\nrequirement a {\n text: \"one\n   two #35;1\"\n}\n", requirement.Diagram{
			Requirements: []requirement.Requirement{{ID: "a", Text: "one\ntwo #1"}},
		}},
		"comments": {"requirementDiagram # a\n%% b\n# c\ndirection LR %% d\nrequirement a { # d\n # e\n risk: low # f\n} # g\n", requirement.Diagram{
			Direction:    diagram.Right,
			Requirements: []requirement.Requirement{{ID: "a", Risk: requirement.Low}},
		}},
		"texts for readers who do not see the drawing": {"requirementDiagram\naccTitle: Short\naccDescr { Long\n text }\n", requirement.Diagram{
			Accessible: diagram.Accessible{Title: "Short", Description: "Long\ntext"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestStylesReachTheirBoxes(t *testing.T) {
	d := read(t, "requirementDiagram\nrequirement a:::red {\n}\nelement b {\n}\nelement c {\n}\nb:::red\n"+
		"classDef red fill:#f00\nclassDef default stroke:#00f\nclass c red\nstyle c,b color:#0f0, fill:#fff\n")
	red, green, blue, white := diagram.RGB(255, 0, 0), diagram.RGB(0, 255, 0), diagram.RGB(0, 0, 255), diagram.RGB(255, 255, 255)
	if got, want := d.Requirements[0].Style, (diagram.Style{Fill: red, Stroke: blue}); got != want {
		t.Errorf("a has the style %+v, want %+v", got, want)
	}
	for _, e := range d.Elements {
		if want := (diagram.Style{Fill: white, Stroke: blue, Text: green}); e.Style != want {
			t.Errorf("%s has the style %+v, want %+v", e.ID, e.Style, want)
		}
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	in := func(body string) string { return "requirementDiagram\n" + body + "\n" }
	expectRefusals(t, map[string]refusal{
		"text after the keyword":     {"requirementDiagram LR\n", 1, 20, mermaid.Syntax},
		"title statement":            {in("title Payments"), 2, 1, mermaid.Syntax},
		"unknown kind of box":        {in("goal a {\n}"), 2, 8, mermaid.Syntax},
		"box without a name":         {in("element {\n}"), 2, 9, mermaid.Syntax},
		"empty name":                 {in("element \"\" {\n}"), 2, 9, mermaid.Syntax},
		"brace on the next line":     {in("element a\n{\n}"), 2, 10, mermaid.Syntax},
		"box in one line":            {in("element a {}"), 2, 12, mermaid.Syntax},
		"two boxes with one name":    {in("element a {\n}\nrequirement a {\n}"), 4, 13, mermaid.Syntax},
		"box without its end":        {in("element a {\n type: b"), 2, 1, mermaid.Syntax},
		"unknown field":              {in("element a {\n owner: b\n}"), 3, 2, mermaid.Syntax},
		"field of a requirement":     {in("element a {\n risk: low\n}"), 3, 2, mermaid.Syntax},
		"field of an element":        {in("requirement a {\n type: b\n}"), 3, 2, mermaid.Syntax},
		"unknown risk":               {in("requirement a {\n risk: huge\n}"), 3, 8, mermaid.Syntax},
		"unknown method":             {in("requirement a {\n verifymethod: guess\n}"), 3, 16, mermaid.Syntax},
		"dash in text without quote": {in("requirement a {\n text: well-known\n}"), 3, 12, mermaid.Syntax},
		"quote without its end":      {in("requirement a {\n text: \"b\n}"), 3, 8, mermaid.Syntax},
		"unknown relation":           {in("element a {\n}\na - eats -> a"), 4, 5, mermaid.Syntax},
		"relation without an arrow":  {in("element a {\n}\na - traces a"), 4, 12, mermaid.Syntax},
		"relation to an unknown box": {in("element a {\n}\na - traces -> b"), 4, 15, mermaid.Syntax},
		"two relations in one line":  {in("element \"a\" {\n}\n\"a\" - traces -> \"a\" \"a\" - copies -> \"a\""), 4, 21, mermaid.Syntax},
		"unknown direction":          {in("direction TD"), 2, 1, mermaid.Syntax},
		"Markdown string":            {in("element \"" + "`" + "a`" + "\" {\n}"), 2, 9, mermaid.Unsupported},
		"unknown setting":            {"---\nconfig:\n  requirement:\n    order: up\n---\nrequirementDiagram\n", 4, 5, mermaid.Unsupported},
	})
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	two := []requirement.Element{{ID: "a"}, {ID: "b"}}
	for name, c := range map[string]struct {
		d  requirement.Diagram
		id string
	}{
		"requirement without an ID": {requirement.Diagram{Requirements: []requirement.Requirement{{}}}, ""},
		"one ID for two boxes":      {requirement.Diagram{Requirements: []requirement.Requirement{{ID: "a"}}, Elements: two}, "a"},
		"unknown kind":              {requirement.Diagram{Requirements: []requirement.Requirement{{ID: "r", Kind: 9}}}, "r"},
		"unknown risk":              {requirement.Diagram{Requirements: []requirement.Requirement{{ID: "r", Risk: 9}}}, "r"},
		"unknown method":            {requirement.Diagram{Requirements: []requirement.Requirement{{ID: "r", Method: -1}}}, "r"},
		"unknown relation":          {requirement.Diagram{Elements: two, Relations: []requirement.Relation{{From: "a", To: "b", Kind: 9}}}, "a->b"},
		"relation to no box":        {requirement.Diagram{Elements: two, Relations: []requirement.Relation{{From: "a", To: "c"}}}, "a->c"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestTooManyRelationsAreRefused(t *testing.T) {
	text := "requirementDiagram\nelement a {\n}\n" + strings.Repeat("a - traces -> a\n", 3)
	_, err := mermaid.Parse(text, mermaid.Options{MaxEdges: 2})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Edges {
		t.Errorf("got error %v, want a *diagram.LimitError for edges", err)
	}
}

// shown returns the lines of text that a scene has in a box, or beside an edge.
func shown(s diagram.Scene, owner string) []string {
	var lines []string
	for _, x := range s.Texts {
		if x.Owner == owner {
			lines = append(lines, x.Lines...)
		}
	}
	return lines
}

func TestBoxShowsItsKindItsNameAndTheFieldsThatItHas(t *testing.T) {
	d := requirement.Diagram{
		Requirements: []requirement.Requirement{
			{ID: "r", Label: "Speed", Kind: requirement.Performance, Number: "1.2", Text: "Fast.", Risk: requirement.High, Method: requirement.Test},
			{ID: "bare"},
		},
		Elements: []requirement.Element{{ID: "e", Reference: "a/b"}},
	}
	s := image(t, d, 0)
	for id, want := range map[string][]string{
		"r":    {"«Performance Requirement»", "Speed", "ID: 1.2", "Text: Fast.", "Risk: High", "Verification: Test"},
		"bare": {"«Requirement»", "bare"},
		"e":    {"«Element»", "e", "Doc Ref: a/b"},
	} {
		if got := shown(s, id); !reflect.DeepEqual(got, want) {
			t.Errorf("%s shows %q, want %q", id, got, want)
		}
	}
}

func TestEveryBoxHasAHeader(t *testing.T) {
	s := image(t, requirement.Diagram{
		Requirements: []requirement.Requirement{{ID: "full", Number: "1"}, {ID: "bare"}},
		Elements:     []requirement.Element{{ID: "element"}},
	}, 0)
	for _, b := range s.Boxes {
		if len(b.Bands) != 1 || b.Bands[0].Kind != diagram.HeaderBand {
			t.Errorf("%s has the bands %v, want one header", b.ID, b.Bands)
		}
	}
}

func TestLongTextStandsOnSeveralLines(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("payment ", 30))
	d := requirement.Diagram{Requirements: []requirement.Requirement{{ID: "r", Text: text}}}
	lines := shown(image(t, d, 0), "r")[2:]
	if len(lines) < 5 || strings.Join(lines, " ") != "Text: "+text {
		t.Errorf("got %q, want the whole text on several lines", lines)
	}
}

func TestLongTextUsesTheWidthOfTheOutput(t *testing.T) {
	d := requirement.Diagram{Requirements: []requirement.Requirement{{ID: "r", Text: strings.Repeat("every payment ", 20)}}}
	drawn := rows(t, d, 36)
	if got := strings.Count(drawn, "\n") + 1; got > 20 {
		t.Errorf("got %d rows for 280 letters in 36 columns, want at most 20:\n%s", got, drawn)
	}
}

func TestOnlyContainsHasASolidLineAndNoArrow(t *testing.T) {
	names := map[requirement.RelationKind]string{
		requirement.Contains: "«contains»", requirement.Copies: "«copies»", requirement.Derives: "«derives»", requirement.Satisfies: "«satisfies»",
		requirement.Verifies: "«verifies»", requirement.Refines: "«refines»", requirement.Traces: "«traces»",
	}
	for kind, name := range names {
		s := image(t, requirement.Diagram{
			Elements: []requirement.Element{{ID: "a"}, {ID: "b"}}, Relations: []requirement.Relation{{ID: "r", From: "a", To: "b", Kind: kind}},
		}, 0)
		line := s.Lines[0]
		stroke, tail, head := diagram.Dashed, diagram.NoMarker, diagram.ArrowMarker
		if kind == requirement.Contains {
			stroke, tail, head = diagram.Solid, diagram.OpenDiamondMarker, diagram.NoMarker
		}
		if line.Stroke != stroke || line.Tail != tail || line.Head != head {
			t.Errorf("%s has stroke %v, tail %v and head %v, want %v, %v and %v", name, line.Stroke, line.Tail, line.Head, stroke, tail, head)
		}
		if got := shown(s, "r"); !reflect.DeepEqual(got, []string{name}) {
			t.Errorf("the relation shows %q, want %q", got, name)
		}
	}
}

func TestDirectionPlacesTheSourceFirst(t *testing.T) {
	for direction, before := range map[string]func(a, b diagram.Rect) bool{
		"LR": func(a, b diagram.Rect) bool { return a.X+a.Width < b.X },
		"RL": func(a, b diagram.Rect) bool { return b.X+b.Width < a.X },
		"TB": func(a, b diagram.Rect) bool { return a.Y+a.Height < b.Y },
		"BT": func(a, b diagram.Rect) bool { return b.Y+b.Height < a.Y },
	} {
		nodes := image(t, read(t, "requirementDiagram\ndirection "+direction+"\nrequirement a {\n}\nelement b {\n}\nb - satisfies -> a\n"), 0).Nodes()
		if !before(nodes["b"], nodes["a"]) {
			t.Errorf("%s: got the source at %v and the target at %v", direction, nodes["b"], nodes["a"])
		}
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	many := requirement.Diagram{Title: "Many"}
	for i := range 20 {
		id := fmt.Sprint("r", i)
		many.Requirements = append(many.Requirements, requirement.Requirement{ID: id, Number: id, Text: strings.Repeat("word ", i*3+1), Risk: requirement.Low})
		if i > 0 {
			many.Relations = append(many.Relations, requirement.Relation{From: fmt.Sprint("r", i/3), To: id, Kind: requirement.RelationKind(i % 7)})
		}
	}
	for name, d := range map[string]requirement.Diagram{"empty": {Title: "Nothing"}, "everything": read(t, everything), "many": many} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 250, 700} {
				s := image(t, d, width)
				inside(t, s)
				rects := s.Nodes()
				for _, x := range s.Texts {
					if box, found := rects[x.Owner]; found && !holds(box, x.Rect) {
						t.Errorf("%q at %v is not in %s at %v", x.Lines, x.Rect, x.Owner, box)
					}
				}
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	d := read(t, everything)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	outputs := map[string]string{"SVG": string(page.Data)}
	for _, width := range []int{0, 40, 90} {
		outputs[fmt.Sprint("terminal of width ", width)] = rows(t, d, width)
	}
	for name, output := range outputs {
		for _, word := range []string{
			"Payments", "«Requirement»", "Payment", "Customers", "cash", "High", "Demonstration", "«Functional", "Card data", "digits", "Low",
			"Inspection", "«Element»", "Terminal", "device", "terminal.md", "«contains»", "«satisfies»",
		} {
			if !strings.Contains(output, word) {
				t.Errorf("the %s does not show %q:\n%s", name, word, output)
			}
		}
	}
	for line := range strings.SplitSeq(outputs["terminal of width 40"], "\n") {
		if n := len([]rune(line)); n > 40 {
			t.Errorf("the row %q has %d columns, want at most 40", line, n)
		}
	}
}

func TestDocumentedExamplesAreDrawn(t *testing.T) {
	const test = "\nrequirement test_req {\n    id: 1\n    text: the test text.\n    risk: high\n    verifymethod: test\n}\n\nelement test_entity {\n    type: simulation\n}\n"
	const styled = "\nrequirement test_req {\n    id: 1\n    text: \"class styling example\"\n    risk: low\n    verifymethod: test\n}\n\nelement test_entity {\n    type: simulation\n}\n"
	for name, c := range map[string]struct {
		text             string
		boxes, relations int
		texts            []string
	}{
		"first":     {"    requirementDiagram\n" + test + "\n    test_entity - satisfies -> test_req\n", 2, 1, []string{"Text: the test text.", "Risk: High", "Verification: Test", "Type: simulation", "«satisfies»"}},
		"direction": {"requirementDiagram\n\ndirection LR\n" + test + "\ntest_entity - satisfies -> test_req\n", 2, 1, nil},
		"Markdown": {"requirementDiagram\n\nrequirement \"__test_req__\" {\n    id: 1\n    text: \"*italicized text* **bold text**\"\n    risk: high\n    verifymethod: test\n}\n",
			1, 0, []string{"test_req", "Text: italicized text bold text"}},
		"larger":           {largerExample, 9, 8, []string{"«Design Constraint»", "Doc Ref: github.com/all_the_tests", "Type: word doc", "Type: test suite"}},
		"direct styling":   {"requirementDiagram\n" + styled + "\nstyle test_req fill:#ffa,stroke:#000, color: green\nstyle test_entity fill:#f9f,stroke:#333, color: blue\n", 2, 0, nil},
		"class definition": {"requirementDiagram\n" + styled + "\nclassDef important fill:#f96,stroke:#333,stroke-width:4px\nclassDef test fill:#ffa,stroke:#000\n", 2, 0, nil},
		"combined":         {"requirementDiagram\n" + strings.Replace(styled, "test_req {", "test_req:::important {", 1) + "\nclassDef important font-weight:bold\n\nclass test_entity important\nstyle test_entity fill:#f9f,stroke:#333\n", 2, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, read(t, c.text), 0)
			inside(t, s)
			related := slices.DeleteFunc(slices.Clone(s.Lines), func(l diagram.Line) bool { return l.ID == "" })
			if len(s.Nodes()) != c.boxes || len(related) != c.relations {
				t.Errorf("got %d boxes and %d relations, want %d and %d", len(s.Nodes()), len(related), c.boxes, c.relations)
			}
			var all []string
			for _, x := range s.Texts {
				all = append(all, strings.Join(x.Lines, " "))
			}
			for _, want := range c.texts {
				if !slices.Contains(all, want) {
					t.Errorf("got the texts %q, want %q among them", all, want)
				}
			}
		})
	}
	d := read(t, largerExample)
	if got, want := d.Relations[7], (requirement.Relation{From: "test_entity2", To: "test_req", Kind: requirement.Copies}); got != want {
		t.Errorf("got the last relation %+v, want %+v", got, want)
	}
}

const largerExample = `    requirementDiagram

    requirement test_req {
    id: 1
    text: the test text.
    risk: high
    verifymethod: test
    }

    functionalRequirement test_req2 {
    id: 1.1
    text: the second test text.
    risk: low
    verifymethod: inspection
    }

    performanceRequirement test_req3 {
    id: 1.2
    text: the third test text.
    risk: medium
    verifymethod: demonstration
    }

    interfaceRequirement test_req4 {
    id: 1.2.1
    text: the fourth test text.
    risk: medium
    verifymethod: analysis
    }

    physicalRequirement test_req5 {
    id: 1.2.2
    text: the fifth test text.
    risk: medium
    verifymethod: analysis
    }

    designConstraint test_req6 {
    id: 1.2.3
    text: the sixth test text.
    risk: medium
    verifymethod: analysis
    }

    element test_entity {
    type: simulation
    }

    element test_entity2 {
    type: word doc
    docRef: reqs/test_entity
    }

    element test_entity3 {
    type: "test suite"
    docRef: github.com/all_the_tests
    }


    test_entity - satisfies -> test_req2
    test_req - traces -> test_req2
    test_req - contains -> test_req3
    test_req3 - contains -> test_req4
    test_req4 - derives -> test_req5
    test_req5 - refines -> test_req6
    test_entity3 - verifies -> test_req5
    test_req <- copies - test_entity2
`
