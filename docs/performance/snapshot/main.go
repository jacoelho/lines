//go:build ignore

// Snapshot fingerprints complete SVG and terminal results for differential checks.
// Run this file from the root of each checkout, using the same flags and Go version:
//
//	go run docs/performance/snapshot/main.go > snapshot.json
//	go run docs/performance/snapshot/main.go -large > snapshot-large.json
//	go run docs/performance/snapshot/main.go -expanded -large > snapshot-expanded.json
//
// Copy this file into an unmodified checkout to compare it with an optimized one.
// Render errors, including refusals, are records rather than harness failures.
// No elapsed times or absolute paths enter the output. A change of sha256 therefore
// means the returned data, dimensions or node rectangles changed, and a change of
// defects_sha256 means the defects changed.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

type settings struct {
	root, filter, formats string
	large, raw, list      bool
	expanded              bool
	timeout               time.Duration
}

type sample struct {
	name       string
	diagram    diagram.Diagram
	widths     []int
	layout     diagram.Options
	fonts      [][]byte
	formats    []string
	characters terminal.Characters
	coloring   terminal.Coloring
	textWidth  func(string) int
	err        error
}

// SHA256 hashes deterministic JSON of the complete returned Image or Drawing.
// OutputSHA256 hashes exact SVG bytes, or JSON of the terminal's exact Lines
// slice (rather than joined lines, so row boundaries and nil stay distinguishable).
// Defects and their order are retained. Terminal node rectangles are included
// in SHA256 even when an image's visible characters happen to remain unchanged.
type record struct {
	Case          string           `json:"case"`
	Format        string           `json:"format"`
	MaxWidth      int              `json:"max_width"`
	Width         int              `json:"width"`
	Height        int              `json:"height"`
	SHA256        string           `json:"sha256"`
	OutputSHA256  string           `json:"output_sha256"`
	DefectsSHA256 string           `json:"defects_sha256"`
	Defects       []diagram.Defect `json:"defects"`
	ErrorKind     string           `json:"error_kind"`
	Error         string           `json:"error"`
	Result        jsontext.Value   `json:"result,omitempty"`
}

func main() {
	var o settings
	flag.StringVar(&o.root, "root", ".", "repository root containing the Mermaid fixtures")
	flag.StringVar(&o.filter, "filter", "", "include only case names containing this substring")
	flag.StringVar(&o.formats, "formats", "svg,terminal", "comma-separated formats: svg,terminal")
	flag.BoolVar(&o.large, "large", false, "also include network free/down 200, fan-in/out 100 and chain 100")
	flag.BoolVar(&o.expanded, "expanded", false, "also include gallery, directions, shapes, nested containers, labelled bundles, fonts and terminal modes")
	flag.BoolVar(&o.raw, "raw", false, "include the complete deterministic JSON result as well as its hashes")
	flag.BoolVar(&o.list, "list", false, "list selected case names without rendering")
	flag.DurationVar(&o.timeout, "timeout", 0, "optional time limit per render; 0 disables timing-dependent cancellation")
	flag.Parse()
	if err := run(context.Background(), o); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o settings) error {
	if o.timeout < 0 {
		return errors.New("timeout must be non-negative")
	}
	formats, err := selectedFormats(o.formats)
	if err != nil {
		return err
	}
	cases, err := fixtures(o.root, o.expanded)
	if err != nil {
		return err
	}
	cases = append(cases, generated(o.large)...)
	if o.expanded {
		cases = append(cases, expandedCases()...)
	}
	cases = slices.DeleteFunc(cases, func(s sample) bool { return !strings.Contains(s.name, o.filter) })
	slices.SortFunc(cases, func(a, b sample) int { return strings.Compare(a.name, b.name) })
	if len(cases) == 0 {
		return errors.New("no cases match the filter")
	}
	if o.list {
		for _, s := range cases {
			if _, err := fmt.Fprintln(os.Stdout, s.name); err != nil {
				return err
			}
		}
		return nil
	}
	var records []record
	for _, s := range cases {
		for _, format := range formats {
			if len(s.formats) > 0 && !slices.Contains(s.formats, format) {
				continue
			}
			widths := []int{0}
			if format == "terminal" && len(s.widths) > 0 {
				widths = s.widths
			}
			for _, width := range widths {
				r, err := capture(ctx, s, format, width, o)
				if err != nil {
					return fmt.Errorf("%s/%s/%d: %w", s.name, format, width, err)
				}
				records = append(records, r)
			}
		}
	}
	if len(records) == 0 {
		return errors.New("no selected cases support the requested formats")
	}
	slices.SortFunc(records, func(a, b record) int {
		return cmp.Or(strings.Compare(a.Case, b.Case), strings.Compare(a.Format, b.Format), cmp.Compare(a.MaxWidth, b.MaxWidth))
	})
	return json.MarshalWrite(os.Stdout, records, json.Deterministic(true), jsontext.WithIndent("  "), json.FormatNilSliceAsNull(true))
}

