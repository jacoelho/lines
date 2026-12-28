// Package route draws the links of a placed graph as horizontal and vertical lines, and places their texts.
package route

import (
	"cmp"
	"context"
	"math/bits"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/limit"
)

type cost int

// The costs per step or cell add up along a line. The others count once for each occurrence.
const (
	gapCost     cost = 120
	bendCost    cost = 100
	centreCost  cost = 36  // per step off the centre of a side, more than a step in an image so that a longer line to the centre wins
	alongCost   cost = 12  // per step on a bar or a stretched box instead of centreCost, because lines may meet them anywhere
	loopCost    cost = 24  // per step of a loop off the centre of a side, so that a shift costs less than another side
	slopeCost   cost = 110 // per step instead of centreCost where a line would meet the outline at a slant
	nearCost    cost = 5   // per cell
	sideCost    cost = 90
	slantCost   cost = 300 // on top of slopeCost
	endCost     cost = 600 // short side of a bar
	ruleCost    cost = 150 // a line that seems to go on inside the box
	stubCost    cost = 300
	crossCost   cost = 900
	siblingCost cost = 600  // instead of crossCost between lines that share a box
	touchCost   cost = 1800 // per cell
	shareCost   cost = 1500 // per cell
	wallCost    cost = 400  // per cell
	textCost    cost = 700  // per cell
	crowdCost   cost = 250
	bunchCost   cost = 40 // per step missing from endsApart
	unreached   cost = 1 << 40
)

// endsApart is the number of steps that the end of a line should keep from the other lines on its side.
const endsApart = 3

type cell int32

type heading uint8

const (
	right heading = iota
	down
	left
	up
	headings
)

func (h heading) opposite() heading { return (h + 2) % headings }
func (h heading) flat() bool        { return h&1 == 0 }

// arms is the set of directions in which a link leaves a cell.
type arms uint8

func arm(h heading) arms { return 1 << h }

const (
	flatThrough  arms = 1<<right | 1<<left
	steepThrough arms = 1<<down | 1<<up
)

// straight reports whether a line passes without a bend or an end.
func (a arms) straight() bool { return a == flatThrough || a == steepThrough }

// wall marks the cells on the border of a container.
type wall uint8

const (
	flatWall wall = 1 << iota
	steepWall
)

// guide marks the cells where a search may bend into a line: beside boxes, texts and other links. A path
// that bends elsewhere can nearly always slide to one of these lines without a higher cost.
type guide uint8

const (
	flatGuide guide = 1 << iota
	steepGuide
)

// visit records that a link uses a cell. Visits of one cell form a list.
type visit struct {
	link       graph.LinkIndex
	arms       arms
	besideSign bool
	next       int32
}

const noVisit int32 = -1

type step struct {
	at   cell
	arms arms
}

// writing says whose text covers a cell.
type writing int32

const (
	noText      writing = 0
	headingText writing = -1
)

func textOf(l graph.LinkIndex) writing { return writing(l) + 1 }

// square is what the router knows about a cell.
type square struct {
	owner  graph.ItemIndex // innermost box over the cell, or NoItem
	text   writing
	visits int32 // first visit
	walls  wall
	near   uint8 // number of boxes right beside the cell
	guides guide
	goal   int32 // index plus one in the current search's doors; fits the square's padding
}

type router struct {
	ctx        context.Context
	p          *graph.Problem
	rects      []graph.Rect
	flows      []diagram.Direction // by LinkIndex
	stretched  []bool              // by ItemIndex
	grid       graph.Pitch
	widestSign int
	branches   map[graph.LinkIndex][2]branchPort
	paired     map[graph.LinkIndex]attachment // signed grid steps from the middle for opposite links
	abreast    [][]graph.LinkIndex            // by LinkIndex, the links with texts of a bundle that has three or more
	origin     graph.Point
	columns    int
	rows       int

	cells []square // by cell
	pool  []visit
	free  int32
	paths [][]step // by LinkIndex

	best       []cost    // by state
	reached    []reached // by state, the predecessor and search round
	round      reached
	queue      queue
	doorBuffer [2][]door // by endRole
	open       []bool    // by ItemIndex, the containers that the current search may cross
	// patience is the number of states after which a search prefers states near its goal, and may then
	// miss the cheapest path.
	patience int
	searched int
	stepX    cost
	stepY    cost
	delta    [headings]cell
}

const (
	searchWork = 8_000_000 // states that the links of a drawing share before their searches hurry
	maxHaste   = 256
)

// state is a cell together with the heading in which a path reached it.
type state int32

func stateOf(c cell, h heading) state { return state(c)*state(headings) + state(h) }
func (s state) split() (cell, heading) {
	return cell(uint32(s) / uint32(headings)), heading(uint32(s) % uint32(headings))
}

const noState state = -1

// entry is an estimate with its state in the low bits, so that one comparison orders entries by the estimate and
// then by the state. The 33 bits of an estimate are far more than the cost of a path across a drawing.
type entry uint64

const stateBits = 31

func newEntry(estimate cost, s state) entry { return entry(estimate)<<stateBits | entry(s) }

func (e entry) state() state   { return state(e & (1<<stateBits - 1)) }
func (e entry) estimate() cost { return cost(e >> stateBits) }

// heap keeps the least entry first. The states make the order of entries total, so that the result does not
// depend on how the heap is built.
type heap []entry

func (q *heap) push(e entry) {
	*q = append(*q, e)
	h := *q
	i := len(h) - 1
	for i > 0 {
		above := (i - 1) / 4
		if e >= h[above] {
			break
		}
		h[i] = h[above]
		i = above
	}
	h[i] = e
}

func (q *heap) pop() entry {
	h := *q
	least, e := h[0], h[len(h)-1]
	h = h[:len(h)-1]
	*q = h
	if len(h) == 0 {
		return least
	}
	i := 0
	for {
		first := 4*i + 1
		if first >= len(h) {
			break
		}
		next := first
		if first+3 < len(h) {
			// Two pairs and a final compile to selections. A loop compiles to branches that no processor can predict.
			four := h[first : first+4 : first+4]
			a, b := 0, 2
			if four[1] < four[0] {
				a = 1
			}
			if four[3] < four[2] {
				b = 3
			}
			if four[b&3] < four[a&3] {
				a = b
			}
			next = first + a
		} else {
			for k := first + 1; k < len(h); k++ {
				if h[k] < h[next] {
					next = k
				}
			}
		}
		if h[next] >= e {
			break
		}
		h[i] = h[next]
		i = next
	}
	h[i] = e
	return least
}

