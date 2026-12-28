package place

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/limit"
)

type (
	vertexIndex int
	rankIndex   int
	slot        int
)

// maxCrossed bounds the vertices that long links add to a layering.
const maxCrossed = 400_000

// onlyLink marks a vertex that stands for a link crossing a layer, and not for an item.
const onlyLink = graph.NoItem

// vertex is an item in its layer, or the place where a longer link passes a layer.
type vertex struct {
	feedback      bool            // placeholder for a link turned to assign ranks
	item          graph.ItemIndex // onlyLink where a link crosses the layer
	rank          rankIndex
	before, after across  // room on both sides of the line through its middle
	at            across  // position of that line
	pull          *across // where the ends outside the group stand
	up, down      []vertexIndex
	branches      [2][]vertexIndex // the two before it and the two after it whose middle it takes, nil for a side without
}

type layering struct {
	positions []across
	room      []along // for texts between a rank and the next
	thick     []along // of the rank itself
	f         frame
	v         []vertex
	layers    [][]vertexIndex // by rank, then by slot
}

// inLayers places one part in layers: ranks, then an order with few crossings, then positions
// that make links straight (Gansner et al., 1993).
func (pl *placer) inLayers(f frame, p part, towards pull) (settled, error) {
	index := make(map[graph.ItemIndex]vertexIndex, len(p.items))
	for i, item := range p.items {
		index[item] = vertexIndex(i)
	}
	arcs := make([]arc, 0, len(p.links))
	for _, l := range p.links {
		arcs = append(arcs, arc{index[l.a], index[l.b], l.id})
	}
	turned := turnCycles(len(p.items), arcs)
	ranks := rank(len(p.items), arcs)
	crossed := 0
	for _, a := range arcs {
		crossed += int(ranks[a.b]-ranks[a.a]) - 1
	}
	if err := limit.Check(diagram.Layers, crossed, maxCrossed); err != nil {
		return settled{}, err
	}

	last := slices.Max(ranks)
	ly := &layering{
		f: f, v: make([]vertex, 0, len(p.items)+crossed),
		layers: make([][]vertexIndex, last+1),
		room:   make([]along, last+1), thick: make([]along, last+1),
	}
	ly.addItems(p.items, ranks, pl.size, towards)
	ly.reserveLoops(pl.p.Links, index)
	// In a single chain a returning link needs room beside the chain, but its
	// intermediate vertices must not pull the steps out of line.
	chain := f.pitchAcross > 1 && int(last)+1 == len(p.items) && !slices.ContainsFunc(p.items, func(i graph.ItemIndex) bool {
		return pl.p.Items[i].Kind != graph.Leaf
	})
	for i, a := range arcs {
		if err := pl.ctx.Err(); err != nil {
			return settled{}, err
		}
		ly.addArc(a, pl.p.Links[a.id], chain && turned[i])
	}
	ly.reserveShortLabels(arcs, pl.p.Links, pl.textsBeside(p.links))
	if err := ly.order(pl.ctx, pl.attempt.Seed); err != nil {
		return settled{}, err
	}
	ly.straighten(pl.attempt.Spread, pl.size, pl.even)
	return ly.placement(pl.size, pl.attempt.Spread, len(p.items)), nil
}

func (ly *layering) addItems(items []graph.ItemIndex, ranks []rankIndex, sizes []graph.Size, towards pull) {
	f := ly.f
	for i, item := range items {
		_, width := f.split(sizes[item])
		port := graph.Port(width, f.pitchAcross)
		v := vertex{item: item, rank: ranks[i], before: port, after: width - port}
		if at, ok := towards[item]; ok {
			_, c := f.split(graph.Size{Width: at.X, Height: at.Y})
			v.pull = &c
		}
		ly.v = append(ly.v, v)
	}
}

