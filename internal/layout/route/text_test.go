package route

import (
	"fmt"
	"testing"

	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestMiddleLabelPrefersEarlierStepOnTie(t *testing.T) {
	p := &graph.Problem{
		Gap:   graph.Size{Width: 4, Height: 4},
		Items: []graph.Item{{Parent: graph.NoItem}, {Parent: graph.NoItem}},
		Links: []graph.Link{{From: 0, To: 1}},
	}
	r, err := new(Workspace).newRouter(t.Context(), p, []graph.Rect{{}, {X: 30}}, nil, make([]bool, len(p.Items)))
	if err != nil {
		t.Fatal(err)
	}
	r.record(0, r.steps([]graph.Point{{}, {X: 30}}))
	// Six steps back along the line costs the same as standing above its middle.
	r.eachCell(graph.Rect{X: 9, Width: 11, Height: 1}, func(c cell) {
		r.cells[c].text = headingText
	})
	got := r.textPlace(0, graph.Tag{Size: graph.Size{Width: 1, Height: 1}})
	if want := (graph.Rect{X: 8, Width: 1, Height: 1}); got != want {
		t.Fatalf("label at %+v, want %+v", got, want)
	}
}

func TestClearanceCostAtEdges(t *testing.T) {
	for _, gap := range []int{4, 40} {
		p := &graph.Problem{
			Gap:   graph.Size{Width: gap, Height: gap},
			Items: []graph.Item{{Parent: graph.NoItem}, {Parent: graph.NoItem}},
			Links: []graph.Link{{From: 0, To: 1}},
		}
		end := graph.Point{X: 10 * gap, Y: 10 * gap}
		r, err := new(Workspace).newRouter(t.Context(), p, []graph.Rect{{}, {X: end.X, Y: end.Y}}, nil, make([]bool, len(p.Items)))
		if err != nil {
			t.Fatal(err)
		}
		pitch := r.grid.X
		p.Links[0].HeadSize.Height = 4 * pitch
		bend := graph.Point{X: end.X}
		sign := graph.Point{X: end.X, Y: end.Y - 4*pitch} // the point of the sign farthest from the end
		r.record(0, r.steps([]graph.Point{{}, bend, end}))
		for _, tc := range []struct {
			name string
			x, y int
			want cost
		}{
			{"bend one step to the left", bend.X + pitch, bend.Y, coverCost},
			{"bend further to the left", bend.X + pitch + 1, bend.Y, 0},
			{"bend one step to the right", bend.X - pitch - 3, bend.Y, coverCost},
			{"bend further to the right", bend.X - pitch - 4, bend.Y, 0},
			{"bend one step above", bend.X, bend.Y + pitch, coverCost},
			{"bend further above", bend.X, bend.Y + pitch + 1, 0},
			{"bend one step below", bend.X, bend.Y - pitch - 1, coverCost},
			{"bend further below", bend.X, bend.Y - pitch - 2, 0},
			{"sign on the left and bottom edges", sign.X, sign.Y - 1, coverCost},
			{"sign beyond the left edge", sign.X + 1, sign.Y - 1, 0},
			{"sign on the right edge", sign.X - 3, sign.Y - 1, coverCost},
			{"sign beyond the right edge", sign.X - 4, sign.Y - 1, 0},
			{"sign beyond the bottom edge", sign.X, sign.Y - 2, 0},
		} {
			t.Run(fmt.Sprintf("pitch %d/%s", pitch, tc.name), func(t *testing.T) {
				if got := r.clearanceCost(0, graph.Rect{X: tc.x, Y: tc.y, Width: 3, Height: 1}); got != tc.want {
					t.Fatalf("cost %d, want %d", got, tc.want)
				}
			})
		}
	}
}