// The buckets of a queue cover minSpan estimates at first, and up to maxSpan when a search needs them.
const (
	minSpan = 1024
	maxSpan = 16384
)

// queue pops entries in the same order as one heap would. An activated bucket has one estimate, so its states
// are sorted once and then read in order. front holds entries added at or below limit while that batch drains,
// buckets hold later estimates up to the last bucket, and far holds the rest.
//
// The waiting entries of a bucket are linked, and so are the free places among them.
type queue struct {
	size    int
	front   heap
	ready   []state
	readyAt int
	limit   cost
	base    cost
	buckets []slot   // by estimate from base
	filled  []uint64 // a bit for each bucket in use
	waiting []waiting
	free    slot
	far     heap
	pending []state // scratch for reprioritisation
}

// slot is an index in the waiting entries plus one, so that zero ends a list.
type slot int32

type waiting struct {
	state state
	next  slot
}

// reset leaves an empty queue. base should be the least estimate to come: lower ones still come out in order,
// but all of them wait in one heap.
func (q *queue) reset(base cost) {
	for w, set := range q.filled {
		for ; set != 0; set &= set - 1 {
			q.buckets[w*64+bits.TrailingZeros64(set)] = 0
		}
	}
	clear(q.filled)
	q.size, q.base, q.limit = 0, base, base-1
	q.front, q.far, q.waiting, q.free = q.front[:0], q.far[:0], q.waiting[:0], 0
	q.ready, q.readyAt = q.ready[:0], 0
}

func (q *queue) push(estimate cost, s state) {
	q.size++
	switch {
	case estimate <= q.limit:
		q.front.push(newEntry(estimate, s))
	case estimate < q.base+maxSpan:
		q.wait(int(estimate-q.base), s)
	default:
		q.far.push(newEntry(estimate, s))
	}
}

func (q *queue) grow(bucket int) {
	span := max(minSpan, len(q.buckets))
	for span <= bucket {
		span *= 2
	}
	q.buckets = append(q.buckets, make([]slot, span-len(q.buckets))...)
	q.filled = append(q.filled, make([]uint64, span/64-len(q.filled))...)
}

func (q *queue) wait(bucket int, s state) {
	if bucket >= len(q.buckets) {
		q.grow(bucket)
	}
	old := q.buckets[bucket]
	i := q.free
	if i == 0 {
		q.waiting = append(q.waiting, waiting{s, old})
		i = slot(len(q.waiting))
	} else {
		v := &q.waiting[i-1]
		q.free = v.next
		*v = waiting{s, old}
	}
	q.buckets[bucket] = i
	q.filled[bucket/64] |= 1 << (bucket % 64)
}

func (q *queue) pop() entry {
	q.size--
	if len(q.front) == 0 && q.readyAt == len(q.ready) {
		q.advance()
	}
	if q.readyAt < len(q.ready) {
		next := newEntry(q.limit, q.ready[q.readyAt])
		if len(q.front) == 0 || next <= q.front[0] {
			q.readyAt++
			return next
		}
	}
	return q.front.pop()
}

func (q *queue) advance() {
	q.ready, q.readyAt = q.ready[:0], 0
	first := int(q.limit + 1 - q.base)
	for w := first / 64; w < len(q.filled); w++ {
		if q.filled[w] == 0 {
			continue
		}
		bucket := w*64 + bits.TrailingZeros64(q.filled[w])
		q.filled[w] &= q.filled[w] - 1
		q.limit = q.base + cost(bucket)
		ready := q.ready
		last := slot(0)
		for i := q.buckets[bucket]; i != 0; i = q.waiting[i-1].next {
			ready = append(ready, q.waiting[i-1].state)
			last = i
		}
		q.ready = ready
		if len(ready) > 1 {
			slices.Sort(ready)
		}
		q.waiting[last-1].next = q.free
		q.free = q.buckets[bucket]
		q.buckets[bucket] = 0
		return
	}
	q.base = q.far[0].estimate()
	q.limit = q.base - 1
	for len(q.far) > 0 && q.far[0].estimate() < q.base+maxSpan {
		e := q.far.pop()
		q.wait(int(e.estimate()-q.base), e.state())
	}
	q.advance()
}

// The result survives reset and pushes, until the next call to unordered.
func (q *queue) unordered() []state {
	states := slices.Grow(q.pending[:0], q.size)
	states = append(states, q.ready[q.readyAt:]...)
	for _, e := range q.front {
		states = append(states, e.state())
	}
	for _, e := range q.far {
		states = append(states, e.state())
	}
	for w, set := range q.filled {
		for ; set != 0; set &= set - 1 {
			for i := q.buckets[w*64+bits.TrailingZeros64(set)]; i != 0; i = q.waiting[i-1].next {
				states = append(states, q.waiting[i-1].state)
			}
		}
	}
	q.pending = states
	return states
}

type way struct {
	dx, dy      int
	limit, near int
	wide        uint
	delta       cell
	stride      cost
	along       wall
	through     arms
	bendsInto   guide
}

// Result holds the points of each link and the rectangles of its texts, by LinkIndex.
type Result struct {
	Points   [][]graph.Point
	Texts    [][]graph.Rect
	Searched int // states that the searches looked at, as a measure of the work
}

// maxSquares bounds the memory of one router, at about 72 bytes for each square.
const maxSquares = 4_000_000

const gridMargin = 14

// Route finds a way for every link. The directions are those that the ends of each link follow. Boxes that
// cover more grid squares than the limit are a *diagram.LimitError.
func Route(ctx context.Context, p *graph.Problem, rects []graph.Rect, flows []diagram.Direction) (Result, error) {
	return new(Workspace).Reroute(ctx, p, rects, flows, make([]bool, len(p.Items)), nil)
}

// Workspace retains grid storage for successive routes by one caller. Results never borrow it.
type Workspace struct {
	cells   []square
	best    []cost
	reached []reached
}

