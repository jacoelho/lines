// Package place gives every box of a graph a position, in layers along a direction or freely in two dimensions.
package place

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Attempt selects one of the drawings that a graph allows.
type Attempt struct {
	Seed   uint64
	Spread Steps // extra grid steps between neighbours
	// Width is what a drawing without a direction should stay within, 0 for no limit. A limit also keeps forks at
	// their given sizes.
	Width int
}

// Steps counts lines of the grid.
type Steps int

// groupIndex is a container by its ItemIndex, or the top level, which follows the last item.
type groupIndex int

type placer struct {
	ctx      context.Context
	p        *graph.Problem
	grid     graph.Pitch
	attempt  Attempt
	top      groupIndex
	children [][]graph.ItemIndex // by groupIndex, as dir, inner and outer
	dir      []diagram.Direction
	inner    [][]link      // links between children
	outer    [][]tie       // links from children to the outside
	size     []graph.Size  // by ItemIndex, as rel and abs
	rel      []graph.Point // from the corner of the container
	abs      []graph.Point
	even     []bool                      // by ItemIndex
	found    map[graph.ItemIndex][]place // the free draft of each part, by its first item. It stays when sizes change.
}

type link struct {
	a, b graph.ItemIndex // in the direction of the flow
	id   graph.LinkIndex
}

// tie is a link from a child of a group to an item outside it.
type tie struct {
	child, other graph.ItemIndex
	link         graph.LinkIndex
}

// Placement holds the rectangle of each item, by ItemIndex, and which items show two branches as
// equals: a box that takes the middle of its branches, and those branches.
type Placement struct {
	Rects []graph.Rect
	Even  []bool
}

// Place gives each item its rectangle.
func Place(ctx context.Context, p *graph.Problem, attempt Attempt) (Placement, error) {
	n := len(p.Items)
	pl := &placer{
		ctx: ctx, p: p, grid: graph.Grid(p.Gap), attempt: attempt, top: groupIndex(n),
		children: make([][]graph.ItemIndex, n+1), dir: append(p.Directions(), p.Direction), size: make([]graph.Size, n),
		rel: make([]graph.Point, n), abs: make([]graph.Point, n), even: make([]bool, n),
		inner: make([][]link, n+1), outer: make([][]tie, n+1),
		found: map[graph.ItemIndex][]place{},
	}
	pl.sizeLeaves()
	pl.sortLinks()
	pl.sizeForks()

	for i := n - 1; i >= 0; i-- {
		if p.Items[i].Kind != graph.Leaf {
			if err := pl.arrange(groupIndex(i), nil); err != nil {
				return Placement{}, err
			}
		}
	}
	if err := pl.arrange(pl.top, nil); err != nil {
		return Placement{}, err
	}
	pl.locate()
	if err := pl.alignContainers(); err != nil {
		return Placement{}, err
	}

	rects := make([]graph.Rect, n)
	for i := range rects {
		rects[i] = graph.Rect{X: pl.abs[i].X, Y: pl.abs[i].Y, Width: pl.size[i].Width, Height: pl.size[i].Height}
	}
	return Placement{rects, pl.even}, nil
}

func (pl *placer) sizeLeaves() {
	looped := make([]bool, len(pl.p.Items))
	for _, l := range pl.p.Links {
		looped[l.From] = looped[l.From] || l.From == l.To
	}
	bundles := bundleRoom(pl.p.Links, pl.grid)
	for i, it := range pl.p.Items {
		group := pl.group(it.Parent)
		pl.children[group] = append(pl.children[group], graph.ItemIndex(i))
		if it.Kind == graph.Leaf {
			size, room := it.Size, bundles[i]
			if d := pl.dir[group]; d == diagram.Down || d == diagram.Up {
				size.Width = max(size.Width, room.Width)
			} else {
				size.Height = max(size.Height, room.Height)
			}
			pl.size[i] = LeafSize(size, pl.grid, looped[i])
		}
	}
}

