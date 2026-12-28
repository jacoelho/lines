package swimlane

import (
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/tracks"
)

// plan gives each item its ranks along the process and its slots across it. The lanes share the ranks, and each has
// slots of its own. An empty container takes one of each, like a leaf.
type plan struct {
	p        *graph.Problem
	children [][]graph.ItemIndex // by item
	rank     []int               // by item, of leaves and empty containers
	along    []tracks.Span
	across   []tracks.Span
	slots    int
	last     int // rank
}

func place(p *graph.Problem, sizes []graph.Size, sideLabels bool) []graph.Rect {
	count := len(p.Items)
	l := plan{p: p, children: make([][]graph.ItemIndex, count), along: make([]tracks.Span, count), across: make([]tracks.Span, count)}
	var lanes, loose []graph.ItemIndex
	for i, it := range p.Items {
		switch {
		case it.Parent != graph.NoItem:
			l.children[it.Parent] = append(l.children[it.Parent], graph.ItemIndex(i))
		case it.Kind == graph.Container:
			lanes = append(lanes, graph.ItemIndex(i))
		default:
			loose = append(loose, graph.ItemIndex(i))
		}
	}
	l.rankItems()
	for _, lane := range lanes {
		l.fill(lane)
		l.along[lane] = tracks.Span{Last: l.last}
	}
	l.line(loose)
	if p.Direction == diagram.Up || p.Direction == diagram.Left {
		for i, s := range l.along {
			l.along[i] = tracks.Span{First: l.last - s.Last, Last: l.last - s.First}
		}
	}
	return l.rects(sizes, lanes, sideLabels)
}

// stand returns the item in whose place a link to a container ends: the first leaf in it.
func (l *plan) stand(i graph.ItemIndex) graph.ItemIndex {
	for len(l.children[i]) > 0 {
		i = l.children[i][0]
	}
	return i
}

// rankItems ranks the items by the longest way to them, then brings independent inputs up to
// the first step that uses them. Links that close a cycle do not count.
func (l *plan) rankItems() {
	count := len(l.p.Items)
	next, entered := make([][]graph.ItemIndex, count), make([]bool, count)
	for _, k := range l.p.Links {
		if from, to := l.stand(k.From), l.stand(k.To); from != to && !l.p.Ancestor(k.From, k.To) && !l.p.Ancestor(k.To, k.From) {
			next[from] = append(next[from], to)
			entered[to] = true
		}
	}
	type state int
	const (
		unseen state = iota
		open
		done
	)
	states := make([]state, count)
	closing := map[[2]graph.ItemIndex]bool{}
	var order []graph.ItemIndex // each item after those that it leads to
	var visit func(i graph.ItemIndex)
	visit = func(i graph.ItemIndex) {
		states[i] = open
		for _, to := range next[i] {
			switch states[to] {
			case open:
				closing[[2]graph.ItemIndex{i, to}] = true
			case unseen:
				visit(to)
			}
		}
		states[i] = done
		order = append(order, i)
	}
	for _, sources := range []bool{true, false} {
		for i := range states {
			if states[i] == unseen && entered[i] != sources {
				visit(graph.ItemIndex(i))
			}
		}
	}
	l.rank = make([]int, count)
	for _, i := range slices.Backward(order) {
		for _, to := range next[i] {
			if !closing[[2]graph.ItemIndex{i, to}] {
				l.rank[to] = max(l.rank[to], l.rank[i]+1)
				l.last = max(l.last, l.rank[to])
			}
		}
	}
	for i, uses := range next {
		if entered[i] || len(uses) == 0 {
			continue
		}
		first := l.rank[uses[0]]
		for _, to := range uses[1:] {
			first = min(first, l.rank[to])
		}
		l.rank[i] = first - 1
	}
}

// fill gives a container the next slots. The leaves in it come first, and each container in it has slots of its own.
func (l *plan) fill(container graph.ItemIndex) {
	first := l.slots
	var leaves []graph.ItemIndex
	for _, i := range l.children[container] {
		if l.p.Items[i].Kind == graph.Leaf {
			leaves = append(leaves, i)
		}
	}
	l.line(leaves)
	for _, i := range l.children[container] {
		if l.p.Items[i].Kind != graph.Leaf {
			l.fill(i)
		}
	}
	if len(l.children[container]) == 0 {
		l.line([]graph.ItemIndex{container})
		return
	}
	span := l.along[l.children[container][0]]
	for _, i := range l.children[container] {
		span.First, span.Last = min(span.First, l.along[i].First), max(span.Last, l.along[i].Last)
	}
	l.along[container], l.across[container] = span, tracks.Span{First: first, Last: l.slots - 1}
}

// line gives items the next slots, where those of one rank stand beside each other.
func (l *plan) line(items []graph.ItemIndex) {
	taken, first := map[int]int{}, l.slots
	for _, i := range items {
		rank := l.rank[i]
		slot := first + taken[rank]
		taken[rank]++
		l.along[i], l.across[i] = tracks.Span{First: rank, Last: rank}, tracks.Span{First: slot, Last: slot}
		l.slots = max(l.slots, slot+1)
	}
}

