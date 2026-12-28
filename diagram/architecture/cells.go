package architecture

import (
	"cmp"
	"context"
	"slices"
)

// top is the parent of an element in no group.
const top = -1

type kind int

const (
	service kind = iota
	junction
	group
)

type element struct {
	id, label, icon string
	kind            kind
	parent          int // index of the group, before the element
	level           int // number of groups around it
}

// plan gives the elements places in a grid of cells. A service or junction takes one cell, and a group the smallest
// rectangle around what it holds.
type plan struct {
	d        Diagram
	elements []element
	index    map[string]int
	at       []area // by element, inside the parent until all are placed
	stacked  bool   // parts of the diagram that no edge joins stand below each other
}

// area is a rectangle of cells.
type area struct{ x, y, width, height int }

func newPlan(d Diagram) *plan {
	p := &plan{d: d, index: map[string]int{}}
	add := func(e element) int {
		if e.parent != top {
			e.level = p.elements[e.parent].level + 1
		}
		if _, twice := p.index[e.id]; !twice {
			p.index[e.id] = len(p.elements)
		}
		p.elements = append(p.elements, e)
		return len(p.elements) - 1
	}
	var fill func(parent int, services []Service, junctions []Junction, groups []Group)
	fill = func(parent int, services []Service, junctions []Junction, groups []Group) {
		for _, s := range services {
			add(element{id: s.ID, label: s.Label, icon: s.Icon, kind: service, parent: parent})
		}
		for _, j := range junctions {
			add(element{id: j.ID, kind: junction, parent: parent})
		}
		for _, g := range groups {
			self := add(element{id: g.ID, label: g.Label, icon: g.Icon, kind: group, parent: parent})
			fill(self, g.Services, g.Junctions, g.Groups)
		}
	}
	fill(top, d.Services, d.Junctions, d.Groups)
	return p
}

// step is the way from one cell to another. Along an axis where it is 0, both stand on the same line.
type step struct{ x, y int }

func (s step) back() step { return step{-s.x, -s.y} }

var outward = map[Side]step{Top: {0, -1}, Bottom: {0, 1}, Left: {-1, 0}, Right: {1, 0}}

// stepOf returns where an edge leads. One between unlike sides that do not face each other bends once, and one between
// two like sides joins neighbours.
func stepOf(e Edge) step {
	from, to := outward[e.From.Side], outward[e.To.Side]
	switch {
	case from == to:
		return step{from.y * from.y, from.x * from.x}
	case from == to.back():
		return from
	}
	return step{from.x - to.x, from.y - to.y}
}

// relation says where an element stands from the view of another one in the same group.
type relation struct {
	other   int
	step    step
	aligned bool  // the step is binding, and counts cells
	at      point // of the end in this element
	otherAt point // of the end in the other element
}

type point struct{ x, y int }

