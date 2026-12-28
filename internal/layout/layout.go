// Package layout turns a graph into a drawing: it places and routes with several seeds and picks the best result.
package layout

import (
	"context"
	"errors"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
	"github.com/jacoelho/lines/internal/layout/route"
	"github.com/jacoelho/lines/internal/layout/score"
)

// Drawing is the chosen result. Points and Texts are by LinkIndex, Rects by ItemIndex.
type Drawing struct {
	Size    graph.Size
	Rects   []graph.Rect
	Points  [][]graph.Point
	Texts   [][]graph.Rect
	Defects []diagram.Defect

	even []bool // by ItemIndex, as place.Placement has it
}

var defaultSeeds = []uint64{1, 2, 3}

// Arrange lays the graph out once for each seed at its natural size. A graph without seeds gets the default ones.
func Arrange(ctx context.Context, p *graph.Problem, seeds []uint64) (Drawing, error) {
	d, _, err := Fit(ctx, p, seeds, 0)
	return d, err
}

// Fit lays the graph out within maxWidth, 0 is no limit, and reports false when it finds no such drawing.
func Fit(ctx context.Context, p *graph.Problem, seeds []uint64, maxWidth int) (Drawing, bool, error) {
	if len(seeds) == 0 {
		seeds = defaultSeeds
	}
	seeds = slices.Clone(seeds)
	slices.Sort(seeds)
	seeds = slices.Compact(seeds)

	results, errs := make([][]Drawing, len(seeds)), make([]error, len(seeds))
	reuse := newRouteReuse(p)
	each(len(seeds), len(seeds), func(i int) { results[i], errs[i] = attempt(ctx, p, seeds[i], maxWidth, reuse) })
	for _, err := range errs {
		if err != nil && !refuses(err) {
			return Drawing{}, false, err
		}
	}
	tried := slices.Concat(results...)
	if len(tried) == 0 {
		if maxWidth <= 0 {
			return Drawing{}, false, errs[0]
		}
		return Drawing{}, false, nil
	}
	if fan, ok := fanDrawing(p, tried[0].Rects); ok && fits(fan.Size.Width, maxWidth) {
		tried = append(tried, fan)
	}
	chosen, err := improve(ctx, p, choose(p, tried), maxWidth)
	if err != nil {
		return Drawing{}, false, err
	}
	if p.Direction == diagram.Free {
		if chosen, err = tryLayers(ctx, p, chosen, seeds, maxWidth); err != nil {
			return Drawing{}, false, err
		}
	}
	chosen.Defects = distinct(append(chosen.Defects, score.Overlaps(named(p, chosen))...))
	return chosen, true, nil
}

// distinct drops repeated defects, which one link with several labels causes. The search counts each of them, so
// that it prefers a drawing that hides fewer labels.
func distinct(defects []diagram.Defect) []diagram.Defect {
	var kept []diagram.Defect
	type place struct {
		kind          diagram.DefectKind
		first, second string
	}
	seen := make(map[place]bool, len(defects))
	for _, d := range defects {
		if key := (place{d.Kind, d.IDs[0], d.IDs[1]}); !seen[key] {
			seen[key] = true
			kept = append(kept, d)
		}
	}
	return kept
}