// Reroute finds a way for the links without points, for those that a box now blocks, and for those that the new
// ways disturb. The others keep their points. Links may meet a stretched box, by ItemIndex, away from the centre
// of a side at a low cost.
func (w *Workspace) Reroute(
	ctx context.Context, p *graph.Problem, rects []graph.Rect, flows []diagram.Direction, stretched []bool, points [][]graph.Point,
) (Result, error) {
	r, err := w.newRouter(ctx, p, rects, flows, stretched)
	if err != nil {
		return Result{}, err
	}
	for i, along := range points {
		if path := r.steps(r.moveEnds(graph.LinkIndex(i), along, -1, 0)); r.clear(graph.LinkIndex(i), path) {
			r.record(graph.LinkIndex(i), path)
		}
	}
	return r.settle()
}

// steps is the inverse of corners. It returns nil for a line that leaves the grid.
func (r *router) steps(points []graph.Point) []step {
	var path []step
	var before graph.Point
	for i, q := range points {
		x, y := r.column(q.X), r.row(q.Y)
		if q.X < r.origin.X || q.Y < r.origin.Y || x >= r.columns || y >= r.rows {
			return nil
		}
		to := r.at(x, y)
		if i == 0 {
			path = append(path, step{at: to})
			before = q
			continue
		}
		h := right
		switch {
		case q.X < before.X:
			h = left
		case q.Y > before.Y:
			h = down
		case q.Y < before.Y:
			h = up
		}
		before = q
		for last := len(path) - 1; path[last].at != to; last++ {
			path[last].arms |= arm(h)
			path = append(path, step{path[last].at + r.delta[h], arm(h.opposite())})
		}
	}
	return path
}

// clear reports whether there is a path and no box stands in its way.
func (r *router) clear(l graph.LinkIndex, path []step) bool {
	return len(path) > 1 && !slices.ContainsFunc(path[1:len(path)-1], func(s step) bool { return !r.passable(l, s.at) })
}

// Route the most constrained links first. A label crossing a container
// boundary needs a free run before other links take the space.
func (r *router) routeOrder() []graph.LinkIndex {
	p, rects := r.p, r.rects
	order := make([]graph.LinkIndex, len(p.Links))
	length := make([]int, len(p.Links))
	for i, l := range p.Links {
		order[i] = graph.LinkIndex(i)
		a, b := rects[l.From], rects[l.To]
		length[i] = max(0, b.X-a.Right(), a.X-b.Right()) + max(0, b.Y-a.Bottom(), a.Y-b.Bottom())
		if p.Items[l.From].Parent != p.Items[l.To].Parent && r.grid.Fine() {
			for _, tag := range l.Labels {
				if tag.At == graph.Middle {
					span := tag.Size.Width + 2*r.grid.X
					if a.X < b.Right() && b.X < a.Right() {
						span = tag.Size.Height + 2*r.grid.Y
					}
					length[i] = max(0, length[i]-span)
				}
			}
		}
	}
	slices.SortStableFunc(order, func(a, b graph.LinkIndex) int { return cmp.Compare(length[a], length[b]) })
	return order
}

// settle draws the links that have no path yet, and again those that are in each other's way.
func (r *router) settle() (Result, error) {
	p := r.p
	stays := make([]bool, len(p.Links)) // although others are in its way
	for i, path := range r.paths {
		stays[i] = len(path) != 0 && r.disturbed(graph.LinkIndex(i))
	}
	order := r.routeOrder()
	r.placeReturns(order)
	for _, looped := range []bool{true, false} {
		for _, i := range order {
			if len(r.paths[i]) != 0 || (p.Links[i].From == p.Links[i].To) != looped {
				continue
			}
			if err := r.draw(i); err != nil {
				return Result{}, err
			}
		}
	}
	passes := 3
	switch {
	case len(p.Links) > 600:
		passes = 1
	case len(p.Links) > 250:
		passes = 2
	}
	siblings := r.laterBranches(order)
	var texts [][]graph.Rect
	for pass := range passes + 1 {
		if texts != nil {
			r.eraseTexts(texts)
		}
		redrawn := false
		var err error
		if pass > 0 {
			redrawn, err = r.redraw(order, stays, r.disturbed)
			if err != nil {
				return Result{}, err
			}
		}
		if texts, err = r.placeTexts(order, siblings); err != nil {
			return Result{}, err
		}
		if pass == passes {
			break
		}
		under, err := r.redraw(order, stays, r.underText)
		if err != nil {
			return Result{}, err
		}
		if pass > 0 && !redrawn && !under {
			break
		}
	}
	r.eraseTexts(texts)
	texts, err := r.placeTexts(order, siblings)
	if err != nil {
		return Result{}, err
	}
	res := Result{Points: make([][]graph.Point, len(p.Links)), Texts: texts, Searched: r.searched}
	for i, path := range r.paths {
		res.Points[i] = r.moveEnds(graph.LinkIndex(i), r.corners(path), 0, -1)
	}
	return res, nil
}

func (r *router) redraw(order []graph.LinkIndex, stays []bool, conflict func(graph.LinkIndex) bool) (bool, error) {
	redrawn := false
	for _, i := range order {
		if r.p.Links[i].From != r.p.Links[i].To && !stays[i] && conflict(i) {
			redrawn = true
			r.remove(i)
			if err := r.draw(i); err != nil {
				return false, err
			}
		}
	}
	return redrawn, nil
}

// moveEnds moves the ends of a link that run into their own boxes, between two distances from the far sides. In
// cells a link leaves the far sides beside the box, at 0, but is drawn from the border, at -1, when it runs inwards.
func (r *router) moveEnds(l graph.LinkIndex, points []graph.Point, from, to int) []graph.Point {
	if len(points) < 2 {
		return points
	}
	moved := func(end, next graph.Point, box graph.Rect) graph.Point {
		if r.grid.X == 1 && end.X == box.Right()+from && end.X > box.X && next.X < end.X {
			end.X = box.Right() + to
		}
		if r.grid.Y == 1 && end.Y == box.Bottom()+from && end.Y > box.Y && next.Y < end.Y {
			end.Y = box.Bottom() + to
		}
		return end
	}
	points = slices.Clone(points)
	link, last := r.p.Links[l], len(points)-1
	points[0] = moved(points[0], points[1], r.rects[link.From])
	points[last] = moved(points[last], points[last-1], r.rects[link.To])
	return points
}

