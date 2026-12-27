package route_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
	"github.com/jacoelho/lines/internal/layout/route"
)

// BenchmarkRoute isolates one routing pass from placement, seed selection and
// layout improvement. Fan-in runs to the right; the network runs downwards.
// The ring uses terminal cells and long labels. Other cases use 100 by 60 boxes with 40 by 40 gaps.
func BenchmarkRoute(b *testing.B) {
	for _, c := range []struct {
		name string
		p    *graph.Problem
	}{
		{"fan_in/25", routingFanIn(25)},
		{"fan_in/100", routingFanIn(100)},
		{"network/200", routingNetwork(200)},
		{"ring/60", routingRing()},
	} {
		b.Run(c.name, func(b *testing.B) {
			placed, err := place.Place(b.Context(), c.p, place.Attempt{Seed: 1, Spread: 0})
			if err != nil {
				b.Fatal(err)
			}
			flows := make([]diagram.Direction, len(c.p.Links))
			for i := range flows {
				flows[i] = c.p.Direction
			}
			b.ReportAllocs()
			var searched uint64
			for b.Loop() {
				result, err := route.Route(b.Context(), c.p, placed.Rects, flows)
				if err != nil {
					b.Fatal(err)
				}
				searched += uint64(result.Searched)
			}
			b.ReportMetric(float64(searched)/float64(b.N), "states/op")
		})
	}
}

func routingProblem(nodes int, direction diagram.Direction) *graph.Problem {
	p := &graph.Problem{
		Items:     make([]graph.Item, nodes),
		Direction: direction,
		Gap:       graph.Size{Width: 40, Height: 40},
	}
	for i := range p.Items {
		p.Items[i] = graph.Item{
			ID:     fmt.Sprintf("n%d", i),
			Parent: graph.NoItem,
			Size:   graph.Size{Width: 100, Height: 60},
		}
	}
	return p
}

// The size counts all nodes, including the shared destination at index zero.
func routingFanIn(nodes int) *graph.Problem {
	p := routingProblem(nodes, diagram.Right)
	for i := 1; i < nodes; i++ {
		p.Links = append(p.Links, graph.Link{ID: fmt.Sprintf("e%d", i-1), From: graph.ItemIndex(i), To: 0})
	}
	return p
}

// routingNetwork has the edges of network in diagram/flowchart/bench_test.go, including its clamped targets,
// self-loops and parallel edges.
func routingNetwork(nodes int) *graph.Problem {
	p := routingProblem(nodes, diagram.Down)
	random := rand.New(rand.NewPCG(1, 2))
	for i := range nodes * 5 / 2 {
		a := random.IntN(nodes)
		b := min(nodes-1, a+1+random.IntN(20))
		p.Links = append(p.Links, graph.Link{ID: fmt.Sprintf("e%d", i), From: graph.ItemIndex(a), To: graph.ItemIndex(b)})
	}
	return p
}

func routingRing() *graph.Problem {
	const nodes = 60
	p := routingProblem(nodes, diagram.Right)
	p.Gap = graph.Size{Width: 4, Height: 3}
	for i := range p.Items {
		p.Items[i].Size = graph.Size{Width: 268, Height: 3}
	}
	for i := range 150 {
		p.Links = append(p.Links, graph.Link{
			ID:   fmt.Sprintf("e%d", i),
			From: graph.ItemIndex(i % nodes), To: graph.ItemIndex((i + 1 + i/nodes) % nodes),
			Labels:   []graph.Tag{{Size: graph.Size{Width: 264, Height: 1}}},
			HeadSize: graph.Size{Width: 1, Height: 1},
		})
	}
	return p
}