func (pl *placer) group(parent graph.ItemIndex) groupIndex {
	if parent == graph.NoItem {
		return pl.top
	}
	return groupIndex(parent)
}

// bundleRoom returns the size that each item needs so that a bundle of links leaves it with room for each text
// on its own line. The texts of two links stand on their outer sides.
func bundleRoom(links []graph.Link, grid graph.Pitch) map[int]graph.Size {
	room := map[int]graph.Size{}
	for _, bundle := range graph.Bundles(links) {
		var largest graph.Size
		for _, l := range bundle {
			text := textRoom(links[l].Labels)
			largest = graph.Size{Width: max(largest.Width, text.Width), Height: max(largest.Height, text.Height)}
		}
		between := len(bundle) - 1
		first := links[bundle[0]]
		for _, i := range []graph.ItemIndex{first.From, first.To} {
			s := room[int(i)]
			room[int(i)] = graph.Size{
				Width:  max(s.Width, between*(largest.Width+2*grid.X)+2*grid.X),
				Height: max(s.Height, between*(largest.Height+grid.Y)+2*grid.Y),
			}
		}
	}
	return room
}

// LeafSize returns the size of a leaf on the grid, with room for a link to itself when it is looped.
func LeafSize(s graph.Size, grid graph.Pitch, looped bool) graph.Size {
	if looped {
		s.Width, s.Height = max(s.Width, 5*grid.X), max(s.Height, 5*grid.Y)
	}
	return graph.Size{Width: graph.EvenSteps(s.Width, grid.X), Height: graph.EvenSteps(s.Height, grid.Y)}
}

func (pl *placer) sortLinks() {
	items := pl.p.Items
	depth := make([]int, len(items))
	for i, it := range items {
		if it.Parent != graph.NoItem {
			depth[i] = depth[it.Parent] + 1
		}
	}
	for i, l := range pl.p.Links {
		id := graph.LinkIndex(i)
		a, b := l.From, l.To
		if a == b || pl.p.Ancestor(a, b) || pl.p.Ancestor(b, a) {
			continue
		}
		for items[a].Parent != items[b].Parent {
			if depth[a] >= depth[b] {
				a = pl.tieTo(a, l.To, id)
			} else {
				b = pl.tieTo(b, l.From, id)
			}
		}
		group := pl.group(items[a].Parent)
		pl.inner[group] = append(pl.inner[group], link{a, b, id})
	}
}

func (pl *placer) sizeForks() {
	pitch := pl.grid.X
	if pitch == 1 || pl.attempt.Width > 0 {
		return
	}
	for group, kids := range pl.children {
		if len(kids) != 2 || group == int(pl.top) || pl.dir[group] != diagram.Down || len(pl.inner[group]) != 0 || pl.p.Items[group].Kind != graph.Container {
			continue
		}
		a, b := kids[0], kids[1]
		hub, first := graph.NoItem, graph.NoItem
		count := 0
		for _, t := range pl.outer[group] {
			l := pl.p.Links[t.link]
			if l.Hidden || l.To != t.child {
				continue
			}
			count++
			if count > 2 || t.child == first || (hub != graph.NoItem && hub != l.From) || len(l.Labels) > 0 || l.Docked() {
				hub = graph.NoItem
				break
			}
			hub, first = l.From, t.child
		}
		if count != 2 || hub == graph.NoItem {
			continue
		}
		flexible := func(i graph.ItemIndex) bool {
			v := pl.p.Items[i]
			return v.Kind == graph.Leaf && !v.Rigid && !v.LongSides
		}
		if !flexible(a) || !flexible(b) || !flexible(hub) || pl.p.Items[hub].Parent != pl.p.Items[group].Parent {
			continue
		}
		room := pl.p.Frame(graph.ItemIndex(group))
		width := graph.EvenSteps(max(pl.size[a].Width, pl.size[b].Width, 2*(pl.p.Items[group].Heading.Width+4*pitch-room.Side)), pitch)
		span := graph.EvenSteps(width+pl.p.Gap.Width+4*pitch, pitch)
		if width > 2*min(pl.size[a].Width, pl.size[b].Width) || span > 2*graph.EvenSteps(pl.p.Items[hub].Size.Width, pitch) {
			continue
		}
		pl.size[a].Width, pl.size[b].Width = width, width
		pl.size[hub].Width = max(span, pl.size[hub].Width)
	}
}