// place gives every element its cells, innermost groups first.
func (p *plan) place(ctx context.Context) error {
	p.at = make([]area, len(p.elements))
	for i := range p.at {
		p.at[i] = area{width: 1, height: 1}
	}
	children := make([][]int, len(p.elements)+1)
	for i, e := range p.elements {
		children[e.parent+1] = append(children[e.parent+1], i)
	}
	type join struct {
		from, to int
		step     step
		aligned  bool
	}
	joins := make([][]join, len(p.elements)+1)
	leading := make([]step, len(p.elements)+1) // how many cells the edges out of each group lead along each axis
	connect := func(a, b string, s step, aligned bool) {
		from, to := p.index[a], p.index[b]
		for x, y := from, to; ; {
			ex, ey := p.elements[x], p.elements[y]
			if ex.parent == ey.parent {
				joins[ex.parent+1] = append(joins[ex.parent+1], join{from, to, s, aligned})
				return
			}
			up := &x
			if ey.level > ex.level {
				up = &y
			}
			*up = p.elements[*up].parent
			leading[*up+1].x += s.x * s.x
			leading[*up+1].y += s.y * s.y
		}
	}
	columns, rows := p.levels(Row), p.levels(Column)
	for _, a := range p.d.Alignments {
		for k, b := range a.Members[1:] {
			from, to := p.index[a.Members[k]], p.index[b]
			s := step{x: max(1, columns[to]-columns[from])}
			if a.Axis == Column {
				s = step{y: max(1, rows[to]-rows[from])}
			}
			connect(a.Members[k], b, s, true)
		}
	}
	for _, e := range p.d.Edges {
		connect(e.From.ID, e.To.ID, stepOf(e), false)
	}
	if p.stacked {
		leading[top+1] = step{x: 1}
	}
	for holder := len(p.elements) - 1; holder >= top; holder-- {
		if len(children[holder+1]) == 0 {
			continue
		}
		b := board{ctx: ctx, at: p.at, relations: map[int][]relation{}, placed: map[int]bool{}}
		for _, j := range joins[holder+1] {
			from, fromAt := p.within(j.from, holder)
			to, toAt := p.within(j.to, holder)
			b.connect(from, to, fromAt, toAt, j.step, j.aligned)
		}
		size, err := b.fill(children[holder+1], leading[holder+1])
		if err != nil {
			return err
		}
		if holder != top {
			p.at[holder] = size
		}
	}
	for i, e := range p.elements {
		if e.parent != top {
			p.at[i].x += p.at[e.parent].x
			p.at[i].y += p.at[e.parent].y
		}
	}
	return nil
}

// within returns the child of a group that holds an element, and the cell of the element in it.
func (p *plan) within(i, holder int) (child int, at point) {
	for p.elements[i].parent != holder {
		at.x += p.at[i].x
		at.y += p.at[i].y
		i = p.elements[i].parent
	}
	return i, at
}

// levels counts, for each element, the elements that have to stand before it along an axis. Alignments along the axis
// give the order, and those across it put their members on one line.
func (p *plan) levels(along Axis) []int {
	line := make([]int, len(p.elements))
	for i := range line {
		line[i] = i
	}
	find := func(i int) int {
		for line[i] != i {
			line[i] = line[line[i]]
			i = line[i]
		}
		return i
	}
	for _, a := range p.d.Alignments {
		if a.Axis != along {
			for _, id := range a.Members[1:] {
				line[find(p.index[id])] = find(p.index[a.Members[0]])
			}
		}
	}
	after, waiting := map[int][]int{}, make([]int, len(p.elements))
	for _, a := range p.d.Alignments {
		if a.Axis == along {
			for k, id := range a.Members[1:] {
				from, to := find(p.index[a.Members[k]]), find(p.index[id])
				after[from] = append(after[from], to)
				waiting[to]++
			}
		}
	}
	level := make([]int, len(p.elements))
	var ready []int
	for i := range level {
		if find(i) == i && waiting[i] == 0 {
			ready = append(ready, i)
		}
	}
	for ; len(ready) > 0; ready = ready[1:] {
		for _, next := range after[ready[0]] {
			level[next] = max(level[next], level[ready[0]]+1)
			if waiting[next]--; waiting[next] == 0 {
				ready = append(ready, next)
			}
		}
	}
	for i := range level {
		level[i] = level[find(i)]
	}
	return level
}

// broken returns the index of the first alignment that the places do not keep, or -1.
func (p *plan) broken() int {
	places := map[int]map[int]int{} // by element and alignment
	found := len(p.d.Alignments)
	for i, a := range p.d.Alignments {
		for k, id := range a.Members {
			if places[p.index[id]] == nil {
				places[p.index[id]] = map[int]int{}
			}
			places[p.index[id]][i] = k
			if k == 0 {
				continue
			}
			before, here := p.at[p.index[a.Members[k-1]]], p.at[p.index[id]]
			if a.Axis == Column {
				before, here = area{x: before.y, y: before.x}, area{x: here.y, y: here.x}
			}
			if before.y != here.y || before.x >= here.x {
				found = min(found, i)
			}
		}
	}
	for _, e := range p.d.Edges {
		s := stepOf(e)
		if outward[e.From.Side] != outward[e.To.Side].back() {
			continue
		}
		for i, from := range places[p.index[e.From.ID]] {
			along := s.x
			if p.d.Alignments[i].Axis == Column {
				along = s.y
			}
			if to, both := places[p.index[e.To.ID]][i]; both && along*(to-from) < 0 {
				found = min(found, i)
			}
		}
	}
	if found == len(p.d.Alignments) {
		return -1
	}
	return found
}

