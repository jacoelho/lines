package score_test

import (
	"testing"

	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/score"
)

func TestMirroredArrowsWinWithTheSameLengthAndArea(t *testing.T) {
	pair := func(y int) graph.Drawing {
		return graph.Drawing{Width: 192, Height: 48, Boxes: []graph.Box{
			{ID: "a", Rect: graph.Rect{Width: 48, Height: 48}},
			{ID: "b", Rect: graph.Rect{X: 144, Width: 48, Height: 48}},
		}, Edges: []graph.Edge{
			edge("a", "b", graph.Point{X: 48, Y: 12}, graph.Point{X: 144, Y: 12}),
			edge("b", "a", graph.Point{X: 144, Y: y}, graph.Point{X: 48, Y: y}),
		}}
	}
	for i, ds := range [][]graph.Drawing{{pair(36), pair(24)}, {pair(24), pair(36)}} {
		if got, _ := score.Best(ds, 24, 24); got != i {
			t.Errorf("selected drawing %d, want mirrored pair %d", got, i)
		}
	}
	if v := score.Inspect(pair(36), 24, 24); v.Alignment != (score.Measure{Matches: 1, Total: 1}) || v.Routing != (score.Measure{Matches: 2, Total: 2}) {
		t.Errorf("one aligned pair with two straight links, got %+v", v)
	}
}

func TestOnlyIndependentBranchesAreJudgedForBalance(t *testing.T) {
	d := graph.Drawing{Boxes: []graph.Box{
		{ID: "a", Rect: graph.Rect{X: 72, Width: 48, Height: 48}},
		{ID: "b", Rect: graph.Rect{X: 0, Y: 144, Width: 48, Height: 48}},
		{ID: "c", Rect: graph.Rect{X: 144, Y: 144, Width: 48, Height: 48}},
	}, Edges: []graph.Edge{
		edge("a", "b", graph.Point{X: 72, Y: 24}, graph.Point{X: 24, Y: 24}, graph.Point{X: 24, Y: 144}),
		edge("a", "c", graph.Point{X: 120, Y: 24}, graph.Point{X: 168, Y: 24}, graph.Point{X: 168, Y: 144}),
	}}
	if v := score.Inspect(d, 24, 24); v.Symmetry.Matches != 1 || v.Spacing.Matches != 1 || v.Alignment.Matches != 0 {
		t.Fatalf("expected a balanced fork with offset children, got %+v", v)
	}
	d.Boxes[2].Rect.X -= 12
	d.Boxes[2].Rect.Width += 24
	if v := score.Inspect(d, 24, 24); v.Symmetry.Matches != 1 || v.Spacing.Matches != 0 || v.Spacing.Total != 1 {
		t.Fatalf("same centres with unequal gaps, got %+v", v)
	}
	d.Edges = append(d.Edges, edge("c", "b", graph.Point{X: 132, Y: 168}, graph.Point{X: 48, Y: 168}))
	if v := score.Inspect(d, 24, 24); v.Symmetry.Total != 0 || v.Spacing.Total != 0 {
		t.Errorf("shared targets should not count as independent, got %+v", v)
	}
}

func TestRoomForDistinctArrowsBeatsCompactOverlap(t *testing.T) {
	compact := parallel(60, 30)
	compact.Edges = append(compact.Edges, edge("b", "a", graph.Point{X: 5, Y: 25}, graph.Point{X: 5, Y: 5}))
	clearance := parallel(600, 300)
	clearance.Edges = append(clearance.Edges, edge("b", "a", graph.Point{X: 8, Y: 295}, graph.Point{X: 8, Y: 5}))
	checkWinner(t, "two distinct routes", clearance, compact)
}

func TestTwoReturnsRewardStraightProgressThroughDecision(t *testing.T) {
	d := graph.Drawing{Width: 180, Height: 240, Boxes: []graph.Box{
		{ID: "edit", Rect: graph.Rect{X: 60, Width: 60, Height: 48}},
		{ID: "check", Decision: true, Rect: graph.Rect{X: 36, Y: 96, Width: 108, Height: 48}},
		{ID: "review", Rect: graph.Rect{X: 60, Y: 192, Width: 60, Height: 48}},
	}, Edges: []graph.Edge{
		edge("edit", "check", graph.Point{X: 90, Y: 48}, graph.Point{X: 90, Y: 96}),
		edge("check", "review", graph.Point{X: 90, Y: 144}, graph.Point{X: 90, Y: 192}),
		edge("check", "edit", graph.Point{X: 36, Y: 120}, graph.Point{X: 0, Y: 120}, graph.Point{X: 0, Y: 24}, graph.Point{X: 60, Y: 24}),
		edge("review", "edit", graph.Point{X: 120, Y: 216}, graph.Point{X: 180, Y: 216}, graph.Point{X: 180, Y: 24}, graph.Point{X: 120, Y: 24}),
	}}
	if v := score.Inspect(d, 24, 24); v.Through.Matches != 2 || v.Returns.Matches != 1 || v.Symmetry.Total != 0 {
		t.Errorf("expected a straight main path and two balanced returns, got %+v", v)
	}
	compact := d
	compact.Edges = append([]graph.Edge(nil), d.Edges...)
	compact.Edges[0] = edge("edit", "check", graph.Point{X: 102, Y: 48}, graph.Point{X: 102, Y: 96})
	compact.Edges[2] = edge("check", "edit", graph.Point{X: 78, Y: 96}, graph.Point{X: 78, Y: 48})
	if best, _ := score.Best([]graph.Drawing{compact, d}, 24, 24); best != 1 {
		t.Error("rater preferred a short return beside the main arrow")
	}
}

func TestMatchedAttachmentsWinForSplitsAndMerges(t *testing.T) {
	for _, merge := range []bool{false, true} {
		drawing := func(right int) graph.Drawing {
			d := graph.Drawing{Width: 180, Height: 144, Boxes: []graph.Box{
				{ID: "hub", Rect: graph.Rect{X: 30, Width: 120, Height: 48}},
				{ID: "left", Rect: graph.Rect{Y: 96, Width: 84, Height: 48}},
				{ID: "right", Rect: graph.Rect{X: 96, Y: 96, Width: 84, Height: 48}},
			}}
			for i, x := range []int{60, right} {
				from, to := "hub", d.Boxes[i+1].ID
				a, b := graph.Point{X: x, Y: 48}, graph.Point{X: x, Y: 96}
				if merge {
					from, to = to, from
					a, b = b, a
				}
				d.Edges = append(d.Edges, edge(from, to, a, b))
			}
			return d
		}
		if best, _ := score.Best([]graph.Drawing{drawing(108), drawing(120)}, 24, 24); best != 1 {
			t.Errorf("merge %v: preferred asymmetric ports", merge)
		}
	}
}
