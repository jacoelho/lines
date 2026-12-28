package layout

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
	"github.com/jacoelho/lines/internal/layout/route"
)

func randomProblem(r *rand.Rand, gap graph.Size) *graph.Problem {
	p := &graph.Problem{Gap: gap, Direction: []diagram.Direction{diagram.Free, diagram.Down, diagram.Right}[r.IntN(3)]}
	containers := r.IntN(3)
	for i := range containers {
		parent := graph.NoItem
		if i > 0 && r.IntN(2) == 0 {
			parent = 0
		}
		p.Items = append(p.Items, graph.Item{
			ID: fmt.Sprint("c", i), Parent: parent, Kind: graph.Container, Heading: graph.Size{Width: gap.Width, Height: gap.Height / 2},
		})
	}
	first := len(p.Items)
	leaves := 3 + r.IntN(8)
	for i := range leaves {
		parent := graph.NoItem
		if containers > 0 && r.IntN(3) > 0 {
			parent = graph.ItemIndex(r.IntN(containers))
		}
		p.Items = append(p.Items, graph.Item{
			ID: fmt.Sprint("n", i), Parent: parent,
			Size: graph.Size{Width: 2*gap.Width + r.IntN(3*gap.Width), Height: max(3, gap.Height+r.IntN(gap.Height))},
		})
	}
	for i := range p.Items[first:] {
		it := &p.Items[first+i]
		it.Rigid = r.IntN(6) == 0
		if r.IntN(6) == 0 {
			it.LongSides, it.Size = true, graph.Size{Width: 3 * gap.Width, Height: 1}
		}
	}
	for i := range leaves + r.IntN(4) {
		l := graph.Link{ID: fmt.Sprint("l", i), From: graph.ItemIndex(first + r.IntN(leaves)), To: graph.ItemIndex(first + r.IntN(leaves))}
		if r.IntN(3) == 0 {
			l.Labels = []graph.Tag{{Size: graph.Size{Width: gap.Width, Height: max(1, gap.Height/2)}}}
		}
		p.Links = append(p.Links, l)
	}
	return p
}