func (w *Workspace) newRouter(ctx context.Context, p *graph.Problem, rects []graph.Rect, flows []diagram.Direction, stretched []bool) (*router, error) {
	r := &router{ctx: ctx, p: p, rects: rects, flows: flows, stretched: stretched, grid: graph.Grid(p.Gap), free: noVisit}
	r.patience = max(1000, searchWork/max(1, len(p.Links)))
	for _, l := range p.Links {
		r.widestSign = max(r.widestSign, l.TailSize.Width, l.HeadSize.Width)
	}
	r.abreast = r.bundles()
	r.pairOpposites()
	r.branches = r.branchPorts()
	low, high := graph.Point{}, graph.Point{}
	for i, b := range rects {
		if i == 0 {
			low, high = graph.Point{X: b.X, Y: b.Y}, graph.Point{X: b.Right(), Y: b.Bottom()}
		}
		low = graph.Point{X: min(low.X, b.X), Y: min(low.Y, b.Y)}
		high = graph.Point{X: max(high.X, b.Right()), Y: max(high.Y, b.Bottom())}
	}
	r.origin = graph.Point{X: low.X - gridMargin*r.grid.X, Y: low.Y - gridMargin*r.grid.Y}
	r.columns = (high.X-low.X)/r.grid.X + 2*gridMargin + 1
	r.rows = (high.Y-low.Y)/r.grid.Y + 2*gridMargin + 1
	if err := limit.CheckArea(diagram.GridSquares, r.columns, r.rows, maxSquares); err != nil {
		return nil, err
	}
	n := r.columns * r.rows
	if cap(w.cells) < n {
		w.cells = make([]square, n)
		w.best = make([]cost, n*int(headings))
		w.reached = make([]reached, n*int(headings))
	} else {
		clear(w.reached[:n*int(headings)])
	}
	for i := range w.cells[:n] {
		w.cells[i] = square{owner: graph.NoItem, visits: noVisit}
	}
	r.cells = w.cells[:n]
	r.best = w.best[:n*int(headings)]
	r.reached = w.reached[:n*int(headings)]
	r.paths = make([][]step, len(p.Links))
	r.open = make([]bool, len(p.Items))
	r.delta = [headings]cell{right: 1, down: cell(r.columns), left: -1, up: cell(-r.columns)}
	r.stepX = max(1, gapCost*cost(r.grid.X)/cost(p.Gap.Width))
	r.stepY = max(1, gapCost*cost(r.grid.Y)/cost(p.Gap.Height))

	r.markBoxes()
	for i, it := range p.Items {
		if it.Kind == graph.Group {
			continue
		}
		b := rects[i]
		x0, y0, x1, y1 := r.column(b.X), r.row(b.Y), r.column(b.Right()), r.row(b.Bottom())
		for _, away := range []int{1, 2} {
			r.guideAround(x0-away, y0-away, x1+away, y1+away)
			if it.Kind == graph.Container {
				r.guideAround(x0+away, y0+away, x1-away, y1-away)
			}
		}
	}
	return r, nil
}

func (r *router) markBoxes() {
	for i, it := range r.p.Items {
		if it.Kind == graph.Group {
			continue
		}
		b := r.rects[i]
		x0, y0 := r.column(b.X), r.row(b.Y)
		x1, y1 := r.column(b.Right()), r.row(b.Bottom())
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c := r.at(x, y)
				r.cells[c].owner = graph.ItemIndex(i)
				r.cells[c].walls = 0
				if it.Kind != graph.Container {
					continue
				}
				// In cells the border stands one before the far side.
				if y == y0 || y == y1 || y == y1-1 && r.grid.Y == 1 {
					r.cells[c].walls |= flatWall
				}
				if x == x0 || x == x1 || x == x1-1 && r.grid.X == 1 {
					r.cells[c].walls |= steepWall
				}
				if it.Heading.Height > 0 && y > y0 && r.origin.Y+y*r.grid.Y <= b.Y+r.grid.Y+it.Heading.Height &&
					r.origin.X+x*r.grid.X <= b.X+2*r.grid.X+it.Heading.Width {
					r.cells[c].text = headingText
				}
			}
		}
		r.markNearby(x0, y0, x1, y1)
	}
}

func (r *router) markNearby(x0, y0, x1, y1 int) {
	for y := y0 - 1; y <= y1+1; y++ {
		for x := x0 - 1; x <= x1+1; x++ {
			if (y < y0 || y > y1 || x < x0 || x > x1) && r.cells[r.at(x, y)].near < 255 {
				r.cells[r.at(x, y)].near++
			}
		}
	}
}

// guideAround adds the four lines through the sides of a rectangle, which may lie partly outside the grid.
func (r *router) guideAround(x0, y0, x1, y1 int) {
	x0, x1 = max(0, x0), min(r.columns-1, x1)
	y0, y1 = max(0, y0), min(r.rows-1, y1)
	if x0 > x1 || y0 > y1 {
		return
	}
	for _, y := range []int{y0, y1} {
		r.guideAlong(r.at(x0, y), r.at(x1, y), right)
	}
	for _, x := range []int{x0, x1} {
		r.guideAlong(r.at(x, y0), r.at(x, y1), down)
	}
}

// guideAlong adds a line from one cell to another, and on from both of them to the next leaf.
func (r *router) guideAlong(from, to cell, along heading) {
	mark := steepGuide
	if along.flat() {
		mark = flatGuide
	}
	for c := from; c != to+r.delta[along]; c += r.delta[along] {
		r.cells[c].guides |= mark
	}
	for _, end := range []struct {
		at cell
		h  heading
	}{{from, along.opposite()}, {to, along}} {
		for c := end.at; !r.leaves(c, end.h); {
			c += r.delta[end.h]
			if o := r.cells[c].owner; o != graph.NoItem && r.p.Items[o].Kind != graph.Container {
				break
			}
			r.cells[c].guides |= mark
		}
	}
}

// leaves reports whether a step from a cell ends outside the grid.
func (r *router) leaves(c cell, h heading) bool {
	x, y := r.place(c)
	return h == right && x+1 >= r.columns || h == left && x == 0 || h == down && y+1 >= r.rows || h == up && y == 0
}

func (r *router) column(x int) int { return (x - r.origin.X) / r.grid.X }
func (r *router) row(y int) int    { return (y - r.origin.Y) / r.grid.Y }
func (r *router) at(x, y int) cell { return cell(y*r.columns + x) }
func (r *router) place(c cell) (x, y int) {
	return int(uint32(c) % uint32(r.columns)), int(uint32(c) / uint32(r.columns))
}
func (r *router) point(c cell) graph.Point {
	x, y := r.place(c)
	return graph.Point{X: r.origin.X + x*r.grid.X, Y: r.origin.Y + y*r.grid.Y}
}

