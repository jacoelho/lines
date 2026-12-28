package sankey

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
)

const (
	usualHeight = 400 // of the picture, when its labels leave room for it
	leastHeight = 200 // of the bars in a column with many nodes
	barWidth    = 12
	thinnest    = 2 // bar
	between     = 12
	beside      = 6   // space from a bar to its label
	widestLabel = 180 // a longer name takes several lines
	ribbonWidth = 70  // least room for the ribbons between a label and the next column
	passes      = 6
	mostLanes   = 100_000
)

// placed is a node in the picture. Its slot is as high as the larger one of its bar and its label.
type placed struct {
	x, top, bar, slot int
	name              []string
	label             diagram.Size
}

func (p placed) middle() int { return p.top + p.slot/2 }
func (p placed) barTop() int { return p.top + (p.slot-p.bar)/2 }

// hop is the part of a link from one column to the next.
type hop struct {
	ends
	value float64
}

// lanes are the nodes of a flow with a further one in each column that a link passes, so that its ribbon has room beside
// the nodes there. They are joined by hops in place of links.
type lanes struct {
	nodes   []node
	columns [][]int
	hops    []hop
	paths   [][]int // the hops of each link
}

func (f flow) lanes() (lanes, error) {
	column := make([]int, len(f.nodes))
	for c, members := range f.columns {
		for _, i := range members {
			column[i] = c
		}
	}
	passed := 0
	for _, e := range f.ends {
		passed += column[e.to] - column[e.from] - 1
	}
	if err := limit.Check(diagram.Layers, passed, mostLanes); err != nil {
		return lanes{}, err
	}
	nodes := make([]node, len(f.nodes), len(f.nodes)+passed)
	columns := make([][]int, len(f.columns))
	for i, n := range f.nodes {
		nodes[i] = node{name: n.name, amount: n.amount}
	}
	for c, members := range f.columns {
		columns[c] = slices.Clone(members)
	}
	r := lanes{nodes: nodes, columns: columns, paths: make([][]int, len(f.ends))}
	for l, e := range f.ends {
		r.connect(l, e, f.Links[l].Value, column)
	}
	return r, nil
}

func (r *lanes) connect(l int, e ends, value float64, column []int) {
	from := e.from
	for c := column[e.from] + 1; c <= column[e.to]; c++ {
		to := e.to
		if c < column[e.to] {
			to = len(r.nodes)
			r.nodes = append(r.nodes, node{amount: value})
			r.columns[c] = append(r.columns[c], to)
		}
		h := len(r.hops)
		r.hops = append(r.hops, hop{ends{from, to}, value})
		r.paths[l] = append(r.paths[l], h)
		r.nodes[from].out = append(r.nodes[from].out, h)
		r.nodes[to].in = append(r.nodes[to].in, h)
		from = to
	}
}

func (f flow) picture(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	all, err := f.lanes()
	if err != nil {
		return diagram.Scene{}, err
	}
	at := make([]placed, len(all.nodes))
	for i, n := range f.nodes {
		p := &at[i]
		p.name, p.label = lettering.WrapToSize(m, n.name, widestLabel, diagram.MemberText)
		if amount := f.written(n.amount); amount != "" {
			size := m.Measure(amount, diagram.MutedText)
			p.label = diagram.Size{Width: max(p.label.Width, size.Width), Height: p.label.Height + size.Height}
		}
	}
	var size diagram.Size
	for _, column := range all.columns {
		widest := 0
		for _, i := range column {
			at[i].x = size.Width
			widest = max(widest, at[i].label.Width)
		}
		size.Width += barWidth + beside + widest + ribbonWidth
	}
	size.Width -= ribbonWidth
	// Trade height for width at constant area on short flows.
	height := usualHeight
	shorter := max(leastHeight, int(math.Sqrt(float64(size.Width*usualHeight)*2/3)))
	wider := shorter * 3 / 2
	if gaps := len(all.columns) - 1; gaps > 0 && size.Width < usualHeight*3/2 && (m.MaxWidth == 0 || wider <= m.MaxWidth) {
		height = shorter
		extra := wider - size.Width
		for column, members := range all.columns {
			for _, i := range members {
				at[i].x += column * extra / gaps
			}
		}
		size.Width += extra
	}
	scale := all.scale(height)
	for _, column := range all.columns {
		bottom := -between
		for _, i := range column {
			p := &at[i]
			least := 1
			if i < len(f.nodes) {
				least = thinnest
			}
			p.bar = max(least, length(all.nodes[i].amount, scale))
			p.slot = max(p.bar, p.label.Height)
			p.top = bottom + between
			bottom = p.top + p.slot
		}
		size.Height = max(size.Height, bottom)
	}
	if err := all.order(ctx, at, size.Height); err != nil {
		return diagram.Scene{}, err
	}
	s := diagram.Scene{Size: size, Areas: f.ribbons(all, at, scale)}
	for i, n := range f.nodes {
		p := at[i]
		s.Boxes = append(s.Boxes, diagram.Box{
			ID: n.name, Shape: diagram.Bar, Style: f.style(i),
			Rect: diagram.Rect{X: p.x, Y: p.barTop(), Width: barWidth, Height: p.bar},
		})
		y := p.top + (p.slot-p.label.Height)/2
		write := func(line string, role diagram.TextRole) {
			size := m.Measure(line, role)
			s.Texts = append(s.Texts, diagram.Text{
				Owner: n.name, Lines: []string{line}, Role: role,
				Rect: diagram.Rect{X: p.x + barWidth + beside, Y: y, Width: size.Width, Height: size.Height},
			})
			y += size.Height
		}
		for _, line := range p.name {
			write(line, diagram.MemberText)
		}
		if amount := f.written(n.amount); amount != "" {
			write(amount, diagram.MutedText)
		}
	}
	return s, nil
}

