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
