package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/usecase"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) usecase.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if _, looks := errors.AsType[*mermaid.IgnoredError](err); err != nil && !looks {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(usecase.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a use case diagram", d.Diagram)
	}
	return drawn
}

// documentation returns the examples of the page about use case diagrams, in the order of the page.
func documentation(t *testing.T) []string {
	t.Helper()
	page, err := os.ReadFile("testdata/documentation.txt")
	if err != nil {
		t.Fatal(err)
	}
	examples := strings.Split(string(page), "=====\n")
	if len(examples) != 22 {
		t.Fatalf("got %d examples, want 22", len(examples))
	}
	return examples
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(ctx context.Context, d diagram.Diagram, width int) (diagram.Scene, error) {
	face, err := typeface.Load(nil)
	if err != nil {
		return diagram.Scene{}, err
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	return d.Arrange(ctx, m, diagram.Options{})
}

func arrange(t *testing.T, d diagram.Diagram, width int) diagram.Scene {
	t.Helper()
	s, err := image(t.Context(), d, width)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d diagram.Diagram, width int) string {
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
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func TestTextBecomesAUseCaseDiagram(t *testing.T) {
	right := diagram.Right
	two := []usecase.UseCase{{ID: "A", Label: "A"}, {ID: "B", Label: "B"}}
	related := func(r usecase.Relation) usecase.Diagram {
		r.From, r.To = "A", "B"
		return usecase.Diagram{Direction: right, UseCases: two, Relations: []usecase.Relation{r}}
	}
	for name, c := range map[string]struct {
		text string
		want usecase.Diagram
	}{
		"nothing":          {"usecase-beta\n", usecase.Diagram{Direction: right}},
		"mentioned only":   {"usecase\nA --> B\n", related(usecase.Relation{Head: usecase.ArrowEnd})},
		"backward arrow":   {"usecase\nA <-- B\n", related(usecase.Relation{Tail: usecase.ArrowEnd})},
		"longer arrow":     {"usecase\nA ----> B\n", related(usecase.Relation{Head: usecase.ArrowEnd})},
		"label at a cross": {"usecase\nA -- is not --x B\n", related(usecase.Relation{Label: "is not", Head: usecase.CrossEnd})},
		"label from a circle": {
			"usecase\nA o-- \"so -- so\" -- B\n", related(usecase.Relation{Label: "so -- so", Tail: usecase.CircleEnd}),
		},
		"include in capitals": {"usecase\nA ..> : INCLUDE B\n", related(usecase.Relation{Kind: usecase.Include})},
		"declared after its use": {"usecase\nMe --> A\nactor Me(You), Other\n", usecase.Diagram{
			Direction: right,
			Actors:    []usecase.Actor{{ID: "Me", Label: "You"}, {ID: "Other", Label: "Other"}},
			UseCases:  []usecase.UseCase{{ID: "A", Label: "A"}},
			Relations: []usecase.Relation{{From: "Me", To: "A", Head: usecase.ArrowEnd}},
		}},
		"declared twice with the same facts": {"usecase\nA(\"x\")\nA(\"x\") <<Core>>\n", usecase.Diagram{
			Direction: right, UseCases: []usecase.UseCase{{ID: "A", Label: "x", Stereotype: "Core"}},
		}},
		"boundary": {"usecase\ndirection TB\nsystemBoundary \"My shop\"\n actor Me\n Buy[Buy it]\nend\nMy_shop@{ type: package }\n",
			usecase.Diagram{Direction: diagram.Down, Boundaries: []usecase.Boundary{{
				ID: "My_shop", Label: "My shop", Package: true,
				Actors:   []usecase.Actor{{ID: "Me", Label: "Me"}},
				UseCases: []usecase.UseCase{{ID: "Buy", Label: "Buy it", Form: usecase.Rectangle}},
			}}}},
		"boundary with its title in parentheses": {"usecase\nsystemBoundary S(Web shop)\nend\n", usecase.Diagram{
			Direction: right, Boundaries: []usecase.Boundary{{ID: "S", Label: "Web shop"}},
		}},
		"boundary around a mentioned use case": {"usecase\nactor Me --> A\nsystemBoundary S\nA\nend\n", usecase.Diagram{
			Direction:  right,
			Actors:     []usecase.Actor{{ID: "Me", Label: "Me"}},
			Boundaries: []usecase.Boundary{{ID: "S", Label: "S", UseCases: []usecase.UseCase{{ID: "A", Label: "A"}}}},
			Relations:  []usecase.Relation{{From: "Me", To: "A", Head: usecase.ArrowEnd}},
		}},
		"table": {"usecase\njson T@{\"b\": [1, {\"c\": -1.50}], \"a\": \"x\", \"l\": [\"y\", null], \"b2\": {}, \"a\": \"z\"}\n",
			usecase.Diagram{Direction: right, Tables: []usecase.Table{{ID: "T", Rows: []usecase.Row{
				{Path: "b[0]", Value: "1"}, {Path: "b[1].c", Value: "-1.50"}, {Path: "a", Value: "z"},
				{Path: "l", Value: "y"}, {Value: "null"}, {Path: "b2", Value: "{}"},
			}}}}},
		"note and business": {"usecase\nnote for A \"Text\"\nA@{\n %% remark\n business: true\n}\nA(a)\n", usecase.Diagram{
			Direction: right, UseCases: []usecase.UseCase{{ID: "A", Label: "a", Business: true}},
			Notes: []usecase.Note{{For: "A", Text: "Text"}},
		}},
		"titles": {"---\ntitle: Out\n---\nusecase\naccTitle: Short\naccDescr: Long\n", usecase.Diagram{
			Title: "Out", Direction: right, Accessible: diagram.Accessible{Title: "Short", Description: "Long"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestStylesReachElementsAndRelations(t *testing.T) {
	d := read(t, "usecase\nactor Me\nMe one@--> A:::big\nclass one big\nstyle Me stroke:#010203\nclassDef big stroke-width:4px\n")
	if got := d.UseCases[0].Style; got == (diagram.Style{}) || d.Relations[0].Style != got {
		t.Errorf("got the styles %+v and %+v, want the class in both", d.UseCases[0].Style, d.Relations[0].Style)
	}
	if d.Actors[0].Style == (diagram.Style{}) || d.Relations[0].ID != "one" {
		t.Errorf("got the actor %+v and the relation %+v", d.Actors[0], d.Relations[0])
	}
}

func TestLooksOfActorsAreReported(t *testing.T) {
	_, err := mermaid.Parse("usecase\nB@{ type: awesome }\nactor A@{ icon: \"fa:user\" }\nactor B\n", mermaid.Options{})
	ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
	if !ok || len(ignored.Settings) != 2 || ignored.Settings[0].Line != 2 || ignored.Settings[1].Line != 3 {
		t.Errorf("got error %v, want the type in line 2 and the icon in line 3", err)
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"text after the keyword":        {"usecase Shop\n", 1, 9, mermaid.Syntax},
		"comment after a statement":     {"usecase\nA --> B %% why\n", 2, 9, mermaid.Syntax},
		"keyword as an ID":              {"usecase\nA --> end\n", 2, 7, mermaid.Syntax},
		"empty label":                   {"usecase\nA(\"\")\n", 2, 3, mermaid.Syntax},
		"label without an end":          {"usecase\nA(\"b)\n", 2, 3, mermaid.Syntax},
		"Markdown without an end":       {"usecase\nA(\"`b\nc)\n", 2, 3, mermaid.Syntax},
		"rectangle for an actor":        {"usecase\nactor A[b]\n", 2, 8, mermaid.Syntax},
		"unknown arrow":                 {"usecase\nA ==> B\n", 2, 3, mermaid.Syntax},
		"unknown dependency":            {"usecase\nA ..> : uses B\n", 2, 3, mermaid.Syntax},
		"include from an actor":         {"usecase\nactor A\nA ..> : include B\n", 3, 3, mermaid.Syntax},
		"generalization of two kinds":   {"usecase\nactor A\nA --|> B\n", 3, 3, mermaid.Syntax},
		"relation to a boundary":        {"usecase\nA --> S\nsystemBoundary S\nend\n", 2, 3, mermaid.Syntax},
		"circle at a table":             {"usecase\njson T@{}\nA --o T\n", 3, 3, mermaid.Syntax},
		"boundary without an end":       {"usecase\nA\n systemBoundary S\nB\n", 3, 2, mermaid.Syntax},
		"boundary in a boundary":        {"usecase\nsystemBoundary S\nsystemBoundary R\nend\nend\n", 3, 1, mermaid.Syntax},
		"relation in a boundary":        {"usecase\nsystemBoundary S\nA --> B\nend\n", 3, 3, mermaid.Syntax},
		"end without a boundary":        {"usecase\nend\n", 2, 1, mermaid.Syntax},
		"use case in two boundaries":    {"usecase\nsystemBoundary S\nA\nend\nsystemBoundary R\nA\nend\n", 6, 1, mermaid.Syntax},
		"actor and use case":            {"usecase\nA(a)\nactor A\n", 3, 7, mermaid.Syntax},
		"two labels":                    {"usecase\nA(a)\nA(b)\n", 3, 1, mermaid.Syntax},
		"names with one ID":             {"usecase\n\"日本\" --> A\nA --> \"中国\"\n", 3, 7, mermaid.Syntax},
		"name with the ID of an end":    {"usecase\n\"日本\" --> A\n\"中国\"\n", 3, 1, mermaid.Syntax},
		"ID of a relation twice":        {"usecase\nA r@--> B\nB r@--> A\n", 3, 3, mermaid.Syntax},
		"unknown field":                 {"usecase\nactor A@{ color: red }\n", 2, 11, mermaid.Syntax},
		"unknown value of a field":      {"usecase\nactor A@{\n type: round\n}\n", 3, 2, mermaid.Syntax},
		"fields without an end":         {"usecase\nactor A@{ type: normal\n", 2, 23, mermaid.Syntax},
		"fields of nothing":             {"usecase\nA\nB@{ business: true }\n", 3, 1, mermaid.Syntax},
		"business on a rectangle":       {"usecase\nA[a]@{ business: true }\n", 2, 1, mermaid.Syntax},
		"icon of a business actor":      {"usecase\nactor A@{ icon: x, business: true }\n", 2, 7, mermaid.Syntax},
		"note for a table":              {"usecase\njson T@{}\nnote for T \"x\"\n", 3, 10, mermaid.Syntax},
		"note for nothing":              {"usecase\nnote for A \"x\"\n", 2, 10, mermaid.Syntax},
		"style of nothing":              {"usecase\nstyle A fill:red\n", 2, 7, mermaid.Syntax},
		"list as a table":               {"usecase\njson T@[1]\n", 2, 8, mermaid.Syntax},
		"wrong value in a table":        {"usecase\njson T@{\n \"a\": yes\n}\n", 3, 7, mermaid.Syntax},
		"text after a table":            {"usecase\njson T@{\n \"a\": 1\n} x\n", 4, 3, mermaid.Syntax},
		"statement of another language": {"usecase\nskinparam x\n", 2, 1, mermaid.Syntax},
		"unknown setting":               {"---\nconfig:\n  usecase:\n    order: up\n---\nusecase\nA\n", 4, 5, mermaid.Unsupported},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestTooMuchTextIsRefused(t *testing.T) {
	var many strings.Builder
	for i := range 5001 {
		fmt.Fprintf(&many, "a%d\n", i)
	}
	var fields strings.Builder
	for i := range 100 {
		fmt.Fprintf(&fields, ", \"%d\": 1", i)
	}
	for name, text := range map[string]string{
		"elements":        "usecase\n" + many.String(),
		"rows":            "usecase\njson T@{\"a\": [1" + strings.Repeat(",1", 5000) + "]}\n",
		"repeated paths":  "usecase\njson T@{\"" + strings.Repeat("k", 20_000) + "\": {\"a\": 1" + fields.String() + "}}\n",
		"levels":          "usecase\njson T@{\"a\": " + strings.Repeat("[", 5000) + strings.Repeat("]", 5000) + "}\n",
		"notes and edges": "usecase\nA\n" + strings.Repeat("note for A \"x\"\nA --> A\n", 5000),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(text, mermaid.Options{})
			if _, ok := errors.AsType[*diagram.LimitError](err); !ok {
				t.Errorf("got error %v, want a *diagram.LimitError", err)
			}
		})
	}
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	actors, cases := []usecase.Actor{{ID: "me"}}, []usecase.UseCase{{ID: "a"}}
	for name, c := range map[string]struct {
		d  usecase.Diagram
		id string
	}{
		"ID twice":     {usecase.Diagram{Actors: actors, UseCases: []usecase.UseCase{{ID: "me"}}}, "me"},
		"unknown form": {usecase.Diagram{UseCases: []usecase.UseCase{{ID: "a", Form: 7}}}, "a"},
		"include from an actor": {usecase.Diagram{Actors: actors, UseCases: cases, Relations: []usecase.Relation{
			{ID: "r", From: "me", To: "a", Kind: usecase.Include},
		}}, "r"},
		"generalization with a label": {usecase.Diagram{UseCases: []usecase.UseCase{{ID: "a"}, {ID: "b"}}, Relations: []usecase.Relation{
			{ID: "r", From: "a", To: "b", Kind: usecase.Generalization, Label: "x"},
		}}, "r"},
		"note for nothing": {usecase.Diagram{Notes: []usecase.Note{{For: "x", Text: "y"}}}, "x"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestRelationRestrictions(t *testing.T) {
	d := usecase.Diagram{
		Actors:     []usecase.Actor{{ID: "actor"}},
		UseCases:   []usecase.UseCase{{ID: "case"}, {ID: "another"}},
		Boundaries: []usecase.Boundary{{ID: "system"}},
		Tables:     []usecase.Table{{ID: "data"}, {ID: "other"}},
	}
	for name, relation := range map[string]usecase.Relation{
		"from boundary":           {From: "system", To: "case"},
		"to boundary":             {From: "actor", To: "system"},
		"circle at table":         {From: "data", To: "case", Tail: usecase.CircleEnd},
		"cross opposite table":    {From: "actor", To: "data", Tail: usecase.CrossEnd},
		"head on include":         {From: "case", To: "another", Kind: usecase.Include, Head: usecase.ArrowEnd},
		"tail on extend":          {From: "case", To: "another", Kind: usecase.Extend, Tail: usecase.ArrowEnd},
		"generalize across kinds": {From: "actor", To: "case", Kind: usecase.Generalization},
		"generalize tables":       {From: "data", To: "other", Kind: usecase.Generalization},
	} {
		t.Run(name, func(t *testing.T) {
			relation.ID = "link"
			d.Relations = []usecase.Relation{relation}
			_, err := image(t.Context(), d, 0)
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != "link" {
				t.Errorf("got %v, want an invalid relation named link", err)
			}
		})
	}
}

func TestCompleteExampleShowsItsFacts(t *testing.T) {
	d := read(t, documentation(t)[20])
	s := arrange(t, d, 0)
	shapes, nodes := map[string]diagram.Shape{}, s.Nodes()
	for _, b := range s.Boxes {
		shapes[b.ID] = b.Shape
	}
	for id, want := range map[string]diagram.Shape{
		"Customer": diagram.Person, "Staff": diagram.Person, "ordering": diagram.Container,
		"Browse": diagram.Ellipse, "Checkout": diagram.Ellipse, "Payment": diagram.Ellipse, "Review": diagram.Rectangle,
	} {
		if shapes[id] != want {
			t.Errorf("%s has the shape %v, want %v", id, shapes[id], want)
		}
	}
	for _, id := range []string{"Browse", "Checkout", "Payment", "Review"} {
		if !holds(nodes["ordering"], nodes[id]) {
			t.Errorf("%s at %v is not in the boundary at %v", id, nodes[id], nodes["ordering"])
		}
	}
	for _, id := range []string{"Customer", "Staff", "OrderData"} {
		if cover(nodes["ordering"], nodes[id]) {
			t.Errorf("%s at %v is in the boundary at %v", id, nodes[id], nodes["ordering"])
		}
	}
	ends := map[string]diagram.Line{}
	for _, l := range s.Lines {
		ends[l.From+" "+l.To] = l
	}
	if l := ends["Checkout Payment"]; l.Stroke != diagram.Dashed || l.Head != diagram.OpenArrowMarker {
		t.Errorf("got the include %+v, want a dashed line with an open arrow", l)
	}
	for _, pair := range []string{"Customer Checkout", "Customer Browse", "Staff Review", "Review OrderData"} {
		if l := ends[pair]; l.Stroke != diagram.Solid || l.Head != diagram.ArrowMarker || l.Tail != diagram.NoMarker {
			t.Errorf("%s: got the line %+v, want a solid line with an arrow at its end", pair, l)
		}
	}
	words := []string{
		"Customer", "«business,", "Employee»", "Order staff", "«package»", "Ordering System", "Browse", "«Core»", "Checkout",
		"Process", "Review order", "OrderData", "status", "pending", "items[0].name", "Book", "items[0].quantity", "1",
		"total", "29.95", "Validates", "cart", "places order", "«include»",
	}
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	shown := rows(t, d, 100)
	for _, word := range words {
		if !strings.Contains(string(page.Data), word) {
			t.Errorf("the SVG does not show %q", word)
		}
		if !strings.Contains(shown, word) {
			t.Errorf("the terminal does not show %q:\n%s", word, shown)
		}
	}
}

func TestActorStandsAboveItsNameAndLinesMeetEither(t *testing.T) {
	s := arrange(t, read(t, documentation(t)[9]), 0)
	symbols, names := map[string]diagram.Rect{}, map[string]diagram.Rect{}
	for _, b := range s.Boxes {
		if b.Shape == diagram.Person {
			symbols[b.ID] = b.Rect
		}
	}
	for _, x := range s.Texts {
		names[x.Owner] = x.Rect
	}
	for id, symbol := range symbols {
		if name := names[id]; name.Y < symbol.Y+symbol.Height {
			t.Errorf("the name of %s at %v is not below the symbol at %v", id, name, symbol)
		}
	}
	for _, l := range s.Lines {
		for id, end := range map[string]diagram.Point{l.From: l.Points[0], l.To: l.Points[len(l.Points)-1]} {
			symbol, person := symbols[id]
			if !person {
				continue
			}
			atSymbol := end.X >= symbol.X && end.X <= symbol.X+symbol.Width && end.Y >= symbol.Y && end.Y <= symbol.Y+symbol.Height
			if name := names[id]; !atSymbol && (end.Y < symbol.Y || end.Y > name.Y+name.Height+20 || end.X < name.X-20 || end.X > name.X+name.Width+20) {
				t.Errorf("the line %s ends at %v, away from %s", l.ID, end, id)
			}
			for _, x := range s.Texts {
				if x.Owner == id && end.X > x.Rect.X && end.X < x.Rect.X+x.Rect.Width && end.Y > x.Rect.Y && end.Y < x.Rect.Y+x.Rect.Height {
					t.Errorf("the line %s ends in the name of %s", l.ID, id)
				}
			}
		}
	}
}

func TestLineAtTheSideOfAnActorIsLevelWithTheFigureOrTheName(t *testing.T) {
	text, err := os.ReadFile("../../docs/gallery/51-usecase.mmd")
	if err != nil {
		t.Fatal(err)
	}
	s := arrange(t, read(t, string(text)), 0)
	parts := map[string][]diagram.Rect{}
	for _, b := range s.Boxes {
		if b.Shape == diagram.Person {
			parts[b.ID] = append(parts[b.ID], b.Rect)
		}
	}
	for _, x := range s.Texts {
		if parts[x.Owner] != nil {
			parts[x.Owner] = append(parts[x.Owner], x.Rect)
		}
	}
	checked := 0
	for _, l := range s.Lines {
		start := l.Points[0]
		if parts[l.From] == nil || start.Y != l.Points[1].Y {
			continue
		}
		checked++
		if !slices.ContainsFunc(parts[l.From], func(r diagram.Rect) bool { return r.Y <= start.Y && start.Y <= r.Y+r.Height }) {
			t.Errorf("the line from %s to %s starts at %v, beside none of %v", l.From, l.To, start, parts[l.From])
		}
	}
	if checked == 0 {
		t.Error("no line starts at the side of an actor")
	}
}

func TestDocumentationIsDrawnInsideAndApart(t *testing.T) {
	for i, text := range documentation(t) {
		t.Run(fmt.Sprint("example ", i+1), func(t *testing.T) {
			d := read(t, text)
			for _, width := range []int{0, 400, 900} {
				s := arrange(t, d, width)
				size := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
				for _, b := range s.Boxes {
					if !holds(size, b.Rect) {
						t.Errorf("width %d: %q at %v is outside %v", width, b.ID, b.Rect, s.Size)
					}
				}
				for k, x := range s.Texts {
					if !holds(size, x.Rect) {
						t.Errorf("width %d: %q at %v is outside %v", width, x.Lines, x.Rect, s.Size)
					}
					for _, o := range s.Texts[k+1:] {
						if cover(x.Rect, o.Rect) {
							t.Errorf("width %d: %q covers %q", width, x.Lines, o.Lines)
						}
					}
				}
				for _, l := range s.Lines {
					for _, p := range l.Points {
						if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
							t.Errorf("width %d: the line %q goes to %v, outside %v", width, l.ID, p, s.Size)
						}
					}
				}
				if !reflect.DeepEqual(arrange(t, d, width), s) {
					t.Errorf("width %d: a second drawing differs", width)
				}
			}
			if shown := rows(t, d, 80); shown == "" {
				t.Error("a terminal shows nothing")
			}
		})
	}
}

func TestConcurrentDrawingsAreEqual(t *testing.T) {
	d := read(t, documentation(t)[20])
	want := arrange(t, d, 0)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if got, err := image(t.Context(), d, 0); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("got another drawing, error %v", err)
			}
		})
	}
	all.Wait()
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, documentation(t)[20]), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}