func selectedFormats(text string) ([]string, error) {
	formats := strings.Split(text, ",")
	for i := range formats {
		formats[i] = strings.TrimSpace(formats[i])
		if formats[i] != "svg" && formats[i] != "terminal" {
			return nil, fmt.Errorf("unsupported format %q; use svg or terminal", formats[i])
		}
	}
	slices.Sort(formats)
	return slices.Compact(formats), nil
}

func fixtures(root string, expanded bool) ([]sample, error) {
	var cases []sample
	directories := []string{"acceptance/drawing/testdata", "docs/images"}
	if expanded {
		directories = append(directories, "docs/gallery")
	}
	for _, directory := range directories {
		paths, err := filepath.Glob(filepath.Join(root, directory, "*.mmd"))
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return nil, fmt.Errorf("no Mermaid fixtures in %s; run from the repository root or set -root", directory)
		}
		for _, path := range paths {
			text, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			d, err := mermaid.Parse(string(text), mermaid.Options{})
			cases = append(cases, sample{name: directory + "/" + filepath.Base(path), diagram: d, err: err})
		}
	}
	return cases, nil
}

func capture(ctx context.Context, s sample, format string, width int, o settings) (record, error) {
	r := record{Case: s.name, Format: format, MaxWidth: width}
	if s.err != nil {
		r.ErrorKind, r.Error = "parse", s.err.Error()
		return r, nil
	}
	if o.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.timeout)
		defer cancel()
	}
	if format == "svg" {
		image, err := svg.Render(ctx, s.diagram, svg.Options{Layout: s.layout, Fonts: s.fonts})
		return fingerprint(r, image, image.Data, image.Size, err, o.raw)
	}
	drawing, renderErr := terminal.Render(ctx, s.diagram, terminal.Options{
		Width: width, Layout: s.layout, Characters: s.characters, Coloring: s.coloring, TextWidth: s.textWidth,
	})
	output, err := canonical(drawing.Lines)
	if err != nil {
		return record{}, err
	}
	return fingerprint(r, drawing, output, drawing.Size, renderErr, o.raw)
}

func fingerprint(r record, result any, output []byte, size diagram.Size, renderErr error, raw bool) (record, error) {
	data, err := canonical(result)
	if err != nil {
		return record{}, err
	}
	var defects []diagram.Defect
	if unclear, ok := errors.AsType[*diagram.DefectsError](renderErr); ok {
		defects, renderErr = unclear.Defects, nil
	}
	defectData, err := canonical(defects)
	if err != nil {
		return record{}, err
	}
	r.Width, r.Height = size.Width, size.Height
	r.SHA256, r.OutputSHA256, r.DefectsSHA256 = digest(data), digest(output), digest(defectData)
	r.Defects = defects
	if raw {
		r.Result = data
	}
	if renderErr != nil {
		r.ErrorKind, r.Error = errorKind(renderErr), renderErr.Error()
	}
	return r, nil
}

func canonical(value any) ([]byte, error) {
	return json.Marshal(value, json.Deterministic(true), json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true))
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func errorKind(err error) string {
	_, invalid := errors.AsType[*diagram.InvalidError](err)
	_, limited := errors.AsType[*diagram.LimitError](err)
	switch {
	case invalid:
		return "invalid"
	case limited:
		return "limit"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	default:
		return "render"
	}
}

