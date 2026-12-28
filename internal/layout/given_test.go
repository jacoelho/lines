package layout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func leaf(id string, parent graph.ItemIndex) graph.Item {
	return graph.Item{ID: id, Parent: parent, Size: graph.Size{Width: 48, Height: 36}}
}

func dock(side diagram.Direction) graph.Dock { return graph.Dock{Side: side} }

func given(t *testing.T, p *graph.Problem, rects []graph.Rect) Drawing {
	t.Helper()
	p.Gap = graph.Size{Width: 24, Height: 24}
	d, err := Route(t.Context(), p, rects)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Route(t.Context(), p, rects)
	if err != nil || !reflect.DeepEqual(d, again) {
		t.Errorf("a second drawing differs, with error %v", err)
	}
	return d
}

// meets reports whether a point is on a side of a rectangle.
func meets(p graph.Point, r graph.Rect, side diagram.Direction) bool {
	switch side {
	case diagram.Left:
		return p.X == r.X && p.Y > r.Y && p.Y < r.Bottom()
	case diagram.Right:
		return p.X == r.Right() && p.Y > r.Y && p.Y < r.Bottom()
	case diagram.Up:
		return p.Y == r.Y && p.X > r.X && p.X < r.Right()
	}
	return p.Y == r.Bottom() && p.X > r.X && p.X < r.Right()
}

func TestLinksMeetTheAskedSidesOfBoxesThatStay(t *testing.T) {
	rects := []graph.Rect{{X: 0, Y: 0, Width: 48, Height: 36}, {X: 96, Y: 72, Width: 48, Height: 36}}
	every := []diagram.Direction{diagram.Left, diagram.Right, diagram.Up, diagram.Down}
	for _, from := range every {
		for _, to := range every {
			p := &graph.Problem{
				Items: []graph.Item{leaf("a", graph.NoItem), leaf("b", graph.NoItem)},
				Links: []graph.Link{{ID: "ab", From: 0, To: 1, FromDock: dock(from), ToDock: dock(to)}},
			}
			d := given(t, p, rects)
			a, b := d.Rects[0], d.Rects[1]
			if b.X-a.X != 96 || b.Y-a.Y != 72 || a.Width != 48 || a.Height != 36 {
				t.Errorf("got the boxes %v and %v, want them where they were given", a, b)
			}
			points := d.Points[0]
			if start, end := points[0], points[len(points)-1]; !meets(start, a, from) || !meets(end, b, to) {
				t.Errorf("a link from side %v to side %v goes from %v to %v at the boxes %v and %v", from, to, start, end, a, b)
			}
			if len(d.Defects) > 0 {
				t.Errorf("got the defects %v, want none", d.Defects)
			}
		}
	}
}

func TestExitAcrossATurnLeavesTheLocalFlowClear(t *testing.T) {
	p := &graph.Problem{
		Direction: diagram.Down,
		Items: []graph.Item{
			{ID: "checkout", Kind: graph.Container, Direction: diagram.Right, Parent: graph.NoItem},
			leaf("pay", 0), leaf("retry", 0), leaf("orders", graph.NoItem),
		},
		Links: []graph.Link{{ID: "refused", From: 1, To: 2}, {ID: "again", From: 2, To: 1}, {ID: "accepted", From: 1, To: 3}},
	}
	d := given(t, p, []graph.Rect{
		{Width: 354, Height: 108},
		{X: 18, Y: 42, Width: 108, Height: 48},
		{X: 222, Y: 42, Width: 114, Height: 48},
		{X: 96, Y: 180, Width: 84, Height: 60},
	})
	if !meets(d.Points[0][0], d.Rects[1], diagram.Right) || !meets(d.Points[2][0], d.Rects[1], diagram.Down) || len(d.Defects) != 0 {
		t.Errorf("want retry to the right and acceptance below, got %v with defects %v", d.Points, d.Defects)
	}
}

