package class_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
)

const members = `classDiagram
  class Shape {
    <<interface>>
    +zeta()
    +alpha()
  }
  class Basket {
    List~int~ items
    +total()
  }
`

func TestClassShowsItsPartsInOrder(t *testing.T) {
	d := parse(t, members)
	if _, ok := d.(class.Diagram); !ok {
		t.Fatalf("got a %T, want a class.Diagram", d)
	}
	s := arrange(t, d)

	last := row{y: -1 << 30}
	for _, text := range []string{"interface", "Shape", "+zeta()", "+alpha()"} {
		r := rowWith(t, s, text)
		if r.owner != "Shape" {
			t.Errorf("text %q belongs to %q, want Shape", r.text, r.owner)
		}
		if r.y <= last.y {
			t.Errorf("text %q is at height %d, want it below %q at %d", r.text, r.y, last.text, last.y)
		}
		last = r
	}

	without := box(t, s, "Shape").Rect.Height
	longer := parse(t, strings.Replace(members, "    +zeta()", "    +int sides\n    +zeta()", 1))
	with := box(t, arrange(t, longer), "Shape").Rect.Height
	if without >= with {
		t.Errorf("Shape is %d high without attributes and %d with one, want less without", without, with)
	}

	o := renderAll(t, d)
	if text := svgText(t, o.svg.Data); !strings.Contains(text, "List<int>") {
		t.Errorf("the SVG does not show List<int>:\n%s", text)
	}
	if text := strings.Join(o.terminal.Lines, "\n"); !strings.Contains(text, "List<int>") {
		t.Errorf("the terminal does not show List<int>:\n%s", text)
	}
}

func TestFirstNamedClassComesFirst(t *testing.T) {
	for _, relation := range []string{"A <|-- B", "A --|> B", "A *-- B", "A --o B", "A --> B", "A <.. B", "A <|--|> B", "A -- B"} {
		s := arrange(t, parse(t, "classDiagram\n  direction LR\n  "+relation+"\n"))
		if a, b := box(t, s, "A").Rect, box(t, s, "B").Rect; a.X+a.Width >= b.X {
			t.Errorf("%s: A ends at %d and B starts at %d, want A left of B", relation, a.X+a.Width, b.X)
		}
	}
}

func TestDottedNamespaceIsInsideItsParent(t *testing.T) {
	s := arrange(t, parse(t, "classDiagram\n  namespace Shop.Orders {\n    class Page\n  }\n  namespace Shop {\n    class Till\n  }\n"))
	outer, inner, page := box(t, s, "Shop"), box(t, s, "Shop.Orders"), box(t, s, "Page")
	if inner.Parent != "Shop" || !inside(inner.Rect, outer.Rect) || !inside(page.Rect, inner.Rect) {
		t.Errorf("got Shop %+v, Shop.Orders %+v and Page %+v, want each inside the one before", outer, inner, page)
	}
	if r := rowWith(t, s, "Orders"); r.owner != "Shop.Orders" || r.text != "Orders" {
		t.Errorf("the title of the inner namespace is %q of %q, want Orders", r.text, r.owner)
	}
}

func TestClassAndNamespaceCanHaveOneID(t *testing.T) {
	d := parse(t, "classDiagram\n  class Shop\n  namespace Shop.Orders {\n    class Order\n  }\n  Shop --> Order\n")
	renderAll(t, d)
	s := arrange(t, d)
	shop, around, order := box(t, s, "Shop"), box(t, s, "namespace Shop"), box(t, s, "Order")
	if shop.Shape == diagram.Container || inside(shop.Rect, around.Rect) {
		t.Errorf("got class %+v and namespace %+v, want the class outside", shop, around)
	}
	if around.Shape != diagram.Container || !inside(order.Rect, around.Rect) || box(t, s, "Shop.Orders").Parent != around.ID {
		t.Errorf("got namespace %+v and Order %+v, want Order inside", around, order)
	}
	between(t, s, "Shop", "Order")
}