func generated(large bool) []sample {
	cases := []sample{
		{name: "generated/simple", diagram: chain(3)},
		{name: "generated/chain/25", diagram: chain(25)},
		{name: "generated/fan_in/25", diagram: star(25, true)},
		{name: "generated/fan_out/25", diagram: star(25, false)},
		{name: "generated/layered/100", diagram: layers(10, 10)},
		{name: "generated/terminal_width", diagram: widthTree(), widths: []int{0, 67}},
	}
	if large {
		cases = append(cases,
			sample{name: "generated/network/free/200", diagram: network(200, diagram.Free)},
			sample{name: "generated/network/down/200", diagram: network(200, diagram.Down)},
			sample{name: "generated/fan_in/100", diagram: star(100, true)},
			sample{name: "generated/fan_out/100", diagram: star(100, false)},
			sample{name: "generated/chain/100", diagram: chain(100)},
		)
	}
	return cases
}

func nodes(count int) flowchart.Diagram {
	d := flowchart.Diagram{Direction: diagram.Down, Nodes: make([]flowchart.Node, count)}
	for i := range d.Nodes {
		d.Nodes[i] = flowchart.Node{ID: fmt.Sprintf("n%d", i)}
	}
	return d
}

func chain(count int) flowchart.Diagram {
	d := nodes(count)
	for i := 1; i < count; i++ {
		d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[i-1].ID, To: d.Nodes[i].ID})
	}
	return d
}

func star(count int, inward bool) flowchart.Diagram {
	d := nodes(count)
	for i := 1; i < count; i++ {
		from, to := d.Nodes[0].ID, d.Nodes[i].ID
		if inward {
			from, to = to, from
		}
		d.Edges = append(d.Edges, flowchart.Edge{From: from, To: to})
	}
	return d
}

func layers(count, width int) flowchart.Diagram {
	d := nodes(count * width)
	for layer := range count - 1 {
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

// network has the edges of network in diagram/flowchart/bench_test.go, including its target
// clamping, parallel edges and self-loops; changing it would invalidate comparisons.
func network(count int, direction diagram.Direction) flowchart.Diagram {
	random := rand.New(rand.NewPCG(1, 2))
	d := nodes(count)
	d.Direction = direction
	for range count * 5 / 2 {
		a := random.IntN(count)
		d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprint("n", a), To: fmt.Sprint("n", min(count-1, a+1+random.IntN(20)))})
	}
	return d
}

func widthTree() flowchart.Diagram {
	d := nodes(12)
	d.Direction = diagram.Free
	for i := range d.Nodes {
		d.Nodes[i].Label = fmt.Sprintf("module%d/package%d", i, i)
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[(i-1)/3].ID, To: d.Nodes[i].ID})
		}
	}
	return d
}