// each calls do with every number below n, on at most the given number of goroutines, and waits for all calls.
func each(n, workers int, do func(int)) {
	next := make(chan int)
	var running sync.WaitGroup
	for range min(n, workers, runtime.GOMAXPROCS(0), 8) {
		running.Go(func() {
			for i := range next {
				do(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	running.Wait()
}

// maxLayeredSum is the most that the sum of a layered drawing may be, in percent of that of the free one, for a
// try to improve it. Higher sums hardly ever fall far enough, and improving them takes the most time.
const maxLayeredSum = 120

// tryLayers draws a graph without a direction also in layers to the right and downwards, and returns the best
// of those that have fewer bends than the free one and are better. It leaves large graphs as they are.
func tryLayers(ctx context.Context, p *graph.Problem, free Drawing, seeds []uint64, maxWidth int) (Drawing, error) {
	if len(p.Links) > maxImprovedLinks {
		return free, nil
	}
	before := measure(p, free)
	if before.bends == 0 {
		return free, nil
	}
	mostSum := before.sum * maxLayeredSum / 100
	flows := []diagram.Direction{diagram.Right, diagram.Down}
	drawn, found, errs := make([]Drawing, len(flows)), make([]bool, len(flows)), make([]error, len(flows))
	each(len(flows), len(seeds), func(i int) {
		drawn[i], found[i], errs[i] = inLayers(ctx, p, flows[i], seeds[0], maxWidth, mostSum)
	})
	var better []Drawing
	for i, d := range drawn {
		if errs[i] != nil {
			return Drawing{}, errs[i]
		}
		if found[i] && measure(p, d).improves(before) {
			better = append(better, d)
		}
	}
	if len(better) == 0 {
		return free, nil
	}
	return choose(p, better), nil
}

// inLayers returns the improved drawing of a graph in layers along a direction. It reports false when the
// direction runs along a bar, when no drawing fits maxWidth, or when the sum before the improvement is above mostSum.
func inLayers(
	ctx context.Context, p *graph.Problem, flow diagram.Direction, seed uint64, maxWidth, mostSum int,
) (Drawing, bool, error) {
	if slices.ContainsFunc(p.Items, func(it graph.Item) bool {
		return it.LongSides && (it.Size.Width > it.Size.Height) == (flow == diagram.Right)
	}) {
		return Drawing{}, false, nil
	}
	layered := *p
	layered.Direction = flow
	tried, err := attempt(ctx, &layered, seed, maxWidth, newRouteReuse(&layered))
	if err != nil && !refuses(err) {
		return Drawing{}, false, err
	}
	if len(tried) == 0 {
		return Drawing{}, false, nil
	}
	d := choose(&layered, tried)
	if score.Sum(named(p, d), p.Gap.Width, p.Gap.Height) > mostSum {
		return Drawing{}, false, nil
	}
	d, err = improve(ctx, &layered, d, maxWidth)
	return d, err == nil, err
}

// refuses reports whether an error says that a graph is too large to draw.
func refuses(err error) bool {
	_, refused := errors.AsType[*diagram.LimitError](err)
	return refused
}

// attempt tries one seed with growing distances until a drawing has no defects, fits maxWidth and keeps its
// links apart. It gives up on links that share a line when more distance does not help. It tries fewer
// distances for a large graph. It returns every drawing that it made and did not refuse, also with the
// *diagram.LimitError of a distance at which the graph is too large.
func attempt(ctx context.Context, p *graph.Problem, seed uint64, maxWidth int, reuse *routeReuse) ([]Drawing, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	spreads := []place.Steps{0, 1, 2, 4}
	switch {
	case len(p.Items) > 300 || len(p.Links) > 250:
		spreads = spreads[:1]
	case len(p.Links) > 100:
		spreads = []place.Steps{0, 2}
	}
	var tried []Drawing
	shared := math.MaxInt
	for _, spread := range spreads {
		placed, err := place.Place(ctx, p, place.Attempt{Seed: seed, Spread: spread, Width: maxWidth})
		if err != nil {
			return tried, err
		}
		if !fits(Width(placed.Rects), maxWidth) {
			break
		}
		d, err := reuse.draw(ctx, placed.Rects)
		if err != nil {
			return tried, err
		}
		d.even = placed.Even
		if !fits(d.Size.Width, maxWidth) {
			continue
		}
		tried = append(tried, d)
		g := named(p, d)
		before := shared
		shared = score.Shared(g)
		if (shared == 0 || shared >= before) && len(score.Defects(g)) == 0 {
			break
		}
	}
	return tried, nil
}

// fits reports whether a width is within a limit, 0 is no limit.
func fits(width, maxWidth int) bool { return maxWidth <= 0 || width <= maxWidth }

// Width is the least that a drawing with these boxes can have.
func Width(rects []graph.Rect) int {
	if len(rects) == 0 {
		return 0
	}
	left, right := rects[0].X, rects[0].Right()
	for _, r := range rects {
		left, right = min(left, r.X), max(right, r.Right())
	}
	return right - left
}

func choose(p *graph.Problem, from []Drawing) Drawing {
	drawings := make([]graph.Drawing, len(from))
	for i, d := range from {
		drawings[i] = named(p, d)
	}
	best, defects := score.Best(drawings, p.Gap.Width, p.Gap.Height)
	chosen := from[best]
	chosen.Defects = defects
	return chosen
}

// flows returns the direction in which each link should run. That is the direction of the innermost box that
// holds both of its ends, or of the drawing when there is none.
func flows(p *graph.Problem) []diagram.Direction {
	inside := p.Directions()
	found := make([]diagram.Direction, len(p.Links))
	for i, l := range p.Links {
		common := p.Items[l.From].Parent
		for common != graph.NoItem && common != l.To && !p.Ancestor(common, l.To) {
			common = p.Items[common].Parent
		}
		found[i] = p.Direction
		if common != graph.NoItem {
			found[i] = inside[common]
		}
	}
	return found
}

// trim translates the drawing so that the top left corner of its bounding box is the origin. It changes rects and
// routed in place, and the drawing keeps both.
func trim(p *graph.Problem, rects []graph.Rect, routed route.Result) Drawing {
	d := Drawing{Rects: rects, Points: routed.Points, Texts: routed.Texts}
	var low, high graph.Point
	started := false
	cover := func(r graph.Rect) {
		if !started {
			low, high, started = graph.Point{X: r.X, Y: r.Y}, graph.Point{X: r.Right(), Y: r.Bottom()}, true
		}
		low = graph.Point{X: min(low.X, r.X), Y: min(low.Y, r.Y)}
		high = graph.Point{X: max(high.X, r.Right()), Y: max(high.Y, r.Bottom())}
	}
	pitch := graph.Grid(p.Gap)
	line := graph.Size{}
	if pitch.X == 1 {
		line.Width = 1
	}
	if pitch.Y == 1 {
		line.Height = 1
	}
	for _, r := range d.Rects {
		cover(r)
	}
	for i, points := range d.Points {
		if p.Links[i].Hidden {
			continue
		}
		for k, q := range points {
			if k > 0 && k < len(points)-1 {
				cover(graph.Rect{X: q.X, Y: q.Y, Width: line.Width, Height: line.Height})
			}
		}
		for _, r := range d.Texts[i] {
			cover(r)
		}
	}
	for i := range d.Rects {
		d.Rects[i].X -= low.X
		d.Rects[i].Y -= low.Y
	}
	for i := range d.Points {
		for k := range d.Points[i] {
			d.Points[i][k].X -= low.X
			d.Points[i][k].Y -= low.Y
		}
		for k := range d.Texts[i] {
			d.Texts[i][k].X -= low.X
			d.Texts[i][k].Y -= low.Y
		}
	}
	d.Size = graph.Size{Width: high.X - low.X, Height: high.Y - low.Y}
	return d
}

func named(p *graph.Problem, d Drawing) graph.Drawing {
	g := graph.Drawing{Width: d.Size.Width, Height: d.Size.Height}
	boxes := 0
	for i := range p.Items {
		if p.Items[i].Kind != graph.Group {
			boxes++
		}
	}
	g.Boxes = slices.Grow(g.Boxes, boxes)
	edges, labels := 0, 0
	for i, l := range p.Links {
		if !l.Hidden {
			edges++
			labels += len(d.Texts[i])
		}
	}
	g.Edges = slices.Grow(g.Edges, edges)
	g.Labels = slices.Grow(g.Labels, labels)
	for i, it := range p.Items {
		if it.Kind != graph.Group {
			g.Boxes = append(g.Boxes, graph.Box{ID: it.ID, Parent: p.HolderID(graph.ItemIndex(i)), Rect: d.Rects[i], Open: it.Open, Decision: len(p.Branches[graph.ItemIndex(i)]) == 2})
		}
	}
	for i, l := range p.Links {
		if l.Hidden {
			continue
		}
		g.Edges = append(g.Edges, graph.Edge{ID: l.ID, From: p.Items[l.From].ID, To: p.Items[l.To].ID, Points: d.Points[i]})
		for _, r := range d.Texts[i] {
			g.Labels = append(g.Labels, graph.Label{Owner: l.ID, Rect: r})
		}
	}
	return g
}
