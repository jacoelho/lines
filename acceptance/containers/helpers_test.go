package containers_test

import (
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

func arrange(t *testing.T, d diagram.Diagram, m diagram.Medium, o diagram.Options) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, o)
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
