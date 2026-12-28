package layout

import (
	"cmp"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/route"
)

// fanDrawing gives the outer branches the lanes nearest the hub so that
// they clear every inner branch before it turns towards its leaf.
func fanDrawing(p *graph.Problem, source []graph.Rect) (Drawing, bool) {
	n := len(p.Links)
	grid := graph.Grid(p.Gap)
	if p.Direction == diagram.Free || !grid.Fine() || n > 16 {
		return Drawing{}, false
	}
	hub, inward, ok := graph.Fan(len(source), n, func(i int) (graph.ItemIndex, graph.ItemIndex) { l := p.Links[i]; return l.From, l.To })
	if !ok || p.Items[hub].Rigid {
		return Drawing{}, false
	}
	flat := p.Direction == diagram.Left || p.Direction == diagram.Right
	if flat {
		grid.X, grid.Y = grid.Y, grid.X
	}
	rects := fanRects(p, source, flat)
	if rects == nil {
		return Drawing{}, false
	}
	h := rects[hub]
	sign, hy := 1, h.Bottom()
	if (p.Direction == diagram.Left || p.Direction == diagram.Up) != inward {
		sign, hy = -1, h.Y
	}
	leaves := fanBranches(p, rects, grid, inward, sign)
	if leaves == nil {
		return Drawing{}, false
	}
	mid := leaves[0].x + ((leaves[n-1].x-leaves[0].x+grid.X)/(2*grid.X))*grid.X
	h.Width = max(h.Width, 2*(n+1)*grid.X)
	h.X = mid - h.Width/2
	rects[hub] = h
	points := make([][]graph.Point, n)
	for i, b := range leaves {
		x := mid + (2*i-n+1)*grid.X
		path := []graph.Point{{X: x, Y: hy}}
		if x != b.x {
			y := hy + sign*(2+min(i, n-1-i))*grid.Y
			if sign*(b.y-y) < 2*grid.Y {
				return Drawing{}, false
			}
			path = append(path, graph.Point{X: x, Y: y}, graph.Point{X: b.x, Y: y})
		}
		path = append(path, graph.Point{X: b.x, Y: b.y})
		if inward {
			slices.Reverse(path)
		}
		if flat {
			for j, q := range path {
				path[j] = graph.Point{X: q.Y, Y: q.X}
			}
		}
		points[b.index] = path
	}
	if flat {
		for i, r := range rects {
			rects[i] = r.Transposed()
		}
	}
	misses := func(i graph.ItemIndex, q graph.Point) bool { return p.Items[i].SlantsAt(rects[i], q) }
	for i, l := range p.Links {
		path := points[i]
		if misses(l.From, path[0]) || misses(l.To, path[len(path)-1]) {
			return Drawing{}, false
		}
	}
	d := trim(p, rects, route.Result{Points: points, Texts: make([][]graph.Rect, n)})
	d.even = make([]bool, len(rects))
	for i := range d.even {
		d.even[i] = true
	}
	return d, true
}

type branch struct{ index, x, y int }

func fanBranches(p *graph.Problem, rects []graph.Rect, grid graph.Pitch, inward bool, sign int) []branch {
	leaves := make([]branch, len(p.Links))
	for i, l := range p.Links {
		if l.Hidden || len(l.Labels) > 0 || l.Docked() || max(l.HeadSize.Width, l.TailSize.Width) > 2*grid.X || max(l.HeadSize.Height, l.TailSize.Height) > 2*grid.Y {
			return nil
		}
		leaf := rects[l.To]
		if inward {
			leaf = rects[l.From]
		}
		y := leaf.Y
		if sign < 0 {
			y = leaf.Bottom()
		}
		leaves[i] = branch{i, leaf.X + leaf.Width/2, y}
	}
	slices.SortFunc(leaves, func(a, b branch) int { return cmp.Compare(a.x, b.x) })
	return leaves
}

func fanRects(p *graph.Problem, source []graph.Rect, flat bool) []graph.Rect {
	rects := make([]graph.Rect, len(source))
	for i, item := range p.Items {
		if item.Kind != graph.Leaf || item.LongSides || len(item.Rules) > 0 {
			return nil
		}
		rects[i] = source[i]
		if flat {
			rects[i] = source[i].Transposed()
		}
	}
	return rects
}
