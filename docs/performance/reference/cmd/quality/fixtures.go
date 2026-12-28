package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func basic(name, direction string, n int) fixture {
	f := fixture{Name: name, Direction: direction, Nodes: []nodeInput{}, Edges: []edgeInput{}, Notes: []string{}}
	for i := range n {
		id := fmt.Sprintf("n%d", i)
		f.Nodes = append(f.Nodes, nodeInput{ID: id, Label: id, Shape: "rectangle"})
	}
	return f
}

func connect(f *fixture, from, to int, label string) {
	connectIDs(f, f.Nodes[from].ID, f.Nodes[to].ID, label)
}

func connectIDs(f *fixture, from, to, label string) {
	f.Edges = append(f.Edges, edgeInput{ID: fmt.Sprintf("e%d", len(f.Edges)), From: from, To: to, Label: label, Tail: "none", Head: "triangle"})
}

func fixtures() []fixture {
	var all []fixture
	f := basic("chain_8", "down", 8)
	for i := 1; i < len(f.Nodes); i++ {
		connect(&f, i-1, i, "")
	}
	all = append(all, f)

	f = basic("diamond_4", "down", 4)
	for _, e := range [][2]int{{0, 1}, {0, 2}, {1, 3}, {2, 3}} {
		connect(&f, e[0], e[1], "")
	}
	f.Notes = append(f.Notes, "Diamond topology with rectangular nodes; shape-specific docking is tested separately.")
	all = append(all, f)

	f = basic("tree_15", "down", 15)
	for i := 1; i < len(f.Nodes); i++ {
		connect(&f, (i-1)/2, i, "")
	}
	all = append(all, f)

	for _, inward := range []bool{true, false} {
		name := "fan_out_9"
		if inward {
			name = "fan_in_9"
		}
		f = basic(name, "down", 9)
		for i := 1; i < len(f.Nodes); i++ {
			from, to := 0, i
			if inward {
				from, to = to, from
			}
			connect(&f, from, to, "")
		}
		all = append(all, f)
	}

	f = basic("layered_12", "down", 12)
	for layer := range 2 {
		for col := range 4 {
			for offset := range 2 {
				connect(&f, layer*4+col, (layer+1)*4+(col+offset)%4, "")
			}
		}
	}
	all = append(all, f)

	f = basic("cycle_8_free", "free", 8)
	for i := range 8 {
		connect(&f, i, (i+1)%8, "")
	}
	all = append(all, f)

	f = basic("parallel_loop", "down", 4)
	for _, e := range [][2]int{{0, 1}, {0, 1}, {0, 1}, {1, 0}, {1, 1}, {1, 2}, {2, 3}, {0, 3}} {
		connect(&f, e[0], e[1], "")
	}
	f.Notes = append(f.Notes, "Includes three parallel directed edges, a reverse edge, and one self-loop; none may be collapsed during capture.")
	all = append(all, f)

	for _, direction := range []string{"down", "free"} {
		f = basic("network_20_"+direction, direction, 20)
		rng := rand.New(rand.NewPCG(1, 2))
		for range 50 {
			from := rng.IntN(20)
			connect(&f, from, min(19, from+1+rng.IntN(20)), "")
		}
		f.Notes = append(f.Notes, "Benchmark-style PCG(1,2) topology; clamping targets to n19 intentionally creates a sink hotspot, parallel edges and self-loops. It is not a uniform random graph.")
		all = append(all, f)
	}

	f = basic("labelled_workflow", "down", 7)
	for i, label := range []string{"Start", "Receive", "Valid?", "Process", "Reject", "Store", "Done"} {
		f.Nodes[i].Label = label
	}
	f.Nodes[0].Shape, f.Nodes[6].Shape, f.Nodes[2].Shape = "circle", "circle", "diamond"
	for _, e := range []struct {
		from, to int
		label    string
	}{{0, 1, "request"}, {1, 2, "check"}, {2, 3, "yes"}, {2, 4, "no"}, {3, 5, "write"}, {5, 6, "saved"}, {4, 6, "stop"}, {3, 1, "retry"}} {
		connect(&f, e.from, e.to, e.label)
	}
	f.Notes = append(f.Notes, "Start and end use the shared circle/ellipse family; the decision is a diamond.")
	all = append(all, f)

	f = fixture{Name: "nested_architecture", Direction: "right", Notes: []string{"Two nested container levels; container sizes are fitted by each engine, not fixed to leaf dimensions. Includes a child-to-ancestor endpoint."}, Nodes: []nodeInput{
		{ID: "client", Label: "Client", Shape: "rectangle"},
		{ID: "platform", Label: "Platform", Shape: "container", Container: true, Direction: "right"},
		{ID: "gateway", Parent: "platform", Label: "Gateway", Shape: "rectangle"},
		{ID: "worker", Parent: "platform", Label: "Worker", Shape: "rectangle"},
		{ID: "storage", Parent: "platform", Label: "Storage", Shape: "container", Container: true, Direction: "down"},
		{ID: "db", Parent: "storage", Label: "Database", Shape: "rectangle"},
		{ID: "cache", Parent: "storage", Label: "Cache", Shape: "rectangle"},
	}}
	for _, e := range [][3]string{{"client", "gateway", "request"}, {"gateway", "worker", "job"}, {"worker", "db", "save"}, {"db", "cache", "fill"}, {"cache", "gateway", "hit"}, {"worker", "platform", "status"}} {
		connectIDs(&f, e[0], e[1], e[2])
	}
	all = append(all, f)

	f = basic("mixed_shapes_ports", "right", 7)
	for i, shape := range []string{"circle", "rectangle", "diamond", "hexagon", "rectangle", "circle", "hexagon"} {
		f.Nodes[i].Shape = shape
	}
	for i, label := range []string{"Begin", "Inspect", "Ready?", "Prepare", "Queue", "Finish", "Audit"} {
		f.Nodes[i].Label = label
	}
	for _, e := range []struct {
		from, to int
		label    string
	}{{0, 1, "in"}, {1, 2, "test"}, {2, 3, "yes"}, {2, 4, "wait"}, {3, 5, "done"}, {4, 5, "ready"}, {1, 6, "log"}, {6, 2, "review"}, {4, 2, "retry"}} {
		connect(&f, e.from, e.to, e.label)
	}
	f.Edges[6].Tail = "triangle"
	f.Notes = append(f.Notes, "Rectangle, diamond, circle and hexagon outlines; multiple approaches at the decision and one double-arrow connection test actual shape contact and marker clearance.")
	all = append(all, f)

	f = basic("shape_text_stress", "down", 5)
	f.NativeMetrics = true
	f.Nodes[0].Label, f.Nodes[4].Label = "Request", "Complete"
	long := strings.TrimSuffix(strings.Repeat("Confirm payment recipient details\n", 8), "\n")
	for i, shape := range []string{"diamond", "circle", "hexagon"} {
		f.Nodes[i+1].Shape, f.Nodes[i+1].Label = shape, long
		connect(&f, 0, i+1, "")
		connect(&f, i+1, 4, "")
	}
	f.Notes = append(f.Notes,
		"Native-sizing stress case: identical labels and Go font at 14/12 sizes; Lines uses outline.Medium and its own shape fitting, while D2 uses its normal SetDimensions and per-shape padding/fitting.",
		"Eight long text lines probe actual glyph containment in diamond, circle and hexagon outlines. The shape-sizing concern is a hypothesis; inspect native glyph bounds and the PNG before attributing a defect.")
	all = append(all, f)
	for _, original := range all {
		switch original.Name {
		case "labelled_workflow", "nested_architecture", "mixed_shapes_ports":
			native := original
			native.Name += "_native"
			native.NativeMetrics = true
			native.Notes = append(append([]string(nil), original.Notes...), "Native-sizing variant of "+original.Name+": same logical inputs and Go font at 14/12 sizes, with each engine's own text measurement and shape fitting. The controlled original remains a layout-reservation comparison, not a default-typography assessment.")
			all = append(all, native)
		}
	}
	return all
}