// expandedCases keeps the generated graphs small enough for complete-result
// checks while varying the geometry and cost rules used by routing. One larger
// rightward star exercises prolonged endpoint congestion; the large
// network and downward 100-node stars remain controlled separately by -large.
func expandedCases() []sample {
	var cases []sample
	largeFan := star(100, true)
	largeFan.Direction = diagram.Right
	cases = append(cases, sample{name: "expanded/fan_in/100/right", diagram: largeFan, formats: []string{"svg"}})
	for _, direction := range []struct {
		name string
		flow diagram.Direction
	}{
		{"free", diagram.Free}, {"down", diagram.Down}, {"up", diagram.Up}, {"right", diagram.Right}, {"left", diagram.Left},
	} {
		cases = append(cases,
			sample{name: "expanded/shapes/" + direction.name, diagram: shapedGraph(direction.flow)},
			sample{name: "expanded/nested/" + direction.name, diagram: nestedGraph(direction.flow), widths: []int{0, 48}},
		)
		for seed := range uint64(3) {
			cases = append(cases, sample{
				name: fmt.Sprintf("expanded/random/%s/%d", direction.name, seed), diagram: randomGraph(seed, direction.flow),
			})
		}
		if direction.flow != diagram.Free {
			d := star(33, true)
			d.Direction = direction.flow
			d.Nodes[0].Shape = flowchart.Diamond
			for i := range d.Edges {
				d.Edges[i].Head = flowchart.Head(i % 4)
				if i%11 == 0 {
					d.Edges[i].Label = fmt.Sprintf("group %d", i/11)
				}
			}
			cases = append(cases, sample{name: "expanded/fan_in/33/" + direction.name, diagram: d})
		}
	}
	for i, seeds := range [][]uint64{{1}, {2, 7}, {3, 1, 2, 2}} {
		cases = append(cases, sample{
			name: fmt.Sprintf("expanded/seeds/%d", i), diagram: shapedGraph(diagram.Down), layout: diagram.Options{Seeds: seeds},
		})
	}
	for _, direction := range []struct {
		name string
		flow diagram.Direction
	}{{"down", diagram.Down}, {"free", diagram.Free}} {
		cases = append(cases, sample{name: "expanded/bundles/" + direction.name, diagram: labelledBundles(direction.flow)})
	}
	cases = append(cases,
		sample{name: "expanded/fonts/mono", diagram: unicodeGraph(), fonts: [][]byte{gomono.TTF}, formats: []string{"svg"}},
		sample{name: "expanded/fonts/bold", diagram: unicodeGraph(), fonts: [][]byte{gobold.TTF}, formats: []string{"svg"}},
		sample{name: "expanded/terminal/ascii", diagram: unicodeGraph(), formats: []string{"terminal"}, characters: terminal.ASCII, widths: []int{0, 32, 67}},
		sample{name: "expanded/terminal/colored", diagram: unicodeGraph(), formats: []string{"terminal"}, coloring: terminal.Colored, widths: []int{0, 32, 67}},
		sample{name: "expanded/terminal/custom_width", diagram: unicodeGraph(), formats: []string{"terminal"}, textWidth: utf8.RuneCountInString, widths: []int{0, 48}},
		sample{name: "expanded/refusal/edge_limit", diagram: chain(6), layout: diagram.Options{MaxEdges: 3}},
	)
	return cases
}

func shapedGraph(direction diagram.Direction) flowchart.Diagram {
	d := nodes(9)
	d.Direction = direction
	labels := []string{"Start", "Read the request", "Queued", "Worker", "Orders DB", "Retry", "Valid?", "Convert", "Archive"}
	for i := range d.Nodes {
		d.Nodes[i].Shape = flowchart.Shape(i)
		d.Nodes[i].Label = labels[i]
		if i%3 == 0 {
			d.Nodes[i].Style = diagram.Style{Fill: diagram.RGB(230, 242, 255), Stroke: diagram.RGB(45, 70, 100)}
		}
		if i > 0 {
			e := flowchart.Edge{From: d.Nodes[i-1].ID, To: d.Nodes[i].ID, Head: flowchart.Head(i % 4), Tail: flowchart.Tail((i + 1) % 4), Line: flowchart.Line(i % 3)}
			if i%3 == 0 {
				e.Label = "continue"
			}
			d.Edges = append(d.Edges, e)
		}
	}
	d.Edges = append(d.Edges,
		flowchart.Edge{From: "n6", To: "n2", Label: "retry"},
		flowchart.Edge{From: "n8", To: "n0"},
		flowchart.Edge{From: "n1", To: "n5"},
		flowchart.Edge{From: "n4", To: "n4"},
	)
	return d
}

