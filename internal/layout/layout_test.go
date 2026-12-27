package layout

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestDrawingWithoutDefectsWinsOverSmallerOne(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{{ID: "a", Parent: graph.NoItem}, {ID: "b", Parent: graph.NoItem}},
		Gap:   graph.Size{Width: 4, Height: 3},
	}
	overlapping := Drawing{
		Size:  graph.Size{Width: 15, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 5, Width: 10, Height: 3}},
	}
	apart := Drawing{
		Size:  graph.Size{Width: 30, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 20, Width: 10, Height: 3}},
	}
	got := choose(p, []Drawing{overlapping, apart})
	if got.Size.Width != apart.Size.Width || len(got.Defects) != 0 {
		t.Errorf("chose width %d with defects %v, want width %d without defects", got.Size.Width, got.Defects, apart.Size.Width)
	}
}

func TestGraphWithoutDirectionIsRarelyWorseThanInLayers(t *testing.T) {
	const graphs, mostWorse = 150, 2
	inLayers, worse := 0, 0
	for seed := range uint64(graphs) {
		p := randomProblem(rand.New(rand.NewPCG(seed, 7)), graph.Size{Width: 48, Height: 48})
		p.Direction = diagram.Free
		d, err := Arrange(t.Context(), p, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, layered := measure(p, d), []quality{}
		chosen := false
		for _, flow := range []diagram.Direction{diagram.Right, diagram.Down} {
			if flow == diagram.Right && slices.ContainsFunc(p.Items, func(it graph.Item) bool { return it.LongSides }) {
				continue
			}
			q := *p
			q.Direction = flow
			other, err := Arrange(t.Context(), &q, []uint64{1})
			if err != nil {
				t.Fatal(err)
			}
			layered = append(layered, measure(p, other))
			chosen = chosen || slices.Equal(d.Rects, other.Rects)
		}
		if chosen {
			inLayers++
		}
		if slices.ContainsFunc(layered, func(q quality) bool {
			better := q.bends == got.bends && q.sum < got.sum && len(q.defects) <= len(got.defects) && len(q.overlaps) <= len(got.overlaps)
			return q.improves(got) || chosen && better
		}) {
			worse++
			t.Logf("seed %d: %d bends and a sum of %d, but %+v in layers", seed, got.bends, got.sum, layered)
		}
	}
	if worse > mostWorse {
		t.Errorf("%d of %d graphs are better in layers, want at most %d", worse, graphs, mostWorse)
	}
	if inLayers < 10 {
		t.Errorf("only %d graphs are in layers, too few to check", inLayers)
	}
}

func TestGraphWithoutDirectionKeepsToTheWidth(t *testing.T) {
	fitted := 0
	for seed := range uint64(60) {
		p := randomProblem(rand.New(rand.NewPCG(seed+150, 11)), graph.Size{Width: 48, Height: 48})
		p.Direction = diagram.Free
		natural, err := Arrange(t.Context(), p, nil)
		if err != nil {
			t.Fatal(err)
		}
		limit := natural.Size.Width * 9 / 10
		d, ok, err := Fit(t.Context(), p, nil, limit)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		fitted++
		if d.Size.Width > limit {
			t.Errorf("seed %d: the drawing that fits is %d wide, want at most %d", seed, d.Size.Width, limit)
		}
	}
	if fitted < 40 {
		t.Errorf("only %d of 60 graphs fit into nine tenths of their width, want at least 40", fitted)
	}
}

func TestOneSeedNeedsNoConcurrentUseOfTheMedium(t *testing.T) {
	var running atomic.Int32
	for seed := range uint64(20) {
		p := randomProblem(rand.New(rand.NewPCG(seed, 7)), graph.Size{Width: 48, Height: 48})
		p.Direction = diagram.Free
		for i := range p.Items {
			p.Items[i].Slants = func(graph.Size, graph.Point) bool {
				if running.Add(1) > 1 {
					t.Error("two calls run at the same time")
				}
				time.Sleep(time.Microsecond)
				running.Add(-1)
				return false
			}
		}
		if _, err := Arrange(t.Context(), p, []uint64{1}); err != nil {
			t.Fatal(err)
		}
		if t.Failed() {
			return
		}
	}
}

// The middle of four is halfway between the two in the middle.
func TestBoxStaysInTheMiddleOfTwoBranchesOnBothSides(t *testing.T) {
	const step = 12
	p := &graph.Problem{Gap: graph.Size{Width: 48, Height: 48}, Direction: diagram.Down}
	for i, width := range []int{136, 68, 55, 158, 145, 129, 82, 134} {
		p.Items = append(p.Items, graph.Item{ID: strconv.Itoa(i), Parent: graph.NoItem, Size: graph.Size{Width: width, Height: 48}})
	}
	for i, ends := range [][2]graph.ItemIndex{{0, 2}, {1, 2}, {2, 3}, {2, 4}, {4, 5}, {4, 6}, {7, 0}} {
		p.Links = append(p.Links, graph.Link{ID: strconv.Itoa(i), From: ends[0], To: ends[1]})
	}
	d, err := Arrange(t.Context(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	middle := func(item int) int { return d.Rects[item].X + d.Rects[item].Width/2 }
	branches := []int{middle(0), middle(1), middle(3), middle(4)}
	slices.Sort(branches)
	want := (branches[1] + branches[2]) / 2
	if off := middle(2) - want; max(off, -off) > step {
		t.Errorf("the middle of the box is at %d, want within a step of %d between %v", middle(2), want, branches)
	}
}
