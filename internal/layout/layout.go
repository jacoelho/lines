// Package layout turns a graph into a drawing: it places and routes with several seeds and picks the best result.
package layout

import (
	"context"
	"errors"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/jacoelho/lines"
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
	Defects []lines.Warning
}

var defaultSeeds = []uint64{1, 2, 3}

// tooWide says what happens to a drawing that is wider than its limit.
type tooWide uint8

const (
	kept tooWide = iota
	refused
)

// Arrange lays the graph out once for each seed. A result within maxWidth goes before a wider one, 0 is no limit.
func Arrange(ctx context.Context, p *graph.Problem, seeds []uint64, maxWidth int) (Drawing, error) {
	d, _, err := arrange(ctx, p, seeds, maxWidth, kept)
	return d, err
}

// Fit returns what Arrange does when that is within maxWidth, and otherwise reports false. It takes less work
// than Arrange, because it routes no links between boxes that take more than the width.
func Fit(ctx context.Context, p *graph.Problem, seeds []uint64, maxWidth int) (Drawing, bool, error) {
	return arrange(ctx, p, seeds, maxWidth, refused)
}

func arrange(ctx context.Context, p *graph.Problem, seeds []uint64, maxWidth int, wide tooWide) (Drawing, bool, error) {
	if len(seeds) == 0 {
		seeds = defaultSeeds
	}
	seeds = slices.Clone(seeds)
	slices.Sort(seeds)
	seeds = slices.Compact(seeds)

	results, errs := make([][]Drawing, len(seeds)), make([]error, len(seeds))
	next := make(chan int)
	var workers sync.WaitGroup
	for range min(len(seeds), runtime.GOMAXPROCS(0), 8) {
		workers.Go(func() {
			for i := range next {
				results[i], errs[i] = attempt(ctx, p, seeds[i], maxWidth, wide)
			}
		})
	}
	for i := range seeds {
		next <- i
	}
	close(next)
	workers.Wait()
	for _, err := range errs {
		if refusal := new(lines.InvalidError); err != nil && !errors.As(err, &refusal) {
			return Drawing{}, false, err
		}
	}
	tried := slices.Concat(results...)
	if len(tried) == 0 {
		if wide == kept {
			return Drawing{}, false, errs[0]
		}
		return Drawing{}, false, nil
	}
	chosen, err := improve(ctx, p, choose(p, tried, maxWidth), maxWidth)
	if err != nil {
		return Drawing{}, false, err
	}
	chosen.Defects = append(chosen.Defects, score.Overlaps(named(p, chosen))...)
	return chosen, true, nil
}

// attempt tries one seed with growing distances until a drawing has no defects, fits maxWidth and keeps its
// links apart. It gives up on links that share a line when more distance does not help. It tries fewer
// distances for a large graph. It returns every drawing that it made and did not refuse, also with the
// *lines.InvalidError of a distance at which the graph is too large.
func attempt(ctx context.Context, p *graph.Problem, seed uint64, maxWidth int, wide tooWide) ([]Drawing, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	flows := flows(p)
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
		rects, err := place.Place(ctx, p, place.Attempt{Seed: seed, Spread: spread})
		if err != nil {
			return tried, err
		}
		if wide == refused && width(rects) > maxWidth {
			continue
		}
		routed, err := route.Route(ctx, p, rects, flows)
		if err != nil {
			return tried, err
		}
		d := trim(p, rects, routed)
		fits := maxWidth <= 0 || d.Size.Width <= maxWidth
		if fits || wide == kept {
			tried = append(tried, d)
		}
		if !fits {
			continue
		}
		g := named(p, d)
		before := shared
		shared = score.Shared(g)
		if (shared == 0 || shared >= before) && len(score.Defects(g)) == 0 {
			break
		}
	}
	return tried, nil
}

// width is the least that a drawing with these boxes can have.
func width(rects []graph.Rect) int {
	if len(rects) == 0 {
		return 0
	}
	left, right := rects[0].X, rects[0].Right()
	for _, r := range rects {
		left, right = min(left, r.X), max(right, r.Right())
	}
	return right - left
}

func choose(p *graph.Problem, from []Drawing, maxWidth int) Drawing {
	if maxWidth > 0 {
		fits := func(d Drawing) bool { return d.Size.Width <= maxWidth }
		if slices.ContainsFunc(from, fits) {
			from = slices.DeleteFunc(slices.Clone(from), func(d Drawing) bool { return !fits(d) })
		}
	}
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
// holds both of its ends, or of the drawing when there is none, and the opposite for an upstream link.
func flows(p *graph.Problem) []lines.Direction {
	inside := p.Directions()
	found := make([]lines.Direction, len(p.Links))
	for i, l := range p.Links {
		common := p.Items[l.From].Parent
		for common != graph.NoItem && common != l.To && !p.Ancestor(common, l.To) {
			common = p.Items[common].Parent
		}
		found[i] = p.Direction
		if common != graph.NoItem {
			found[i] = inside[common]
		}
		if l.Flow == graph.Upstream {
			found[i] = opposite[found[i]]
		}
	}
	return found
}

var opposite = map[lines.Direction]lines.Direction{
	lines.Down: lines.Up, lines.Up: lines.Down, lines.Right: lines.Left, lines.Left: lines.Right,
}

// trim translates the drawing so that the top left corner of its bounding box is the origin.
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
	for i, it := range p.Items {
		if it.Kind != graph.Group {
			g.Boxes = append(g.Boxes, graph.Box{ID: it.ID, Parent: p.HolderID(graph.ItemIndex(i)), Rect: d.Rects[i]})
		}
	}
	for i, l := range p.Links {
		g.Edges = append(g.Edges, graph.Edge{ID: l.ID, From: p.Items[l.From].ID, To: p.Items[l.To].ID, Points: d.Points[i]})
		for _, r := range d.Texts[i] {
			g.Labels = append(g.Labels, graph.Label{Owner: l.ID, Rect: r})
		}
	}
	return g
}
