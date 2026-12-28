package place

import (
	"context"
	"math"
	"math/bits"
	"slices"

	"github.com/jacoelho/lines/internal/layout/graph"
)

// Costs of a draft on a grid of places, where a step has the length 10.
const (
	stepCost     = 10
	bendCost     = 8
	backwardCost = 1
	throughCost  = 60
	crossCost    = 90
	extentCost   = 6
	endCost      = 45         // beside the short side of a bar
	tooWideCost  = 250        // for each gap between boxes that a draft is wider than its limit
	draftLimit   = 150        // items up to which crossings are counted
	draftWork    = 10_000_000 // moves times links, which bounds the search where crossings are counted
)

// place is a cell of the draft grid.
type place struct{ col, row int }

type (
	pieceIndex int
	joinIndex  int
)

const noPiece pieceIndex = -1

// draft assigns the items of a part, its pieces, to cells. A join is a link between two pieces. ends is
// indexed by joinIndex, at and of by pieceIndex.
type draft struct {
	at    []place
	taken board
	ends  [][2]pieceIndex
	of    [][]joinIndex
	bars  []bar // by pieceIndex
	room  room
	boxes []box // by joinIndex
	// crossings counts the joins that each join crosses, by joinIndex. A draft of more than draftLimit pieces
	// has none.
	crossings []int
	crossed   bitRows
	next      bitRows // what crossed becomes if the move is accepted, by position among the moved joins
}

// room is the width that a draft should stay within.
type room struct {
	limit   int // 0 for none
	gap     int
	widths  []int // by pieceIndex
	columns []int // the widest piece of each column, reused between calls
}

// excess returns how far the columns of a draft go past the limit. low and high are its first and last column.
func (r *room) excess(at []place, low, high int) int {
	if r.limit <= 0 {
		return 0
	}
	n := high - low + 1
	r.columns = append(r.columns[:0], make([]int, n)...)
	for i, p := range at {
		r.columns[p.col-low] = max(r.columns[p.col-low], r.widths[i])
	}
	width := 0 // a gap more than between the columns, for lines beside the outer ones
	for _, w := range r.columns {
		if w > 0 {
			width += w + r.gap
		}
	}
	return max(0, width-r.limit)
}

// A box bounds the interior of a join. Even values represent grid coordinates,
// odd values the gaps between them. Each varying axis excludes its endpoints.
// The high lanes store complemented maxima. Saturation can only add candidates.
type box uint64

const (
	laneMax  = 1<<15 - 1
	laneZero = 1 << 14
	laneTops = 0x8000_8000_8000_8000
)

func boxOf(p, q place) box {
	lane := func(v int) uint64 { return uint64(min(max(v+laneZero, 0), laneMax)) }
	span := func(a, b int) uint64 {
		low, high := 2*min(a, b), 2*max(a, b)
		if a != b {
			low++
			high--
		}
		return lane(low) | (laneMax-lane(high))<<32
	}
	return box(span(p.col, q.col) | span(p.row, q.row)<<16)
}

// reach is what the lanes of another box must not exceed for the two to meet.
func (b box) reach() uint64 { return bits.RotateLeft64(uint64(b)^^uint64(laneTops), 32) }

// within reports whether the box meets the one that the reach is of. It compares all lanes at once: the top bit
// that it adds to each stays set unless the lane of the box is greater.
func (b box) within(reach uint64) bool { return ((reach|laneTops)-uint64(b))&laneTops == laneTops }

type bitRows struct {
	words int // of a row
	bits  []uint64
}

func newBitRows(rows, columns int) bitRows {
	words := (columns + 63) / 64
	return bitRows{words, make([]uint64, rows*words)}
}

func (b bitRows) row(i int) []uint64 { return b.bits[i*b.words : (i+1)*b.words] }

// board tells which piece is on a cell. It grows when a piece goes beyond its edge.
type board struct {
	low           place
	columns, rows int
	pieces        []pieceIndex // by row, then column
}

func (b *board) index(p place) (int, bool) {
	col, row := p.col-b.low.col, p.row-b.low.row
	return row*b.columns + col, 0 <= col && col < b.columns && 0 <= row && row < b.rows
}