func (l *plan) rects(sizes []graph.Size, lanes []graph.ItemIndex, sideLabels bool) []graph.Rect {
	p, grid := l.p, graph.Grid(l.p.Gap)
	across, down := l.across, l.along
	if sideways(p.Direction) {
		across, down = down, across
	}
	l.leaveForLoops()
	tracks.Frame(p, across, down)
	strip := 0
	if sideLabels {
		for _, lane := range lanes {
			h := p.Items[lane].Heading
			strip = max(strip, stripWidth(h.Width, grid.X))
			down[lane].Lead -= graph.RoundUp(h.Height, grid.Y)
		}
	}
	var ends tracks.Span
	for _, lane := range lanes {
		ends.Lead, ends.Trail = max(ends.Lead, l.along[lane].Lead), max(ends.Trail, l.along[lane].Trail)
	}
	for _, lane := range lanes {
		l.along[lane].Lead, l.along[lane].Trail = ends.Lead+strip, ends.Trail
	}
	passing := l.passing()
	step := grid.X
	if sideways(p.Direction) {
		step = grid.Y
	}
	for _, lane := range lanes {
		l.across[lane].Trail += max(0, passing[l.across[lane].Last+1]-1) * step
	}
	columns, rows := tracks.Of(across, p.Gap.Width), tracks.Of(down, p.Gap.Height)
	for i, it := range p.Items {
		if it.Kind == graph.Leaf {
			columns[across[i].First].Widen(sizes[i].Width)
			rows[down[i].First].Widen(sizes[i].Height)
		}
	}
	slots := columns
	if sideways(p.Direction) {
		slots = rows
	}
	for i := range slots {
		slots[i].Gap += max(0, passing[i]-1) * step
	}
	for _, lane := range lanes {
		first := &slots[l.across[lane].First]
		first.Gap = 0
		if step == 1 { // in cells, two lanes share the border between them
			first.Gap = -1
		}
	}
	l.leaveForLinks(columns, rows)
	for i, it := range slices.Backward(p.Items) {
		if sideLabels && it.Open {
			tracks.WidenFor(rows, down[i], it.Heading.Height+2*grid.Y, grid.Y)
		} else if it.Kind == graph.Container {
			tracks.WidenFor(columns, across[i], it.Heading.Width+across[i].Lead+across[i].Trail, 2*grid.X)
		}
	}
	rects := tracks.Rects(p, sizes, across, down, columns, rows)
	if sideLabels {
		for _, lane := range lanes {
			// Keep the full heading strip clear when routing between lanes.
			p.Items[lane].Heading = graph.Size{Width: strip - 2*grid.X, Height: rects[lane].Height}
		}
	}
	return rects
}

// leaveForLoops makes room beside an item for a link from it to itself.
func (l *plan) leaveForLoops() {
	grid := graph.Grid(l.p.Gap)
	for _, k := range l.p.Links {
		if k.Hidden || k.From != k.To {
			continue
		}
		var text graph.Size
		for _, t := range k.Labels {
			text.Width, text.Height = max(text.Width, t.Size.Width), max(text.Height, t.Size.Height)
		}
		room := graph.EvenSteps(text.Width+2*grid.X, grid.X)
		if sideways(l.p.Direction) {
			room = graph.RoundUp(text.Height+2*grid.Y, grid.Y)
		}
		l.across[k.From].Trail = max(l.across[k.From].Trail, room)
	}
}

// passing counts the links that run along the gap before each slot, because they pass a rank or lead back.
func (l *plan) passing() []int {
	count := make([]int, l.slots+1)
	for _, k := range l.p.Links {
		from, to := l.stand(k.From), l.stand(k.To)
		if passed := l.rank[to] - l.rank[from]; !k.Hidden && from != to && passed != 1 {
			count[l.across[to].First+1]++
		}
	}
	return count
}

// leaveForLinks makes room between the ranks for the texts and bends of links.
func (l *plan) leaveForLinks(columns, rows []tracks.Track) {
	grid := graph.Grid(l.p.Gap)
	bends := make([]int, l.last+2)
	for _, k := range l.p.Links {
		from, to := l.stand(k.From), l.stand(k.To)
		first, last := l.along[from].First, l.along[to].First
		if first > last {
			first, last = last, first
		}
		if k.Hidden || first == last {
			continue
		}
		signs := k.TailSize.Height + k.HeadSize.Height
		for _, gap := range slices.Compact([]int{first + 1, last}) {
			for _, t := range k.Labels {
				if sideways(l.p.Direction) {
					tracks.Leave(columns, gap, graph.RoundUp(t.Size.Width+signs+4*grid.X, grid.X))
					continue
				}
				tracks.Leave(rows, gap, graph.RoundUp(t.Size.Height+signs+2*grid.Y, grid.Y))
				columns[l.across[from].First].Widen(graph.EvenSteps(t.Size.Width, grid.X))
				columns[l.across[to].First].Widen(graph.EvenSteps(t.Size.Width, grid.X))
			}
			if l.across[from].First != l.across[to].First {
				bends[gap]++
			}
		}
	}
	for gap, count := range bends {
		if sideways(l.p.Direction) {
			tracks.Leave(columns, gap, l.p.Gap.Width+max(0, count-2)*grid.X)
		} else {
			tracks.Leave(rows, gap, l.p.Gap.Height+max(0, count-2)*grid.Y)
		}
	}
}
