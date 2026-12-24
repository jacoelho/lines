// Command quality captures controlled layout geometry for a visual study. Its
// elapsed times are operational diagnostics, not performance benchmark samples.
package main

import (
	"math"
	"net/url"
	"runtime"

	"github.com/jacoelho/lines/diagram"
)

const (
	d2Revision    = "14c73e93c1f779d9fdecbc7b920b4415ff1256de"
	d2Module      = "v0.12.1-0.20261222170825-14c73e93c1f7"
	boundaryError = 0.2
)

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type command struct {
	Verb   string  `json:"verb"`
	Points []point `json:"points,omitempty"`
}

type textBox struct {
	Text          string `json:"text"`
	Kind          string `json:"kind"`
	PlacementKind string `json:"placement_kind"`
	Box           rect   `json:"box"`
}

type textRun struct {
	Text       string  `json:"text"`
	X          float64 `json:"x"`
	Baseline   float64 `json:"baseline"`
	Width      float64 `json:"width"`
	FontSize   int     `json:"font_size"`
	FontFamily string  `json:"font_family"`
	FontWeight string  `json:"font_weight"`
	FontStyle  string  `json:"font_style"`
	Anchor     string  `json:"anchor"`
	AnchorX    float64 `json:"anchor_x"`
	InkBox     *rect   `json:"ink_box,omitempty"`
}

type mark struct {
	Path        []command `json:"path,omitempty"`
	Rect        *rect     `json:"rect,omitempty"`
	Filled      bool      `json:"filled"`
	Stroked     bool      `json:"stroked"`
	StrokeWidth float64   `json:"stroke_width"`
}