func measure(text string, role diagram.TextRole) diagram.Size {
	if role == diagram.EdgeText {
		return diagram.Size{Width: 7 * utf8.RuneCountInString(text), Height: 16}
	}
	return diagram.Size{Width: 80, Height: 40}
}

// initialSize is the size of a leaf before either layout can stretch it. Supplying
// it to D2 gives both engines the same initial rectangles, including shapes.
func initialSize(shape string, text, pad diagram.Size) (float64, float64) {
	s, _ := figure.RoomFor(outlineShape(shape), graph.Size(text), graph.Size(pad))
	return float64(s.Width), float64(s.Height)
}

func outlineShape(name string) diagram.Shape {
	switch name {
	case "diamond":
		return diagram.Diamond
	case "circle":
		return diagram.Circle
	case "hexagon":
		return diagram.Hexagon
	default:
		return diagram.Rectangle
	}
}

func direction(s string) diagram.Direction {
	switch s {
	case "down":
		return diagram.Down
	case "up":
		return diagram.Up
	case "right":
		return diagram.Right
	case "left":
		return diagram.Left
	default:
		return diagram.Free
	}
}

// fanFixtures keeps the calibration and holdout inputs separate from the reviewed regression suite.
func fanFixtures() []fixture {
	var all []fixture
	for _, dir := range []string{"down", "right", "up", "left"} {
		split, counts := "calibrate", []int{3, 5, 6, 8}
		if dir == "up" || dir == "left" {
			split, counts = "holdout", []int{4, 7, 9, 10}
		}
		for _, n := range counts {
			for _, way := range []string{"in", "out"} {
				f := basic(fmt.Sprintf("%s_%s_%s_%d", split, dir, way, n), dir, n+1)
				f.NativeMetrics = split == "holdout"
				for i := 1; i <= n; i++ {
					from, to := 0, i
					if way == "in" {
						from, to = to, from
					}
					connect(&f, from, to, "")
				}
				all = append(all, f)
			}
		}
	}
	return all
}
