package layers_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
}

func arrange(t *testing.T, d diagram.Diagram, m diagram.Medium) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

func rectOf(t *testing.T, s diagram.Scene, id string) diagram.Rect {
	t.Helper()
	for _, b := range s.Boxes {
		if b.ID == id {
			return b.Rect
		}
	}
	t.Fatalf("scene has no box %q, boxes are %+v", id, s.Boxes)
	return diagram.Rect{}
}

func lineOf(t *testing.T, s diagram.Scene, id string) diagram.Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.ID == id {
			if len(l.Points) < 2 {
				t.Fatalf("line %q has points %v, want at least 2", id, l.Points)
			}
			return l
		}
	}
	t.Fatalf("scene has no line %q, lines are %+v", id, s.Lines)
	return diagram.Line{}
}

func onBorder(p diagram.Point, r diagram.Rect) bool {
	right, bottom := r.X+r.Width, r.Y+r.Height
	if p.X < r.X || p.X > right || p.Y < r.Y || p.Y > bottom {
		return false
	}
	return p.X == r.X || p.X == right || p.Y == r.Y || p.Y == bottom
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func checkNoOverlap(t *testing.T, s diagram.Scene) {
	t.Helper()
	for i, a := range s.Boxes {
		for _, b := range s.Boxes[:i] {
			if overlap(a.Rect, b.Rect) {
				t.Errorf("boxes %s %+v and %s %+v overlap, want them apart", b.ID, b.Rect, a.ID, a.Rect)
			}
		}
	}
}

func nodes(ids ...string) []flowchart.Node {
	list := make([]flowchart.Node, len(ids))
	for i, id := range ids {
		list[i] = flowchart.Node{ID: id}
	}
	return list
}

func edges(pairs ...string) []flowchart.Edge {
	list := make([]flowchart.Edge, len(pairs))
	for i, pair := range pairs {
		from, to, _ := strings.Cut(pair, "->")
		list[i] = flowchart.Edge{From: from, To: to}
	}
	return list
}

func hub(direction diagram.Direction) flowchart.Diagram {
	d := flowchart.Diagram{
		Direction: direction,
		Nodes: []flowchart.Node{
			{ID: "s1", Label: "Collect"}, {ID: "s2", Label: "Check"}, {ID: "s3", Label: "Route"},
			{ID: "s4", Label: "Merge"}, {ID: "s5", Label: "Store"},
		},
		Edges: edges("s1->s2", "s2->s3", "s3->s4", "s4->s5"),
	}
	for i := 1; i <= 8; i++ {
		worker := fmt.Sprintf("w%d", i)
		d.Nodes = append(d.Nodes, flowchart.Node{ID: worker})
		d.Edges = append(d.Edges, flowchart.Edge{From: "s3", To: worker}, flowchart.Edge{From: worker, To: "s4"})
	}
	return d
}
