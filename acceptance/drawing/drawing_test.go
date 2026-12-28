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
		{"at both ends", edge("c", "d", P{100, 0}, P{100, 10}), 1},
		{"collinear at endpoint", edge("c", "d", P{100, 10}, P{130, 10}), 1},
		{"reversed overlap and separate crossing", edge("c", "d", P{70, 10}, P{40, 10}, P{40, 20}, P{10, 20}, P{10, 0}), 2},
		{"collinear beyond end", edge("c", "d", P{110, 10}, P{130, 10}), 0},
		{"zero length", edge("c", "d", P{50, 10}, P{50, 10}), 0},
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

func TestReturningToInteriorOfSharedStretchIsOneCrossing(t *testing.T) {
	type P = drawing.Point
	d := drawing.Drawing{Edges: []drawing.Edge{
		edge("a", "b", P{20, 10}, P{120, 10}),
		edge("c", "d", P{40, 10}, P{100, 10}, P{100, 40}, P{70, 40}, P{70, 0}),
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

func TestBoxReturnsFirstMatchAndReportsMissingID(t *testing.T) {
	d := drawing.Drawing{Boxes: []drawing.Box{{ID: "a", X: 2}, {ID: "a", X: 9}}}
	if b, found := d.Box("a"); !found || b.X != 2 {
		t.Errorf("first a = %v, found %t", b, found)
	}
	if _, found := d.Box("missing"); found {
		t.Error("found a box for a missing ID")
	}
}

func TestGuideContributesOnlyToExtent(t *testing.T) {
	d := drawing.FromScene(diagram.Scene{Lines: []diagram.Line{
		{Points: []diagram.Point{{X: 10, Y: 12}, {X: 10, Y: 64}}},
		{ID: "out", From: "a", Points: []diagram.Point{{X: 20, Y: 20}, {X: 50, Y: 20}}},
		{ID: "in", To: "b", Points: []diagram.Point{{X: 20, Y: 30}, {X: 50, Y: 30}}},
	}})
	if d.Width != 40 || d.Height != 52 || len(d.Edges) != 2 || d.Edges[0].From != "a" || d.Edges[1].To != "b" {
		t.Errorf("want two one-ended edges in a 40 by 52 drawing, got %+v", d)
	}
}

func TestTextBelongsToNearestParticipantCentre(t *testing.T) {
	for _, step := range []diagram.Point{{X: 12}, {Y: 12}} {
		var s diagram.Scene
		for i, label := range []string{"first", "middle", "last"} {
			r := diagram.Rect{X: 30 + i*step.X, Y: 30 + i*step.Y, Width: 10, Height: 10}
			s.Boxes = append(s.Boxes, diagram.Box{ID: "actor", Rect: r})
			s.Texts = append(s.Texts, diagram.Text{Owner: "actor", Rect: r, Lines: []string{label}})
		}
		d := drawing.FromScene(s)
		for i, b := range d.Boxes {
			if !reflect.DeepEqual(b.Texts, s.Texts[i].Lines) {
				t.Errorf("at (%v,%v) got %v, want %v", b.X, b.Y, b.Texts, s.Texts[i].Lines)
			}
		}
	}
}
