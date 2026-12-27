package layout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func reuseProblem() (*graph.Problem, []graph.Rect) {
	p := &graph.Problem{
		Items: []graph.Item{
			{ID: "a", Parent: graph.NoItem, Size: graph.Size{Width: 8, Height: 6}},
			{ID: "b", Parent: graph.NoItem, Size: graph.Size{Width: 8, Height: 6}},
		},
		Links:     []graph.Link{{ID: "ab", From: 0, To: 1}},
		Gap:       graph.Size{Width: 4, Height: 4},
		Direction: diagram.Right,
	}
	return p, []graph.Rect{{X: 40, Y: 30, Width: 8, Height: 6}, {X: 56, Y: 30, Width: 8, Height: 6}}
}

func TestReuseFindsAnIdenticalPlacementAgain(t *testing.T) {
	p, rects := reuseProblem()
	want, err := newRouteReuse(p).fresh(t.Context(), slices.Clone(rects))
	if err != nil {
		t.Fatal(err)
	}
	reuse := newRouteReuse(p)
	for range 2 {
		got, err := reuse.draw(t.Context(), slices.Clone(rects))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("reused drawing %+v differs from fresh drawing %+v", got, want)
		}
	}
	if len(reuse.all) != 1 {
		t.Fatalf("an identical placement was routed again: %d routes", len(reuse.all))
	}
	other := slices.Clone(rects)
	other[1].Y += 8
	want, err = newRouteReuse(p).fresh(t.Context(), slices.Clone(other))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reuse.draw(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || len(reuse.all) != 2 {
		t.Fatal("a different placement reused the first drawing")
	}
}

func TestReuseRoutesConcurrentDuplicatesOnce(t *testing.T) {
	p, rects := reuseProblem()
	var calls atomic.Int64
	var block atomic.Bool
	var once sync.Once
	entered, release := make(chan struct{}), make(chan struct{})
	p.Items[0].Slants = func(graph.Size, graph.Point) bool {
		calls.Add(1)
		if block.Load() {
			once.Do(func() { close(entered); <-release })
		}
		return false
	}
	want, err := newRouteReuse(p).fresh(t.Context(), slices.Clone(rects))
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := calls.Swap(0)
	if wantCalls == 0 {
		t.Fatal("the example did not exercise the outline callback")
	}
	block.Store(true)
	reuse := newRouteReuse(p)
	type result struct {
		drawing Drawing
		err     error
	}
	const workers = 8
	ready, start, results := make(chan struct{}, workers), make(chan struct{}), make(chan result, workers)
	for range workers {
		go func() {
			ready <- struct{}{}
			<-start
			d, err := reuse.draw(t.Context(), slices.Clone(rects))
			results <- result{d, err}
		}()
	}
	for range workers {
		<-ready
	}
	close(start)
	<-entered
	close(release)
	for range workers {
		got := <-results
		if got.err != nil {
			t.Error(got.err)
		} else if !reflect.DeepEqual(got.drawing, want) {
			t.Errorf("concurrent reused drawing differs from fresh drawing: %+v", got.drawing)
		}
	}
	if got := calls.Load(); got != wantCalls {
		t.Errorf("outline called %d times for duplicate placements, want one route's %d calls", got, wantCalls)
	}
}

func TestReuseWaitHonoursCancellation(t *testing.T) {
	p, rects := reuseProblem()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	p.Items[0].Slants = func(graph.Size, graph.Point) bool {
		once.Do(func() { close(entered); <-release })
		return false
	}
	reuse := newRouteReuse(p)
	producer, waiter := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := reuse.draw(ctx, slices.Clone(rects))
		producer <- err
	}()
	<-entered
	go func() {
		_, err := reuse.draw(ctx, slices.Clone(rects))
		waiter <- err
	}()
	cancel()
	select {
	case err := <-waiter:
		close(release)
		producerErr := <-producer
		if !errors.Is(err, context.Canceled) || !errors.Is(producerErr, context.Canceled) {
			t.Fatalf("waiter returned %v and producer returned %v, want cancellation", err, producerErr)
		}
	case <-time.After(time.Second):
		close(release)
		<-producer
		<-waiter
		t.Fatal("a canceled waiter waited for routing to finish")
	}
}

func TestReusePreservesRefusal(t *testing.T) {
	p, rects := reuseProblem()
	rects[1].X = 1_000_000_000
	reuse := newRouteReuse(p)
	var first diagram.LimitError
	for range 2 {
		_, err := reuse.draw(t.Context(), slices.Clone(rects))
		refusal, ok := errors.AsType[*diagram.LimitError](err)
		if !ok || refusal.Quantity != diagram.GridSquares {
			t.Fatalf("got %v, want the router's size refusal", err)
		}
		if first != (diagram.LimitError{}) && *refusal != first {
			t.Fatalf("reused refusal %+v differs from %+v", *refusal, first)
		}
		first = *refusal
	}
	if len(reuse.all) != 1 {
		t.Fatalf("got %d attempts for an identical refused placement, want one", len(reuse.all))
	}
}