// door is a cell on the border of a box where a link may begin or end.
type door struct {
	at    cell
	out   heading // away from the box, or into it for a link to its own container
	extra cost
}

// indexGoals makes the current search's doors directly addressable by cell. On a box of one cell several
// doors share a place, and the last one counts, even when an earlier one has the requested heading.
func (r *router) indexGoals(goals []door) {
	for i, d := range goals {
		r.cells[d.at].goal = int32(i) + 1
	}
}

func (r *router) clearGoals(goals []door) {
	for _, d := range goals {
		r.cells[d.at].goal = 0
	}
}

func (r *router) goal(goals []door, c cell, h heading) (door, bool) {
	if i := r.cells[c].goal; i != 0 {
		d := goals[i-1]
		return d, d.out.opposite() == h
	}
	return door{}, false
}

type endRole int

const (
	leaving endRole = iota
	arriving
)

var sides = map[diagram.Direction]heading{diagram.Right: right, diagram.Down: down, diagram.Left: left, diagram.Up: up}

// A link across a change of direction leaves the sides along the inner flow for local links,
// even when that costs one more bend and a gap of travel.
func (r *router) sidePenalty(end, other graph.ItemIndex, want heading) cost {
	parent := r.p.Items[end].Parent
	if parent == r.p.Items[other].Parent {
		return sideCost
	}
	for ; parent != graph.NoItem; parent = r.p.Items[parent].Parent {
		if inside, ok := sides[r.p.Items[parent].Direction]; ok {
			if inside.flat() != want.flat() {
				return sideCost + bendCost + gapCost
			}
			break
		}
	}
	return sideCost
}

// Prefer opposite tips for a decision with two branches in the same rank.
// Keep the forward tip available if it can lead straight to either target.
func (r *router) branchSide(end, other graph.ItemIndex, flow heading) heading {
	targets := r.p.Branches[end]
	if len(targets) != 2 {
		return flow
	}
	a, b, c := r.rects[end], r.rects[other], r.rects[targets[0]]
	if targets[0] == other {
		c = r.rects[targets[1]]
	}
	first := left
	if flow.flat() {
		first = up
		a, b, c = a.Transposed(), b.Transposed(), c.Transposed()
	}
	if b.Bottom() <= c.Y || c.Bottom() <= b.Y {
		return flow
	}
	middle := a.X + a.Width/2
	reaches := func(l, h graph.Rect) bool {
		return l.Right() <= middle && middle <= h.X && l.X+l.Width/2 < a.X && h.X+h.Width/2 > a.Right()
	}
	switch {
	case reaches(b, c):
		return first
	case reaches(c, b):
		return first.opposite()
	}
	return flow
}

func (r *router) preferredSide(l graph.LinkIndex, end, other graph.ItemIndex, role endRole, fixed, inward bool) (heading, cost) {
	want, flows := sides[r.flows[l]]
	if !flows || inward {
		return want, 0
	}
	if role == arriving {
		want = want.opposite()
	}
	a, b := r.rects[end], r.rects[other]
	switch want {
	case right:
		flows = a.Right() < b.X
	case left:
		flows = b.Right() < a.X
	case down:
		flows = a.Bottom() < b.Y
	case up:
		flows = b.Bottom() < a.Y
	}
	if !flows {
		return want, 0
	}
	if ports, ok := r.branches[l]; ok {
		return ports[role].side, sideCost + gapCost
	}
	if role == leaving && !fixed {
		if side := r.branchSide(end, other, want); side != want {
			return side, sideCost + gapCost
		}
	}
	return want, r.sidePenalty(end, other, want)
}

// Break ties in favour of the narrower box only when its centre
// projects well inside the opposite side.
func (r *router) preferCentre(l graph.LinkIndex, end, other graph.ItemIndex, midX, midY int) (bool, bool) {
	b := r.rects[end]
	var preferX, preferY bool
	if r.p.Items[end].Rigid && r.p.Items[other].Rigid && len(r.p.Links[l].Labels) == 0 && r.grid.Fine() {
		o := r.rects[other]
		preferX = b.Width < o.Width && midX >= r.column(o.X)+2 && midX <= r.column(o.Right())-2
		preferY = b.Height < o.Height && midY >= r.row(o.Y)+2 && midY <= r.row(o.Bottom())-2
	}
	return preferX, preferY
}

// The doors belong to the router until the next call with the same role.
func (r *router) doors(l graph.LinkIndex, end, other graph.ItemIndex, role endRole) []door {
	b := r.rects[end]
	dock := r.p.Links[l].FromDock
	if role == arriving {
		dock = r.p.Links[l].ToDock
	}
	asked, only := sides[dock.Side]
	middle := b
	if dock.Beside != 0 {
		middle = r.rects[dock.Beside]
	}
	inward := r.p.Ancestor(end, other)
	want, against := r.preferredSide(l, end, other, role, only, inward)
	item := r.p.Items[end]
	lies := b.Width > b.Height
	ruled := func(y int) bool {
		return slices.Contains(item.Rules, r.origin.Y+y*r.grid.Y-b.Y-(b.Height-item.Size.Height)/2)
	}
	offCentre := centreCost
	if item.LongSides || r.stretched[end] {
		offCentre = alongCost
	}
	x0, x1 := r.column(b.X), r.column(b.Right())
	y0, y1 := r.row(b.Y), r.row(b.Bottom())
	midX := r.column(middle.X) + graph.Port(middle.Width, r.grid.X)/r.grid.X
	midY := r.row(middle.Y) + graph.Port(middle.Height, r.grid.Y)/r.grid.Y
	lastX, lastY := x1-1, y1-1
	if r.grid.X == 1 {
		lastX--
	}
	if r.grid.Y == 1 {
		lastY--
	}
	fromX, toX := min(x0+1, midX), max(lastX, midX)
	fromY, toY := min(y0+1, midY), max(lastY, midY)
	found := slices.Grow(r.doorBuffer[role][:0], 2*(toX-fromX+1)+2*(toY-fromY+1))
	pair := r.port(l, role)
	preferX, preferY := r.preferCentre(l, end, other, midX, midY)
	add := func(side heading, x, y, off int) {
		if only && side != asked {
			return
		}
		c, step, once := r.at(x, y), offCentre, cost(0)
		preferred := side == pair.side && off == pair.steps
		slanted := off != 0 && !preferred && item.SlantsAt(b, r.point(c))
		switch {
		case slanted:
			step, once = slopeCost, slantCost
		case item.LongSides && side.flat() == lies:
			once = endCost
		case side.flat() && ruled(y):
			once = ruleCost
		}
		if off != 0 && step == centreCost && (side.flat() && preferY || !side.flat() && preferX) {
			once++
		}
		if side == pair.side && !slanted {
			off -= pair.steps
		}
		d := door{at: c, out: side, extra: step*cost(max(off, -off)) + once}
		if side != want {
			d.extra += against
		}
		if inward {
			d.out = side.opposite()
		}
		found = append(found, d)
	}
	for x := fromX; x <= toX; x++ {
		add(up, x, y0, x-midX)
		add(down, x, y1, x-midX)
	}
	for y := fromY; y <= toY; y++ {
		add(left, x0, y, y-midY)
		add(right, x1, y, y-midY)
	}
	r.doorBuffer[role] = found
	return found
}

