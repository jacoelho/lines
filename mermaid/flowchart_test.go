package mermaid_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
)

func readFlowchart(t *testing.T, text string) flowchart.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("Parse failed: %v\n%s", err, text)
	}
	f, ok := d.(flowchart.Diagram)
	if !ok {
		t.Fatalf("Parse returned %T, want flowchart.Diagram", d)
	}
	return f
}

func TestFlowchartStatements(t *testing.T) {
	a, b := flowchart.Node{ID: "a"}, flowchart.Node{ID: "b"}
	for _, tt := range []struct {
		name, text string
		want       flowchart.Diagram
	}{
		{"labels on links", "a -- one --> b; a -.->|two| b; a == \"th -- ree\" === b; a -. four .-> b", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b},
			Edges: []flowchart.Edge{
				{From: "a", To: "b", Label: "one"},
				{From: "a", To: "b", Label: "two", Line: flowchart.Dotted},
				{From: "a", To: "b", Label: "th -- ree", Line: flowchart.Thick, Head: flowchart.HeadNone},
				{From: "a", To: "b", Label: "four", Line: flowchart.Dotted},
			},
		}},
		{"signs at both ends", "a x--x b\na o--o b\na <==> b\na ----> b\na -..- b", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b},
			Edges: []flowchart.Edge{
				{From: "a", To: "b", Tail: flowchart.TailCross, Head: flowchart.HeadCross},
				{From: "a", To: "b", Tail: flowchart.TailCircle, Head: flowchart.HeadCircle},
				{From: "a", To: "b", Tail: flowchart.TailArrow, Line: flowchart.Thick},
				{From: "a", To: "b"},
				{From: "a", To: "b", Line: flowchart.Dotted, Head: flowchart.HeadNone},
			},
		}},
		{"names with a dash or a dot", "my-app-->db.main", flowchart.Diagram{
			Nodes: []flowchart.Node{{ID: "my-app"}, {ID: "db.main"}},
			Edges: []flowchart.Edge{{From: "my-app", To: "db.main"}},
		}},
		{"text of a label", "a[\"x; #quot;y#quot; [z]\"]\nb(one<br/>two)", flowchart.Diagram{
			Nodes: []flowchart.Node{
				{ID: "a", Label: "x; \"y\" [z]"}, {ID: "b", Label: "one\ntwo", Shape: flowchart.Rounded},
			},
		}},
		{"subgraph with a title of two words", "subgraph Two words\n direction RL\n a\nend\nb", flowchart.Diagram{
			Nodes: []flowchart.Node{b},
			Containers: []flowchart.Container{{
				ID: "subGraph0", Label: "Two words", Direction: diagram.Left, Nodes: []flowchart.Node{a},
			}},
		}},
		{"subgraph named inside another one", "subgraph x\n y\nend\nsubgraph y\n x\n a\nend", flowchart.Diagram{
			Containers: []flowchart.Container{{ID: "x", Label: "x", Containers: []flowchart.Container{{
				ID: "y", Label: "y", Nodes: []flowchart.Node{a},
			}}}},
		}},
		{"colours by name and by parts", "a\nclassDef default fill:White,color:rgb(1, 2, 3);", flowchart.Diagram{
			Nodes: []flowchart.Node{{ID: "a", Style: diagram.Style{Fill: diagram.RGB(255, 255, 255), Text: diagram.RGB(1, 2, 3)}}},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := readFlowchart(t, "graph\n"+tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestLinesMayEndAsOnWindows(t *testing.T) {
	got := readFlowchart(t, "\xef\xbb\xbf---\r\ntitle: \"Orders: all\"\r\n---\r\nflowchart LR\r\na --> b\r\n")
	if got.Title != "Orders: all" || got.Direction != diagram.Right || len(got.Edges) != 1 {
		t.Errorf("got %+v, want the title, the direction and one edge", got)
	}
}

func TestRefusedFlowcharts(t *testing.T) {
	for text, want := range map[string]mermaid.Error{
		"":                            {Reason: mermaid.Syntax, Line: 1, Column: 1},
		"graph\nsubgraph x\na":        {Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "subgraph x"},
		"graph\nend":                  {Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "end"},
		"graph\na[one":                {Reason: mermaid.Syntax, Line: 2, Column: 3, Text: "one"},
		"graph\na[one (two)]":         {Reason: mermaid.Syntax, Line: 2, Column: 7, Text: "(two)]"},
		"graph\na -->":                {Reason: mermaid.Syntax, Line: 2, Column: 6},
		"graph\na; b ~~~ c; d":        {Reason: mermaid.Unsupported, Line: 2, Column: 4, Text: "b ~~~ c"},
		"graph\na(((one)))":           {Reason: mermaid.Unsupported, Line: 2, Column: 1, Text: "a(((one)))"},
		"graph\nstyle a fill:url(x)":  {Reason: mermaid.Unsupported, Line: 2, Column: 1, Text: "style a fill:url(x)"},
		"graph\nstyle a fill #fff":    {Reason: mermaid.Syntax, Line: 2, Column: 14, Text: "#fff"},
		"%%{init: {'theme': 'base'}":  {Reason: mermaid.Syntax, Line: 1, Column: 1, Text: "%%{init: {'theme': 'base'}"},
		"---\ntitle: x\ngraph\na-->b": {Reason: mermaid.Syntax, Line: 3, Column: 6},
	} {
		_, err := mermaid.Parse(text, mermaid.Options{})
		var got *mermaid.Error
		if !errors.As(err, &got) || *got != want {
			t.Errorf("%q: got %v, want %v", text, err, &want)
		}
	}
}
