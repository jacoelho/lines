package route

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestDrawFindsCheapestPath(t *testing.T) {
	t.Parallel()
	for _, gap := range []graph.Size{{Width: 4, Height: 4}, {Width: 4, Height: 3}, {Width: 40, Height: 40}} {
		t.Run(fmt.Sprintf("gap %dx%d", gap.Width, gap.Height), func(t *testing.T) {
			t.Parallel()
			meeting := 0
			for seed := range uint64(15) {
				r := crowdedRouter(t, gap, rand.New(rand.NewPCG(seed, 1)))
				for i, link := range r.p.Links {
					if link.From == link.To {
						continue
					}
					l := graph.LinkIndex(i)
					r.remove(l)
					prices := pricesOf(r, l)
					want := prices.cheapest() // before draw adds guides beside the path
					if err := r.draw(l); err != nil {
						t.Fatal(err)
					}
					if got := prices.path(t, r.paths[l]); got != want {
						t.Errorf("seed %d: link %d costs %d, and the cheapest path %d", seed, l, got, want)
					}
					if r.disturbed(l) {
						meeting++
					}
				}
			}
			if meeting == 0 {
				t.Error("no path meets another link or a text")
			}
		})
	}
}

// crowdedRouter returns a router that has drawn links and texts around two leaves, and a container with two more.
func crowdedRouter(t *testing.T, gap graph.Size, random *rand.Rand) *router {
	t.Helper()
	const container = 0 // items stand before those that they hold
	grid := graph.Grid(gap)
	size := func(width, height int) graph.Size { return graph.Size{Width: width * grid.X, Height: height * grid.Y} }
	rect := func(x, y, width, height int) graph.Rect {
		return graph.Rect{X: x * grid.X, Y: y * grid.Y, Width: width * grid.X, Height: height * grid.Y}
	}
	leaf := func(x, y int) graph.Rect {
		return rect(x+random.IntN(3), y+random.IntN(3), 3+random.IntN(6), 3+random.IntN(3))
	}
	p := &graph.Problem{
		Gap: gap,
		Items: []graph.Item{
			{Parent: graph.NoItem, Kind: graph.Container, Heading: size(5, 1)},
			{Parent: container}, {Parent: container, LongSides: true}, {Parent: graph.NoItem}, {Parent: graph.NoItem},
		},
	}
	rects := []graph.Rect{rect(15, 0, 28, 28), leaf(20, 5), leaf(20+random.IntN(8), 16), leaf(0, 0), leaf(0, 14)}
	directions := []diagram.Direction{diagram.Free, diagram.Right, diagram.Down, diagram.Left, diagram.Up}
	var flows []diagram.Direction
	for range 16 {
		link := graph.Link{
			From: graph.ItemIndex(random.IntN(len(p.Items))), To: graph.ItemIndex(random.IntN(len(p.Items))),
			TailSize: size(random.IntN(4), random.IntN(2)), HeadSize: size(random.IntN(4), random.IntN(2)),
		}
		if random.IntN(2) == 0 {
			link.Labels = []graph.Tag{{Size: size(1+random.IntN(6), 1)}}
		}
		p.Links = append(p.Links, link)
		flows = append(flows, directions[random.IntN(len(directions))])
	}
	r, err := new(Workspace).newRouter(t.Context(), p, rects, flows)
	if err != nil {
		t.Fatal(err)
	}
	r.stretched = make([]bool, len(p.Items))
	r.stretched[3] = true
	if _, err := r.settle(); err != nil {
		t.Fatal(err)
	}
	return r
}

// prices tells what the parts of a path of one link cost, one step at a time.
type prices struct {
	r             *router
	l             graph.LinkIndex
	starts, goals map[state]cost // by the first and the last state of a path
}

func pricesOf(r *router, l graph.LinkIndex) prices {
	link := r.p.Links[l]
	s := prices{r, l, map[state]cost{}, map[state]cost{}}
	price := func(d door, width int) cost { return d.extra + r.crowd(l, d, width) + r.meet(l, d.at, arm(d.out)) }
	for _, d := range r.doors(l, link.From, link.To, leaving) {
		s.starts[stateOf(d.at, d.out)] = price(d, link.TailSize.Width)
	}
	for _, d := range r.doors(l, link.To, link.From, arriving) {
		s.goals[stateOf(d.at, d.out.opposite())] = price(d, link.HeadSize.Width)
	}
	return s
}