// tieTo records a link of a child to the outside of its container, and returns the container.
func (pl *placer) tieTo(child, other graph.ItemIndex, id graph.LinkIndex) graph.ItemIndex {
	parent := pl.p.Items[child].Parent
	pl.outer[parent] = append(pl.outer[parent], tie{child, other, id})
	return parent
}

// pull maps an item to the mean position of the items outside its group that it is linked to. Items without
// such links are absent.
type pull map[graph.ItemIndex]graph.Point

// arrange places the children of a group and sets the size of the container.
func (pl *placer) arrange(group groupIndex, towards pull) error {
	kids := pl.children[group]
	size := graph.Size{}
	if len(kids) > 0 {
		var err error
		if size, err = pl.arrangeParts(group, towards); err != nil {
			return err
		}
	}
	if group == pl.top {
		return nil
	}
	it := pl.p.Items[group]
	if it.Kind == graph.Group {
		pl.size[group] = size
		return nil
	}
	room := pl.p.Frame(graph.ItemIndex(group))
	for _, k := range kids {
		pl.rel[k].X += room.Side
		pl.rel[k].Y += room.Top
	}
	pl.size[group] = graph.Size{
		Width:  graph.RoundUp(max(size.Width, it.Heading.Width)+2*room.Side, pl.grid.X),
		Height: graph.RoundUp(room.Top+size.Height+room.Bottom, pl.grid.Y),
	}
	return nil
}

// widthWithin returns the width that the containers around the content of a group leave of the limit, 0 for no limit.
func (pl *placer) widthWithin(group groupIndex) int {
	if pl.attempt.Width <= 0 {
		return 0
	}
	width := pl.attempt.Width
	for g := group; g != pl.top; g = pl.group(pl.p.Items[g].Parent) {
		if pl.p.Items[g].Kind == graph.Container {
			width -= 2 * pl.p.Frame(graph.ItemIndex(g)).Side
		}
	}
	return max(1, width)
}

func (pl *placer) locate() {
	for i, it := range pl.p.Items {
		pl.abs[i] = pl.rel[i]
		if it.Parent != graph.NoItem {
			pl.abs[i].X += pl.abs[it.Parent].X
			pl.abs[i].Y += pl.abs[it.Parent].Y
		}
	}
}

// alignContainers orders the content of each container by what it is joined to outside, one container
// at a time, so that two containers do not both turn towards the old place of the other.
func (pl *placer) alignContainers() error {
	if len(pl.outer) > 400 {
		return nil
	}
	for range 2 {
		for i, it := range pl.p.Items {
			group := groupIndex(i)
			if len(pl.outer[group]) == 0 || it.Parts != graph.Rearranged {
				continue
			}
			sum, count := pull{}, map[graph.ItemIndex]int{}
			for _, t := range pl.outer[group] {
				s := sum[t.child]
				s.X += pl.abs[t.other].X + pl.size[t.other].Width/2
				s.Y += pl.abs[t.other].Y + pl.size[t.other].Height/2
				sum[t.child] = s
				count[t.child]++
			}
			for child, n := range count {
				sum[child] = graph.Point{X: sum[child].X / n, Y: sum[child].Y / n}
			}
			if err := pl.arrange(group, sum); err != nil {
				return err
			}
			for g := group; g != pl.top; {
				g = pl.group(pl.p.Items[g].Parent)
				if err := pl.arrange(g, nil); err != nil {
					return err
				}
			}
			pl.locate()
		}
	}
	return nil
}