func (r *router) commonEnd(a, b graph.LinkIndex) bool {
	p, q := &r.p.Links[a], &r.p.Links[b]
	return p.From == q.From || p.From == q.To || p.To == q.From || p.To == q.To
}

// meet is the cost of using a cell with the given arms beside the links that are already there.
func (r *router) meet(l graph.LinkIndex, c cell, mine arms) cost {
	total := cost(0)
	for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
		other := r.pool[v]
		if other.link == l {
			continue
		}
		total += r.contact(l, mine, other)
	}
	return total
}

func (r *router) contact(l graph.LinkIndex, mine arms, other visit) cost {
	if mine&other.arms == 0 && mine.straight() && other.arms.straight() {
		if r.commonEnd(l, other.link) {
			return siblingCost
		}
		return crossCost
	}
	return alongside(mine, other.arms)
}

func alongside(mine, other arms) cost {
	if mine&other != 0 {
		return shareCost
	}
	return touchCost
}

// bundles returns, for each link, the bundle it belongs to, or nil.
func (r *router) bundles() [][]graph.LinkIndex {
	links := r.p.Links
	all := make([][]graph.LinkIndex, len(links))
	for _, bundle := range graph.Bundles(links) {
		for _, l := range bundle {
			all[l] = bundle
		}
	}
	return all
}

// textAcross returns the largest extent of the texts of a link across a line that leaves in the given heading.
func (r *router) textAcross(l graph.LinkIndex, out heading) int {
	extent := 0
	for _, t := range r.p.Links[l].Labels {
		if out.flat() {
			extent = max(extent, t.Size.Height)
		} else {
			extent = max(extent, t.Size.Width)
		}
	}
	return extent
}

// crowd is the cost of a sign of the given width at a door beside other links. Outside cells, a step of the
// grid stays free between a sign and the line or sign beside it. An end closer than endsApart to another
// line costs more, signs or not.
func (r *router) crowd(l graph.LinkIndex, d door, width int) cost {
	total := cost(0)
	along, pitch := r.delta[(d.out+1)%headings], r.grid.X
	if d.out.flat() {
		pitch = r.grid.Y
	}
	clearance := pitch
	if pitch == 1 {
		clearance = 0
	}
	reach := width + r.widestSign + clearance
	for _, other := range r.abreast[l] {
		reach = max(reach, r.textAcross(l, d.out)+r.textAcross(other, d.out))
	}
	for _, side := range []cell{along, -along} {
		for k := 1; k < endsApart || 2*k*pitch < reach; k++ {
			c := d.at + cell(k)*side
			if c < 0 || int(c) >= len(r.cells) || r.cells[c].owner != r.cells[d.at].owner {
				break
			}
			for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
				other := r.pool[v].link
				if other == l {
					continue
				}
				total += bunchCost * cost(max(0, endsApart-k))
				need := 0
				if signs := r.signWidth(other, c) + width; signs > 0 {
					need = signs + clearance
				}
				if slices.Contains(r.abreast[l], other) {
					need = max(need, r.textAcross(l, d.out)+r.textAcross(other, d.out))
				}
				if need > 2*k*pitch {
					total += crowdCost
				}
			}
		}
	}
	return total
}

func (r *router) signWidth(l graph.LinkIndex, c cell) int {
	path := r.paths[l]
	switch c {
	case path[0].at:
		return r.p.Links[l].TailSize.Width
	case path[len(path)-1].at:
		return r.p.Links[l].HeadSize.Width
	}
	return 0
}

// passable reports whether a link may use a cell that is not one of its ends.
func (r *router) passable(l graph.LinkIndex, c cell) bool {
	o := r.cells[c].owner
	return o == graph.NoItem || r.p.Items[o].Kind == graph.Container &&
		(r.p.Items[o].Open || r.p.Ancestor(o, r.p.Links[l].From) || r.p.Ancestor(o, r.p.Links[l].To))
}