// step returns the cost of going on to the next cell in the given heading, and false when the way is blocked.
func (s prices) step(from state, begins bool, to heading) (cost, bool) {
	r := s.r
	c, h := from.split()
	bends := to != h
	if to == h.opposite() || bends && (begins || !s.mayBend(c, to)) || r.leaves(c, to) {
		return 0, false
	}
	here, there := r.cells[c], r.cells[c+r.delta[to]]
	door, arrives := s.goals[stateOf(c+r.delta[to], to)]
	if !arrives && !r.passable(s.l, c+r.delta[to]) {
		return 0, false
	}
	total, along := r.stepX, flatWall
	if !to.flat() {
		total, along = r.stepY, steepWall
	}
	if !begins {
		total += r.meet(s.l, c, arm(h.opposite())|arm(to))
	}
	if bends {
		total += bendCost
		if here.walls != 0 {
			total += wallCost
		}
	}
	if here.owner == there.owner && here.walls&there.walls&along != 0 {
		total += wallCost
	}
	if there.text != noText && there.text != textOf(s.l) {
		total += textCost
	}
	switch {
	case arrives && bends:
		total += door + stubCost
	case arrives:
		total += door
	case there.near > 0:
		total += nearCost
	}
	return total, true
}

// mayBend reports whether a path may bend into a heading at a cell: along a guide, or straight towards the target.
func (s prices) mayBend(c cell, to heading) bool {
	r := s.r
	x, y := r.place(c)
	target := r.rects[r.p.Links[s.l].To]
	if to.flat() {
		return r.cells[c].guides&flatGuide != 0 || r.row(target.Y) <= y && y <= r.row(target.Bottom())
	}
	return r.cells[c].guides&steepGuide != 0 || r.column(target.X) <= x && x <= r.column(target.Right())
}

func (s prices) path(t *testing.T, path []step) cost {
	t.Helper()
	headingOf := func(i int) heading {
		h := slices.Index(s.r.delta[:], path[i+1].at-path[i].at)
		if h < 0 {
			t.Fatalf("path %v has a gap after step %d", path, i)
		}
		return heading(h)
	}
	at := stateOf(path[0].at, headingOf(0))
	total, ok := s.starts[at]
	if !ok {
		t.Fatalf("path %v starts at no door", path)
	}
	want := make([]arms, len(path)) // implied by the cells
	for i := range path[1:] {
		h := headingOf(i)
		want[i] |= arm(h)
		want[i+1] |= arm(h.opposite())
		price, ok := s.step(at, i == 0, h)
		if !ok {
			t.Fatalf("path %v is blocked after step %d", path, i)
		}
		total += price
		at = stateOf(path[i+1].at, h)
	}
	for i, s := range path {
		if s.arms != want[i] {
			t.Fatalf("path %v has arms %04b at step %d, want %04b", path, s.arms, i, want[i])
		}
	}
	if _, ok := s.goals[at]; !ok {
		t.Fatalf("path %v ends at no door", path)
	}
	return total
}

// cheapest tries every allowed bend until no path gets cheaper.
func (s prices) cheapest() cost {
	least := unreached
	known := slices.Repeat([]cost{unreached}, len(s.r.cells)*int(headings))
	var changed []state
	extend := func(from state, begins bool, spent cost) {
		for to := range headings {
			price, ok := s.step(from, begins, to)
			if !ok {
				continue
			}
			c, _ := from.split()
			next, total := stateOf(c+s.r.delta[to], to), spent+price
			if _, arrives := s.goals[next]; arrives {
				least = min(least, total)
				continue
			}
			if total < known[next] {
				known[next] = total
				changed = append(changed, next)
			}
		}
	}
	for start, spent := range s.starts {
		extend(start, true, spent)
	}
	for len(changed) > 0 {
		next := changed[0]
		changed = changed[1:]
		extend(next, false, known[next])
	}
	return least
}
