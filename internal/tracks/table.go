package tracks

import (
	"cmp"
	"slices"

	"github.com/jacoelho/lines/internal/layout/graph"
)

// Cell is the place of an item in the table of its container, or in that of the drawing. A band is some rows of a table
// with columns of their own.
type Cell struct {
	Band, Row, Column     int
	Span                  int  // columns, at least 1
	KeepWidth, KeepHeight bool // instead of filling the cell
}

// table holds the items of one container.
type table struct {
	items []graph.ItemIndex // by row and column
	bands [][]Track         // the columns of each band
	rows  []Track
	links []joint
}

// joint is a link at the table that holds both of its ends, or what holds them.
type joint struct {
	link     *graph.Link
	from, to int // in the items of the table
}

type tables struct {
	p      *graph.Problem
	cells  []Cell
	gap    graph.Size
	inside []table // by graph.ItemIndex + 1, the first for the drawing
	loops  []int   // by graph.ItemIndex, the room at the right for a link from an item to itself with a text
}

// Table places items in tables that stand inside each other, with cells by graph.ItemIndex and at least gap between
// them. A column is as wide as its widest item and a row as tall as its tallest one, an item fills its cell, and links
// get room for their texts. With fill, what a container holds grows with the container.
func Table(p *graph.Problem, sizes []graph.Size, cells []Cell, gap graph.Size, fill bool) []graph.Rect {
	t := tables{p: p, cells: cells, gap: gap, inside: make([]table, len(p.Items)+1), loops: make([]int, len(p.Items))}
	for i, it := range p.Items {
		level := &t.inside[it.Parent+1]
		level.items = append(level.items, graph.ItemIndex(i))
	}
	at := make([]int, len(p.Items))
	for _, level := range t.inside {
		slices.SortStableFunc(level.items, func(a, b graph.ItemIndex) int {
			return cmp.Or(cells[a].Row-cells[b].Row, cells[a].Column-cells[b].Column)
		})
		for k, i := range level.items {
			at[i] = k
		}
	}
	for i := range p.Links {
		t.join(&p.Links[i], at)
	}
	needed := slices.Clone(sizes)
	for i, it := range slices.Backward(p.Items) {
		if it.Kind != graph.Container {
			continue
		}
		grid, frame := graph.Grid(p.Gap), p.Frame(graph.ItemIndex(i))
		inner := t.measure(&t.inside[i+1], needed)
		if len(t.inside[i+1].items) == 0 {
			inner = graph.Size{Width: 2 * grid.X, Height: 2 * grid.Y}
		}
		inner.Width = max(inner.Width, graph.EvenSteps(it.Heading.Width, grid.X))
		needed[i] = graph.Size{Width: inner.Width + 2*frame.Side, Height: inner.Height + frame.Top + frame.Bottom}
	}
	t.measure(&t.inside[0], needed)

	rects := make([]graph.Rect, len(p.Items))
	t.put(&t.inside[0], graph.Point{}, needed, rects)
	for i, it := range p.Items {
		if it.Kind != graph.Container {
			continue
		}
		level, r, frame := &t.inside[i+1], rects[i], p.Frame(graph.ItemIndex(i))
		if fill {
			for _, columns := range level.bands {
				t.stretch(columns, r.Width-2*frame.Side)
			}
			t.stretch(level.rows, r.Height-frame.Top-frame.Bottom)
		}
		t.put(level, graph.Point{X: r.X + frame.Side, Y: r.Y + frame.Top}, needed, rects)
	}
	return rects
}

// join gives a link to the table in which its ends stand apart.
func (t *tables) join(l *graph.Link, at []int) {
	if l.From == l.To && !l.Hidden {
		for _, tag := range l.Labels {
			grid := graph.Grid(t.p.Gap).X
			t.loops[l.From] = max(t.loops[l.From], graph.EvenSteps(tag.Size.Width+4*grid, grid))
		}
	}
	if l.Hidden || l.From == l.To || t.p.Ancestor(l.From, l.To) || t.p.Ancestor(l.To, l.From) {
		return
	}
	from := l.From
	for t.p.Items[from].Parent != graph.NoItem && !t.p.Ancestor(t.p.Items[from].Parent, l.To) {
		from = t.p.Items[from].Parent
	}
	to, holder := l.To, t.p.Items[from].Parent
	for t.p.Items[to].Parent != holder {
		to = t.p.Items[to].Parent
	}
	level := &t.inside[holder+1]
	level.links = append(level.links, joint{link: l, from: at[from], to: at[to]})
}

