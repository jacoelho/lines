package flowchart_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/flowchart"
	"github.com/jacoelho/lines/svg"
)

// network joins each node to about five near ones.
func network(nodes int, dir lines.Direction) flowchart.Diagram {
	r := rand.New(rand.NewPCG(1, 2))
	d := flowchart.Diagram{Direction: dir}
	for i := range nodes {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprint("n", i)})
	}
	for range nodes * 5 / 2 {
		a := r.IntN(nodes)
		d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprint("n", a), To: fmt.Sprint("n", min(nodes-1, a+1+r.IntN(20)))})
	}
	return d
}

func BenchmarkRender(b *testing.B) {
	for _, c := range []struct {
		name string
		dir  lines.Direction
	}{{"free", lines.Free}, {"down", lines.Down}} {
		for _, nodes := range []int{25, 100, 200, 800, 2000} {
			b.Run(fmt.Sprintf("%s/%d", c.name, nodes), func(b *testing.B) {
				d := network(nodes, c.dir)
				for b.Loop() {
					if _, err := svg.Render(b.Context(), d, svg.Options{}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
