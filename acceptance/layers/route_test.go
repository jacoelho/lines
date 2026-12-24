package layers_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

func TestEdgesGoAroundForeignBoxesInAnyGraph(t *testing.T) {
	t.Run("edge that skips a layer", func(t *testing.T) {
		d := flowchart.Diagram{Direction: diagram.Down, Nodes: nodes("a", "b", "c"), Edges: edges("a->b", "b->c", "a->c")}
		s := arrange(t, d, imageMedium())
		lineOf(t, s, "a->c")
		for _, hit := range foreignBoxesHit(s) {
			t.Error(hit)
		}
	})

	t.Run("cycle", func(t *testing.T) {
		d := flowchart.Diagram{Direction: diagram.Down, Nodes: nodes("a", "b", "c"), Edges: edges("a->b", "b->c", "c->a")}
		s := arrange(t, d, imageMedium())
		a, b, c := rectOf(t, s, "a"), rectOf(t, s, "b"), rectOf(t, s, "c")
		if a.Y+a.Height > b.Y || b.Y+b.Height > c.Y {
			t.Errorf("a is %+v, b is %+v, c is %+v, want a above b above c", a, b, c)
		}
		back := lineOf(t, s, "c->a")
		if start := back.Points[0]; back.From != "c" || !onBorder(start, c) {
			t.Errorf("c->a runs from %q at %v, want c at its border %+v", back.From, start, c)
		}
		if end := back.Points[len(back.Points)-1]; back.To != "a" || !onBorder(end, a) {
			t.Errorf("c->a runs to %q at %v, want a at its border %+v", back.To, end, a)
		}
		if back.Head != diagram.ArrowMarker || back.Tail != diagram.NoMarker {
			t.Errorf("c->a has head %v at a and tail %v at c, want %v and %v", back.Head, back.Tail, diagram.ArrowMarker, diagram.NoMarker)
		}
		for _, hit := range foreignBoxesHit(s) {
			t.Error(hit)
		}
	})

	t.Run("edge from a node to itself", func(t *testing.T) {
		d := flowchart.Diagram{Direction: diagram.Down, Nodes: nodes("a"), Edges: edges("a->a")}
		s := arrange(t, d, imageMedium())
		a, loop := rectOf(t, s, "a"), lineOf(t, s, "a->a")
		start, end := loop.Points[0], loop.Points[len(loop.Points)-1]
		right, bottom := a.X+a.Width, a.Y+a.Height
		sameSide := (start.X == end.X && (start.X == a.X || start.X == right)) ||
			(start.Y == end.Y && (start.Y == a.Y || start.Y == bottom))
		if !onBorder(start, a) || !onBorder(end, a) || !sameSide {
			t.Errorf("a->a starts at %v and ends at %v, want both on one side of %+v", start, end, a)
		}
		between := loop.Points[1 : len(loop.Points)-1]
		if len(between) == 0 {
			t.Errorf("a->a has points %v, want some between its ends", loop.Points)
		}
		for _, p := range between {
			if p.X >= a.X && p.X <= right && p.Y >= a.Y && p.Y <= bottom {
				t.Errorf("a->a passes %v, want all points between its ends outside %+v", p, a)
			}
		}
	})

	t.Run("100 generated graphs", func(t *testing.T) {
		total := 0
		for seed := uint64(1); seed <= 100; seed++ {
			d := generatedFlowchart(seed)
			s := arrange(t, d, imageMedium())
			if len(s.Lines) != len(d.Edges) {
				t.Errorf("graph of seed %d has %d lines, want its %d edges", seed, len(s.Lines), len(d.Edges))
			}
			hits := foreignBoxesHit(s)
			total += len(hits)
			if len(hits) > 0 {
				t.Logf("graph of seed %d: %s", seed, hits[0])
			}
		}
		if total != 0 {
			t.Errorf("lines touch the inside of a foreign box %d times in all graphs, want 0", total)
		}
	})
}

func foreignBoxesHit(s diagram.Scene) []string {
	var hits []string
	for _, l := range s.Lines {
		for _, b := range s.Boxes {
			if b.ID == l.From || b.ID == l.To {
				continue
			}
			for i := 1; i < len(l.Points); i++ {
				p, q := l.Points[i-1], l.Points[i]
				if max(p.X, q.X) > b.Rect.X && min(p.X, q.X) < b.Rect.X+b.Rect.Width &&
					max(p.Y, q.Y) > b.Rect.Y && min(p.Y, q.Y) < b.Rect.Y+b.Rect.Height {
					hits = append(hits, fmt.Sprintf("line %s from %v to %v touches the inside of %s %+v", l.ID, p, q, b.ID, b.Rect))
				}
			}
		}
	}
	return hits
}

func generatedFlowchart(seed uint64) flowchart.Diagram {
	random := rand.New(rand.NewPCG(seed, 0))
	d := flowchart.Diagram{Direction: diagram.Down}
	for i := range 5 + random.IntN(16) {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
	}
	n := len(d.Nodes)
	used := map[flowchart.Edge]bool{}
	for range n - 1 + random.IntN(n) {
		e := flowchart.Edge{From: d.Nodes[random.IntN(n)].ID, To: d.Nodes[random.IntN(n)].ID}
		if !used[e] {
			used[e] = true
			d.Edges = append(d.Edges, e)
		}
	}
	return d
}