func TestLinkOfAContainerLeavesBesideAnItem(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{{ID: "box", Parent: graph.NoItem, Kind: graph.Container}, leaf("a", 0), leaf("b", 0), leaf("c", graph.NoItem)},
		Links: []graph.Link{{ID: "bc", From: 0, To: 3, FromDock: graph.Dock{Side: diagram.Right, Beside: 2}, ToDock: dock(diagram.Left)}},
		Gap:   graph.Size{Width: 24, Height: 24},
	}
	f := p.Frame(0)
	inner := graph.Rect{X: f.Side, Y: f.Top, Width: 48, Height: 36}
	lower := graph.Rect{X: f.Side, Y: f.Top + 72, Width: 48, Height: 36}
	box := graph.Rect{Width: 48 + 2*f.Side, Height: lower.Bottom() + f.Bottom}
	d := given(t, p, []graph.Rect{box, inner, lower, {X: box.Width + 48, Y: lower.Y, Width: 48, Height: 36}})
	want := []graph.Point{{X: d.Rects[0].Right(), Y: d.Rects[2].Y + 18}, {X: d.Rects[3].X, Y: d.Rects[2].Y + 18}}
	if !slices.Equal(d.Points[0], want) {
		t.Errorf("got the way %v, want %v", d.Points[0], want)
	}
}

func TestShutInLinkIsADefect(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{leaf("a", graph.NoItem), leaf("wall", graph.NoItem), leaf("b", graph.NoItem)},
		Links: []graph.Link{{ID: "ab", From: 0, To: 2, FromDock: dock(diagram.Right), ToDock: dock(diagram.Left)}},
	}
	d := given(t, p, []graph.Rect{{Width: 48, Height: 36}, {X: 48, Y: -48, Width: 48, Height: 132}, {X: 96, Width: 48, Height: 36}})
	want := diagram.Defect{Kind: diagram.EdgeThroughBox, IDs: []string{"ab", "wall"}}
	if !slices.ContainsFunc(d.Defects, func(got diagram.Defect) bool { return reflect.DeepEqual(got, want) }) {
		t.Errorf("got the defects %v, want %v", d.Defects, want)
	}
}

func TestBoxesOverEachOtherAreADefect(t *testing.T) {
	p := &graph.Problem{Items: []graph.Item{leaf("a", graph.NoItem), leaf("b", graph.NoItem)}}
	d := given(t, p, []graph.Rect{{Width: 48, Height: 36}, {X: 24, Y: 12, Width: 48, Height: 36}})
	if want := []diagram.Defect{{Kind: diagram.BoxesOverlap, IDs: []string{"a", "b"}}}; !reflect.DeepEqual(d.Defects, want) {
		t.Errorf("got the defects %v, want %v", d.Defects, want)
	}
}

func TestGivenPlacesHaveLimits(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{leaf("a", graph.NoItem), leaf("b", graph.NoItem)},
		Links: []graph.Link{{ID: "ab", From: 0, To: 1}},
		Gap:   graph.Size{Width: 24, Height: 24},
	}
	far := []graph.Rect{{Width: 48, Height: 36}, {X: 6_000_000, Y: 6_000_000, Width: 48, Height: 36}}
	if _, err := Route(t.Context(), p, far); !isLimit(err, diagram.GridSquares) {
		t.Errorf("got error %v, want a *diagram.LimitError for grid squares", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Route(ctx, p, []graph.Rect{{Width: 48, Height: 36}, {X: 96, Width: 48, Height: 36}}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func isLimit(err error, q diagram.Quantity) bool {
	limit, ok := errors.AsType[*diagram.LimitError](err)
	return ok && limit.Quantity == q
}

func TestFeedbackUsesAvailableSides(t *testing.T) {
	p := graph.Problem{
		Direction: diagram.Down,
		Items:     []graph.Item{leaf("first", graph.NoItem), leaf("decision", graph.NoItem), leaf("next", graph.NoItem)},
		Links:     []graph.Link{{ID: "a", From: 0, To: 1}, {ID: "b", From: 1, To: 0}, {ID: "c", From: 1, To: 2}, {ID: "d", From: 2, To: 0}},
		Branches:  map[graph.ItemIndex][]graph.ItemIndex{1: {0, 2}},
	}
	boxes := []graph.Rect{{Width: 48, Height: 36}, {Y: 120, Width: 48, Height: 36}, {Y: 240, Width: 48, Height: 36}}
	p.Links[3].ToDock = dock(diagram.Left)
	d := given(t, &p, boxes)
	back := d.Points[3]
	if !meets(back[len(back)-1], d.Rects[0], diagram.Left) {
		t.Errorf("return ignored left dock: %v", back)
	}
	p.Links[3].ToDock = graph.Dock{}
	p.Items = append(p.Items, leaf("obstacle", graph.NoItem))
	boxes = append(boxes, graph.Rect{X: 48, Y: 60, Width: 48, Height: 36})
	d = given(t, &p, boxes)
	for i, b := range d.Points[3][1:] {
		if d.Rects[3].Crosses(d.Points[3][i], b) {
			t.Fatalf("return crosses obstacle: %v", d.Points[3])
		}
	}
}