type marker struct {
	Kind       string  `json:"kind"`
	NativeKind string  `json:"native_kind"`
	Tip        point   `json:"tip"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Bounds     *rect   `json:"bounds,omitempty"`
	Marks      []mark  `json:"marks,omitempty"`
}

type node struct {
	ID             string    `json:"id"`
	Parent         string    `json:"parent"`
	Label          string    `json:"label"`
	Shape          string    `json:"shape"`
	NativeShape    string    `json:"native_shape"`
	IsContainer    bool      `json:"is_container"`
	X              float64   `json:"x"`
	Y              float64   `json:"y"`
	Width          float64   `json:"width"`
	Height         float64   `json:"height"`
	StrokeWidth    float64   `json:"stroke_width"`
	BorderRadius   float64   `json:"border_radius"`
	Outline        []command `json:"outline"`
	BoundaryPoints []point   `json:"boundary_points"`
	LabelBox       *rect     `json:"label_box,omitempty"`
	LabelBoxes     []textBox `json:"label_boxes"`
	LabelPosition  string    `json:"label_position"`
	TextRuns       []textRun `json:"text_runs,omitempty"`
	NativeMarks    []mark    `json:"native_marks,omitempty"`
}

type edge struct {
	ID              string    `json:"id"`
	From            string    `json:"from"`
	To              string    `json:"to"`
	Label           string    `json:"label"`
	Points          []point   `json:"points"`
	IsCurve         bool      `json:"is_curve"`
	ExportedPoints  []point   `json:"exported_points,omitempty"`
	TailAttachment  point     `json:"tail_attachment"`
	HeadAttachment  point     `json:"head_attachment"`
	RenderPath      []command `json:"render_path"`
	StrokeWidth     float64   `json:"stroke_width"`
	TailMarker      marker    `json:"tail_marker"`
	HeadMarker      marker    `json:"head_marker"`
	LabelBox        *rect     `json:"label_box,omitempty"`
	LabelBoxes      []textBox `json:"label_boxes"`
	LabelPosition   string    `json:"label_position"`
	LabelPercentage *float64  `json:"label_percentage,omitempty"`
	TextRuns        []textRun `json:"text_runs,omitempty"`
	NativeMarks     []mark    `json:"native_marks,omitempty"`
}

type warning struct {
	Kind     string   `json:"kind"`
	Elements []string `json:"elements"`
	Message  string   `json:"message"`
}

type nodeInput struct {
	ID            string  `json:"id"`
	Parent        string  `json:"parent"`
	Label         string  `json:"label"`
	Shape         string  `json:"shape"`
	Container     bool    `json:"is_container"`
	Direction     string  `json:"direction,omitempty"`
	LabelWidth    int     `json:"label_width"`
	LabelHeight   int     `json:"label_height"`
	InitialWidth  float64 `json:"initial_width"`
	InitialHeight float64 `json:"initial_height"`
}

type edgeInput struct {
	ID          string `json:"id"`
	From        string `json:"from"`
	To          string `json:"to"`
	Label       string `json:"label"`
	Tail        string `json:"tail"`
	Head        string `json:"head"`
	LabelWidth  int    `json:"label_width"`
	LabelHeight int    `json:"label_height"`
}

type fixture struct {
	Name          string      `json:"name"`
	Direction     string      `json:"direction"`
	Nodes         []nodeInput `json:"nodes"`
	Edges         []edgeInput `json:"edges"`
	Notes         []string    `json:"notes"`
	NativeMetrics bool        `json:"native_metrics"`
}

type metadata struct {
	LinesRevision  string   `json:"lines_revision"`
	RevisionSource string   `json:"lines_revision_source"`
	BuildRevision  string   `json:"build_vcs_revision,omitempty"`
	BuildModified  *bool    `json:"build_vcs_modified,omitempty"`
	D2Revision     string   `json:"d2_revision"`
	D2Module       string   `json:"d2_module"`
	Go             string   `json:"go"`
	GoArch         string   `json:"goarch"`
	GoMaxProcs     int      `json:"gomaxprocs"`
	NodeTextSize   []int    `json:"node_text_size,omitempty"`
	NodePadding    *[2]int  `json:"node_padding,omitempty"`
	LinesGap       [2]int   `json:"lines_gap"`
	NodeFontSize   int      `json:"node_font_size"`
	EdgeFontSize   int      `json:"edge_font_size"`
	EdgeTextMetric string   `json:"edge_text_metric"`
	BoundaryError  float64  `json:"boundary_error"`
	LayoutMode     string   `json:"layout_mode"`
	PortPolicy     string   `json:"port_policy"`
	LabelGeometry  string   `json:"label_geometry"`
	NativeArtifact string   `json:"native_artifact,omitempty"`
	NativeImage    string   `json:"native_image,omitempty"`
	TextMetricMode string   `json:"text_metric_mode"`
	SizingMode     string   `json:"sizing_mode"`
	SizingPolicy   string   `json:"sizing_policy"`
	Preparation    string   `json:"preparation"`
	Sources        []string `json:"sources"`
}

type capture struct {
	SchemaVersion int       `json:"schema_version"`
	Case          string    `json:"case"`
	Engine        string    `json:"engine"`
	Direction     string    `json:"direction"`
	Seeds         []uint64  `json:"seeds"`
	Status        string    `json:"status"`
	Error         string    `json:"error"`
	ErrorStage    string    `json:"error_stage,omitempty"`
	Nodes         []node    `json:"nodes"`
	Edges         []edge    `json:"edges"`
	Warnings      []warning `json:"warnings"`
	Input         fixture   `json:"input"`
	Metadata      metadata  `json:"metadata"`
	Notes         []string  `json:"notes"`
}

func newCapture(f fixture, engine string, build provenance) capture {
	c := capture{
		SchemaVersion: 1, Case: f.Name, Engine: engine, Direction: f.Direction,
		Seeds: []uint64{1, 2, 3}, Status: "ok", Nodes: []node{}, Edges: []edge{}, Warnings: []warning{}, Input: f,
		Metadata: metadata{
			LinesRevision: build.linesRevision, RevisionSource: build.revisionSource,
			BuildRevision: build.buildVCSRevision, BuildModified: build.buildVCSModified,
			D2Revision: d2Revision, D2Module: d2Module,
			Go: runtime.Version(), GoArch: runtime.GOARCH, GoMaxProcs: runtime.GOMAXPROCS(0),
			NodeTextSize: []int{80, 40}, NodePadding: &[2]int{10, 10}, LinesGap: [2]int{40, 40}, TextMetricMode: "controlled_fixed_node_metrics",
			SizingMode: "controlled_common_boxes", SizingPolicy: "Matched initial leaf boxes from Lines RoomFor; fixed 80x40 node-label reservations and 7-per-rune x16 edge-label reservations",
			NodeFontSize: 14, EdgeFontSize: 12, EdgeTextMetric: "7 units per rune; 16 units per line",
			BoundaryError: boundaryError,
			LabelGeometry: "label_box is the allocated text rectangle; text_runs preserve native baselines, font identity, advances, anchors and outline ink bounds. Lines bounds use the native PNG scale 2; TALA bounds use the embedded Go font at 1/4096-unit precision, not device raster bounds",
			Sources: []string{
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2layouts/d2talalayout/layout.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2layouts/d2talalayout/dense_directed.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2target/connection_path.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2exporter/export.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2renderers/d2svg/d2svg.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2renderers/d2svg/connection_gradient.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/internal/d2renderers/svgassets/svgassets.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2graph/d2graph.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/d2lib/d2.go",
				"https://github.com/d2lang/d2/blob/" + d2Revision + "/internal/d2layouts/d2layouts.go",
			},
		},
		Notes: []string{
			"One successful capture per engine/case, with seeds 1,2,3; this is not a timing study or a human preference experiment.",
			"Native circle and rounded-rectangle primitives are sampled to boundary_error; custom native path commands are retained and flattened with the same tolerance.",
			"Proper intersections, shared runs, endpoint crowding, shape docking and text fit require separate assessments; warning vocabularies are not comparable across engines.",
		},
	}
	if build.linesRevision != "unknown" {
		revision := url.PathEscape(build.linesRevision)
		c.Metadata.Sources = append([]string{
			"https://github.com/jacoelho/lines/blob/" + revision + "/internal/outline/outline.go",
			"https://github.com/jacoelho/lines/blob/" + revision + "/internal/figure/arrange.go",
		}, c.Metadata.Sources...)
	}
	if f.NativeMetrics {
		c.Metadata.SizingMode = "native_engine_sizing"
		c.Notes = append(c.Notes, "Native-sizing track: identical topology, labels, shape families, direction and Go font at explicit 14/12 sizes. Each engine performs its own text measurement, shape fitting and padding; initial and final boxes may differ.")
	} else {
		c.Notes = append(c.Notes, "Controlled-box track: same topology, labels, direction, initial leaf dimensions and supplied label metrics. Engine spacing, refinement and final sizing remain their own policies. This track evaluates layout reservations, not default typography or default D2 shape fitting.")
	}
	if engine == "lines" {
		c.Metadata.Preparation = "flowchart.Diagram.Arrange with controlled or native outline.Medium; outline.Draw and native PNG from the captured Scene"
		c.Metadata.LayoutMode = "lines default orthogonal routing"
		c.Metadata.PortPolicy = "outline.Medium Slants and MarkerSize callbacks retained; fixed Measure, Padding and Gap"
		c.Notes = append(c.Notes, "points are raw Scene rectangle-port routes; use tail_attachment/head_attachment and render_path for actual shape contacts and drawn shafts. Native outline's 20-unit margin is removed from captured Picture coordinates.")
	} else {
		c.Metadata.Preparation = "Manually constructed ordinary D2 graph with supplied dimensions; d2talalayout.Layout then d2exporter.Export and native SVG"
		c.Metadata.LayoutMode = "TALA automatic"
		if engine == "tala_orthogonal" {
			c.Metadata.LayoutMode = "TALA root layout explicitly orthogonal"
		}
		c.Metadata.PortPolicy = "TALA native shape outlines and port policy; authored font sizes keep supplied text metrics from automatic font scaling"
		c.Notes = append(c.Notes, "points are raw D2 graph routes and cubic controls when is_curve=true; exported_points retain exporter rounding. render_path includes native marker/stroke insets and corner rounding.", "TALA does not expose the lines warning taxonomy; an empty warnings array is not evidence that no visual defect exists.")
		c.Notes = append(c.Notes, "Marker marks are the native filled triangle polygons transformed by SVG orient=auto on render_path. Marker tip is the painted tip; attachment is the exported shape port, from which native stroke/border policy can inset the paint.", "TALA text_runs use native SVG middle anchors, label-top plus font-size baselines, allocated-height multiline spacing, and rounded edge-label positions. The embedded QualityGo family is the same Go font used by lines; native rasterization remains renderer-specific.")
		c.Notes = append(c.Notes, "The corpus uses ordinary graph/container scopes, with no named ports, edge endpoints, cycle-layout keywords, grid, sequence or constant-near scopes. D2 LayoutNested therefore adds no extracted-scope routing for these graphs. These captures do not cover the D2 DSL/compiler or those specialized layout pipelines.")
	}
	return c
}

func linesRect(r diagram.Rect) rect {
	return rect{float64(r.X), float64(r.Y), float64(r.Width), float64(r.Height)}
}

func rectPath(b rect) []command {
	return closedPath([]point{{b.X, b.Y}, {b.X + b.Width, b.Y}, {b.X + b.Width, b.Y + b.Height}, {b.X, b.Y + b.Height}})
}

func closedPath(vertices []point) []command {
	out := make([]command, 0, len(vertices)+1)
	verb := "M"
	for _, p := range vertices {
		out = append(out, command{Verb: verb, Points: []point{p}})
		verb = "L"
	}
	return append(out, command{Verb: "Z"})
}

// Curves are flattened by control-polygon distance from the chord. The convex
// hull property bounds the error without mistaking control points for bends.
func flatten(path []command, tolerance float64) []point {
	var out []point
	var start, at point
	appendPoint := func(p point) {
		if len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	var cubic func(point, point, point, point, int)
	cubic = func(a, b, c, d point, depth int) {
		distance := func(p point) float64 {
			dx, dy := d.X-a.X, d.Y-a.Y
			if dx == 0 && dy == 0 {
				return math.Hypot(p.X-a.X, p.Y-a.Y)
			}
			t := max(0, min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/(dx*dx+dy*dy)))
			return math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy))
		}
		if depth >= 24 || max(distance(b), distance(c)) <= tolerance {
			appendPoint(d)
			return
		}
		mid := func(p, q point) point { return point{(p.X + q.X) / 2, (p.Y + q.Y) / 2} }
		ab, bc, cd := mid(a, b), mid(b, c), mid(c, d)
		abc, bcd := mid(ab, bc), mid(bc, cd)
		middle := mid(abc, bcd)
		cubic(a, ab, abc, middle, depth+1)
		cubic(middle, bcd, cd, d, depth+1)
	}
	for _, c := range path {
		switch c.Verb {
		case "M":
			at, start = c.Points[0], c.Points[0]
			appendPoint(at)
		case "L":
			at = c.Points[0]
			appendPoint(at)
		case "C":
			cubic(at, c.Points[0], c.Points[1], c.Points[2], 0)
			at = c.Points[2]
		case "Z":
			at = start
			appendPoint(at)
		}
	}
	return out
}

func bounds(points []point) *rect {
	if len(points) == 0 {
		return nil
	}
	left, top, right, bottom := points[0].X, points[0].Y, points[0].X, points[0].Y
	for _, p := range points[1:] {
		left, top, right, bottom = min(left, p.X), min(top, p.Y), max(right, p.X), max(bottom, p.Y)
	}
	return &rect{left, top, right - left, bottom - top}
}
