package score_test

import (
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/score"
)

const (
	gapX = 4
	gapY = 2
)

func box(id string, x, y int) graph.Box {
	return graph.Box{ID: id, Rect: graph.Rect{X: x, Y: y, Width: 10, Height: 5}}
}

func edge(from, to string, points ...graph.Point) graph.Edge {
	return graph.Edge{ID: from + "->" + to, From: from, To: to, Points: points}
}

func TestCrossingWeighsMoreThanTwiceTheAreaAndLessThanAThousandTimes(t *testing.T) {
	a := graph.Drawing{
		Width: 60, Height: 30,
		Boxes: []graph.Box{box("a", 0, 0), box("b", 50, 0), box("c", 0, 25), box("d", 50, 25)},
		Edges: []graph.Edge{
			edge("a", "d", graph.Point{X: 7, Y: 5}, graph.Point{X: 7, Y: 12}, graph.Point{X: 53, Y: 12}, graph.Point{X: 53, Y: 25}),
			edge("b", "c", graph.Point{X: 57, Y: 5}, graph.Point{X: 57, Y: 18}, graph.Point{X: 3, Y: 18}, graph.Point{X: 3, Y: 25}),
		},
	}
	b := graph.Drawing{
		Width: 120, Height: 30,
		Boxes: []graph.Box{box("a", 0, 0), box("b", 110, 0), box("c", 64, 25), box("d", 50, 25)},
		Edges: []graph.Edge{
			edge("a", "d", graph.Point{X: 7, Y: 5}, graph.Point{X: 7, Y: 12}, graph.Point{X: 53, Y: 12}, graph.Point{X: 53, Y: 25}),
			edge("b", "c", graph.Point{X: 119, Y: 5}, graph.Point{X: 119, Y: 18}, graph.Point{X: 65, Y: 18}, graph.Point{X: 65, Y: 25}),
		},
	}
	c := graph.Drawing{
		Width: 1800, Height: 1000,
		Boxes: []graph.Box{box("a", 0, 0), box("b", 1790, 0), box("c", 1790, 995), box("d", 0, 995)},
		Edges: []graph.Edge{
			edge("a", "d", graph.Point{X: 5, Y: 5}, graph.Point{X: 5, Y: 995}),
			edge("b", "c", graph.Point{X: 1795, Y: 5}, graph.Point{X: 1795, Y: 995}),
		},
	}
	checkWinner(t, "B without crossing, twice the area of A with one", b, a)
	checkWinner(t, "A with one crossing, a thousandth of the area of C", a, c)
}

func checkWinner(t *testing.T, name string, winner, loser graph.Drawing) {
	t.Helper()
	if got, _ := score.Best([]graph.Drawing{winner, loser}, gapX, gapY); got != 0 {
		t.Errorf("%s: Best returns %d when the expected winner is 0 of 2", name, got)
	}
	if got, _ := score.Best([]graph.Drawing{loser, winner}, gapX, gapY); got != 1 {
		t.Errorf("%s: Best returns %d when the expected winner is 1 of 2", name, got)
	}
}

func parallel(width, height int, labels ...graph.Label) graph.Drawing {
	return graph.Drawing{
		Width: width, Height: height,
		Boxes: []graph.Box{
			box("a", 0, 0), box("b", 0, height-5), box("c", width-10, 0), box("d", width-10, height-5),
		},
		Edges: []graph.Edge{
			edge("a", "b", graph.Point{X: 5, Y: 5}, graph.Point{X: 5, Y: height - 5}),
			edge("c", "d", graph.Point{X: width - 5, Y: 5}, graph.Point{X: width - 5, Y: height - 5}),
		},
		Labels: labels,
	}
}

func label(owner string, x, y int) graph.Label {
	return graph.Label{Owner: owner, Rect: graph.Rect{X: x, Y: y, Width: 5, Height: 1}}
}

func TestDefectsDecideBeforeTheScoreAndAreNamed(t *testing.T) {
	t.Run("label on a foreign box against ten times the area", func(t *testing.T) {
		onBox := parallel(60, 30, label("a->b", 52, 2))
		clean := parallel(200, 90, label("a->b", 3, 45))
		checkWinner(t, "drawing without defects", clean, onBox)
	})

	t.Run("one label over a foreign edge against two", func(t *testing.T) {
		one := parallel(60, 30, label("a->b", 53, 12), label("c->d", 53, 17))
		two := parallel(60, 30, label("a->b", 53, 12), label("c->d", 3, 17))
		checkWinner(t, "drawing with one defect", one, two)

		_, defects := score.Best([]graph.Drawing{two, one}, gapX, gapY)
		if len(defects) != 1 {
			t.Fatalf("Best returns defects %+v, want one", defects)
		}
		ids := slices.Sorted(slices.Values(defects[0].IDs))
		if defects[0].Defect != diagram.TextHidden || !slices.Equal(ids, []string{"a->b", "c->d"}) {
			t.Errorf("Best returns defect %+v, want TextHidden (%d) of label a->b and edge c->d", defects[0], diagram.TextHidden)
		}
	})

	t.Run("label over its own edge", func(t *testing.T) {
		index, defects := score.Best([]graph.Drawing{parallel(60, 30, label("a->b", 3, 15))}, gapX, gapY)
		if index != 0 || len(defects) != 0 {
			t.Errorf("Best returns %d with defects %+v, want 0 without defects", index, defects)
		}
	})

	t.Run("two equal drawings", func(t *testing.T) {
		if index, _ := score.Best([]graph.Drawing{parallel(60, 30), parallel(60, 30)}, gapX, gapY); index != 0 {
			t.Errorf("Best returns %d for a tie, want 0", index)
		}
	})
}
