// Command layout-comparison measures public, in-process layout entry points.
// Input construction, result inspection and JSON encoding are outside timing.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2dagrelayout"
	"github.com/d2lang/d2/d2layouts/d2talalayout"
	"github.com/d2lang/d2/d2target"
	"github.com/d2lang/d2/lib/geo"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

type edge struct{ From, To int }
type input struct {
	Name  string
	Nodes int
	Edges []edge
	Free  bool
}

type point struct{ X, Y float64 }
type box struct{ X, Y, Width, Height float64 }
type geometry struct {
	Boxes    []box
	Routes   [][]point
	Warnings int
}

type result struct {
	Engine                string   `json:"engine"`
	Case                  string   `json:"case"`
	Sample                int      `json:"sample"`
	Warmup                bool     `json:"warmup"`
	Nodes                 int      `json:"nodes"`
	Edges                 int      `json:"edges"`
	SelfLoops             int      `json:"self_loops"`
	DuplicatePairs        int      `json:"duplicate_pairs"`
	MaximumInDegree       int      `json:"maximum_in_degree"`
	Seeds                 []uint64 `json:"seeds,omitempty"`
	Nanoseconds           int64    `json:"nanoseconds"`
	Bytes                 uint64   `json:"bytes"`
	Allocations           uint64   `json:"allocations"`
	Width                 float64  `json:"width"`
	Height                float64  `json:"height"`
	Segments              int      `json:"segments"`
	Bends                 int      `json:"bends"`
	NonOrthogonalSegments int      `json:"non_orthogonal_segments"`
	Warnings              int      `json:"warnings"`
	Error                 string   `json:"error,omitempty"`
}

