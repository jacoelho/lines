package route

import (
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Costs of a place for a text, in the unit of a path.
const (
	hiddenCost cost = 5000 // over a foreign box, link or text, for each cell
	coverCost  cost = 400  // over a bend or an end of its own link
	besideCost cost = 60
	borderCost cost = 1000 // over the border of a container
	awayCost   cost = 10   // for each step from the wanted place
	ownBoxCost cost = 3000
	abutCost   cost = 100 // right beside a foreign link, for each cell
)

func (r *router) laterBranches(order []graph.LinkIndex) map[graph.ItemIndex]graph.LinkIndex {
	if len(r.p.Branches) == 0 || !r.grid.Fine() {
		return nil
	}
	later := make(map[graph.ItemIndex]graph.LinkIndex, len(r.p.Branches))
	for _, l := range order {
		link := r.p.Links[l]
		if !link.Hidden && len(r.p.Branches[link.From]) == 2 {
			later[link.From] = l
		}
	}
	return later
}

func (r *router) placeTexts(order []graph.LinkIndex, later map[graph.ItemIndex]graph.LinkIndex) ([][]graph.Rect, error) {
	texts := make([][]graph.Rect, len(r.p.Links))
	place := func(l graph.LinkIndex, rect graph.Rect) {
		texts[l] = append(texts[l], rect)
		r.guideAround(r.column(rect.X)-1, r.row(rect.Y)-1, r.column(rect.Right())+1, r.row(rect.Bottom())+1)
		r.eachCell(rect, func(c cell) {
			if r.cells[c].text == noText {
				r.cells[c].text = textOf(l)
			}
		})
	}
	for _, l := range order {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		link := r.p.Links[l]
		if len(link.Labels) == 0 || len(texts[l]) != 0 {
			continue
		}
		if other, ok := later[link.From]; ok && other != l && !link.Hidden {
			if a, b, fit := r.branchTexts(l, other); fit {
				place(l, a)
				place(other, b)
				continue
			}
		}
		for _, tag := range link.Labels {
			place(l, r.textPlace(l, tag))
		}
	}
	return texts, nil
}

type run struct {
	flat              bool
	low, high, across int
}

func (r *router) longestRun(l graph.LinkIndex) run {
	path := r.paths[l]
	start, first, last := 0, 0, 0
	for i, s := range path {
		if s.arms.straight() {
			continue
		}
		if i-start > last-first {
			first, last = start, i
		}
		start = i
	}
	a, b := r.point(path[first].at), r.point(path[last].at)
	if a.Y == b.Y {
		return run{true, min(a.X, b.X), max(a.X, b.X), a.Y}
	}
	return run{false, min(a.Y, b.Y), max(a.Y, b.Y), a.X}
}

func (s run) label(at int, size graph.Size) graph.Rect {
	x, y := s.across, at
	if s.flat {
		x, y = y, x
	}
	return graph.Rect{X: x - size.Width/2, Y: y - size.Height/2, Width: size.Width, Height: size.Height}
}

func (r *router) branchTexts(i, j graph.LinkIndex) (graph.Rect, graph.Rect, bool) {
	a, b := r.p.Links[i], r.p.Links[j]
	middle := func(link graph.Link) bool {
		return link.From != link.To && len(link.Labels) == 1 && link.Labels[0].At == graph.Middle
	}
	if a.To == b.To || !middle(a) || !middle(b) {
		return graph.Rect{}, graph.Rect{}, false
	}
	p, q := r.longestRun(i), r.longestRun(j)
	if p.flat != q.flat {
		return graph.Rect{}, graph.Rect{}, false
	}
	pitch := r.grid.Y
	if p.flat {
		pitch = r.grid.X
	}
	lo, hi := max(p.low, q.low), min(p.high, q.high)
	mid := (lo + hi) / 2
	for _, step := range [...]int{0, -1, 1, -2, 2} {
		at := mid + step*pitch
		if at <= lo || at >= hi {
			continue
		}
		x, y := p.label(at, a.Labels[0].Size), q.label(at, b.Labels[0].Size)
		if x.Overlaps(y) {
			return graph.Rect{}, graph.Rect{}, false
		}
		if r.textCost(i, a.Labels[0], x) == 0 && r.textCost(j, b.Labels[0], y) == 0 {
			return x, y, true
		}
	}
	return graph.Rect{}, graph.Rect{}, false
}

func (r *router) eraseTexts(texts [][]graph.Rect) {
	for l, rects := range texts {
		for _, rect := range rects {
			r.eachCell(rect, func(c cell) {
				if r.cells[c].text == textOf(graph.LinkIndex(l)) {
					r.cells[c].text = noText
				}
			})
		}
	}
}

// eachCell visits the grid points that a rectangle covers. In cells, the right and lower edge are outside.
func (r *router) eachCell(b graph.Rect, use func(cell)) {
	first := func(v, origin, pitch int) int { return max(0, (v-origin+pitch-1)/pitch) }
	last := func(v, origin, pitch, n int) int {
		if pitch == 1 {
			v--
		}
		return min(n-1, (v-origin)/pitch)
	}
	for y := first(b.Y, r.origin.Y, r.grid.Y); y <= last(b.Bottom(), r.origin.Y, r.grid.Y, r.rows); y++ {
		for x := first(b.X, r.origin.X, r.grid.X); x <= last(b.Right(), r.origin.X, r.grid.X, r.columns); x++ {
			use(r.at(x, y))
		}
	}
}

func (r *router) textPlace(l graph.LinkIndex, tag graph.Tag) graph.Rect {
	path := r.paths[l]
	if pair, ok := r.paired[l]; ok && tag.At == graph.Middle {
		if rect, fits := r.pairText(l, tag, pair); fits {
			return rect
		}
	}
	wanted := r.middle(l)
	loop := r.p.Links[l].From == r.p.Links[l].To
	switch tag.At {
	case graph.NearFrom:
		wanted = 1
	case graph.NearTo:
		wanted = len(path) - 2
	}
	var best graph.Rect
	least := unreached
	bestStep := -1
	tryStep := func(i int) {
		better := func(c cost) bool { return c < least || c == least && i < bestStep }
		try := func(rect graph.Rect, extra cost) {
			if !better(extra) {
				return
			}
			if total := extra + r.textCost(l, tag, rect); better(total) {
				best, least, bestStep = rect, total, i
			}
		}
		r.textCandidates(path[i], tag, loop, awayCost*cost(max(i-wanted, wanted-i)), try)
	}
	// Start near the desired step for a low upper bound. Equal costs still prefer
	// the earliest path step, then the first candidate tried at that step.
	first := min(max(wanted, 0), len(path)-1)
	tryStep(first)
	for distance := 1; distance <= max(first, len(path)-1-first); distance++ {
		if awayCost*cost(distance) > least {
			break
		}
		if left := first - distance; left >= 0 {
			tryStep(left)
		}
		if right := first + distance; right < len(path) {
			tryStep(right)
		}
	}
	return best
}

func (r *router) textCandidates(s step, tag graph.Tag, loop bool, away cost, try func(graph.Rect, cost)) {
	w, h := tag.Size.Width, tag.Size.Height
	p := r.point(s.at)

	if s.arms.straight() && tag.At == graph.Middle && !loop {
		try(graph.Rect{X: p.X - graph.Port(w, 1), Y: p.Y - graph.Port(h, 1), Width: w, Height: h}, away)
	}
	// A text at an end leaves room for the sign that stands there.
	steps := 1
	if tag.At != graph.Middle && r.grid.X > 1 {
		steps = 2
	}
	dx, dy := steps*r.grid.X, steps*r.grid.Y
	if r.grid.Y == 1 {
		dy = 1
	}
	if s.arms&steepThrough != 0 {
		for _, y := range []int{p.Y - graph.Port(h, 1), p.Y, p.Y - h} {
			try(graph.Rect{X: p.X + dx, Y: y, Width: w, Height: h}, away+besideCost)
			try(graph.Rect{X: p.X - dx + 1 - w, Y: y, Width: w, Height: h}, away+besideCost+1)
		}
	}
	if s.arms&flatThrough != 0 {
		for _, x := range []int{p.X - graph.Port(w, 1), p.X, p.X - w} {
			try(graph.Rect{X: x, Y: p.Y - dy + 1 - h, Width: w, Height: h}, away+besideCost)
			try(graph.Rect{X: x, Y: p.Y + dy, Width: w, Height: h}, away+besideCost+1)
		}
	}
}

// middle returns the step of a path in the middle of the line that shows between the signs. In cells, one end
// of a path lies in the border of its box.
func (r *router) middle(l graph.LinkIndex) int {
	path, link := r.paths[l], r.p.Links[l]
	first, last := 0, len(path)-1
	if link.From == link.To {
		return last / 2
	}
	if r.grid.X == 1 && r.grid.Y == 1 {
		if path[0].arms&(arm(left)|arm(up)) != 0 {
			first++
		}
		if path[last].arms&(arm(left)|arm(up)) != 0 {
			last--
		}
	}
	return (first + last + (link.TailSize.Height-link.HeadSize.Height)/max(r.grid.X, r.grid.Y)) / 2
}

func (r *router) textCost(l graph.LinkIndex, tag graph.Tag, rect graph.Rect) cost {
	total := cost(0)
	link := r.p.Links[l]
	loop := link.From == link.To
	margin := r.grid.X / 2
	covered := graph.Rect{X: rect.X - margin, Y: rect.Y, Width: rect.Width + 2*margin, Height: rect.Height}
	r.eachCell(covered, func(c cell) {
		if w := r.cells[c].text; w != noText {
			total += hiddenCost
		}
		if o := r.cells[c].owner; o != graph.NoItem {
			switch {
			case o == link.From || o == link.To:
				total += ownBoxCost
			case !r.passable(l, c):
				total += hiddenCost
			case r.cells[c].walls != 0:
				total += borderCost
			}
		}
		for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
			switch other := r.pool[v]; {
			case other.link != l:
				total += hiddenCost
			case tag.At != graph.Middle || loop || !other.arms.straight():
				total += coverCost
			}
		}
	})
	// The margin is empty in cells, where a text can stand right beside a line.
	if margin == 0 {
		for _, x := range []int{rect.X - 1, rect.Right()} {
			r.eachCell(graph.Rect{X: x, Y: rect.Y, Width: 1, Height: rect.Height}, func(c cell) {
				for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
					if r.pool[v].link != l {
						total += abutCost
					}
				}
			})
		}
	}
	if tag.At != graph.Middle || loop {
		return total
	}
	return total + r.clearanceCost(l, rect)
}