func nestedGraph(direction diagram.Direction) flowchart.Diagram {
	return flowchart.Diagram{
		Title: "Nested routes through container borders", Direction: direction,
		Nodes: []flowchart.Node{{ID: "entry", Label: "Incoming requests", Shape: flowchart.Stadium}, {ID: "exit", Label: "Response", Shape: flowchart.Rounded}},
		Containers: []flowchart.Container{{
			ID: "cloud", Label: "Cloud services", Direction: diagram.Right,
			Nodes: []flowchart.Node{{ID: "gateway", Label: "Valid?", Shape: flowchart.Diamond}},
			Containers: []flowchart.Container{{
				ID: "data", Label: "Data systems", Direction: diagram.Up,
				Nodes: []flowchart.Node{{ID: "db", Label: "Orders DB", Shape: flowchart.Cylinder}, {ID: "cache", Label: "Cache", Shape: flowchart.Subroutine}},
				Containers: []flowchart.Container{{
					ID: "cold", Label: "Cold storage", Direction: diagram.Left,
					Nodes: []flowchart.Node{{ID: "backup", Label: "Backup", Shape: flowchart.Hexagon}},
				}},
			}},
		}},
		Edges: []flowchart.Edge{
			{From: "entry", To: "cloud", Label: "open"},
			{From: "entry", To: "data"},
			{From: "cloud", To: "db"},
			{From: "gateway", To: "db", Label: "load"},
			{From: "db", To: "backup", Label: "copy"},
			{From: "backup", To: "gateway"},
			{From: "cache", To: "cloud", Label: "refresh"},
			{From: "db", To: "exit"},
			{From: "cold", To: "exit"},
			{From: "entry", To: "entry", Label: "again"},
		},
	}
}

func labelledBundles(direction diagram.Direction) flowchart.Diagram {
	d := nodes(4)
	d.Direction = direction
	d.Nodes[0].Label, d.Nodes[1].Label = "Queue", "Worker"
	d.Nodes[2].Label, d.Nodes[3].Label = "Log", "Result"
	for i := range 6 {
		d.Edges = append(d.Edges, flowchart.Edge{
			From: "n0", To: "n1", Label: fmt.Sprintf("command %d", i),
			Head: flowchart.Head(i % 4), Tail: flowchart.Tail((i + 1) % 4), Line: flowchart.Line(i % 3),
		})
	}
	for i := range 3 {
		d.Edges = append(d.Edges, flowchart.Edge{From: "n1", To: "n0", Label: fmt.Sprintf("reply %d", i)})
	}
	d.Edges = append(d.Edges,
		flowchart.Edge{From: "n0", To: "n0", Label: "retry"},
		flowchart.Edge{From: "n1", To: "n1", Label: "poll"},
		flowchart.Edge{From: "n0", To: "n2", Label: "audit"},
		flowchart.Edge{From: "n1", To: "n3", Label: "done"},
		flowchart.Edge{From: "n2", To: "n3", Label: "merge"},
	)
	return d
}

func randomGraph(seed uint64, direction diagram.Direction) flowchart.Diagram {
	random := rand.New(rand.NewPCG(seed+11, 29))
	d := nodes(7 + int(seed))
	d.Direction = direction
	for i := range d.Nodes {
		d.Nodes[i].Shape = flowchart.Shape(random.IntN(9))
		d.Nodes[i].Label = fmt.Sprintf("node %d", i)
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[i-1].ID, To: d.Nodes[i].ID})
		}
	}
	for i := range len(d.Nodes) + 2 {
		e := flowchart.Edge{From: d.Nodes[random.IntN(len(d.Nodes))].ID, To: d.Nodes[random.IntN(len(d.Nodes))].ID, Head: flowchart.Head(random.IntN(4))}
		if i%4 == 0 {
			e.Label = fmt.Sprintf("route %d", i)
		}
		d.Edges = append(d.Edges, e)
	}
	return d
}

func unicodeGraph() flowchart.Diagram {
	d := nodes(6)
	d.Title = "Requests, accents and wide characters"
	d.Direction = diagram.Free
	labels := []string{"Olá, ação", "Ελληνικά", "Привет", "🚀 Deploy ✅", "module/path/with/a/long/name", "First line\nsecond line"}
	for i := range d.Nodes {
		d.Nodes[i].Label = labels[i]
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[(i-1)/2].ID, To: d.Nodes[i].ID})
		}
	}
	d.Nodes[0].Style = diagram.Style{Fill: diagram.RGB(200, 225, 245), Text: diagram.RGB(20, 40, 60)}
	d.Edges = append(d.Edges, flowchart.Edge{From: "n4", To: "n2", Label: "café"})
	return d
}