func main() {
	engine := flag.String("engine", "lines", "lines, tala, tala-orthogonal or dagre")
	cases := flag.String("cases", "simple,chain/25,fan_in/25,fan_out/25,layered/100,network/100", "comma-separated exact case names")
	count := flag.Int("count", 3, "measured repetitions per case")
	warmup := flag.Int("warmup", 1, "warm-up repetitions per case")
	seedText := flag.String("seeds", "1,2,3", "same seed list for lines and TALA; not applicable to Dagre")
	timeout := flag.Duration("timeout", 60*time.Second, "deadline per layout")
	artifacts := flag.String("artifacts", "", "optional output directory for first measured geometry per case")
	flag.Parse()
	if *count < 1 || *warmup < 0 {
		fail(fmt.Errorf("invalid repetition count"))
	}
	if *engine != "lines" && *engine != "tala" && *engine != "tala-orthogonal" && *engine != "dagre" {
		fail(fmt.Errorf("unknown engine %q", *engine))
	}
	var seeds []uint64
	for _, s := range strings.Split(*seedText, ",") {
		n, err := strconv.ParseUint(s, 10, 63)
		if err != nil {
			fail(err)
		}
		seeds = append(seeds, n)
	}
	if *artifacts != "" {
		if err := os.MkdirAll(*artifacts, 0755); err != nil {
			fail(err)
		}
	}
	meta := map[string]any{"type": "environment", "go": runtime.Version(), "gomaxprocs": runtime.GOMAXPROCS(0), "goos": runtime.GOOS, "goarch": runtime.GOARCH, "initial_node_size": []int{100, 60}, "lines_gap": []int{40, 40}}
	if bi, ok := debug.ReadBuildInfo(); ok {
		meta["build"] = bi
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(meta); err != nil {
		fail(err)
	}
	failed := false
	for _, name := range strings.Split(*cases, ",") {
		in, err := makeInput(name)
		if err != nil {
			fail(err)
		}
		facts := topology(in)
		for sample := -*warmup; sample < *count; sample++ {
			run, inspect := prepare(*engine, in, seeds)
			ctx, cancel := context.WithTimeout(context.Background(), *timeout)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			err := run(ctx)
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			cancel()
			r := facts
			r.Engine, r.Case, r.Sample, r.Warmup = *engine, name, sample, sample < 0
			r.Nanoseconds, r.Bytes, r.Allocations = elapsed.Nanoseconds(), after.TotalAlloc-before.TotalAlloc, after.Mallocs-before.Mallocs
			if *engine != "dagre" {
				r.Seeds = seeds
			}
			if err != nil {
				r.Error = err.Error()
				failed = true
			} else {
				g := inspect()
				if err = measure(in, g, &r); err != nil {
					r.Error = err.Error()
					failed = true
				}
				if sample == 0 && *artifacts != "" {
					data, err := json.MarshalIndent(struct {
						Input    input
						Geometry geometry
					}{in, g}, "", "  ")
					if err != nil {
						fail(err)
					}
					path := *artifacts + "/" + *engine + "_" + strings.ReplaceAll(name, "/", "_") + ".json"
					if err := os.WriteFile(path, data, 0644); err != nil {
						fail(err)
					}
				}
			}
			if err := enc.Encode(r); err != nil {
				fail(err)
			}
			if r.Error != "" {
				break
			}
		}
	}
	if failed {
		os.Exit(1)
	}
}

// topology returns a result with only the facts that depend on the input alone.
func topology(in input) result {
	r := result{Nodes: in.Nodes, Edges: len(in.Edges)}
	degree := make([]int, in.Nodes)
	pairs := make(map[edge]bool)
	for _, e := range in.Edges {
		if e.From == e.To {
			r.SelfLoops++
		}
		if pairs[e] {
			r.DuplicatePairs++
		}
		pairs[e] = true
		degree[e.To]++
		r.MaximumInDegree = max(r.MaximumInDegree, degree[e.To])
	}
	return r
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(2) }

func makeInput(name string) (input, error) {
	in := input{Name: name}
	if name == "simple" {
		name = "chain/3"
	}
	kind, size, ok := strings.Cut(name, "/")
	if !ok {
		return in, fmt.Errorf("invalid case %q", name)
	}
	n, err := strconv.Atoi(size)
	if err != nil || n < 2 {
		return in, fmt.Errorf("invalid node count %q", size)
	}
	in.Nodes = n
	switch kind {
	case "chain":
		for i := 1; i < n; i++ {
			in.Edges = append(in.Edges, edge{i - 1, i})
		}
	case "fan_in", "fan_out":
		for i := 1; i < n; i++ {
			e := edge{0, i}
			if kind == "fan_in" {
				e = edge{i, 0}
			}
			in.Edges = append(in.Edges, e)
		}
	case "network", "network_free":
		in.Free = kind == "network_free"
		r := rand.New(rand.NewPCG(1, 2))
		for range n * 5 / 2 {
			a := r.IntN(n)
			in.Edges = append(in.Edges, edge{a, min(n-1, a+1+r.IntN(20))})
		}
	case "layered":
		if n%10 != 0 {
			return in, fmt.Errorf("layered count must be divisible by 10")
		}
		for layer := range n/10 - 1 {
			for col := range 10 {
				for off := range 2 {
					in.Edges = append(in.Edges, edge{layer*10 + col, (layer+1)*10 + (col+off)%10})
				}
			}
		}
	default:
		return in, fmt.Errorf("unknown case %q", name)
	}
	return in, nil
}

func prepare(engine string, in input, seeds []uint64) (func(context.Context) error, func() geometry) {
	if engine == "lines" {
		d := flowchart.Diagram{Direction: diagram.Down}
		if in.Free {
			d.Direction = diagram.Free
		}
		for i := range in.Nodes {
			d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i)})
		}
		for _, e := range in.Edges {
			d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprintf("n%d", e.From), To: fmt.Sprintf("n%d", e.To)})
		}
		m := diagram.Medium{Measure: func(string, diagram.TextRole) diagram.Size { return diagram.Size{Width: 80, Height: 40} }, Padding: diagram.Size{Width: 10, Height: 10}, Gap: diagram.Size{Width: 40, Height: 40}}
		var scene diagram.Scene
		run := func(ctx context.Context) error {
			var err error
			scene, err = d.Arrange(ctx, m, diagram.Options{Seeds: seeds})
			return err
		}
		inspect := func() geometry {
			g := geometry{Warnings: len(scene.Warnings)}
			for _, b := range scene.Boxes {
				g.Boxes = append(g.Boxes, box{float64(b.Rect.X), float64(b.Rect.Y), float64(b.Rect.Width), float64(b.Rect.Height)})
			}
			for _, l := range scene.Lines {
				p := make([]point, len(l.Points))
				for i, q := range l.Points {
					p[i] = point{float64(q.X), float64(q.Y)}
				}
				g.Routes = append(g.Routes, p)
			}
			return g
		}
		return run, inspect
	}
	g := d2graph.NewGraph()
	if engine == "tala-orthogonal" {
		// An explicit orthogonal layout prevents TALA's dense spline strategy.
		g.Root.Layout = &d2graph.Scalar{Value: d2target.LayoutOrthogonal}
	}
	if !in.Free {
		g.Root.Direction = d2graph.Scalar{Value: "down"}
	}
	for i := range in.Nodes {
		id := fmt.Sprintf("n%d", i)
		o := &d2graph.Object{Graph: g, Parent: g.Root, ID: id, IDVal: id, Box: geo.NewBox(geo.NewPoint(0, 0), 100, 60), Children: make(map[string]*d2graph.Object), Attributes: d2graph.Attributes{Label: d2graph.Scalar{Value: id}, Shape: d2graph.Scalar{Value: "rectangle"}, LabelDimensions: d2target.TextDimensions{Width: 80, Height: 40}}}
		g.Objects = append(g.Objects, o)
		g.Root.Children[id] = o
		g.Root.ChildrenArray = append(g.Root.ChildrenArray, o)
	}
	indexes := make(map[edge]int)
	for _, e := range in.Edges {
		g.Edges = append(g.Edges, &d2graph.Edge{Src: g.Objects[e.From], Dst: g.Objects[e.To], DstArrow: true, Index: indexes[e]})
		indexes[e]++
	}
	opts := d2talalayout.DefaultOptions()
	opts.Seeds = make([]int64, len(seeds))
	for i, s := range seeds {
		opts.Seeds[i] = int64(s)
	}
	opts.MaxConcurrency = min(len(seeds), runtime.GOMAXPROCS(0))
	run := func(ctx context.Context) error {
		if engine == "tala" || engine == "tala-orthogonal" {
			return d2talalayout.Layout(ctx, g, &opts)
		}
		return d2dagrelayout.Layout(ctx, g, nil)
	}
	inspect := func() geometry {
		out := geometry{}
		for _, o := range g.Objects {
			out.Boxes = append(out.Boxes, box{o.TopLeft.X, o.TopLeft.Y, o.Width, o.Height})
		}
		for _, e := range g.Edges {
			p := make([]point, len(e.Route))
			for i, q := range e.Route {
				p[i] = point{q.X, q.Y}
			}
			out.Routes = append(out.Routes, p)
		}
		return out
	}
	return run, inspect
}