// clearanceCost counts bends within one grid step and sign points inside the closed rectangle.
func (r *router) clearanceCost(l graph.LinkIndex, rect graph.Rect) cost {
	span := func(low, high, origin, pitch, count int) (int, int) {
		first := max(0, (low-origin-1)/pitch)
		end := min(count, (high-origin+2*pitch)/pitch)
		return first, end
	}
	x0, x1 := span(rect.X, rect.Right(), r.origin.X, r.grid.X, r.columns)
	y0, y1 := span(rect.Y, rect.Bottom(), r.origin.Y, r.grid.Y, r.rows)
	total := cost(0)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := r.at(x, y)
			for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
				own := r.pool[v]
				if own.link != l {
					continue
				}
				if !own.arms.straight() {
					total += coverCost
				}
				if own.besideSign {
					p := r.point(c)
					if p.X >= rect.X && p.X <= rect.Right() && p.Y >= rect.Y && p.Y <= rect.Bottom() {
						total += coverCost
					}
				}
			}
		}
	}
	return total
}

// besideSign reports whether a point of a link is on a sign of the given length or right after it, when it
// is some steps away from the end with that sign.
func (r *router) besideSign(steps, length int) bool {
	return steps <= 1 || (steps-1)*max(r.grid.X, r.grid.Y) < length
}