func (ly *layering) reserveLoops(links []graph.Link, index map[graph.ItemIndex]vertexIndex) {
	f := ly.f
	for _, l := range links {
		if l.From == l.To {
			if i, ok := index[l.From]; ok {
				length, width := f.split(textRoom(l.Labels))
				ly.v[i].after += 4*f.pitchAcross + width
				ly.thick[ly.v[i].rank] = max(ly.thick[ly.v[i].rank], length)
			}
		}
	}
}

func (ly *layering) addArc(a arc, link graph.Link, feedback bool) {
	f := ly.f
	length, width := f.split(textRoom(link.Labels))
	length += along(lineRoom(link, int(f.gapAlong)))
	half := across(0)
	if len(link.Labels) > 0 {
		half = width/2 + f.pitchAcross
	}
	prev := a.a
	first, end := ly.v[a.a].rank, ly.v[a.b].rank
	for r := first + 1; r < end; r++ {
		v := vertex{item: onlyLink, rank: r, feedback: feedback}
		if r == (first+end+1)/2 {
			v.before, v.after = half, half
			ly.thick[r] = max(ly.thick[r], length)
		}
		ly.v = append(ly.v, v)
		id := vertexIndex(len(ly.v) - 1)
		ly.join(prev, id)
		prev = id
	}
	ly.join(prev, a.b)
	if end == first+1 {
		ly.room[first] = max(ly.room[first], length)
	}
}

func (ly *layering) reserveShortLabels(arcs []arc, links []graph.Link, beside textsBeside) {
	degree := func(i vertexIndex) int { return len(ly.v[i].up) + len(ly.v[i].down) }
	// The text of a short link gets its room from the end with fewer links.
	for _, a := range arcs {
		if ly.v[a.b].rank != ly.v[a.a].rank+1 || len(links[a.id].Labels) == 0 {
			continue
		}
		_, width := ly.f.split(textRoom(links[a.id].Labels))
		half := across(beside.room(link{ly.v[a.a].item, ly.v[a.b].item, a.id}, int(width), int(ly.f.pitchAcross)))
		v := &ly.v[a.b]
		if degree(a.b) > degree(a.a) {
			v = &ly.v[a.a]
		}
		v.before, v.after = max(v.before, half), max(v.after, half)
	}
}

func (ly *layering) placement(sizes []graph.Size, spread Steps, count int) settled {
	f := ly.f
	low, high := across(math.MaxInt), across(math.MinInt)
	for _, v := range ly.v {
		low, high = min(low, v.at-v.before), max(high, v.at+v.after)
		if v.item != onlyLink {
			length, _ := f.split(sizes[v.item])
			ly.thick[v.rank] = max(ly.thick[v.rank], length)
		}
	}
	low = floorTo(low, f.pitchAcross)
	spots := make([]spot, 0, count)
	at := along(0)
	for r, layer := range ly.layers {
		for _, i := range layer {
			v := ly.v[i]
			if v.item == onlyLink {
				continue
			}
			length, width := f.split(sizes[v.item])
			middle := graph.Port(ly.thick[r], f.pitchAlong) - graph.Port(length, f.pitchAlong)
			spots = append(spots, spot{v.item, at + middle, v.at - graph.Port(width, f.pitchAcross) - low})
		}
		if r+1 < len(ly.layers) {
			gap := max(f.gapAlong, ly.room[r]+f.pitchAlong, along(ly.tracks(rankIndex(r))+3)*f.pitchAlong)
			at = graph.RoundUp(at+ly.thick[r]+gap+along(spread)*f.pitchAlong, f.pitchAlong)
		}
	}
	return settled{spots: spots, width: high - low}
}

// textsBeside counts the links with a text between each two items. Two lines that run side by side have
// their texts on the outer sides, and a single line has its text over it.
type textsBeside map[[2]graph.ItemIndex]int

func (pl *placer) textsBeside(links []link) textsBeside {
	count := textsBeside{}
	for _, l := range links {
		if len(pl.p.Links[l.id].Labels) > 0 {
			count[l.pair()]++
		}
	}
	return count
}

