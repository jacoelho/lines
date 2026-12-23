package containers_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/flowchart"
)

func imageMedium() lines.Medium {
	return lines.Medium{
		Measure: func(text string, _ lines.TextRole) lines.Size {
			return lines.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     lines.Size{Width: 20, Height: 20},
		Padding: lines.Size{Width: 16, Height: 12},
	}
}

func arrange(t *testing.T, d lines.Diagram, m lines.Medium, o lines.Options) lines.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, o)
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

func rectOf(t *testing.T, s lines.Scene, id string) lines.Rect {
	t.Helper()
	for _, b := range s.Boxes {
		if b.ID == id {
			return b.Rect
		}
	}
	t.Fatalf("scene has no box %q, boxes are %+v", id, s.Boxes)
	return lines.Rect{}
}

func lineOf(t *testing.T, s lines.Scene, id string) lines.Line {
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
	return lines.Line{}
}

func onBorder(p lines.Point, r lines.Rect) bool {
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
