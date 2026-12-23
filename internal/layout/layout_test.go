package layout

import (
	"testing"

	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestDrawingThatFitsWinsDespiteItsDefect(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{{ID: "a", Parent: graph.NoItem}, {ID: "b", Parent: graph.NoItem}},
		Gap:   graph.Size{Width: 4, Height: 3},
	}
	fits := Drawing{
		Size:  graph.Size{Width: 15, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 5, Width: 10, Height: 3}},
	}
	wide := Drawing{
		Size:  graph.Size{Width: 30, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 20, Width: 10, Height: 3}},
	}
	for _, c := range []struct {
		name                     string
		maxWidth, width, defects int
	}{
		{"one fits", 20, 15, 1},
		{"both fit", 30, 30, 0},
		{"none fits", 10, 30, 0},
		{"no limit", 0, 30, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := choose(p, []Drawing{fits, wide}, c.maxWidth)
			if got.Size.Width != c.width || len(got.Defects) != c.defects {
				t.Errorf("chose width %d with %d defects, want width %d with %d", got.Size.Width, len(got.Defects), c.width, c.defects)
			}
		})
	}
}
