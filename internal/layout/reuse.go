package layout

import (
	"context"
	"slices"
	"sync"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/route"
)

// routeReuse shares routing of identical placements within one problem and direction. Seeds often find
// the same layers, but routing depends only on the resulting rectangles, the problem and its flows.
type routeReuse struct {
	p     *graph.Problem
	flows []diagram.Direction
	mu    sync.Mutex
	all   []*pendingRoute
}

// The default three seeds try at most twelve placements. Bound the extra keys and drawings retained when
// callers request many seeds; a new placement beyond this limit is still routed normally.
const maxReusedRoutes = 32

type pendingRoute struct {
	rects   []graph.Rect
	done    chan struct{}
	drawing Drawing // immutable after done closes; improvement clones before changing a drawing
	err     error
}

func newRouteReuse(p *graph.Problem) *routeReuse {
	return &routeReuse{p: p, flows: flows(p)}
}

// draw returns the drawing of a placement. It keeps rects, which the caller must not change afterwards.
func (r *routeReuse) draw(ctx context.Context, rects []graph.Rect) (Drawing, error) {
	if err := ctx.Err(); err != nil {
		return Drawing{}, err
	}
	r.mu.Lock()
	for _, pending := range r.all {
		if !slices.Equal(pending.rects, rects) {
			continue
		}
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return Drawing{}, ctx.Err()
		case <-pending.done:
			return pending.drawing, pending.err
		}
	}
	if len(r.all) == maxReusedRoutes {
		r.mu.Unlock()
		return r.fresh(ctx, rects)
	}
	pending := &pendingRoute{rects: rects, done: make(chan struct{})}
	r.all = append(r.all, pending)
	r.mu.Unlock()

	pending.drawing, pending.err = r.fresh(ctx, rects)
	close(pending.done)
	return pending.drawing, pending.err
}

func (r *routeReuse) fresh(ctx context.Context, rects []graph.Rect) (Drawing, error) {
	routed, err := route.Route(ctx, r.p, rects, r.flows)
	if err != nil {
		return Drawing{}, err
	}
	return trim(r.p, slices.Clone(rects), routed), nil
}