func (b *board) on(p place) pieceIndex {
	if k, ok := b.index(p); ok {
		return b.pieces[k]
	}
	return noPiece
}

func (b *board) set(p place, i pieceIndex) {
	k, ok := b.index(p)
	if !ok {
		b.grow(p)
		k, _ = b.index(p)
	}
	b.pieces[k] = i
}

func (b *board) grow(p place) {
	extend := func(low, size, at int) (int, int) {
		if size == 0 {
			return at - 4, 10
		}
		growth := max(8, size/2)
		if at < low {
			n := max(growth, low-at)
			return low - n, size + n
		}
		if at >= low+size {
			return low, max(size+growth, at-low+1)
		}
		return low, size
	}
	old := *b
	b.low.col, b.columns = extend(old.low.col, old.columns, p.col)
	b.low.row, b.rows = extend(old.low.row, old.rows, p.row)
	b.pieces = make([]pieceIndex, b.columns*b.rows)
	for k := range b.pieces {
		b.pieces[k] = noPiece
	}
	for row := range old.rows {
		k, _ := b.index(place{old.low.col, old.low.row + row})
		copy(b.pieces[k:], old.pieces[row*old.columns:(row+1)*old.columns])
	}
}

// bar says how a piece lies when lines should meet its long sides only.
type bar uint8

const (
	noBar bar = iota
	lying
	standing
)

func (pl *placer) barOf(i graph.ItemIndex) bar {
	switch s := pl.size[i]; {
	case !pl.p.Items[i].LongSides:
		return noBar
	case s.Width > s.Height:
		return lying
	}
	return standing
}

// freely places one part in two dimensions, near what each item is joined to and if possible within a width,
// where 0 is no limit. It moves items over a
// grid of places and accepts a worse draft less and less often, then gives rows and columns their sizes.
func (pl *placer) freely(p part, width int) (settled, error) {
	if at, ok := pl.found[p.items[0]]; ok {
		return pl.measure(at, p), nil
	}
	bars := make([]bar, len(p.items))
	widths := make([]int, len(p.items))
	index := make(map[graph.ItemIndex]pieceIndex, len(p.items))
	for i, item := range p.items {
		bars[i] = pl.barOf(item)
		widths[i] = pl.size[item].Width
		index[item] = pieceIndex(i)
	}
	d := &draft{
		bars: bars, of: make([][]joinIndex, len(p.items)),
		room: room{limit: width, gap: pl.columnGap(), widths: widths},
	}
	for _, l := range p.links {
		d.join(index[l.a], index[l.b])
	}
	r := random{pl.attempt.Seed*7_919 + uint64(pl.attempt.Spread)*104_729 + 3}
	at, err := d.search(pl.ctx, &r)
	if err != nil {
		return settled{}, err
	}
	pl.found[p.items[0]] = at
	return pl.measure(at, p), nil
}

func (d *draft) join(a, b pieceIndex) {
	i := joinIndex(len(d.ends))
	d.ends = append(d.ends, [2]pieceIndex{a, b})
	d.of[a] = append(d.of[a], i)
	d.of[b] = append(d.of[b], i)
}

func (d *draft) start(r *random) {
	n := len(d.of)
	side := squareRoot(n) + 1
	d.at = make([]place, n)
	for k, i := range d.walk(r) {
		row := k / side
		col := k % side
		if row%2 == 1 {
			col = side - 1 - col
		}
		d.at[i] = place{col, row}
		d.taken.set(d.at[i], i)
	}
}

func (d *draft) countCrossings() {
	m := len(d.ends)
	d.crossings, d.crossed, d.next = make([]int, m), newBitRows(m, m), newBitRows(m, m)
	d.boxes = make([]box, m)
	every := make([]joinIndex, m)
	for e := range every {
		every[e] = joinIndex(e)
	}
	d.span(every)
	d.addCrossings(every, 0, math.MaxInt)
	d.adoptCrossings(every)
}