// measure sizes the columns and rows of a table and returns the size of all.
func (t *tables) measure(level *table, sizes []graph.Size) graph.Size {
	var wide []graph.ItemIndex
	for _, i := range level.items {
		c := t.cells[i]
		for len(level.bands) <= c.Band {
			level.bands = append(level.bands, nil)
		}
		columns := &level.bands[c.Band]
		for len(*columns) < c.Column+c.Span {
			*columns = append(*columns, Track{Gap: t.gap.Width})
		}
		for len(level.rows) <= c.Row {
			level.rows = append(level.rows, Track{Gap: t.gap.Height})
		}
		level.rows[c.Row].Widen(sizes[i].Height)
		if c.Span == 1 {
			(*columns)[c.Column].Widen(sizes[i].Width + t.loops[i])
		} else {
			wide = append(wide, i)
		}
	}
	for _, i := range wide {
		c := t.cells[i]
		t.stretch(level.bands[c.Band][c.Column:c.Column+c.Span], sizes[i].Width+t.loops[i])
	}
	for _, columns := range level.bands {
		widenEmpty(columns)
	}
	widenEmpty(level.rows)
	t.leaveForLinks(level)
	var size graph.Size
	for _, columns := range level.bands {
		size.Width = max(size.Width, length(columns))
	}
	size.Height = length(level.rows)
	return size
}

// widenEmpty makes tracks that hold nothing as large as the smallest other one.
func widenEmpty(tracks []Track) {
	smallest := 0
	for _, t := range tracks {
		if t.Size > 0 && (smallest == 0 || t.Size < smallest) {
			smallest = t.Size
		}
	}
	for i := range tracks {
		tracks[i].Widen(smallest)
	}
}

// leaveForLinks widens the gaps in which links have their texts and bends.
func (t *tables) leaveForLinks(level *table) {
	grid := graph.Grid(t.p.Gap)
	bends, straight := make([]int, len(level.rows)+1), map[int]bool{}
	for _, j := range level.links {
		first, second := min(j.from, j.to), max(j.from, j.to)
		a, b := t.cells[level.items[first]], t.cells[level.items[second]]
		signs := j.link.TailSize.Height + j.link.HeadSize.Height
		if a.Row == b.Row && second == first+1 {
			columns := level.bands[a.Band]
			between := length(columns[a.Column+a.Span-1:b.Column+1]) - columns[a.Column+a.Span-1].Size - columns[b.Column].Size
			for _, tag := range j.link.Labels {
				need := graph.RoundUp(tag.Size.Width+signs+4*grid.X, 2*grid.X)
				columns[b.Column].Gap += max(0, need-between)
				between = max(between, need)
			}
			if !straight[first] {
				straight[first] = true
				continue
			}
		}
		height := 0
		for _, tag := range j.link.Labels {
			height = max(height, tag.Size.Height)
		}
		if height > 0 {
			Leave(level.rows, a.Row+1, graph.RoundUp(height+signs+2*grid.Y, grid.Y))
		}
		if a.Row == b.Row || a.Column != b.Column || b.Row > a.Row+1 {
			bends[a.Row+1]++
		}
		if b.Row > a.Row+1 {
			bends[b.Row]++
		}
	}
	for i, count := range bends {
		if i < len(level.rows) {
			level.rows[i].Gap += max(0, count-2) * grid.Y
		}
	}
}

func length(tracks []Track) int {
	all := 0
	for i, t := range tracks {
		if i > 0 {
			all += t.Gap
		}
		all += t.Size
	}
	return all
}

// stretch shares out what tracks need to reach a length. The first ones take the rest.
func (t *tables) stretch(tracks []Track, need int) {
	step := graph.EvenSteps(1, graph.Grid(t.p.Gap).X)
	rest := need - length(tracks)
	if rest <= 0 || len(tracks) == 0 {
		return
	}
	each := rest / len(tracks) / step * step
	rest -= each * len(tracks)
	for i := range tracks {
		more := min(rest, step)
		tracks[i].Size += each + more
		rest -= more
	}
}

// put places the items of a table whose first cell is at a point.
func (t *tables) put(level *table, at graph.Point, sizes []graph.Size, rects []graph.Rect) {
	grid := graph.Grid(t.p.Gap)
	for _, columns := range level.bands {
		setStarts(columns)
	}
	setStarts(level.rows)
	for _, i := range level.items {
		c := t.cells[i]
		first, last, row := level.bands[c.Band][c.Column], level.bands[c.Band][c.Column+c.Span-1], level.rows[c.Row]
		r := graph.Rect{
			X: at.X + first.Start, Y: at.Y + row.Start,
			Width: last.Start + last.Size - first.Start - t.loops[i], Height: row.Size,
		}
		if c.KeepWidth {
			r.X, r.Width = r.X+graph.Port(r.Width, grid.X)-graph.Port(sizes[i].Width, grid.X), sizes[i].Width
		}
		if c.KeepHeight {
			r.Y, r.Height = r.Y+graph.Port(r.Height, grid.Y)-graph.Port(sizes[i].Height, grid.Y), sizes[i].Height
		}
		rects[i] = r
	}
}
