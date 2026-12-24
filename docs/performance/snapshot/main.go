//go:build ignore

// Snapshot fingerprints complete SVG and terminal results for differential checks.
// Run this file from the root of each checkout, using the same flags and Go version:
//
//	go run docs/performance/snapshot/main.go > snapshot.json
//	go run docs/performance/snapshot/main.go -large > snapshot-large.json
//
// Copy this file into an unmodified checkout to compare it with an optimized one.
// Render errors, including refusals, are records rather than harness failures.
// No elapsed times or absolute paths enter the output. A SHA256 change therefore
// means the returned data, dimensions, node rectangles or warnings changed.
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

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/flowchart"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/svg"
	"github.com/jacoelho/lines/terminal"
)

type settings struct {
	root, filter, formats string
	large, raw, list      bool
	timeout               time.Duration
}

type sample struct {
	name    string
	diagram lines.Diagram
	widths  []int
	err     error
}

// SHA256 hashes deterministic JSON of the complete returned Image or Drawing.
// OutputSHA256 hashes exact SVG bytes, or JSON of the terminal's exact Lines
// slice (rather than joined lines, so row boundaries and nil stay distinguishable).
// Warnings and their order are retained. Terminal node rectangles are included
// in SHA256 even when an image's visible characters happen to remain unchanged.
type record struct {
	Case           string          `json:"case"`
	Format         string          `json:"format"`
	MaxWidth       int             `json:"max_width"`
	Width          int             `json:"width"`
	Height         int             `json:"height"`
	SHA256         string          `json:"sha256"`
	OutputSHA256   string          `json:"output_sha256"`
	WarningsSHA256 string          `json:"warnings_sha256"`
	Warnings       []lines.Warning `json:"warnings"`
	ErrorKind      string          `json:"error_kind"`
	Error          string          `json:"error"`
	Result         jsontext.Value  `json:"result,omitempty"`
}

func main() {
	var o settings
	flag.StringVar(&o.root, "root", ".", "repository root containing the Mermaid fixtures")
	flag.StringVar(&o.filter, "filter", "", "include only case names containing this substring")
	flag.StringVar(&o.formats, "formats", "svg,terminal", "comma-separated formats: svg,terminal")
	flag.BoolVar(&o.large, "large", false, "also include network free/down 200, fan-in/out 100 and chain 100")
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
	cases, err := fixtures(o.root)
	if err != nil {
		return err
	}
	cases = append(cases, generated(o.large)...)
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

func fixtures(root string) ([]sample, error) {
	var cases []sample
	for _, directory := range []string{"acceptance/drawing/testdata", "docs/images"} {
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
		image, err := svg.Render(ctx, s.diagram, svg.Options{})
		return fingerprint(r, image, image.Data, image.Size, image.Warnings, err, o.raw)
	}
	drawing, renderErr := terminal.Render(ctx, s.diagram, terminal.Options{Width: width})
	output, err := canonical(drawing.Lines)
	if err != nil {
		return record{}, err
	}
	return fingerprint(r, drawing, output, drawing.Size, drawing.Warnings, renderErr, o.raw)
}

func fingerprint(r record, result any, output []byte, size lines.Size, warnings []lines.Warning, renderErr error, raw bool) (record, error) {
	data, err := canonical(result)
	if err != nil {
		return record{}, err
	}
	warningData, err := canonical(warnings)
	if err != nil {
		return record{}, err
	}
	r.Width, r.Height = size.Width, size.Height
	r.SHA256, r.OutputSHA256, r.WarningsSHA256 = digest(data), digest(output), digest(warningData)
	r.Warnings = warnings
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
	var invalid *lines.InvalidError
	switch {
	case errors.As(err, &invalid):
		return "invalid"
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
			sample{name: "generated/network/free/200", diagram: network(200, lines.Free)},
			sample{name: "generated/network/down/200", diagram: network(200, lines.Down)},
			sample{name: "generated/fan_in/100", diagram: star(100, true)},
			sample{name: "generated/fan_out/100", diagram: star(100, false)},
			sample{name: "generated/chain/100", diagram: chain(100)},
		)
	}
	return cases
}

func nodes(count int) flowchart.Diagram {
	d := flowchart.Diagram{Direction: lines.Down, Nodes: make([]flowchart.Node, count)}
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

// network is the original flowchart/bench_test.go workload, including its target
// clamping, parallel edges and self-loops; changing it would invalidate comparisons.
func network(count int, direction lines.Direction) flowchart.Diagram {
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
	d.Direction = lines.Free
	for i := range d.Nodes {
		d.Nodes[i].Label = fmt.Sprintf("module%d/package%d", i, i)
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[(i-1)/3].ID, To: d.Nodes[i].ID})
		}
	}
	return d
}