// board places the elements of one group.
type board struct {
	ctx       context.Context
	at        []area // by element
	relations map[int][]relation
	placed    map[int]bool
	part      []int // the placed elements that relations join to each other
}

// fill places the elements and returns the size that they need. Parts that nothing joins stand beside each other. They
// follow the edges that lead out of the group, across them, and otherwise fill rows.
func (b *board) fill(elements []int, leading step) (area, error) {
	type block struct {
		part []int
		size area
	}
	var blocks []block
	total, widest := 0, 0
	for _, aligned := range []bool{true, false} {
		for _, first := range elements {
			inAlignment := slices.ContainsFunc(b.relations[first], func(r relation) bool { return r.aligned })
			if b.placed[first] || aligned && !inAlignment {
				continue
			}
			if err := b.join(first); err != nil {
				return area{}, err
			}
			size := b.trim()
			blocks = append(blocks, block{b.part, size})
			total += size.width * size.height
			widest = max(widest, size.width)
		}
	}
	slices.SortStableFunc(blocks, func(a, b block) int { return cmp.Compare(slices.Min(a.part), slices.Min(b.part)) })
	limit := 1
	switch {
	case leading.x > leading.y:
	case leading.y > leading.x:
		limit = len(elements) * total
	default:
		for limit*limit < 2*total {
			limit++
		}
	}
	limit = max(limit, widest)
	var whole area
	x, y, height := 0, 0, 0
	for _, part := range blocks {
		if x > 0 && x+part.size.width > limit {
			x, y, height = 0, y+height, 0
		}
		for _, i := range part.part {
			b.at[i].x += x
			b.at[i].y += y
		}
		x += part.size.width
		height = max(height, part.size.height)
		whole.width, whole.height = max(whole.width, x), max(whole.height, y+height)
	}
	return whole, nil
}

// join places an element and all that relations join to it. Alignments come before edges, so that an edge finds the
// middle of a row or column.
func (b *board) join(first int) error {
	b.placed[first], b.part = true, []int{first}
	aligned, next := 0, map[int]int{}
	for turn := 0; turn < len(b.part); {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		if aligned < len(b.part) {
			for _, r := range b.relations[b.part[aligned]] {
				if r.aligned && !b.placed[r.other] {
					b.put(r)
				}
			}
			aligned++
			continue
		}
		from := b.part[turn]
		if next[from] == len(b.relations[from]) {
			turn++
			continue
		}
		if r := b.relations[from][next[from]]; !b.placed[r.other] {
			b.put(r)
		}
		next[from]++
	}
	return nil
}