// draw finds the cheapest path of a link with the A* algorithm, and records it.
//
//nolint:gocognit,cyclop,funlen,maintidx // The search loop runs for every cell, and calls would slow it.
func (r *router) draw(l graph.LinkIndex) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	link := r.p.Links[l]
	if link.From == link.To {
		r.record(l, r.loop(l))
		return nil
	}
	goals := r.doors(l, link.To, link.From, arriving)
	entrance := unreached // the least that any door costs
	for i, d := range goals {
		goals[i].extra += r.crowd(l, d, link.HeadSize.Width) + r.meet(l, d.at, arm(d.out))
		entrance = min(entrance, goals[i].extra)
	}
	r.indexGoals(goals)
	defer r.clearGoals(goals)
	for i := range r.open {
		it := graph.ItemIndex(i)
		r.open[i] = r.p.Items[i].Kind == graph.Container && (r.p.Items[i].Open || r.p.Ancestor(it, link.From) || r.p.Ancestor(it, link.To))
	}
	target := r.rects[link.To]
	x0, x1 := r.column(target.X), r.column(target.Right())
	y0, y1 := r.row(target.Y), r.row(target.Bottom())
	inward := r.p.Ancestor(link.To, link.From)
	// ahead is the least that the rest of a path can cost: its length, a bend when it does not lead straight
	// to the box, and the door.
	haste := cost(1)
	ahead := func(x, y int, h heading) cost {
		if inward {
			return 0
		}
		aside, below := max(0, x0-x, x-x1), max(0, y0-y, y-y1)
		least := r.stepX*cost(aside) + r.stepY*cost(below)
		if aside|below == 0 {
			return 0
		}
		across := aside
		if h.flat() {
			across = below
		}
		if across != 0 {
			least += bendCost
		}
		return least*haste + entrance
	}
	aheadOf := func(s state) cost {
		c, h := s.split()
		x, y := r.place(c)
		return ahead(x, y, h)
	}

	ways := [headings]way{
		right: {
			dx: 1, limit: r.columns - 1, near: x0, wide: uint(x1 - x0),
			delta: r.delta[right], stride: r.stepX, along: flatWall, through: flatThrough, bendsInto: steepGuide,
		},
		down: {
			dy: 1, limit: r.rows - 1, near: y0, wide: uint(y1 - y0),
			delta: r.delta[down], stride: r.stepY, along: steepWall, through: steepThrough, bendsInto: flatGuide,
		},
		left: {
			dx: -1, limit: 0, near: -x1, wide: uint(x1 - x0),
			delta: r.delta[left], stride: r.stepX, along: flatWall, through: flatThrough, bendsInto: steepGuide,
		},
		up: {
			dy: -1, limit: 0, near: -y1, wide: uint(y1 - y0),
			delta: r.delta[up], stride: r.stepY, along: steepWall, through: steepThrough, bendsInto: flatGuide,
		},
	}
	r.nextRound()
	starts := r.doors(l, link.From, link.To, leaving)
	least := unreached
	for _, d := range starts {
		x, y := r.place(d.at)
		least = min(least, ahead(x, y, d.out))
	}
	r.queue.reset(least)
	for _, d := range starts {
		x, y := r.place(d.at)
		s, spent := stateOf(d.at, d.out), d.extra+r.crowd(l, d, link.TailSize.Width)+r.meet(l, d.at, arm(d.out))
		if r.improve(s, noState, spent) {
			r.queue.push(spent+ahead(x, y, d.out), s)
		}
	}
	nextHaste := r.patience
	for n := 0; r.queue.size > 0; n++ {
		r.searched++
		if n%4096 == 0 {
			if err := r.ctx.Err(); err != nil {
				return err
			}
		}
		if n == nextHaste && haste < maxHaste {
			nextHaste += r.patience
			haste *= 4
			waiting := r.queue.unordered()
			least := unreached
			for _, s := range waiting {
				least = min(least, r.best[s]+aheadOf(s))
			}
			r.queue.reset(least)
			for _, s := range waiting {
				r.queue.push(r.best[s]+aheadOf(s), s)
			}
		}
		e := r.queue.pop()
		s := e.state()
		c, h := s.split()
		x, y := r.place(c)
		d := r.best[s]
		if e.estimate() > d+ahead(x, y, h) {
			continue
		}
		begins := r.reached[s].from() == noState
		if r.cells[c].owner == link.To && !begins {
			if _, ok := r.goal(goals, c, h); ok {
				r.record(l, r.trace(s, r.paths[l]))
				return nil
			}
		}
		cw, ccw := (h+1)%headings, (h+3)%headings
		bend := d + bendCost
		if r.cells[c].walls != 0 {
			bend += wallCost
		}
		depart := [3]cost{d, bend, bend}
		if r.cells[c].visits != noVisit && !begins {
			in := arm(h.opposite())
			for v := r.cells[c].visits; v != noVisit; v = r.pool[v].next {
				other := r.pool[v]
				if other.link == l {
					continue
				}
				depart[0] += r.contact(l, in|arm(h), other)
				depart[1] += alongside(in|arm(cw), other.arms)
				depart[2] += alongside(in|arm(ccw), other.arms)
			}
		}
		for j, turn := range [3]heading{h, cw, ccw} {
			bends := j != 0
			if bends && begins {
				break
			}
			way := &ways[turn]
			next := depart[j]
			// Project onto the direction of travel so each step increases position by one.
			position := x*way.dx + y*way.dy
			room, near := way.limit-position, way.near-position
			here := &r.cells[c]
			for at, k := c, 1; k <= room; k++ {
				to := at + way.delta
				there := &r.cells[to]
				next += way.stride
				arrives := false
				if o := there.owner; o != graph.NoItem {
					if o == link.To {
						var g door
						g, arrives = r.goal(goals, to, turn)
						if arrives {
							next += g.extra
							if bends && at == c {
								next += stubCost
							}
						}
					}
					if !arrives && !r.open[o] {
						break
					}
					if here.walls&there.walls&way.along != 0 && here.owner == o {
						next += wallCost
					}
				}
				if w := there.text; w != noText && w != textOf(l) {
					next += textCost
				}
				if there.near > 0 && !arrives {
					next += nearCost
				}
				dest := stateOf(to, turn)
				// Unowned cells can reject a more expensive scan even between
				// stops. A door in an owned cell can also be a starting state.
				openCell := there.owner == graph.NoItem
				if openCell && !r.improve(dest, s, next) {
					break
				}
				if arrives || there.guides&way.bendsInto != 0 || uint(k-near) <= way.wide {
					if openCell || r.improve(dest, s, next) {
						r.queue.push(next+ahead(x+k*way.dx, y+k*way.dy, turn), dest)
					}
					break
				}
				if there.visits != noVisit {
					next += r.meet(l, to, way.through)
				}
				at, here = to, there
			}
		}
	}
	r.record(l, r.direct(starts, goals))
	return nil
}

// direct joins two boxes over everything between them, for a link that other boxes shut in.
func (r *router) direct(starts, goals []door) []step {
	cheapest := func(doors []door) door {
		return slices.MinFunc(doors, func(a, b door) int { return cmp.Compare(a.extra, b.extra) })
	}
	from, to := cheapest(starts), cheapest(goals)
	a, z := r.point(from.at), r.point(to.at)
	corner := graph.Point{X: a.X, Y: z.Y}
	if from.out.flat() {
		corner = graph.Point{X: z.X, Y: a.Y}
	}
	return r.steps([]graph.Point{a, corner, z})
}

