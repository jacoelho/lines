package flowchart_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
)

func TestMermaidFlowchartIsDrawnLikeTheSameGoValue(t *testing.T) {
	for _, name := range []string{"hub", "reverse", "cycle", "nested"} {
		t.Run(name, func(t *testing.T) {
			d := parse(t, drawing.Sample(t, name))
			if _, ok := d.(flowchart.Diagram); !ok {
				t.Fatalf("got a %T, want a flowchart.Diagram", d)
			}
			renderAll(t, d)
			sameContent(t, drawing.FromScene(arrange(t, d)), expected[name])
		})
	}

	t.Run("one line", func(t *testing.T) {
		d := parse(t, "flowchart LR; api --> db")
		if _, ok := d.(flowchart.Diagram); !ok {
			t.Fatalf("got a %T, want a flowchart.Diagram", d)
		}
		renderAll(t, d)
		s := arrange(t, d)
		if len(s.Boxes) != 2 || len(s.Lines) != 1 {
			t.Errorf("got %d boxes and %d lines, want 2 and 1", len(s.Boxes), len(s.Lines))
		}
		box(t, s, "api")
		box(t, s, "db")
		line(t, s, "api", "db")
	})

	t.Run("nested equals the Go value", func(t *testing.T) {
		got := renderAll(t, parse(t, drawing.Sample(t, "nested")))
		api := flowchart.Node{ID: "api"}
		db := flowchart.Node{ID: "db", Label: "Orders", Shape: flowchart.Cylinder}
		inOrderOfTheSubgraph := renderAll(t, nested(api, db))
		inOrderOfFirstUse := renderAll(t, nested(db, api))

		if data := got.svg.Data; !bytes.Equal(data, inOrderOfTheSubgraph.svg.Data) && !bytes.Equal(data, inOrderOfFirstUse.svg.Data) {
			t.Errorf("SVG of the text differs from that of the Go value\ngot  %s\nwant %s", data, inOrderOfTheSubgraph.svg.Data)
		}
		if data := got.png.Data; !bytes.Equal(data, inOrderOfTheSubgraph.png.Data) && !bytes.Equal(data, inOrderOfFirstUse.png.Data) {
			t.Errorf("PNG of the text, %d bytes, differs from that of the Go value, %d bytes", len(data), len(inOrderOfTheSubgraph.png.Data))
		}
		if d := got.terminal; !reflect.DeepEqual(d, inOrderOfTheSubgraph.terminal) && !reflect.DeepEqual(d, inOrderOfFirstUse.terminal) {
			t.Errorf("terminal result of the text differs from that of the Go value\ngot\n%s\nwant\n%s",
				strings.Join(d.Lines, "\n"), strings.Join(inOrderOfTheSubgraph.terminal.Lines, "\n"))
		}
	})

	t.Run("forms that no entry states", func(t *testing.T) {
		s := arrange(t, parse(t, drawing.Sample(t, "cycle")))
		b, _ := drawing.FromScene(s).Box("b")
		if got := strings.Join(b.Texts, " "); got != "Step (2)" {
			t.Errorf("b shows %q, want %q", got, "Step (2)")
		}
		for _, text := range drawing.FromScene(s).Texts {
			if strings.Contains(text, "%%") || strings.Contains(text, "way back") {
				t.Errorf("the comment is shown: %q", text)
			}
		}
		if l := line(t, s, "c", "f"); l.Tail != diagram.NoMarker || l.Head != diagram.NoMarker {
			t.Errorf("c --- f has markers %v and %v, want none", l.Tail, l.Head)
		}
		if l := line(t, s, "x", "y"); l.Tail != diagram.ArrowMarker || l.Head != diagram.ArrowMarker {
			t.Errorf("x <--> y has markers %v and %v, want two arrows (%v)", l.Tail, l.Head, diagram.ArrowMarker)
		}
	})
}

func nested(net ...flowchart.Node) flowchart.Diagram {
	return flowchart.Diagram{
		Direction: diagram.Right,
		Nodes:     []flowchart.Node{{ID: "user"}, {ID: "log"}},
		Containers: []flowchart.Container{{
			ID: "cloud", Label: "cloud",
			Containers: []flowchart.Container{{
				ID: "vpc", Label: "vpc",
				Nodes:      []flowchart.Node{{ID: "cache"}},
				Containers: []flowchart.Container{{ID: "net", Label: "net", Nodes: net}},
			}},
		}},
		Edges: []flowchart.Edge{
			{From: "user", To: "db"},
			{From: "user", To: "vpc"},
			{From: "api", To: "db"},
			{From: "api", To: "cache", Line: flowchart.Dotted},
			{From: "cache", To: "log", Line: flowchart.Thick},
		},
	}
}

const styled = `---
title: Orders
---
flowchart TB
  a[One] --> b
  a(Two) --> c
  a --> d
  classDef hot fill:#f00,stroke:#900
  b:::hot
  class c hot
  style d color:#00f
`

func TestLaterLabelStylesAndTitleAreRead(t *testing.T) {
	s := arrange(t, parse(t, styled))

	if shape := box(t, s, "a").Shape; shape != diagram.Rounded {
		t.Errorf("a has shape %v, want Rounded (%v)", shape, diagram.Rounded)
	}
	a, _ := drawing.FromScene(s).Box("a")
	if got := strings.Join(a.Texts, " "); got != "Two" {
		t.Errorf("a shows %q, want %q", got, "Two")
	}

	for _, id := range []string{"b", "c"} {
		style := box(t, s, id).Style
		if want := diagram.RGB(255, 0, 0); style.Fill != want {
			t.Errorf("%s has fill %v, want %v", id, style.Fill, want)
		}
		if want := diagram.RGB(153, 0, 0); style.Stroke != want {
			t.Errorf("%s has stroke %v, want %v", id, style.Stroke, want)
		}
	}

	blue := diagram.RGB(0, 0, 255)
	isBlue := box(t, s, "d").Style.Text == blue
	for _, text := range s.Texts {
		isBlue = isBlue || text.Owner == "d" && text.Style.Text == blue
	}
	if !isBlue {
		t.Errorf("neither box d nor its text has the text colour %v", blue)
	}

	titles := 0
	for _, text := range s.Texts {
		if text.Owner != "" || strings.Join(text.Lines, " ") != "Orders" {
			continue
		}
		titles++
		for _, b := range s.Boxes {
			if bottom := text.Rect.Y + text.Rect.Height; bottom > b.Rect.Y {
				t.Errorf("the title ends at %d, want it above box %s, which starts at %d", bottom, b.ID, b.Rect.Y)
			}
		}
	}
	if titles != 1 {
		t.Errorf("got %d titles %q, want 1", titles, "Orders")
	}

	d, err := mermaid.Parse(strings.Replace(styled, "color:#00f", "font-size:4px", 1), mermaid.Options{})
	ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
	if !ok || len(ignored.Settings) != 1 || ignored.Settings[0].Text != "font-size:4px" {
		t.Errorf("font-size: got error %v, want one ignored property", err)
	}
	if d.Diagram == nil {
		t.Error("font-size: got no diagram, want a complete one")
	}
}
