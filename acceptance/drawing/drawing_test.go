package drawing_test

import (
	"reflect"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
)

func edge(from, to string, points ...drawing.Point) drawing.Edge {
	return drawing.Edge{From: from, To: to, Points: points}
}

func TestCrossings(t *testing.T) {
	type P = drawing.Point
	across := edge("a", "b", P{0, 10}, P{100, 10})
	for _, c := range []struct {
		name string
		with drawing.Edge
		want int
	}{
		{"apart", edge("c", "d", P{0, 20}, P{100, 20}), 0},
		{"one point", edge("c", "d", P{50, 0}, P{50, 20}), 1},
		{"slanted", edge("c", "d", P{0, 0}, P{100, 20}), 1},
		{"two points", edge("c", "d", P{20, 0}, P{20, 20}, P{80, 20}, P{80, 0}), 2},
		{"at a bend of the other line", edge("c", "d", P{40, 0}, P{50, 10}, P{40, 20}), 1},
		{"shared stretch", edge("c", "d", P{20, 0}, P{20, 10}, P{80, 10}, P{80, 20}), 1},
		{"shared stretch in two parts", edge("c", "d", P{20, 0}, P{20, 10}, P{50, 10}, P{80, 10}, P{80, 0}), 1},
		{"common start", edge("a", "d", P{50, 0}, P{50, 20}), 0},
		{"start is the end of the other", edge("b", "d", P{50, 0}, P{50, 20}), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := drawing.Drawing{Edges: []drawing.Edge{across, c.with}}.Crossings()
			if got != c.want {
				t.Errorf("got %d crossings, want %d", got, c.want)
			}
		})
	}
}

func TestSharedStretchThatBendsIsOneCrossing(t *testing.T) {
	type P = drawing.Point
	d := drawing.Drawing{Edges: []drawing.Edge{
		edge("a", "b", P{0, 0}, P{50, 0}, P{50, 50}, P{100, 50}),
		edge("c", "d", P{20, 0}, P{50, 0}, P{50, 80}),
	}}
	if got := d.Crossings(); got != 1 {
		t.Errorf("got %d crossings, want 1", got)
	}
}

func TestNodeAreas(t *testing.T) {
	d := drawing.Drawing{Width: 100, Height: 60, Boxes: []drawing.Box{
		{ID: "c", Kind: "container", Width: 90, Height: 50},
		{ID: "a", Parent: "c", Kind: "node", Width: 10, Height: 10},
		{ID: "b", Parent: "c", Kind: "node", Width: 20, Height: 10},
	}}
	if got := d.NodeAreas(); got != 40 {
		t.Errorf("got %v, want 100*60 over the mean of 100 and 200, which is 40", got)
	}
}

func TestFromScene(t *testing.T) {
	got := drawing.FromScene(diagram.Scene{
		Size: diagram.Size{Width: 500, Height: 500},
		Boxes: []diagram.Box{
			{ID: "c", Rect: diagram.Rect{X: 10, Y: 10, Width: 90, Height: 50}, Shape: diagram.Container},
			{ID: "a", Parent: "c", Rect: diagram.Rect{X: 20, Y: 20, Width: 10, Height: 10}},
			{ID: "a", Rect: diagram.Rect{X: 20, Y: 90, Width: 10, Height: 10}},
		},
		Lines: []diagram.Line{
			{ID: "a->c", From: "a", To: "c", Points: []diagram.Point{{X: 30, Y: 25}, {X: 100, Y: 25}}},
			{ID: "between", Points: []diagram.Point{{X: 50, Y: 10}, {X: 50, Y: 60}}},
		},
		Texts: []diagram.Text{
			{Rect: diagram.Rect{X: 10, Y: 0, Width: 8, Height: 5}, Lines: []string{"title"}},
			{Owner: "a", Rect: diagram.Rect{X: 21, Y: 91, Width: 8, Height: 8}, Lines: []string{"low"}},
			{Owner: "a", Rect: diagram.Rect{X: 21, Y: 21, Width: 8, Height: 8}, Lines: []string{"high"}},
			{Owner: "a->c", Rect: diagram.Rect{X: 100, Y: 20, Width: 30, Height: 10}, Lines: []string{"calls"}},
		},
	})
	want := drawing.Drawing{
		Width: 120, Height: 100,
		Boxes: []drawing.Box{
			{ID: "c", Kind: "container", X: 10, Y: 10, Width: 90, Height: 50},
			{ID: "a", Parent: "c", Kind: "node", Texts: []string{"high"}, X: 20, Y: 20, Width: 10, Height: 10},
			{ID: "a", Kind: "node", Texts: []string{"low"}, X: 20, Y: 90, Width: 10, Height: 10},
		},
		Edges: []drawing.Edge{{From: "a", To: "c", Texts: []string{"calls"}, Points: []drawing.Point{{X: 30, Y: 25}, {X: 100, Y: 25}}}},
		Texts: []string{"calls", "high", "low", "title"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