func TestRelationsShowTheirSignsAtTheRightEnd(t *testing.T) {
	d := parse(t, drawing.Sample(t, "class"))
	renderAll(t, d)
	s := arrange(t, d)

	for _, c := range []struct {
		signAt, other string
		sign          diagram.Marker
		solid         bool
		anyStroke     bool
	}{
		{signAt: "Order", other: "Line", sign: diagram.FilledDiamondMarker, anyStroke: true},
		{signAt: "Order", other: "Tag", sign: diagram.OpenDiamondMarker, anyStroke: true},
		{signAt: "Shape", other: "Circle", sign: diagram.TriangleMarker, solid: true},
		{signAt: "Shape", other: "Square", sign: diagram.TriangleMarker},
		{signAt: "Customer", other: "Order", sign: diagram.ArrowMarker, solid: true},
		{signAt: "Clock", other: "Order", sign: diagram.ArrowMarker},
	} {
		l, at, _ := between(t, s, c.signAt, c.other)
		if at.marker != c.sign {
			t.Errorf("%s and %s: got marker %v at %s, want %v", c.signAt, c.other, at.marker, c.signAt, c.sign)
		}
		if solid := l.Stroke == diagram.Solid; !c.anyStroke && solid != c.solid {
			t.Errorf("%s and %s: got stroke %v, want solid to be %v", c.signAt, c.other, l.Stroke, c.solid)
		}
	}

	for _, c := range []struct {
		a, b   string
		stroke diagram.Stroke
	}{{"A", "B", diagram.Solid}, {"C", "D", diagram.Dotted}} {
		l, atA, atB := between(t, s, c.a, c.b)
		if l.Stroke != c.stroke {
			t.Errorf("%s and %s: got stroke %v, want %v", c.a, c.b, l.Stroke, c.stroke)
		}
		if atA.marker != diagram.NoMarker || atB.marker != diagram.NoMarker {
			t.Errorf("%s and %s: got markers %v and %v, want none", c.a, c.b, atA.marker, atB.marker)
		}
	}

	for _, c := range []struct{ text, near, far string }{{"1", "Order", "Line"}, {"many", "Line", "Order"}} {
		found := 0
		for _, text := range s.Texts {
			if strings.Join(text.Lines, " ") != c.text {
				continue
			}
			found++
			near, far := gap(text.Rect, box(t, s, c.near).Rect), gap(text.Rect, box(t, s, c.far).Rect)
			if near >= far {
				t.Errorf("%q is %d from %s and %d from %s, want it nearer to %s", c.text, near, c.near, far, c.far, c.near)
			}
		}
		if found != 1 {
			t.Errorf("got %d texts %q, want 1", found, c.text)
		}
	}

	for _, c := range []struct{ upper, lower string }{{"Shape", "Circle"}, {"Shape", "Square"}, {"Order", "Line"}, {"Order", "Tag"}} {
		upper, lower := box(t, s, c.upper).Rect, box(t, s, c.lower).Rect
		if upper.Y+upper.Height > lower.Y {
			t.Errorf("%s ends at %d and %s starts at %d, want %s above", c.upper, upper.Y+upper.Height, c.lower, lower.Y, c.upper)
		}
	}

	invoice, billing := box(t, s, "Invoice"), box(t, s, "billing")
	if invoice.Parent != "billing" || !inside(invoice.Rect, billing.Rect) {
		t.Errorf("Invoice %+v with parent %q is not inside billing %+v", invoice.Rect, invoice.Parent, billing.Rect)
	}

	sameContent(t, drawing.FromScene(s), expected)
}

func TestNotesStandBesideTheirClasses(t *testing.T) {
	for _, direction := range []string{"TB", "LR", "RL", "BT"} {
		t.Run(direction, func(t *testing.T) {
			d := parse(t, "classDiagram\n  direction "+direction+"\n  note \"alone outside\"\n  namespace shop[\"Web shop\"] {\n    class Order\n    note \"alone inside\"\n  }\n  Order --> Printer\n  note for Order \"first remark\"\n  note for Order \"second remark\"\n")
			s := arrange(t, d)
			order, shop := box(t, s, "Order"), box(t, s, "shop")
			for _, text := range []string{"first remark", "second remark"} {
				note := box(t, s, rowWith(t, s, text).owner)
				if note.Shape != diagram.Note || !inside(note.Rect, shop.Rect) || note.Rect.X < order.Rect.X+order.Rect.Width {
					t.Errorf("the note %q is %+v, want it in %+v and right of %+v", text, note, shop.Rect, order.Rect)
				}
				if l, a, b := between(t, s, "Order", note.ID); l.Stroke != diagram.Dashed || a.marker != diagram.NoMarker || b.marker != diagram.NoMarker {
					t.Errorf("the line to the note %q is %+v, want a dashed one without markers", text, l)
				}
			}
			for text, within := range map[string]bool{"alone outside": false, "alone inside": true} {
				note := box(t, s, rowWith(t, s, text).owner)
				if inside(note.Rect, shop.Rect) != within {
					t.Errorf("the note %q at %+v: in the namespace %+v is %t, want %t", text, note.Rect, shop.Rect, !within, within)
				}
				for _, l := range s.Lines {
					if l.From == note.ID || l.To == note.ID {
						t.Errorf("the note %q has the line %+v, want none", text, l)
					}
				}
			}
			o := renderAll(t, d)
			picture, image := strings.Join(o.terminal.Lines, "\n"), svgText(t, o.svg.Data)
			for _, text := range []string{"first remark", "second remark", "alone outside", "alone inside", "Web shop"} {
				if !strings.Contains(picture, text) || !strings.Contains(image, text) {
					t.Errorf("%q is missing in the terminal or the SVG:\n%s\n%s", text, picture, image)
				}
			}
		})
	}
}

func TestNotesKeepApartFromClassesWithTheirNames(t *testing.T) {
	d := class.Diagram{
		Classes:    []class.Class{{ID: "A"}, {ID: "A note 1"}, {ID: "note"}},
		Namespaces: []class.Namespace{{ID: "note (2)", Classes: []class.Class{{ID: "B"}}}},
		Notes:      []class.Note{{Class: "A", Text: "x"}, {Text: "y"}},
	}
	if s := arrange(t, d); len(s.Boxes) != 7 {
		t.Errorf("got %d boxes, want 4 classes, a namespace and 2 notes", len(s.Boxes))
	}
	for _, id := range []string{"A note 1 (2)", "note (3)"} {
		d.Relations = []class.Relation{{From: "A", To: id}}
		if _, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{}); err == nil {
			t.Errorf("a relation to the note %q is drawn, want an error", id)
		}
	}
}
