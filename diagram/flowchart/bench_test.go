package flowchart_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// network joins each node to about five near ones.
func network(nodes int, dir diagram.Direction) flowchart.Diagram {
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
		dir  diagram.Direction
	}{{"free", diagram.Free}, {"down", diagram.Down}} {
		for _, nodes := range []int{25, 100, 200, 800, 2000} {
			b.Run(fmt.Sprintf("%s/%d", c.name, nodes), func(b *testing.B) {
				d := network(nodes, c.dir)
				b.ReportAllocs()
				for b.Loop() {
					_, err := svg.Render(b.Context(), d, svg.Options{})
					checkDrawn(b, err)
				}
			})
		}
	}
}

// BenchmarkTopology separates congestion at a shared endpoint from long paths
// and ordinary layered graphs. Sizes count all nodes, including a star's hub.
func BenchmarkTopology(b *testing.B) {
	for _, c := range []struct {
		name string
		d    flowchart.Diagram
	}{
		{"simple", benchmarkChain(3)},
		{"chain/25", benchmarkChain(25)},
		{"chain/100", benchmarkChain(100)},
		{"fan_in/25", benchmarkStar(25, true)},
		{"fan_in/100", benchmarkStar(100, true)},
		{"fan_in/200", benchmarkStar(200, true)},
		{"fan_out/25", benchmarkStar(25, false)},
		{"fan_out/100", benchmarkStar(100, false)},
		{"layered/100", benchmarkLayers(10, 10)},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := svg.Render(b.Context(), c.d, svg.Options{})
				checkDrawn(b, err)
			}
		})
	}
}

func benchmarkNodes(nodes int) flowchart.Diagram {
	d := flowchart.Diagram{Direction: diagram.Down, Nodes: make([]flowchart.Node, nodes)}
	for i := range d.Nodes {
		d.Nodes[i] = flowchart.Node{ID: fmt.Sprintf("n%d", i)}
	}
	return d
}

func benchmarkChain(nodes int) flowchart.Diagram {
	d := benchmarkNodes(nodes)
	for i := 1; i < nodes; i++ {
		d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[i-1].ID, To: d.Nodes[i].ID})
	}
	return d
}

func benchmarkStar(nodes int, inward bool) flowchart.Diagram {
	d := benchmarkNodes(nodes)
	for i := 1; i < nodes; i++ {
		from, to := d.Nodes[0].ID, d.Nodes[i].ID
		if inward {
			from, to = to, from
		}
		d.Edges = append(d.Edges, flowchart.Edge{From: from, To: to})
	}
	return d
}

// Every node connects to two nodes in the next layer, with no self-loops,
// parallel edges or concentration of edges at the final node.
func benchmarkLayers(layers, width int) flowchart.Diagram {
	d := benchmarkNodes(layers * width)
	for layer := range layers - 1 {
		for column := range width {
			from := d.Nodes[layer*width+column].ID
			for offset := range 2 {
				to := d.Nodes[(layer+1)*width+(column+offset)%width].ID
				d.Edges = append(d.Edges, flowchart.Edge{From: from, To: to})
			}
		}
	}
	return d
}

// The same labelled tree exercises both natural layout and the width-fitting
// retries used by terminals. The 67-column case also has acceptance coverage.
func BenchmarkTerminalWidth(b *testing.B) {
	d := benchmarkNodes(12)
	d.Direction = diagram.Free
	for i := range d.Nodes {
		d.Nodes[i].Label = fmt.Sprintf("module%d/package%d", i, i)
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[(i-1)/3].ID, To: d.Nodes[i].ID})
		}
	}
	for _, width := range []int{0, 67} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := terminal.Render(b.Context(), d, terminal.Options{Width: width})
				checkDrawn(b, err)
			}
		})
	}
}

// An edge to the container around its own start can end at many cells. Without a lookup of ends by cell, the
// route search checks each of them at every step, and that dominates the time.
func BenchmarkOwnContainer(b *testing.B) {
	for _, nodes := range []int{10, 40} {
		b.Run(fmt.Sprint(nodes), func(b *testing.B) {
			d := flowchart.Diagram{Direction: diagram.Down}
			box := flowchart.Container{ID: "box"}
			for i := range nodes {
				id := fmt.Sprint("n", i)
				box.Nodes = append(box.Nodes, flowchart.Node{ID: id})
				if i > 0 {
					d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprint("n", (i-1)/2), To: id})
				}
				if i%5 == 0 {
					d.Edges = append(d.Edges, flowchart.Edge{From: id, To: box.ID})
				}
			}
			d.Containers = []flowchart.Container{box}
			b.ReportAllocs()
			for b.Loop() {
				_, err := svg.Render(b.Context(), d, svg.Options{})
				checkDrawn(b, err)
			}
		})
	}
}

func BenchmarkLongEdgeLabels(b *testing.B) {
	const nodes = 60
	d := benchmarkNodes(nodes)
	d.Direction = diagram.Right
	label := strings.Repeat("abcdefg ", 33)
	for i := range d.Nodes {
		d.Nodes[i].Label = label
	}
	for i := range 150 {
		d.Edges = append(d.Edges, flowchart.Edge{
			From: d.Nodes[i%nodes].ID, To: d.Nodes[(i+1+i/nodes)%nodes].ID, Label: label,
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		_, err := terminal.Render(b.Context(), d, terminal.Options{})
		checkDrawn(b, err)
	}
}

func checkDrawn(b *testing.B, err error) {
	b.Helper()
	if _, unclear := errors.AsType[*diagram.DefectsError](err); err != nil && !unclear {
		b.Fatal(err)
	}
}
