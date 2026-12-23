package layout

import (
	"math/rand/v2"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestDrawingThatFitsWinsDespiteItsDefect(t *testing.T) {
	p := &graph.Problem{
		Items: []graph.Item{{ID: "a", Parent: graph.NoItem}, {ID: "b", Parent: graph.NoItem}},
		Gap:   graph.Size{Width: 4, Height: 3},
	}
	fits := Drawing{
		Size:  graph.Size{Width: 15, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 5, Width: 10, Height: 3}},
	}
	wide := Drawing{
		Size:  graph.Size{Width: 30, Height: 3},
		Rects: []graph.Rect{{Width: 10, Height: 3}, {X: 20, Width: 10, Height: 3}},
	}
	for _, c := range []struct {
		name                     string
		maxWidth, width, defects int
	}{
		{"one fits", 20, 15, 1},
		{"both fit", 30, 30, 0},
		{"none fits", 10, 30, 0},
		{"no limit", 0, 30, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := choose(p, []Drawing{fits, wide}, c.maxWidth)
			if got.Size.Width != c.width || len(got.Defects) != c.defects {
				t.Errorf("chose width %d with %d defects, want width %d with %d", got.Size.Width, len(got.Defects), c.width, c.defects)
			}
		})
	}
}

func TestGraphWithoutDirectionIsRarelyWorseThanInLayers(t *testing.T) {
	const graphs, mostWorse = 150, 2
	inLayers, worse := 0, 0
	for seed := range uint64(graphs) {
		p := randomProblem(rand.New(rand.NewPCG(seed, 7)), graph.Size{Width: 48, Height: 48})
		p.Direction = lines.Free
		d, err := Arrange(t.Context(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		got, layered := measure(p, d), []quality{}
		chosen := false
		for _, flow := range []lines.Direction{lines.Right, lines.Down} {
			if flow == lines.Right && slices.ContainsFunc(p.Items, func(it graph.Item) bool { return it.LongSides }) {
				continue
			}
			q := *p
			q.Direction = flow
			other, err := Arrange(t.Context(), &q, []uint64{1}, 0)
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
			return q.improves(got, 0) || chosen && better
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
		p.Direction = lines.Free
		natural, err := Arrange(t.Context(), p, nil, 0)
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
		if d, err = Arrange(t.Context(), p, nil, limit); err != nil {
			t.Fatal(err)
		}
		if d.Size.Width > limit {
			t.Errorf("seed %d: the drawing is %d wide although another fits into %d", seed, d.Size.Width, limit)
		}
	}
	if fitted < 10 {
		t.Errorf("only %d graphs fit, too few to check", fitted)
	}
}

func TestOneSeedNeedsNoConcurrentUseOfTheMedium(t *testing.T) {
	var running atomic.Int32
	for seed := range uint64(20) {
		p := randomProblem(rand.New(rand.NewPCG(seed, 7)), graph.Size{Width: 48, Height: 48})
		p.Direction = lines.Free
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
		if _, err := Arrange(t.Context(), p, []uint64{1}, 0); err != nil {
			t.Fatal(err)
		}
		if t.Failed() {
			return
		}
	}
}