// improve records a way to a state, and reports whether it is cheaper than the known one.
func (r *router) improve(s, from state, d cost) bool {
	b := &r.reached[s]
	if *b&^predecessorMask == r.round && r.best[s] <= d {
		return false
	}
	r.best[s] = d
	*b = r.round | reached(from+1)
	return true
}

func (r *router) trace(s state, reuse []step) []step {
	path := reuse[:0]
	var after arms
	for s != noState {
		c, h := s.split()
		from := r.reached[s].from()
		if from == noState {
			path = append(path, step{c, after})
			break
		}
		path = append(path, step{c, after | arm(h.opposite())})
		after = arm(h)
		start, _ := from.split()
		for c -= r.delta[h]; c != start; c -= r.delta[h] {
			path = append(path, step{c, after | arm(h.opposite())})
		}
		s = from
	}
	slices.Reverse(path)
	return path
}

// loop draws a link from a box to itself on the side where it disturbs least. It prefers a side that the flow
// does not use, and crosses another box only when every side is blocked.
func (r *router) loop(l graph.LinkIndex) []step {
	item := r.p.Links[l].From
	b := r.rects[item]
	x0, x1 := r.column(b.X), r.column(b.Right())
	y0, y1 := r.row(b.Y), r.row(b.Bottom())
	midX, midY := x0+graph.Port(b.Width, r.grid.X)/r.grid.X, y0+graph.Port(b.Height, r.grid.Y)/r.grid.Y
	link := r.p.Links[l]
	marker := max(link.TailSize.Height, link.HeadSize.Height)
	var best []step
	least := 2 * unreached
	try := func(side heading, start cell, back heading, span int, extra cost) {
		path, total := r.loopPath(l, side, start, back, span, marker)
		total += extra
		if total < least {
			best, least = path, total
		}
	}
	extra := [headings]cost{right: 0, left: sideCost, down: 2 * sideCost, up: 2 * sideCost}
	if want, ok := sides[r.flows[l]]; ok && want.flat() {
		extra = [headings]cost{down: 0, up: sideCost, right: 2 * sideCost, left: 2 * sideCost}
	}
	spanX, spanY := min(4, (x1-x0-2)&^1), min(4, (y1-y0-2)&^1)
	for turn := range 3 {
		shift := cost(turn) * loopCost
		for _, move := range []int{turn, -turn} {
			if y := midY - spanY/2 + move; y > y0 && y+spanY < y1 {
				try(right, r.at(x1, y), down, spanY, shift+extra[right])
				try(left, r.at(x0, y), down, spanY, shift+extra[left])
			}
			if x := midX - spanX/2 + move; x > x0 && x+spanX < x1 {
				try(down, r.at(x, y1), right, spanX, shift+extra[down])
				try(up, r.at(x, y0), right, spanX, shift+extra[up])
			}
		}
	}
	if best == nil {
		panic("route: a box is too small for a loop")
	}
	return best
}

func (r *router) loopPath(l graph.LinkIndex, side heading, start cell, back heading, span, marker int) ([]step, cost) {
	c := start
	path := []step{{c, arm(side)}}
	var total cost
	unblocked := true
	walk := func(h, next heading, n int) {
		for k := range n {
			c += r.delta[h]
			out := h
			if k == n-1 {
				out = next
			}
			path = append(path, step{c, arm(h.opposite()) | arm(out)})
			unblocked = unblocked && r.passable(l, c)
			if r.cells[c].text != noText {
				total += textCost
			}
			if r.cells[c].near > 1 {
				total += nearCost
			}
		}
	}
	pitch := r.grid.Y
	if side.flat() {
		pitch = r.grid.X
	}
	depth := 3
	if pitch > 1 && marker >= depth*pitch {
		depth = min(gridMargin, graph.RoundUp(marker, pitch)/pitch+2)
	}
	walk(side, back, depth)
	walk(back, side.opposite(), span)
	walk(side.opposite(), side.opposite(), depth-1)
	c += r.delta[side.opposite()]
	path = append(path, step{c, arm(side)})
	for _, s := range path {
		total += r.meet(l, s.at, s.arms)
	}
	if !unblocked {
		total += unreached
	}
	return path, total
}

func (r *router) record(l graph.LinkIndex, path []step) {
	r.paths[l] = path
	for start, i := 0, 1; i < len(path); i++ {
		if arms := path[i].arms; i < len(path)-1 && arms.straight() {
			continue
		}
		from, to, along := min(path[start].at, path[i].at), max(path[start].at, path[i].at), right
		if to-from >= r.delta[down] {
			along = down
		}
		for _, side := range []heading{(along + 1) % headings, (along + 3) % headings} {
			if !r.leaves(from, side) {
				r.guideAlong(from+r.delta[side], to+r.delta[side], along)
			}
		}
		start = i
	}
	link := &r.p.Links[l]
	for i, s := range path {
		v := r.free
		if v == noVisit {
			r.pool = append(r.pool, visit{})
			v = int32(len(r.pool) - 1)
		} else {
			r.free = r.pool[v].next
		}
		r.pool[v] = visit{
			link: l, arms: s.arms, next: r.cells[s.at].visits,
			besideSign: r.besideSign(i, link.TailSize.Height) || r.besideSign(len(path)-1-i, link.HeadSize.Height),
		}
		r.cells[s.at].visits = v
	}
}

func (r *router) remove(l graph.LinkIndex) {
	for _, s := range r.paths[l] {
		p := &r.cells[s.at].visits
		for r.pool[*p].link != l || r.pool[*p].arms != s.arms {
			p = &r.pool[*p].next
		}
		v := *p
		*p = r.pool[v].next
		r.pool[v].next = r.free
		r.free = v
	}
	r.paths[l] = r.paths[l][:0]
}

func (r *router) disturbed(l graph.LinkIndex) bool {
	return slices.ContainsFunc(r.paths[l], func(s step) bool { return r.meet(l, s.at, s.arms) > 0 }) || r.underText(l)
}

func (r *router) underText(l graph.LinkIndex) bool {
	return slices.ContainsFunc(r.paths[l], func(s step) bool {
		return r.cells[s.at].text != noText && r.cells[s.at].text != textOf(l)
	})
}

func (r *router) corners(path []step) []graph.Point {
	var points []graph.Point
	for i, s := range path {
		if i == 0 || i == len(path)-1 || !s.arms.straight() {
			points = append(points, r.point(s.at))
		}
	}
	return points
}