func drawn(t *testing.T, p *graph.Problem) Drawing {
	t.Helper()
	placed, err := place.Place(t.Context(), p, place.Attempt{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	routed, err := route.Route(t.Context(), p, placed.Rects, flows(p))
	if err != nil {
		t.Fatal(err)
	}
	d := trim(p, placed.Rects, routed)
	d.even = placed.Even
	return d
}

func TestImprovementsTakeOutBendsAndKeepTheArrangement(t *testing.T) {
	for name, gap := range map[string]graph.Size{"image": {Width: 24, Height: 24}, "terminal": {Width: 4, Height: 3}} {
		t.Run(name, func(t *testing.T) {
			improved := 0
			for seed := range uint64(300) {
				p := randomProblem(rand.New(rand.NewPCG(seed, 1)), gap)
				before := drawn(t, p)
				rects, points := slices.Clone(before.Rects), slices.Clone(before.Points)
				limit := before.Size.Width
				after, err := improve(t.Context(), p, before, limit)
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				if !slices.Equal(before.Rects, rects) || !slices.EqualFunc(before.Points, points, slices.Equal) {
					t.Fatalf("seed %d: improve changed the drawing it was given", seed)
				}
				if slices.Equal(after.Rects, rects) {
					continue
				}
				improved++
				old, now := measure(p, before), measure(p, after)
				for _, w := range now.defects {
					if !slices.ContainsFunc(old.defects, func(o diagram.Defect) bool { return o.Kind == w.Kind && slices.Equal(o.IDs, w.IDs) }) {
						t.Errorf("seed %d: the drawing has the new defect %+v", seed, w)
					}
				}
				if now.bends >= old.bends || len(now.defects) > len(old.defects) || after.Size.Width > limit {
					t.Errorf("seed %d: %+v in width %d became %+v in width %d", seed, old, limit, now, after.Size.Width)
				}
				checkBoxes(t, seed, p, before, after)
				checkEnds(t, seed, p, after)
			}
			if improved == 0 {
				t.Error("no drawing was improved")
			}
		})
	}
}

func checkBoxes(t *testing.T, seed uint64, p *graph.Problem, before, after Drawing) {
	t.Helper()
	for i, a := range after.Rects {
		it := p.Items[i]
		if it.Kind == graph.Leaf && (a.Width < before.Rects[i].Width || a.Height < before.Rects[i].Height) {
			t.Errorf("seed %d: %s shrank from %+v to %+v", seed, it.ID, before.Rects[i], a)
		}
		if x := before.Rects[i]; it.Rigid && (a.Width != x.Width || a.Height != x.Height) {
			t.Errorf("seed %d: %s must keep its size and grew from %+v to %+v", seed, it.ID, x, a)
		}
		if x := before.Rects[i]; it.LongSides && min(a.Width, a.Height) != min(x.Width, x.Height) {
			t.Errorf("seed %d: the bar %s got thicker, from %+v to %+v", seed, it.ID, x, a)
		}
		if it.Parent != graph.NoItem {
			if o := after.Rects[it.Parent]; a.X <= o.X || a.Y <= o.Y || a.Right() >= o.Right() || a.Bottom() >= o.Bottom() {
				t.Errorf("seed %d: %s at %+v is not inside its container at %+v", seed, it.ID, a, o)
			}
		}
		for j := range i {
			if p.Items[j].Parent != it.Parent {
				continue
			}
			b := after.Rects[j]
			if a.Overlaps(b) {
				t.Errorf("seed %d: %s at %+v covers %s at %+v", seed, it.ID, a, p.Items[j].ID, b)
			}
			if x, y := before.Rects[i], before.Rects[j]; passed(x, y, a, b) || passed(y, x, b, a) {
				t.Errorf("seed %d: %s and %s changed places", seed, it.ID, p.Items[j].ID)
			}
		}
		x, first := before.Rects[i], before.Rects[0]
		if p.Direction == diagram.Down && (a.Height != x.Height || a.Y-after.Rects[0].Y != x.Y-first.Y) ||
			p.Direction == diagram.Right && (a.Width != x.Width || a.X-after.Rects[0].X != x.X-first.X) {
			t.Errorf("seed %d: %s left its layer, from %+v to %+v", seed, it.ID, x, a)
		}
	}
}

// passed reports whether a box that stood before another in one row or column stands behind it there.
func passed(a, b, laterA, laterB graph.Rect) bool {
	row := a.Y < b.Bottom() && b.Y < a.Bottom() && laterA.Y < laterB.Bottom() && laterB.Y < laterA.Bottom()
	column := a.X < b.Right() && b.X < a.Right() && laterA.X < laterB.Right() && laterB.X < laterA.Right()
	return row && a.Right() <= b.X && laterB.Right() <= laterA.X || column && a.Bottom() <= b.Y && laterB.Bottom() <= laterA.Y
}

func checkEnds(t *testing.T, seed uint64, p *graph.Problem, d Drawing) {
	t.Helper()
	meets := func(q graph.Point, b graph.Rect) bool {
		within := b.X <= q.X && q.X <= b.Right() && b.Y <= q.Y && q.Y <= b.Bottom()
		return within && (q.X == b.X || q.X == b.Right() || q.Y == b.Y || q.Y == b.Bottom())
	}
	for i, points := range d.Points {
		l := p.Links[i]
		if a, b := points[0], points[len(points)-1]; !meets(a, d.Rects[l.From]) || !meets(b, d.Rects[l.To]) {
			t.Errorf("seed %d: %s runs from %+v to %+v and misses its boxes %+v and %+v", seed, l.ID, a, b, d.Rects[l.From], d.Rects[l.To])
		}
		for k := 1; k < len(points); k++ {
			if a, b := points[k-1], points[k]; (a.X == b.X) == (a.Y == b.Y) {
				t.Errorf("seed %d: %s has a part from %+v to %+v, want it upright or flat", seed, l.ID, a, b)
			}
		}
	}
}

func TestTextsStayWhereLinksKeepTheirWays(t *testing.T) {
	for name, gap := range map[string]graph.Size{"image": {Width: 24, Height: 24}, "terminal": {Width: 4, Height: 3}} {
		t.Run(name, func(t *testing.T) {
			kept, searched := 0, 0
			for seed := range uint64(100) {
				p := randomProblem(rand.New(rand.NewPCG(seed, 3)), gap)
				for i, it := range p.Items {
					if it.Kind == graph.Leaf && it.Parent != graph.NoItem {
						p.Links = append(p.Links, graph.Link{
							ID: fmt.Sprint("out", i), From: graph.ItemIndex(i), To: it.Parent,
							Labels: []graph.Tag{{Size: graph.Size{Width: gap.Width, Height: 1}}},
						})
					}
				}
				before := drawn(t, p)
				again, err := new(route.Workspace).Reroute(t.Context(), p, before.Rects, flows(p), make([]bool, len(p.Items)), before.Points)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.EqualFunc(again.Points, before.Points, slices.Equal) {
					continue
				}
				kept++
				if again.Searched > 0 {
					searched++
				}
				if !slices.EqualFunc(again.Texts, before.Texts, slices.Equal) {
					t.Errorf("seed %d: the texts were at %v and are now at %v", seed, before.Texts, again.Texts)
				}
			}
			if kept < 90 {
				t.Errorf("only %d of 100 drawings kept the ways of all links", kept)
			}
			if searched > 10 {
				t.Errorf("%d of 100 drawings searched for ways that did not change", searched)
			}
		})
	}
}

func TestImprovementsAddNoDefectOrOverlap(t *testing.T) {
	hidden := func(owner string) diagram.Defect {
		return diagram.Defect{Kind: diagram.BoxCoversLabel, IDs: []string{owner, "box"}}
	}
	over := func(other string) diagram.Defect {
		return diagram.Defect{Kind: diagram.EdgesOverlap, IDs: []string{"a", other}}
	}
	before := quality{defects: []diagram.Defect{hidden("a")}, overlaps: []diagram.Defect{over("b")}, bends: 4, sum: 100}
	for name, c := range map[string]struct {
		defects, overlaps []diagram.Defect
		want              bool
	}{
		"same defect":       {[]diagram.Defect{hidden("a")}, nil, true},
		"no defect":         {nil, nil, true},
		"another defect":    {[]diagram.Defect{hidden("b")}, nil, false},
		"same defect twice": {[]diagram.Defect{hidden("a"), hidden("a")}, nil, false},
		"another overlap":   {nil, []diagram.Defect{over("c")}, true},
		"more overlaps":     {nil, []diagram.Defect{over("b"), over("c")}, false},
	} {
		after := quality{defects: c.defects, overlaps: c.overlaps, bends: 2, sum: 90}
		if got := after.improves(before); got != c.want {
			t.Errorf("%s: improves returns %t, want %t", name, got, c.want)
		}
	}
}

func TestImprovementStopsWhenCancelled(t *testing.T) {
	leaf := func(id string) graph.Item {
		return graph.Item{ID: id, Parent: graph.NoItem, Size: graph.Size{Width: 60, Height: 48}}
	}
	p := &graph.Problem{
		Items: []graph.Item{leaf("a"), leaf("b"), leaf("c"), leaf("d")}, Direction: diagram.Right, Gap: graph.Size{Width: 24, Height: 24},
		Links: []graph.Link{{ID: "ab", From: 0, To: 1}, {ID: "ac", From: 0, To: 2}, {ID: "ad", From: 0, To: 3}, {ID: "db", From: 3, To: 1}},
	}
	d := drawn(t, p)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := improve(ctx, p, d, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("improve returns %v, want %v", err, context.Canceled)
	}
}