func (d *draft) search(ctx context.Context, r *random) ([]place, error) {
	d.start(r)
	n := len(d.of)
	if n == 1 {
		return d.at, nil
	}
	steps := 200 * n
	if n <= draftLimit {
		steps = min(4000*n, 400_000, draftWork/len(d.ends))
		d.countCrossings()
	}
	var moved []joinIndex
	best, now := slices.Clone(d.at), 0
	lowest := 0
	for step := range steps {
		if step%512 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		heat := 120 * (steps - step) / steps * (steps - step) / steps
		i := pieceIndex(r.below(n))
		from := d.at[i]
		to := place{from.col + r.below(5) - 2, from.row + r.below(5) - 2}
		if near := d.of[i]; r.below(3) == 0 {
			e := d.ends[near[r.below(len(near))]]
			other := d.at[e[0]+e[1]-i]
			to = place{other.col + r.below(3) - 1, other.row + r.below(3) - 1}
		}
		if to == from {
			continue
		}
		j := d.taken.on(to)
		moved = d.movedJoins(moved, i, j)
		before := d.cost(i, j, moved, math.MaxInt)
		if d.crossings != nil {
			for _, e := range moved {
				before += crossCost * d.crossings[e]
			}
		}
		d.move(i, j, from, to)
		d.span(moved)
		limit := before + r.below(heat+1)
		after := d.cost(i, j, moved, limit)
		if d.crossings != nil {
			after = d.addCrossings(moved, after, limit)
		}
		if after > limit {
			d.move(i, j, to, from)
			d.span(moved)
			continue
		}
		if d.crossings != nil {
			d.adoptCrossings(moved)
		}
		if now += after - before; now < lowest {
			lowest = now
			copy(best, d.at)
		}
	}
	return best, nil
}

func (d *draft) movedJoins(moved []joinIndex, i, j pieceIndex) []joinIndex {
	moved = append(moved[:0], d.of[i]...)
	if j != noPiece {
		for _, e := range d.of[j] {
			if d.ends[e][0] != i && d.ends[e][1] != i {
				moved = append(moved, e)
			}
		}
	}
	return moved
}

// move moves piece i between two cells. When piece j occupies the target, the two swap cells; otherwise j
// is noPiece.
func (d *draft) move(i, j pieceIndex, from, to place) {
	d.at[i] = to
	d.taken.set(to, i)
	d.taken.set(from, j)
	if j != noPiece {
		d.at[j] = from
	}
}

// span brings the boxes of joins up to date with the places of their pieces.
func (d *draft) span(moved []joinIndex) {
	if d.boxes == nil {
		return
	}
	for _, e := range moved {
		d.boxes[e] = boxOf(d.at[d.ends[e][0]], d.at[d.ends[e][1]])
	}
}

// walk lists the items so that joined ones follow each other.
func (d *draft) walk(r *random) []pieceIndex {
	seen := make([]bool, len(d.of))
	var order []pieceIndex
	start := r.below(len(d.of))
	for k := range d.of {
		first := pieceIndex((start + k) % len(d.of))
		if seen[first] {
			continue
		}
		seen[first] = true
		order = append(order, first)
		for q := len(order) - 1; q < len(order); q++ {
			for _, e := range d.of[order[q]] {
				if j := d.ends[e][0] + d.ends[e][1] - order[q]; !seen[j] {
					seen[j] = true
					order = append(order, j)
				}
			}
		}
	}
	return order
}

