package route_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/route"
)

func TestUnequalBranchesMeetOppositeSidesOfRoundJoin(t *testing.T) {
	p := graph.Problem{Gap: graph.Size{Width: 24, Height: 24},
		Links: []graph.Link{{From: 0, To: 1}, {From: 0, To: 2}, {From: 1, To: 3}, {From: 2, To: 3}}}
	rects := []graph.Rect{
		{X: 90, Width: 96, Height: 48},
		{X: 36, Y: 114, Width: 72, Height: 48},
		{X: 132, Y: 114, Width: 108, Height: 48},
		{X: 96, Y: 222, Width: 84, Height: 84},
	}
	for range rects {
		p.Items = append(p.Items, graph.Item{Parent: graph.NoItem})
	}
	p.Items[3].Slants = func(size graph.Size, at graph.Point) bool { return at.X != size.Width/2 && at.Y != size.Height/2 }
	d, err := route.Route(t.Context(), &p, rects, []diagram.Direction{diagram.Down, diagram.Down, diagram.Down, diagram.Down})
	if err != nil {
		t.Fatal(err)
	}
	a, b := d.Points[0], d.Points[1]
	if len(a) != 2 || len(b) != 2 || a[0].X+b[0].X != rects[0].X+rects[0].Right() || a[1].X > rects[1].Right()-12 {
		t.Fatalf("expected mirrored straight branches clear of the corners, got %v and %v", a, b)
	}
	x, y := d.Points[2], d.Points[3]
	join := rects[3]
	if len(x) != 3 || len(y) != 3 || x[2].X != join.X || y[2].X != join.Right() || x[2].Y != y[2].Y || x[0].X+y[0].X != join.X+join.Right() {
		t.Fatalf("expected mirrored elbows entering opposite sides, got %v and %v", x, y)
	}
}

func TestLoopClearsLongEndMarkers(t *testing.T) {
	marker := graph.Size{Width: 14, Height: 19}
	p := graph.Problem{Gap: graph.Size{Width: 24, Height: 24}, Items: []graph.Item{{Parent: graph.NoItem}}, Links: []graph.Link{{From: 0, To: 0, HeadSize: marker, TailSize: marker}}}
	box := graph.Rect{Width: 168, Height: 132}
	d, err := route.Route(t.Context(), &p, []graph.Rect{box}, []diagram.Direction{diagram.Down})
	if err != nil {
		t.Fatal(err)
	}
	path := d.Points[0]
	if len(path) != 4 || path[1].X-path[0].X <= marker.Height || path[2].X-path[3].X <= marker.Height {
		t.Fatalf("loop %v turns before it clears the markers", path)
	}
}

func TestWideBranchesClearUnequalLeafCorners(t *testing.T) {
	p := graph.Problem{Gap: graph.Size{Width: 24, Height: 24},
		Links: []graph.Link{{From: 0, To: 1}, {From: 0, To: 2}}}
	rects := []graph.Rect{
		{X: 156, Width: 48, Height: 48},
		{Y: 120, Width: 48, Height: 48},
		{X: 312, Y: 120, Width: 60, Height: 48},
	}
	for range rects {
		p.Items = append(p.Items, graph.Item{Parent: graph.NoItem})
	}
	p.Items[0].Slants = func(size graph.Size, at graph.Point) bool { return at.X != size.Width/2 && at.Y != size.Height/2 }
	d, err := route.Route(t.Context(), &p, rects, []diagram.Direction{diagram.Down, diagram.Down})
	if err != nil {
		t.Fatal(err)
	}
	a, b := d.Points[0], d.Points[1]
	if len(a) != 3 || len(b) != 3 || a[0].X != 156 || b[0].X != 204 || a[0].Y != b[0].Y ||
		a[2].X < 12 || a[2].X > 36 || b[2].X < 324 || b[2].X > 360 || a[2].X+b[2].X != 360 {
		t.Fatalf("expected mirrored elbows clear of leaf corners, got %v and %v", a, b)
	}
}
