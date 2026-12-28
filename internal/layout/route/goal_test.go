package route

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestGoalsMatchLastDoorAtCell(t *testing.T) {
	for _, tc := range []struct {
		name   string
		size   graph.Size
		grid   graph.Pitch
		inward bool
	}{
		{"single cell", graph.Size{Width: 1, Height: 1}, graph.Pitch{X: 1, Y: 1}, false},
		{"one column", graph.Size{Width: 1, Height: 6}, graph.Pitch{X: 1, Y: 1}, false},
		{"one row", graph.Size{Width: 6, Height: 1}, graph.Pitch{X: 1, Y: 1}, false},
		{"two cells", graph.Size{Width: 2, Height: 2}, graph.Pitch{X: 1, Y: 1}, false},
		{"terminal box", graph.Size{Width: 12, Height: 7}, graph.Pitch{X: 1, Y: 1}, false},
		{"image box", graph.Size{Width: 24, Height: 18}, graph.Pitch{X: 3, Y: 3}, false},
		{"inward container", graph.Size{Width: 24, Height: 18}, graph.Pitch{X: 1, Y: 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &graph.Problem{
				Items: []graph.Item{{Parent: graph.NoItem}, {Parent: graph.NoItem}},
				Links: []graph.Link{{From: 1, To: 0}},
			}
			if tc.inward {
				p.Items[0].Kind = graph.Container
				p.Items[1].Parent = 0
			}
			r := &router{
				p: p, columns: 64, rows: 64, grid: tc.grid,
				origin: graph.Point{X: -12, Y: -12},
				rects: []graph.Rect{
					{Width: tc.size.Width, Height: tc.size.Height},
					{X: 6, Y: 6, Width: 3, Height: 3},
				},
				flows: []diagram.Direction{diagram.Right}, stretched: make([]bool, 2),
				cells: make([]square, 64*64),
			}
			goals := r.doors(0, 0, 1, arriving)
			r.indexGoals(goals)
			for c := range r.cells {
				for h := range headings {
					var want door
					ok := false
					// A mismatched last door must hide any earlier matching heading.
					for _, d := range slices.Backward(goals) {
						if d.at == cell(c) {
							want, ok = d, d.out.opposite() == h
							break
						}
					}
					if got, found := r.goal(goals, cell(c), h); got != want || found != ok {
						t.Fatalf("cell %d heading %d: got (%+v, %t), want (%+v, %t)", c, h, got, found, want, ok)
					}
				}
			}
			r.clearGoals(goals)
			for c, s := range r.cells {
				if s.goal != 0 {
					t.Fatalf("cell %d keeps a goal after the search", c)
				}
			}
		})
	}
}

func TestGoalsClearBetweenSearches(t *testing.T) {
	r := &router{cells: make([]square, 4)}
	first := []door{{at: 1, out: left}, {at: 1, out: right}, {at: 2, out: up}}
	r.indexGoals(first)
	r.clearGoals(first)
	second := []door{{at: 2, out: down, extra: 37}}
	r.indexGoals(second)
	defer r.clearGoals(second)
	if _, ok := r.goal(second, 1, left); ok {
		t.Fatal("the next search sees a door from the previous search")
	}
	if got, ok := r.goal(second, 2, up); !ok || got != second[0] {
		t.Fatalf("the next search has door (%+v, %t), want (%+v, true)", got, ok, second[0])
	}
}

type cancelledDuringSearch struct {
	context.Context
	calls int
}

func (c *cancelledDuringSearch) Err() error {
	c.calls++
	if c.calls > 1 {
		return context.Canceled
	}
	return nil
}

func TestDrawClearsGoals(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		name := "success"
		ctx := t.Context()
		if cancelled {
			name = "cancellation"
			ctx = &cancelledDuringSearch{Context: ctx}
		}
		t.Run(name, func(t *testing.T) {
			p := &graph.Problem{
				Items: []graph.Item{{Parent: graph.NoItem}, {Parent: graph.NoItem}},
				Links: []graph.Link{{From: 0, To: 1}},
				Gap:   graph.Size{Width: 4, Height: 4},
			}
			rects := []graph.Rect{{Width: 6, Height: 5}, {X: 12, Width: 6, Height: 5}}
			r, err := new(Workspace).newRouter(ctx, p, rects, []diagram.Direction{diagram.Right})
			if err != nil {
				t.Fatal(err)
			}
			r.stretched = make([]bool, len(p.Items))
			err = r.draw(0)
			if cancelled && !errors.Is(err, context.Canceled) || !cancelled && err != nil {
				t.Fatalf("draw returned %v with cancellation %t", err, cancelled)
			}
			for c, s := range r.cells {
				if s.goal != 0 {
					t.Fatalf("cell %d keeps a goal after draw returns", c)
				}
			}
		})
	}
}