// frame turns width and height into lengths along and across the flow.
type frame struct {
	dir         diagram.Direction
	pitchAlong  along
	pitchAcross across
	gapAlong    along
	gapAcross   across
}

type (
	along  int
	across int
)

func (pl *placer) frame(dir diagram.Direction) frame {
	if dir == diagram.Right || dir == diagram.Left {
		return frame{dir, along(pl.grid.X), across(pl.grid.Y), along(pl.p.Gap.Width), across(pl.p.Gap.Height)}
	}
	return frame{dir, along(pl.grid.Y), across(pl.grid.X), along(pl.p.Gap.Height), across(pl.p.Gap.Width)}
}

func (f frame) sideways() bool { return f.dir == diagram.Right || f.dir == diagram.Left }

func (f frame) split(s graph.Size) (along, across) {
	if f.sideways() {
		return along(s.Width), across(s.Height)
	}
	return along(s.Height), across(s.Width)
}

func (f frame) point(a along, c across) graph.Point {
	if f.sideways() {
		return graph.Point{X: int(a), Y: int(c)}
	}
	return graph.Point{X: int(c), Y: int(a)}
}

type spot struct {
	item graph.ItemIndex
	a    along
	c    across
}

// settled holds the places of one part, and the room that its items and texts take.
type settled struct {
	spots  []spot
	length along
	width  across
}

// arrangeParts places the separate parts of a group beside each other, across the flow.
func (pl *placer) arrangeParts(group groupIndex, towards pull) (graph.Size, error) {
	parts := pl.parts(group, towards)
	dir := pl.dir[group]
	f := pl.frame(dir)
	width := pl.widthWithin(group)

	var blocks []settled
	for _, part := range parts {
		var b settled
		var err error
		if dir == diagram.Free {
			b, err = pl.freely(part, width)
		} else {
			b, err = pl.inLayers(f, part, towards)
		}
		if err != nil {
			return graph.Size{}, err
		}
		for _, s := range b.spots {
			a, c := f.split(pl.size[s.item])
			b.length, b.width = max(b.length, s.a+a), max(b.width, s.c+c)
		}
		blocks = append(blocks, b)
	}

	// Without a direction, parts fill rows of about the width of the whole.
	limit := across(math.MaxInt)
	if dir == diagram.Free {
		area, widest := 0, across(0)
		for _, b := range blocks {
			area += int(b.length+f.gapAlong) * int(b.width+f.gapAcross)
			widest = max(widest, b.width)
		}
		limit = across(squareRoot(area) * 5 / 4)
		if width > 0 {
			limit = min(limit, across(width))
		}
		limit = max(widest, limit)
	}
	gap := pl.partGap(group, f, len(blocks))
	total := graph.Size{}
	var row, rowEnd along
	var at across
	for _, b := range blocks {
		if at > 0 && at+b.width > limit {
			row, at = rowEnd+graph.RoundUp(f.gapAlong, f.pitchAlong), 0
		}
		for _, s := range b.spots {
			corner := f.point(row+s.a, at+s.c)
			pl.rel[s.item] = corner
			total.Width = max(total.Width, corner.X+pl.size[s.item].Width)
			total.Height = max(total.Height, corner.Y+pl.size[s.item].Height)
		}
		edge := f.point(row+b.length, at+b.width)
		total.Width, total.Height = max(total.Width, edge.X), max(total.Height, edge.Y)
		rowEnd = max(rowEnd, row+b.length)
		at = graph.RoundUp(at+b.width+gap+across(pl.attempt.Spread)*f.pitchAcross, f.pitchAcross)
	}
	for _, k := range pl.children[group] {
		switch dir {
		case diagram.Up:
			pl.rel[k].Y = total.Height - pl.rel[k].Y - pl.size[k].Height
		case diagram.Left:
			pl.rel[k].X = total.Width - pl.rel[k].X - pl.size[k].Width
		}
	}
	return total, nil
}