func (l link) pair() [2]graph.ItemIndex { return [2]graph.ItemIndex{min(l.a, l.b), max(l.a, l.b)} }

// room returns the space that a text of the given width needs on each side of its line.
func (t textsBeside) room(l link, width, pitch int) int {
	switch t[l.pair()] {
	case 0:
		return 0
	case 1:
		return width/2 + pitch
	}
	return width + 2*pitch
}

func textRoom(tags []graph.Tag) graph.Size {
	var s graph.Size
	for _, t := range tags {
		s.Width, s.Height = s.Width+t.Size.Width, s.Height+t.Size.Height
	}
	return s
}

// lineRoom returns the length that a link needs besides its texts: its signs, and enough line on both sides
// of a text to show the stroke.
func lineRoom(l graph.Link, gap int) int {
	signs := l.TailSize.Height + l.HeadSize.Height
	if len(l.Labels) == 0 {
		return signs
	}
	return signs + 2*(gap*3/4)
}

func (ly *layering) join(a, b vertexIndex) {
	ly.v[a].down = append(ly.v[a].down, b)
	ly.v[b].up = append(ly.v[b].up, a)
}

type arcIndex int

// arc is a link between the items of a part, turned so that it follows the ranks.
type arc struct {
	a, b vertexIndex
	id   graph.LinkIndex
}

// turnCycles reverses the links closing a cycle for ranking and marks them for alignment.
func turnCycles(n int, arcs []arc) []bool {
	next := make([][]arcIndex, n)
	fed := make([]bool, n)
	for i, a := range arcs {
		next[a.a] = append(next[a.a], arcIndex(i))
		fed[a.b] = true
	}
	const (
		unseen = iota
		open
		done
	)
	state := make([]int, n)
	turned := make([]bool, len(arcs))
	var visit func(i vertexIndex)
	visit = func(i vertexIndex) {
		state[i] = open
		for _, e := range next[i] {
			switch state[arcs[e].b] {
			case unseen:
				visit(arcs[e].b)
			case open:
				turned[e] = true
			}
		}
		state[i] = done
	}
	for _, start := range []bool{false, true} {
		for i := range n {
			if fed[i] == start && state[i] == unseen {
				visit(vertexIndex(i))
			}
		}
	}
	for i := range arcs {
		if turned[i] {
			arcs[i].a, arcs[i].b = arcs[i].b, arcs[i].a
		}
	}
	return turned
}