// cost sums what the moved joins cost, which are those of the pieces i and j, and what the places of the two
// cost. j may be noPiece. Crossings are left out. It may stop at any sum above limit, so the parts that take the
// least work come first.
func (d *draft) cost(i, j pieceIndex, moved []joinIndex, limit int) int {
	total := 0
	for _, e := range moved {
		a, b := d.ends[e][0], d.ends[e][1]
		p, q := d.at[a], d.at[b]
		dx, dy := q.col-p.col, q.row-p.row
		total += stepCost * (abs(dx) + abs(dy))
		if dx != 0 && dy != 0 {
			total += bendCost
		}
		if dx < 0 || dy < 0 {
			total += backwardCost
		}
		for _, b := range [2]bar{d.bars[a], d.bars[b]} {
			if b == lying && dy == 0 || b == standing && dx == 0 {
				total += endCost
			}
		}
	}
	small := len(d.of) <= draftLimit
	if small {
		lo, hi := d.at[i], d.at[i]
		for _, p := range d.at {
			lo = place{min(lo.col, p.col), min(lo.row, p.row)}
			hi = place{max(hi.col, p.col), max(hi.row, p.row)}
		}
		total += extentCost * (hi.col - lo.col + 1) * (hi.row - lo.row + 1)
		if total <= limit {
			total += tooWideCost * d.room.excess(d.at, lo.col, hi.col) / d.room.gap
		}
	}
	for _, e := range moved {
		if total > limit {
			return total
		}
		total += throughCost * d.between(d.at[d.ends[e][0]], d.at[d.ends[e][1]])
	}
	if small && total <= limit {
		total += throughCost * d.joinsOver(i)
		if j != noPiece {
			total += throughCost * d.joinsOver(j)
		}
	}
	return total
}

// joinsOver counts the joins of other pieces that pass over piece i.
func (d *draft) joinsOver(i pieceIndex) int {
	n, at := 0, d.at[i]
	reach := boxOf(at, at).reach()
	for k, b := range d.boxes {
		if !b.within(reach) {
			continue
		}
		if e := d.ends[k]; e[0] != i && e[1] != i && on(at, d.at[e[0]], d.at[e[1]]) {
			n++
		}
	}
	return n
}

// addCrossings adds the cost of the crossings of the moved joins to a sum, and notes them in next. It may stop
// at any sum above limit.
func (d *draft) addCrossings(moved []joinIndex, total, limit int) int {
	for k, e := range moved {
		row := d.next.row(k)
		clear(row)
		if total > limit {
			return total
		}
		a, b := d.at[d.ends[e][0]], d.at[d.ends[e][1]]
		reach := d.boxes[e].reach()
		for other, bounds := range d.boxes {
			if !bounds.within(reach) {
				continue
			}
			ends := d.ends[other]
			if cross(a, b, d.at[ends[0]], d.at[ends[1]]) {
				if total += crossCost; total > limit {
					return total
				}
				row[other/64] |= 1 << (other % 64)
			}
		}
	}
	return total
}

// adoptCrossings makes the crossings that addCrossings noted for the moved joins the current ones.
func (d *draft) adoptCrossings(moved []joinIndex) {
	for k, e := range moved {
		now := d.crossed.row(int(e))
		for w, next := range d.next.row(k) {
			for changed := now[w] ^ next; changed != 0; changed &= changed - 1 {
				other := w*64 + bits.TrailingZeros64(changed)
				by := 1
				if now[w]&(changed&-changed) != 0 {
					by = -1
				}
				d.crossings[e] += by
				d.crossings[other] += by
				d.crossed.row(other)[e/64] ^= 1 << (e % 64)
			}
			now[w] = next
		}
	}
}

// between counts the items that a straight line would pass through.
func (d *draft) between(p, q place) int {
	n := 0
	steps := divisor(abs(q.col-p.col), abs(q.row-p.row))
	for k := 1; k < steps; k++ {
		if d.taken.on(place{p.col + (q.col-p.col)/steps*k, p.row + (q.row-p.row)/steps*k}) != noPiece {
			n++
		}
	}
	return n
}

