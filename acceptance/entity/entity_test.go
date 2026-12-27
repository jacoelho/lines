package entity_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/entity"
	"github.com/jacoelho/lines/render/terminal"
)

func onBorder(p diagram.Point, r diagram.Rect) bool {
	right, bottom := r.X+r.Width, r.Y+r.Height
	within := p.X >= r.X && p.X <= right && p.Y >= r.Y && p.Y <= bottom
	return within && (p.X == r.X || p.X == right || p.Y == r.Y || p.Y == bottom)
}

func TestEntityIsATableWithItsRelationsAtTheBorder(t *testing.T) {
	d := parse(t, drawing.Sample(t, "entity"))
	if _, ok := d.(entity.Diagram); !ok {
		t.Fatalf("got a %T, want an entity.Diagram", d)
	}

	lines := renderAll(t, d).terminal.Lines
	id := slices.IndexFunc(lines, regexp.MustCompile(`\bstring\b.*\bid\b.*\bPK\b.*\border number\b`).MatchString)
	customer := slices.IndexFunc(lines, regexp.MustCompile(`\bcustomer_id\b`).MatchString)
	if id < 0 {
		t.Errorf("no terminal row holds string, id, PK and order number in this order:\n%s", strings.Join(lines, "\n"))
	}
	if customer <= id {
		t.Errorf("customer_id is in row %d, want it below id in row %d:\n%s", customer, id, strings.Join(lines, "\n"))
	}

	s := arrange(t, d)
	for _, l := range s.Lines {
		if len(l.Points) < 2 {
			t.Errorf("line %s has %d points, want 2 or more", l.ID, len(l.Points))
			continue
		}
		if from := box(t, s, l.From).Rect; !onBorder(l.Points[0], from) {
			t.Errorf("line %s starts at %v, want it on the border of %s %+v", l.ID, l.Points[0], l.From, from)
		}
		if to := box(t, s, l.To).Rect; !onBorder(l.Points[len(l.Points)-1], to) {
			t.Errorf("line %s ends at %v, want it on the border of %s %+v", l.ID, l.Points[len(l.Points)-1], l.To, to)
		}
	}
	sameContent(t, drawing.FromScene(s), expected)
}

func TestCommentWithSeveralLinesMakesItsRowTaller(t *testing.T) {
	d := entity.Diagram{Entities: []entity.Entity{{ID: "a", Attributes: []entity.Attribute{
		{Type: "int", Name: "id", Comment: "first\nsecond"}, {Type: "int", Name: "next"},
	}}}}
	out := renderAll(t, d).terminal.Lines
	row := func(word string) int {
		return slices.IndexFunc(out, func(line string) bool { return strings.Contains(line, word) })
	}
	if first := row("first"); first < 0 || row("second") != first+1 || row("next") <= first+1 {
		t.Errorf("first, second and next are in rows %d, %d and %d, want them one below the other:\n%s",
			first, row("second"), row("next"), strings.Join(out, "\n"))
	}
}