// rank gives the longest-path ranks and then moves items to shorten links.
func rank(n int, arcs []arc) []rankIndex {
	ranks := make([]rankIndex, n)
	out, in := make([][]vertexIndex, n), make([][]vertexIndex, n)
	missing := make([]int, n)
	for _, a := range arcs {
		out[a.a] = append(out[a.a], a.b)
		in[a.b] = append(in[a.b], a.a)
		missing[a.b]++
	}
	var order []vertexIndex
	for i := range n {
		if missing[i] == 0 {
			order = append(order, vertexIndex(i))
		}
	}
	for k := 0; k < len(order); k++ {
		for _, b := range out[order[k]] {
			ranks[b] = max(ranks[b], ranks[order[k]]+1)
			if missing[b]--; missing[b] == 0 {
				order = append(order, b)
			}
		}
	}
	for range 8 {
		moved := false
		for _, i := range slices.Backward(order) {
			if len(out[i]) <= len(in[i]) {
				continue
			}
			nearest := ranks[out[i][0]]
			for _, b := range out[i] {
				nearest = min(nearest, ranks[b])
			}
			if nearest-1 > ranks[i] {
				ranks[i] = nearest - 1
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	lowest := slices.Min(ranks)
	for i := range ranks {
		ranks[i] -= lowest
	}
	return ranks
}

// order looks for few crossings with sweeps over the layers, from several first orders.
func (ly *layering) order(ctx context.Context, seed uint64) error {
	r := random{seed*1_000_003 + 17}
	tries, sweeps := 6, 12
	if len(ly.v) > 400 {
		tries, sweeps = 2, 6
	}
	var best [][]vertexIndex
	fewest := 0
	position := make([]slot, len(ly.v))
	for try := range tries {
		if err := ctx.Err(); err != nil {
			return err
		}
		ly.firstOrder(&r, try)
		for sweep := 0; sweep <= sweeps; sweep++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			for _, layer := range ly.layers {
				for k, i := range layer {
					position[i] = slot(k)
				}
			}
			if sweep%2 == 1 {
				ly.swap(position)
			}
			count := 0
			for _, layer := range ly.layers {
				count += ly.crossings(layer, position)
			}
			if best == nil || count < fewest {
				fewest = count
				best = make([][]vertexIndex, len(ly.layers))
				for k, layer := range ly.layers {
					best[k] = slices.Clone(layer)
				}
			}
			if fewest == 0 {
				ly.layers = best
				return nil
			}
			ly.sweep(position, sweepOrder[sweep%2])
		}
	}
	ly.layers = best
	return nil
}

// firstOrder follows the links from a random item, or on the first try from the first one.
func (ly *layering) firstOrder(r *random, try int) {
	for k := range ly.layers {
		ly.layers[k] = nil
	}
	seen := make([]bool, len(ly.v))
	starts := make([]vertexIndex, 0, len(ly.v))
	for i := range ly.v {
		starts = append(starts, vertexIndex(i))
	}
	if try > 0 {
		shuffle(r, starts)
	}
	byRank := make([][]vertexIndex, len(ly.layers))
	for _, i := range starts {
		byRank[ly.v[i].rank] = append(byRank[ly.v[i].rank], i)
	}
	var walk func(i vertexIndex)
	walk = func(i vertexIndex) {
		seen[i] = true
		ly.layers[ly.v[i].rank] = append(ly.layers[ly.v[i].rank], i)
		for _, side := range [][]vertexIndex{ly.v[i].down, ly.v[i].up} {
			for _, j := range side {
				if !seen[j] {
					walk(j)
				}
			}
		}
	}
	for _, layer := range byRank {
		for _, i := range layer {
			if !seen[i] {
				walk(i)
			}
		}
	}
	if try%2 == 1 {
		return
	}
	for _, layer := range ly.layers {
		sortPulled(layer, func(i vertexIndex) (across, bool) {
			if ly.v[i].pull == nil {
				return 0, false
			}
			return *ly.v[i].pull, true
		})
	}
}

type sweepDirection int

const (
	downwards sweepDirection = iota
	upwards
)

var sweepOrder = [2]sweepDirection{downwards, upwards}

// sweep orders each layer by the mean position of the neighbours in the layer before it.
func (ly *layering) sweep(position []slot, dir sweepDirection) {
	for k := range ly.layers {
		if dir == upwards {
			k = len(ly.layers) - 1 - k
		}
		layer := ly.layers[k]
		weight := make(map[vertexIndex]int, len(layer))
		for here, i := range layer {
			near := ly.v[i].up
			if dir == upwards {
				near = ly.v[i].down
			}
			weight[i] = here * 1024
			if len(near) > 0 {
				sum := 0
				for _, j := range near {
					sum += int(position[j])
				}
				weight[i] = sum * 1024 / len(near)
			}
		}
		slices.SortStableFunc(layer, func(a, b vertexIndex) int { return cmp.Compare(weight[a], weight[b]) })
		for here, i := range layer {
			position[i] = slot(here)
		}
	}
}

// swap exchanges neighbours in a layer while that removes crossings.
func (ly *layering) swap(position []slot) {
	pairs := func(a, b []vertexIndex) int {
		n := 0
		for _, x := range a {
			for _, y := range b {
				if position[x] > position[y] {
					n++
				}
			}
		}
		return n
	}
	for range 6 {
		better := false
		for _, layer := range ly.layers {
			for k := 1; k < len(layer); k++ {
				a, b := &ly.v[layer[k-1]], &ly.v[layer[k]]
				if len(a.up)*len(b.up)+len(a.down)*len(b.down) > 4000 {
					continue
				}
				now := pairs(a.up, b.up) + pairs(a.down, b.down)
				then := pairs(b.up, a.up) + pairs(b.down, a.down)
				if then < now {
					layer[k-1], layer[k] = layer[k], layer[k-1]
					position[layer[k-1]], position[layer[k]] = slot(k-1), slot(k)
					better = true
				}
			}
		}
		if !better {
			return
		}
	}
}

// crossings counts those between a layer and the next, with a Fenwick tree.
func (ly *layering) crossings(layer []vertexIndex, position []slot) int {
	width := slot(0)
	for _, i := range layer {
		for _, j := range ly.v[i].down {
			width = max(width, position[j]+1)
		}
	}
	tree := make([]int, width+1)
	seen, total := 0, 0
	var ends []slot
	for _, i := range layer {
		ends = ends[:0]
		for _, j := range ly.v[i].down {
			ends = append(ends, position[j])
		}
		for _, e := range ends {
			below := 0
			for k := e + 1; k > 0; k -= k & -k {
				below += tree[k]
			}
			total += seen - below
		}
		for _, e := range ends {
			for k := e + 1; k <= width; k += k & -k {
				tree[k]++
			}
			seen++
		}
	}
	return total
}

func (ly *layering) apart(a, b vertexIndex, spread Steps) across {
	va, vb := ly.v[a], ly.v[b]
	gap := ly.f.gapAcross + across(spread)*ly.f.pitchAcross
	if va.item == onlyLink || vb.item == onlyLink {
		gap = max(2*ly.f.pitchAcross, gap/2)
	}
	return va.after + gap + vb.before
}

// straighten moves the vertices of each layer towards the middle of their neighbours, and keeps the
// order and the distances. Pooling neighbours that push each other gives the least squares.
func (ly *layering) straighten(spread Steps, sizes []graph.Size, even []bool) {
	for i := range ly.v {
		ly.v[i].branches = ly.branches(&ly.v[i])
	}
	for _, layer := range ly.layers {
		at := across(0)
		for k, i := range layer {
			if k > 0 {
				at += ly.apart(layer[k-1], i, spread)
			}
			ly.v[i].at = at
		}
	}
	rounds := 16
	if len(ly.v) > 2000 {
		rounds = 6
	}
	for round := range rounds {
		for k := range ly.layers {
			if round%2 == 1 {
				k = len(ly.layers) - 1 - k
			}
			ly.settle(ly.layers[k], spread, round)
		}
	}
	for i := range ly.v {
		ly.v[i].at = floorTo(ly.v[i].at, ly.f.pitchAcross)
	}
	for _, layer := range ly.layers {
		for k := 1; k < len(layer); k++ {
			a, b := layer[k-1], layer[k]
			least := graph.RoundUp(ly.apart(a, b, spread), ly.f.pitchAcross)
			ly.v[b].at = max(ly.v[b].at, ly.v[a].at+least)
		}
	}
	for range 4 {
		for _, layer := range ly.layers {
			ly.align(layer, spread, downwards, sizes)
		}
		for _, layer := range slices.Backward(ly.layers) {
			ly.align(layer, spread, upwards, sizes)
		}
	}
	ly.balanceBranches(sizes, even)
}

func (ly *layering) balanceBranches(sizes []graph.Size, even []bool) {
	for i := range ly.v {
		if v := &ly.v[i]; v.item != onlyLink && v.branched() {
			even[v.item] = true
			// When a neighbour limits the parent, its two terminal children
			// can still move together if they own the whole last layer.
			lastPair := int(v.rank)+2 == len(ly.layers) && len(ly.layers[v.rank+1]) == 2
			if pair := v.branches[1]; pair != nil && v.branches[0] == nil && lastPair && ly.f.pitchAcross > 1 {
				shift := v.at - ly.branchCentre(v, sizes)
				for _, j := range pair {
					ly.v[j].at += shift
				}
			}
			for _, j := range slices.Concat(v.branches[:]...) {
				even[ly.v[j].item] = true
			}
		}
	}
}

func (v *vertex) branched() bool { return v.branches[0] != nil || v.branches[1] != nil }

// If the two nearest grid lines are equally symmetric, prefer equal whitespace
// between the parent axis and the facing edges of the two children.
func (ly *layering) branchCentre(v *vertex, sizes []graph.Size) across {
	pitch := ly.f.pitchAcross
	if pitch == 1 || v.branches[0] != nil && v.branches[1] != nil {
		return floorTo(ly.middle(v.branches[:]...), pitch)
	}
	pair := v.branches[0]
	if pair == nil {
		pair = v.branches[1]
	}
	a, b := ly.v[pair[0]], ly.v[pair[1]]
	if a.at > b.at {
		a, b = b, a
	}
	left := floorTo(floorDiv(a.at+b.at, 2), pitch)
	if a.at+b.at == 2*left+pitch {
		_, w := ly.f.split(sizes[a.item])
		_, other := ly.f.split(sizes[b.item])
		if w > other {
			return left + pitch
		}
	}
	return left
}

// align moves a vertex onto the line of a neighbour when that makes its links shorter or straighter, within
// the room that its layer leaves. When nothing is lost, it follows the layer before it in the direction of the
// pass, so that a chain moves as a whole. A vertex with branches moves as close to their middle as it can,
// and its branches do not follow it.
func (ly *layering) align(layer []vertexIndex, spread Steps, dir sweepDirection, sizes []graph.Size) {
	for k, i := range layer {
		low, high := across(math.MinInt), across(math.MaxInt)
		if k > 0 {
			low = ly.v[layer[k-1]].at + graph.RoundUp(ly.apart(layer[k-1], i, spread), ly.f.pitchAcross)
		}
		if k+1 < len(layer) {
			high = ly.v[layer[k+1]].at - graph.RoundUp(ly.apart(i, layer[k+1], spread), ly.f.pitchAcross)
		}
		if v := &ly.v[i]; v.branched() {
			v.at = min(high, max(low, ly.branchCentre(v, sizes)))
			continue
		}
		if len(ly.v[i].up)+len(ly.v[i].down) > 64 {
			continue
		}
		near := slices.DeleteFunc(slices.Concat(ly.v[i].up, ly.v[i].down), func(j vertexIndex) bool {
			return ly.v[i].item != onlyLink && ly.v[j].feedback || slices.ContainsFunc(ly.v[j].branches[:], func(pair []vertexIndex) bool { return slices.Contains(pair, i) })
		})
		least := ly.bendCost(near, ly.v[i].at)
		before := ly.v[i].up
		if dir == upwards {
			before = ly.v[i].down
		}
		for _, j := range near {
			at := ly.v[j].at
			if at < low || at > high {
				continue
			}
			if b := ly.bendCost(near, at); b < least || b == least && slices.Contains(before, j) {
				ly.v[i].at, least = at, b
			}
		}
	}
}

func (ly *layering) bendCost(near []vertexIndex, at across) across {
	total := across(0)
	for _, j := range near {
		if d := max(ly.v[j].at-at, at-ly.v[j].at); d > 0 {
			total += d + 2*ly.f.pitchAcross
		}
	}
	return total
}

func (ly *layering) settle(layer []vertexIndex, spread Steps, round int) {
	type pool struct {
		sum, weight across
		n           int
	}
	var pools []pool
	shift := make([]across, len(layer))
	for k, i := range layer {
		if k > 0 {
			shift[k] = shift[k-1] + graph.RoundUp(ly.apart(layer[k-1], i, spread), ly.f.pitchAcross)
		}
		want, weight := ly.wish(i, round)
		pools = append(pools, pool{(want - shift[k]) * weight, weight, 1})
		for len(pools) > 1 {
			a, b := pools[len(pools)-2], pools[len(pools)-1]
			if a.sum*b.weight <= b.sum*a.weight {
				break
			}
			pools = append(pools[:len(pools)-2], pool{a.sum + b.sum, a.weight + b.weight, a.n + b.n})
		}
	}
	k := 0
	for _, p := range pools {
		at := floorDiv(p.sum, p.weight)
		for range p.n {
			ly.v[layer[k]].at = at + shift[k]
			k++
		}
	}
}

// wish is where a vertex wants to stand, and how strongly. A long link should be straight above all.
func (ly *layering) wish(i vertexIndex, round int) (at, weight across) {
	v := &ly.v[i]
	near := [][]vertexIndex{v.up, v.down}
	if round < 4 {
		near = near[round%2 : round%2+1]
	} else if v.branched() {
		near = v.branches[:]
	}
	ends := 0
	weight = 1
	for _, side := range near {
		ends += len(side)
		for _, j := range side {
			if v.item == onlyLink && ly.v[j].item == onlyLink {
				weight = 8
			}
		}
	}
	if ends == 0 {
		return v.at, 1
	}
	return ly.middle(near...), weight * across(min(ends, 4))
}

// middle returns the median of where the vertices of some lists stand.
func (ly *layering) middle(lists ...[]vertexIndex) across {
	ends := ly.positions[:0]
	for _, list := range lists {
		for _, j := range list {
			ends = append(ends, ly.v[j].at)
		}
	}
	ly.positions = ends
	if len(ends) > 2 {
		slices.Sort(ends)
	}
	mid := len(ends) / 2
	if len(ends)%2 == 0 {
		return floorDiv(ends[mid-1]+ends[mid], 2)
	}
	return ends[mid]
}

// branches returns the two boxes before v and the two after it, each pair only when one link joins v to each of them
// and nothing else is on that side of them. A box in the middle of its branches shows that they are equals. A link that
// passes the layer is no equal of a box.
func (ly *layering) branches(v *vertex) [2][]vertexIndex {
	pair := func(near []vertexIndex, linksBack func(vertexIndex) int) []vertexIndex {
		alone := func(j vertexIndex) bool { return ly.v[j].item != onlyLink && linksBack(j) == 1 }
		if len(near) != 2 || !alone(near[0]) || !alone(near[1]) {
			return nil
		}
		return near
	}
	return [2][]vertexIndex{
		pair(v.up, func(j vertexIndex) int { return len(ly.v[j].down) }),
		pair(v.down, func(j vertexIndex) int { return len(ly.v[j].up) }),
	}
}

// tracks counts the lines across the flow that must stand beside each other after rank r.
func (ly *layering) tracks(r rankIndex) int {
	type span struct{ lo, hi across }
	var spans []span
	for _, i := range ly.layers[r] {
		v := ly.v[i]
		for _, j := range v.down {
			if w := ly.v[j]; w.at != v.at {
				spans = append(spans, span{min(v.at, w.at), max(v.at, w.at)})
			}
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Or(cmp.Compare(a.lo, b.lo), cmp.Compare(a.hi, b.hi)) })
	var tracks []across
	for _, s := range spans {
		free := slices.IndexFunc(tracks, func(end across) bool { return end <= s.lo })
		if free < 0 {
			tracks = append(tracks, s.hi)
		} else {
			tracks[free] = s.hi
		}
	}
	return len(tracks)
}

func floorDiv[L ~int](a, b L) L {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

func floorTo[L ~int](v, step L) L { return floorDiv(v, step) * step }
