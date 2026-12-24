package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode/utf8"

	"github.com/jacoelho/lines"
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

func measure(text string, role lines.TextRole) lines.Size {
	if role == lines.EdgeText {
		return lines.Size{Width: 7 * utf8.RuneCountInString(text), Height: 16}
	}
	return lines.Size{Width: 80, Height: 40}
}

func textDimensions(text string, role lines.TextRole) (width, height int) {
	if text == "" {
		return 0, 0
	}
	for _, line := range strings.Split(text, "\n") {
		s := measure(line, role)
		width, height = max(width, s.Width), height+s.Height
	}
	return width, height
}

// These are lines' roomFor dimensions for the shared 80×40 text and 10-unit
// padding, before either layout can stretch a node. Supplying them to D2 gives
// both engines identical initial leaf bounding rectangles, including shapes.
func initialSize(shape string, textWidth, textHeight, padX, padY int) (float64, float64) {
	w, h := textWidth+2*padX, textHeight+2*padY
	switch shape {
	case "diamond":
		w, h = textWidth*3/2+2*padX, textHeight*2+2*padY
	case "circle":
		side := 1
		for side*side < textWidth*textWidth+textHeight*textHeight {
			side++
		}
		w, h = side+padX, side+padX
	case "hexagon":
		w += h / 2
	}
	return float64(w), float64(h)
}

func direction(s string) lines.Direction {
	switch s {
	case "down":
		return lines.Down
	case "up":
		return lines.Up
	case "right":
		return lines.Right
	case "left":
		return lines.Left
	default:
		return lines.Free
	}
}
