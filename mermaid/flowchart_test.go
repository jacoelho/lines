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
	d := parse(t, text).Diagram
	f, ok := d.(flowchart.Diagram)
	if !ok {
		t.Fatalf("Parse returned %T, want flowchart.Diagram", d)
	}
	return f
}

func TestFlowchartStatements(t *testing.T) {
	a, b := flowchart.Node{ID: "a"}, flowchart.Node{ID: "b"}
	blue := diagram.Style{Fill: diagram.RGB(0, 0, 255)}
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
		{"shapes by brackets", "a(((A)))\nb(-B-)\nc[/C\\]\nd[\\D/]\ne[\\E\\]\nf>F]\ng[/G/]\nh(-5 degrees)", flowchart.Diagram{
			Nodes: []flowchart.Node{
				{ID: "a", Label: "A", Shape: flowchart.DoubleCircle}, {ID: "b", Label: "B", Shape: flowchart.Ellipse},
				{ID: "c", Label: "C", Shape: flowchart.Trapezoid}, {ID: "d", Label: "D", Shape: flowchart.InvertedTrapezoid},
				{ID: "e", Label: "E", Shape: flowchart.LeanLeft}, {ID: "f", Label: "F", Shape: flowchart.Asymmetric},
				{ID: "g", Label: "G", Shape: flowchart.Parallelogram}, {ID: "h", Label: "-5 degrees", Shape: flowchart.Rounded},
			},
		}},
		{"shapes by name", "a@{ shape: doc, label: \"One: two\" }\nb[B]\nb@{\n shape: manual-input\n label: Three four\n}\na --> c@{ shape: stop }", flowchart.Diagram{
			Nodes: []flowchart.Node{
				{ID: "a", Label: "One: two", Shape: flowchart.Document},
				{ID: "b", Label: "Three four", Shape: flowchart.SlopedRectangle}, {ID: "c", Shape: flowchart.EndDot},
			},
			Edges: []flowchart.Edge{{From: "a", To: "c"}},
		}},
		{"styles of links", "a e1@--> b\na ~~~ b\na --> b\ne1@{ animate: true }\nclassDef x stroke:red,stroke-dasharray:5 5\nclass e1 x\nclassDef default fill:blue\nlinkStyle default stroke:lime,stroke-width:4px\nlinkStyle 1,2 stroke-dasharray:2\\,2,stroke-width:1px", flowchart.Diagram{
			Nodes: []flowchart.Node{{ID: "a", Style: blue}, {ID: "b", Style: blue}},
			Edges: []flowchart.Edge{
				{ID: "e1", From: "a", To: "b", Style: diagram.Style{Stroke: diagram.RGB(255, 0, 0), Weight: diagram.ThickWeight, Dash: diagram.LongDash}},
				{From: "a", To: "b", Line: flowchart.Hidden, Head: flowchart.HeadNone, Style: diagram.Style{Stroke: diagram.RGB(0, 255, 0), Weight: diagram.ThinWeight, Dash: diagram.ShortDash}},
				{From: "a", To: "b", Style: diagram.Style{Stroke: diagram.RGB(0, 255, 0), Weight: diagram.ThinWeight, Dash: diagram.ShortDash}},
			},
		}},
		{"object over several lines", "a@{\n shape: doc\n %% the }\n label: Don't stop, now\n}\nb@{ label: \"x }\"\n shape: doc }\nc@{\n label:\n shape: doc\n}\nd[\"write @{ here\"]\ne@{ shape: doc, label: Don't }", flowchart.Diagram{
			Nodes: []flowchart.Node{
				{ID: "a", Label: "Don't stop, now", Shape: flowchart.Document}, {ID: "b", Label: "x }", Shape: flowchart.Document},
				{ID: "c", Shape: flowchart.Document}, {ID: "d", Label: "write @{ here"}, {ID: "e", Label: "Don't", Shape: flowchart.Document},
			},
		}},
		{"texts that look like an object", "a -->|see @{x| b\nc --> d", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b, {ID: "c"}, {ID: "d"}},
			Edges: []flowchart.Edge{{From: "a", To: "b", Label: "see @{x"}, {From: "c", To: "d"}},
		}},
		{"quotes in an object", "a@{ shape: doc, label: \"one\ntwo\" }\nb@{ label: 5\" pipe }\nc@{\n label: 'x }'\n shape: doc\n}\nd@{ label: 'it''s }' }", flowchart.Diagram{
			Nodes: []flowchart.Node{
				{ID: "a", Label: "one\ntwo", Shape: flowchart.Document}, {ID: "b", Label: "5\" pipe"},
				{ID: "c", Label: "x }", Shape: flowchart.Document}, {ID: "d", Label: "it's }"},
			},
		}},
		{"name of a link between equal nodes", "a & a e1@--> b & b\na -->|me@--x| b", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b},
			Edges: []flowchart.Edge{{From: "a", To: "b"}, {From: "a", To: "b"}, {ID: "e1", From: "a", To: "b"}, {From: "a", To: "b"}, {From: "a", To: "b", Label: "me@--x"}},
		}},
		{"looks by the name of a link", "a e1@--> b\ne1:::x\nstyle e1 stroke-width:4px\nclassDef x stroke:red", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b},
			Edges: []flowchart.Edge{{ID: "e1", From: "a", To: "b", Style: diagram.Style{Stroke: diagram.RGB(255, 0, 0), Weight: diagram.ThickWeight}}},
		}},
		{"name of one link among several", "a & b e1@--> c & d", flowchart.Diagram{
			Nodes: []flowchart.Node{a, b, {ID: "c"}, {ID: "d"}},
			Edges: []flowchart.Edge{{From: "a", To: "c"}, {From: "a", To: "d"}, {ID: "e1", From: "b", To: "c"}, {From: "b", To: "d"}},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := readFlowchart(t, "graph\n"+tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestObjectOnTheFirstLine(t *testing.T) {
	want := flowchart.Diagram{Direction: diagram.Right, Nodes: []flowchart.Node{{ID: "a", Shape: flowchart.Document}}}
	if got := readFlowchart(t, "flowchart LR; a@{\n shape: doc\n}"); !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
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
		"":                                      {Reason: mermaid.Syntax, Line: 1, Column: 1},
		"graph\nsubgraph x\na":                  {Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "subgraph x"},
		"graph\nend":                            {Reason: mermaid.Syntax, Line: 2, Column: 1, Text: "end"},
		"graph\na[one":                          {Reason: mermaid.Syntax, Line: 2, Column: 3, Text: "one"},
		"graph\na[one (two)]":                   {Reason: mermaid.Syntax, Line: 2, Column: 7, Text: "(two)]"},
		"graph\na -->":                          {Reason: mermaid.Syntax, Line: 2, Column: 6},
		"graph\nb ~~~|x| c":                     {Reason: mermaid.Unsupported, Line: 2, Column: 6, Text: "|x| c"},
		"graph\na@{ shape: cloud }":             {Reason: mermaid.Unsupported, Line: 2, Column: 5, Text: "shape: cloud"},
		"graph\na@{ icon: x }":                  {Reason: mermaid.Unsupported, Line: 2, Column: 5, Text: "icon"},
		"graph\na@{ shape: doc":                 {Reason: mermaid.Syntax, Line: 2, Column: 15},
		"graph\na e@--> b e@--> c":              {Reason: mermaid.Syntax, Line: 2, Column: 11, Text: "e@--> c"},
		"graph\na --> b\nlinkStyle 1 color:red": {Reason: mermaid.Syntax, Line: 3, Column: 11, Text: "1 color:red"},
		"graph\na --> b\nlinkStyle 1 interpolate basis": {Reason: mermaid.Syntax, Line: 3, Column: 11, Text: "1 interpolate basis"},
		"graph\nstyle a fill:":                          {Reason: mermaid.Syntax, Line: 2, Column: 14},
		"graph\nstyle a fill #fff":                      {Reason: mermaid.Syntax, Line: 2, Column: 14, Text: "#fff"},
		"%%{init: {'theme': 'base'}":                    {Reason: mermaid.Syntax, Line: 1, Column: 1, Text: "%%{init: {'theme': 'base'}"},
		"---\ntitle: x\ngraph\na-->b":                   {Reason: mermaid.Syntax, Line: 3, Column: 6},
	} {
		_, err := mermaid.Parse(text, mermaid.Options{})
		var got *mermaid.Error
		if !errors.As(err, &got) || *got != want {
			t.Errorf("%q: got %v, want %v", text, err, &want)
		}
	}
}