func measure(in input, g geometry, r *result) error {
	if len(g.Boxes) != in.Nodes || len(g.Routes) != len(in.Edges) {
		return fmt.Errorf("output lost nodes or edges: %d/%d, %d/%d", len(g.Boxes), in.Nodes, len(g.Routes), len(in.Edges))
	}
	lowX, lowY, highX, highY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	cover := func(p point) error {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
			return fmt.Errorf("nonfinite coordinate")
		}
		lowX, lowY, highX, highY = min(lowX, p.X), min(lowY, p.Y), max(highX, p.X), max(highY, p.Y)
		return nil
	}
	for _, b := range g.Boxes {
		if err := cover(point{b.X, b.Y}); err != nil {
			return err
		}
		if err := cover(point{b.X + b.Width, b.Y + b.Height}); err != nil {
			return err
		}
	}
	for i, path := range g.Routes {
		if len(path) < 2 {
			return fmt.Errorf("edge %d has fewer than two route points", i)
		}
		for j, p := range path {
			if err := cover(p); err != nil {
				return err
			}
			if j == 0 {
				continue
			}
			a := path[j-1]
			if a == p {
				continue
			}
			r.Segments++
			if a.X != p.X && a.Y != p.Y {
				r.NonOrthogonalSegments++
			}
			if j > 1 {
				b := path[j-2]
				if (a.X-b.X)*(p.Y-a.Y) != (a.Y-b.Y)*(p.X-a.X) {
					r.Bends++
				}
			}
		}
	}
	r.Width, r.Height, r.Warnings = highX-lowX, highY-lowY, g.Warnings
	return nil
}