// put places the other element of a relation. It takes all relations of the same kind and direction to placed elements
// into account, and slides to the nearest free cells.
func (b *board) put(reached relation) {
	i := reached.other
	size := b.at[i]
	var xs, ys []int
	fixedX, fixedY := false, false
	for _, r := range b.relations[i] {
		if !b.placed[r.other] || r.aligned != reached.aligned {
			continue
		}
		s, other := r.step.back(), b.at[r.other]
		x := other.x + r.otherAt.x - r.at.x
		y := other.y + r.otherAt.y - r.at.y
		if r.aligned {
			if s.x == 0 {
				xs, fixedX = []int{x}, true
			}
			if s.y == 0 {
				ys, fixedY = []int{y}, true
			}
		}
		if s != reached.step && (!r.aligned || direction(s) != direction(reached.step)) {
			continue
		}
		if s.x != 0 && !fixedX {
			xs = append(xs, beyond(s.x, x, other.x, other.width, size.width, r.aligned))
		} else if !fixedX {
			xs = append(xs, x)
		}
		if s.y != 0 && !fixedY {
			ys = append(ys, beyond(s.y, y, other.y, other.height, size.height, r.aligned))
		} else if !fixedY {
			ys = append(ys, y)
		}
	}
	size.x, size.y = pick(xs, reached.step.x), pick(ys, reached.step.y)
	switch {
	case reached.aligned && fixedY, !reached.aligned && reached.step.x == 0:
		size.x = b.slide(size, reached.step.x)
	case reached.aligned || reached.step.y == 0:
		flipped := func(a area) area { return area{a.y, a.x, a.height, a.width} }
		size.y = b.slideAcross(flipped(size), reached.step.y, flipped)
	default:
		size.x = b.slide(size, reached.step.x)
	}
	b.at[i] = size
	b.placed[i] = true
	b.part = append(b.part, i)
}

func direction(s step) step { return step{cmp.Compare(s.x, 0), cmp.Compare(s.y, 0)} }

// beyond returns the place right behind another element, or before it for a step below 0. An alignment also keeps the
// cells of its step from the place on the same line.
func beyond(step, sameLine, other, otherLength, length int, aligned bool) int {
	at := other - length
	if step > 0 {
		at = other + otherLength
	}
	switch {
	case !aligned:
		return at
	case step > 0:
		return max(at, sameLine+step)
	}
	return min(at, sameLine+step)
}

// pick returns the farthest place along a step, and the middle one of the places on the same line.
func pick(places []int, step int) int {
	slices.Sort(places)
	switch {
	case step > 0:
		return places[len(places)-1]
	case step < 0:
		return places[0]
	}
	return places[(len(places)-1)/2]
}

// slide returns the x of the nearest free place on the rows of an area, on both sides or only towards one.
func (b *board) slide(want area, towards int) int {
	return b.slideAcross(want, towards, func(a area) area { return a })
}

func (b *board) slideAcross(want area, towards int, view func(area) area) int {
	var taken []area
	for _, i := range b.part {
		if a := view(b.at[i]); a.y < want.y+want.height && want.y < a.y+a.height {
			taken = append(taken, a)
		}
	}
	after, before := want.x, want.x
	slices.SortFunc(taken, func(a, b area) int { return cmp.Compare(a.x, b.x) })
	for _, a := range taken {
		if a.x < after+want.width && after < a.x+a.width {
			after = a.x + a.width
		}
	}
	slices.SortFunc(taken, func(a, b area) int { return cmp.Compare(b.x+b.width, a.x+a.width) })
	for _, a := range taken {
		if a.x < before+want.width && before < a.x+a.width {
			before = a.x - want.width
		}
	}
	if towards < 0 || towards == 0 && want.x-before < after-want.x {
		return before
	}
	return after
}

// trim moves the last part to the origin and returns its size.
func (b *board) trim() area {
	low, high := point{b.at[b.part[0]].x, b.at[b.part[0]].y}, point{}
	for _, i := range b.part {
		low = point{min(low.x, b.at[i].x), min(low.y, b.at[i].y)}
	}
	for _, i := range b.part {
		a := &b.at[i]
		a.x, a.y = a.x-low.x, a.y-low.y
		high = point{max(high.x, a.x+a.width), max(high.y, a.y+a.height)}
	}
	return area{width: high.x, height: high.y}
}

func (b *board) connect(from, to int, fromAt, toAt point, s step, aligned bool) {
	b.relations[from] = append(b.relations[from], relation{to, s, aligned, fromAt, toAt})
	b.relations[to] = append(b.relations[to], relation{from, s.back(), aligned, toAt, fromAt})
}
