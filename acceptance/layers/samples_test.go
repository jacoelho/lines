package layers_test

import (
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

func TestReferenceDiagramsAreCompactAndHaveFewCrossings(t *testing.T) {
	reverse := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes: []flowchart.Node{
			{ID: "b1", Label: "One"}, {ID: "b2", Label: "Two"}, {ID: "b3", Label: "Three"},
			{ID: "b4", Label: "Four"}, {ID: "b5", Label: "Five"},
			{ID: "r"}, {ID: "a1"}, {ID: "a2"}, {ID: "a3"}, {ID: "a4"}, {ID: "a5"},
		},
		Edges: edges("r->a1", "r->a2", "r->a3", "r->a4", "r->a5", "a1->b5", "a2->b4", "a3->b3", "a4->b2", "a5->b1"),
	}
	cycle := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes: []flowchart.Node{
			{ID: "a"}, {ID: "b", Label: "Step (2)"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}, {ID: "x"}, {ID: "y"},
		},
		Edges: []flowchart.Edge{
			{From: "a", To: "b"},
			{From: "b", To: "c"},
			{From: "c", To: "d"},
			{From: "a", To: "c", Label: "skip"},
			{From: "a", To: "d"},
			{From: "d", To: "a", Label: "again"},
			{From: "b", To: "e"},
			{From: "e", To: "e"},
			{From: "c", To: "f", Head: flowchart.HeadNone},
			{From: "x", To: "y", Tail: flowchart.TailArrow},
		},
	}
	for name, d := range map[string]flowchart.Diagram{"hub": hub(diagram.Right), "reverse": reverse, "cycle": cycle} {
		t.Run(name, func(t *testing.T) {
			drawing.CheckCompact(t, name, drawing.FromScene(arrange(t, d, imageMedium())))
		})
	}
}