// scale returns the units for an amount of 1, with which each column has room for its bars.
func (r lanes) scale(height int) float64 {
	scale := math.Inf(1)
	for _, column := range r.columns {
		total := 0.0
		for _, i := range column {
			total += r.nodes[i].amount
		}
		if total > 0 {
			scale = min(scale, float64(max(leastHeight, height-between*(len(column)-1)))/total)
		}
	}
	if math.IsInf(scale, 1) {
		return 0
	}
	return scale
}

func length(amount, scale float64) int { return int(math.Round(amount * scale)) }

// order moves each node to the height of the nodes it is joined to, by turns those on its left and those on its right, so
// that few ribbons cross.
func (r lanes) order(ctx context.Context, at []placed, height int) error {
	for pass := range passes {
		if err := ctx.Err(); err != nil {
			return err
		}
		columns := slices.Clone(r.columns)
		joined := func(n node) ([]int, func(ends) int) { return n.in, fromOf }
		if pass%2 == 1 {
			slices.Reverse(columns)
			joined = func(n node) ([]int, func(ends) int) { return n.out, toOf }
		}
		for _, column := range columns {
			for _, i := range column {
				links, end := joined(r.nodes[i])
				var sum, weight float64
				for _, l := range links {
					value := r.hops[l].value
					sum += float64(value * float64(at[end(r.hops[l].ends)].middle()))
					weight += value
				}
				if weight > 0 {
					at[i].top = int(math.Round(sum/weight)) - at[i].slot/2
				}
			}
			stack(column, at, height)
		}
	}
	return nil
}

func stack(column []int, at []placed, height int) {
	slices.SortStableFunc(column, func(a, b int) int { return cmp.Compare(at[a].middle(), at[b].middle()) })
	free := 0
	for _, i := range column {
		at[i].top = max(at[i].top, free)
		free = at[i].top + at[i].slot + between
	}
	free = height
	for _, i := range slices.Backward(column) {
		at[i].top = min(at[i].top, free-at[i].slot)
		free = at[i].top - between
	}
}

// ribbons returns the links as areas. At each node they follow each other in the order of their other ends.
func (f flow) ribbons(r lanes, at []placed, scale float64) []diagram.Area {
	type side struct{ top, bottom int }
	from, to := make([]side, len(r.hops)), make([]side, len(r.hops))
	share := func(hops []int, other func(ends) int, p placed, sides []side) {
		hops = slices.Clone(hops)
		slices.SortStableFunc(hops, func(a, b int) int {
			return cmp.Compare(at[other(r.hops[a].ends)].middle(), at[other(r.hops[b].ends)].middle())
		})
		before := 0.0
		for _, h := range hops {
			start := min(length(before, scale), p.bar-1)
			before += r.hops[h].value
			end := min(max(start+1, length(before, scale)), p.bar)
			sides[h] = side{p.barTop() + start, p.barTop() + end}
		}
	}
	for i, n := range r.nodes {
		share(n.out, toOf, at[i], from)
		share(n.in, fromOf, at[i], to)
	}
	areas := make([]diagram.Area, len(r.paths))
	for i, path := range r.paths {
		first, last := r.hops[path[0]], r.hops[path[len(path)-1]]
		area := diagram.Area{
			ID: f.ids[i], Finish: diagram.Sheer, Style: f.style(first.from),
			Start: diagram.Point{X: at[first.from].x + barWidth, Y: from[path[0]].top},
		}
		add := func(x, y int, b diagram.Bend) {
			area.Edges = append(area.Edges, diagram.AreaEdge{To: diagram.Point{X: x, Y: y}, Bend: b})
		}
		for k, h := range path {
			if k > 0 {
				add(at[r.hops[h].from].x+barWidth, from[h].top, diagram.Straight)
			}
			add(at[r.hops[h].to].x, to[h].top, diagram.Wave)
		}
		add(at[last.to].x, to[path[len(path)-1]].bottom, diagram.Straight)
		for k, h := range slices.Backward(path) {
			add(at[r.hops[h].from].x+barWidth, from[h].bottom, diagram.Wave)
			if k > 0 {
				add(at[r.hops[h].from].x, to[path[k-1]].bottom, diagram.Straight)
			}
		}
		areas[i] = area
	}
	return areas
}