func divisor(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func on(at, p, q place) bool {
	return min(p.col, q.col) <= at.col && at.col <= max(p.col, q.col) &&
		min(p.row, q.row) <= at.row && at.row <= max(p.row, q.row) && turn(p, q, at) == 0
}

// Strictly opposite sides exclude shared endpoints and collinear joins.
func cross(a, b, c, d place) bool {
	opposite := func(u, v int) bool { return min(u, v) < 0 && max(u, v) > 0 }
	return opposite(turn(a, b, c), turn(a, b, d)) && opposite(turn(c, d, a), turn(c, d, b))
}

func turn(a, b, c place) int {
	return (b.col-a.col)*(c.row-a.row) - (b.row-a.row)*(c.col-a.col)
}

// columnGap is the least distance between two columns.
func (pl *placer) columnGap() int { return pl.p.Gap.Width + int(pl.attempt.Spread)*pl.grid.X }

// measure gives each column the width of its widest item and each row the height of its highest.
func (pl *placer) measure(at []place, p part) settled {
	xs, ys := distinct(at, func(p place) int { return p.col }), distinct(at, func(p place) int { return p.row })
	left, right := make([]int, len(xs)), make([]int, len(xs))
	above, below := make([]int, len(ys)), make([]int, len(ys))
	for i, item := range p.items {
		c, r := slices.Index(xs, at[i].col), slices.Index(ys, at[i].row)
		s := pl.size[item]
		portX, portY := graph.Port(s.Width, pl.grid.X), graph.Port(s.Height, pl.grid.Y)
		left[c], right[c] = max(left[c], portX), max(right[c], s.Width-portX)
		above[r], below[r] = max(above[r], portY), max(below[r], s.Height-portY)
	}
	for _, l := range pl.p.Links {
		if i := slices.Index(p.items, l.From); i >= 0 && l.From == l.To {
			c, s := slices.Index(xs, at[i].col), pl.size[l.From]
			right[c] = max(right[c], s.Width-graph.Port(s.Width, pl.grid.X)+4*pl.grid.X+textRoom(l.Labels).Width)
		}
	}
	gapX, gapY := make([]int, len(xs)), make([]int, len(ys))
	for c := range gapX {
		gapX[c] = pl.columnGap()
	}
	for r := range gapY {
		gapY[r] = pl.p.Gap.Height + int(pl.attempt.Spread)*pl.grid.Y
	}
	beside := pl.textsBeside(p.links)
	for _, l := range p.links {
		link := pl.p.Links[l.id]
		need := textRoom(link.Labels)
		a, b := at[slices.Index(p.items, l.a)], at[slices.Index(p.items, l.b)]
		switch a.row {
		case b.row:
			c, r := slices.Index(xs, min(a.col, b.col)), slices.Index(ys, a.row)
			gapX[c] = max(gapX[c], need.Width+lineRoom(link, pl.p.Gap.Width)+pl.grid.X)
			side := beside.room(l, need.Height, pl.grid.Y)
			above[r], below[r] = max(above[r], side), max(below[r], side)
		default:
			r := slices.Index(ys, min(a.row, b.row))
			gapY[r] = max(gapY[r], need.Height+lineRoom(link, pl.p.Gap.Height)+pl.grid.Y)
			if a.col == b.col {
				c := slices.Index(xs, a.col)
				side := beside.room(l, need.Width, pl.grid.X)
				left[c], right[c] = max(left[c], side), max(right[c], side)
			}
		}
	}
	middleX, middleY := settleLines(left, right, gapX, pl.grid.X), settleLines(above, below, gapY, pl.grid.Y)
	spots := make([]spot, len(p.items))
	for i, item := range p.items {
		c, r := slices.Index(xs, at[i].col), slices.Index(ys, at[i].row)
		s := pl.size[item]
		spots[i] = spot{
			item: item,
			c:    across(middleX[c] - graph.Port(s.Width, pl.grid.X)),
			a:    along(middleY[r] - graph.Port(s.Height, pl.grid.Y)),
		}
	}
	return settled{
		spots:  spots,
		width:  across(middleX[len(xs)-1] + right[len(xs)-1]),
		length: along(middleY[len(ys)-1] + below[len(ys)-1]),
	}
}

func distinct(at []place, of func(place) int) []int {
	var used []int
	for _, p := range at {
		used = append(used, of(p))
	}
	slices.Sort(used)
	return slices.Compact(used)
}

func settleLines(before, after, gap []int, pitch int) []int {
	middle := make([]int, len(before))
	at := 0
	for i := range middle {
		middle[i] = graph.RoundUp(at+before[i], pitch)
		at = middle[i] + after[i] + gap[i]
	}
	return middle
}