func TestCardinalityStandsAtItsOwnEntity(t *testing.T) {
	d := parse(t, "erDiagram\n  CUSTOMER ||--o{ ORDER : places\n  A |o..|{ B : has\n")
	s := arrange(t, d)

	first, atCustomer, atOrder := between(t, s, "CUSTOMER", "ORDER")
	second, atA, atB := between(t, s, "A", "B")
	for _, c := range []struct {
		id        string
		got, want diagram.Marker
	}{
		{"CUSTOMER", atCustomer.marker, diagram.OneMarker},
		{"ORDER", atOrder.marker, diagram.ZeroOrMoreMarker},
		{"A", atA.marker, diagram.ZeroOrOneMarker},
		{"B", atB.marker, diagram.OneOrMoreMarker},
	} {
		if c.got != c.want {
			t.Errorf("got marker %v at %s, want %v", c.got, c.id, c.want)
		}
	}
	if first.Stroke != diagram.Solid {
		t.Errorf("CUSTOMER and ORDER: got stroke %v, want Solid (%v)", first.Stroke, diagram.Solid)
	}
	if second.Stroke != diagram.Dashed {
		t.Errorf("A and B: got stroke %v, want Dashed (%v)", second.Stroke, diagram.Dashed)
	}

	drawing, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatalf("terminal.Render failed: %v", err)
	}
	picture := strings.Join(drawing.Lines, "\n")
	signs := map[string][]diagram.Rect{}
	for y, line := range drawing.Lines {
		for _, at := range regexp.MustCompile(`[01]\.\.[1*]|1`).FindAllStringIndex(line, -1) {
			sign := line[at[0]:at[1]]
			signs[sign] = append(signs[sign], diagram.Rect{X: utf8.RuneCountInString(line[:at[0]]), Y: y, Width: len(sign), Height: 1})
		}
	}
	for sign, own := range map[string]string{"1": "CUSTOMER", "0..*": "ORDER", "0..1": "A", "1..*": "B"} {
		if len(signs[sign]) != 1 {
			t.Errorf("the terminal shows %q %d times, want once:\n%s", sign, len(signs[sign]), picture)
			continue
		}
		near := gap(signs[sign][0], drawing.Nodes[own])
		for _, other := range []string{"CUSTOMER", "ORDER", "A", "B"} {
			if far := gap(signs[sign][0], drawing.Nodes[other]); far < near {
				t.Errorf("%q is %d cells from %s and %d from %s, want %s nearest:\n%s", sign, near, own, far, other, own, picture)
			}
		}
	}
}

func TestSubgraphHoldsItsEntitiesAndMeetsRelations(t *testing.T) {
	for _, direction := range []string{"TB", "LR", "RL", "BT"} {
		t.Run(direction, func(t *testing.T) {
			d := parse(t, "erDiagram\n  direction "+direction+"\n  subgraph sales [Sales team]\n    CUSTOMER ||--o{ ORDER : places\n"+
				"    subgraph stock\n      ITEM\n    end\n  end\n  AUDIT one to many sales : watches\n  ORDER one to 1+ ITEM : lists\n")
			s := arrange(t, d)
			sales, stock := box(t, s, "sales").Rect, box(t, s, "stock").Rect
			for id, want := range map[string][2]bool{
				"CUSTOMER": {true, false}, "ORDER": {true, false}, "ITEM": {true, true}, "AUDIT": {false, false},
			} {
				r := box(t, s, id).Rect
				if got := [2]bool{within(r, sales), within(r, stock)}; got != want {
					t.Errorf("%s at %+v is in sales %+v and in stock %+v: %v, want %v", id, r, sales, stock, got, want)
				}
			}
			if !within(stock, sales) {
				t.Errorf("stock %+v is outside sales %+v", stock, sales)
			}
			if _, _, atSales := between(t, s, "AUDIT", "sales"); !onBorder(atSales.at, sales) || atSales.marker != diagram.ZeroOrMoreMarker {
				t.Errorf("the relation ends at sales with %+v, want zero or more on the border of %+v", atSales, sales)
			}
			o := renderAll(t, d)
			picture, image := strings.Join(o.terminal.Lines, "\n"), string(o.svg.Data)
			for _, text := range []string{"Sales team", "stock", "CUSTOMER", "ORDER", "ITEM", "AUDIT", "watches", "places", "lists", "1..*"} {
				if !strings.Contains(picture, text) {
					t.Errorf("%q is missing in the terminal:\n%s", text, picture)
				}
				if text != "1..*" && text != "Sales team" && !strings.Contains(image, text) {
					t.Errorf("%q is missing in the SVG", text)
				}
			}
			if !strings.Contains(image, "Sales") {
				t.Error("the title of sales is missing in the SVG")
			}
		})
	}
}

func within(inner, outer diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}