func (pl *placer) partGap(group groupIndex, f frame, count int) across {
	gap := f.gapAcross
	if count < 2 || f.dir == diagram.Free || f.pitchAcross <= 1 {
		return gap
	}
	for _, t := range pl.outer[group] {
		for _, label := range pl.p.Links[t.link].Labels {
			if label.At == graph.Middle {
				_, width := f.split(label.Size)
				gap = max(gap, width+3*f.pitchAcross)
			}
		}
	}
	return gap
}

type part struct {
	items []graph.ItemIndex
	links []link
}

// parts splits a group into sets of joined items, those of two items first.
// Parts that are joined to something outside stand in the order of that instead.
func (pl *placer) parts(group groupIndex, towards pull) []part {
	kids := pl.children[group]
	order := graph.Rearranged
	if group != pl.top {
		order = pl.p.Items[group].Parts
	}
	if order == graph.Apart {
		parts := make([]part, len(kids))
		for i, k := range kids {
			parts[i].items = []graph.ItemIndex{k}
		}
		return parts
	}
	root := map[graph.ItemIndex]graph.ItemIndex{}
	for _, k := range kids {
		root[k] = k
	}
	find := func(i graph.ItemIndex) graph.ItemIndex {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	for _, l := range pl.inner[group] {
		root[find(l.b)] = find(l.a)
	}
	index := map[graph.ItemIndex]int{}
	var parts []part
	for _, k := range kids {
		r := find(k)
		if _, seen := index[r]; !seen {
			index[r] = len(parts)
			parts = append(parts, part{})
		}
		parts[index[r]].items = append(parts[index[r]].items, k)
	}
	for _, l := range pl.inner[group] {
		p := &parts[index[find(l.a)]]
		p.links = append(p.links, l)
	}
	if order == graph.AsGiven {
		return parts
	}
	f := pl.frame(pl.dir[group])
	place := func(p part) (across, bool) {
		var sum, n across
		for _, i := range p.items {
			if at, ok := towards[i]; ok {
				_, c := f.split(graph.Size{Width: at.X, Height: at.Y})
				sum += c
				n++
			}
		}
		if n == 0 {
			return 0, false
		}
		return sum / n, true
	}
	if towards != nil {
		sortPulled(parts, place)
		return parts
	}
	slices.SortStableFunc(parts, func(a, b part) int {
		first := func(p part) int {
			if len(p.items) == 2 {
				return 0
			}
			return 1
		}
		return cmp.Compare(first(a), first(b))
	})
	return parts
}

// sortPulled orders the elements that have a pull by it. The others keep their places.
func sortPulled[T any](all []T, pull func(T) (across, bool)) {
	type pulled struct {
		element T
		by      across
	}
	var places []int
	var moved []pulled
	for i, e := range all {
		if by, ok := pull(e); ok {
			places, moved = append(places, i), append(moved, pulled{e, by})
		}
	}
	slices.SortStableFunc(moved, func(a, b pulled) int { return cmp.Compare(a.by, b.by) })
	for k, i := range places {
		all[i] = moved[k].element
	}
}

// squareRoot is exact on every processor, which math.Sqrt after a conversion need not be.
func squareRoot(v int) int {
	r := 0
	for bit := 1 << 30; bit > 0; bit >>= 1 {
		if (r+bit)*(r+bit) <= v {
			r += bit
		}
	}
	return r
}

// random is the splitmix64 generator, whose results do not depend on the Go version.
type random struct{ state uint64 }

func (r *random) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (r *random) below(n int) int { return int(r.next() % uint64(n)) }

func shuffle[T any](r *random, s []T) {
	for i := len(s) - 1; i > 0; i-- {
		j := r.below(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

func abs[L ~int](v L) L { return max(v, -v) }
