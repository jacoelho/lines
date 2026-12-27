package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/d2lang/d2/d2exporter"
	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2talalayout"
	"github.com/d2lang/d2/d2renderers/d2fonts"
	"github.com/d2lang/d2/d2renderers/d2svg"
	"github.com/d2lang/d2/d2target"
	"github.com/d2lang/d2/d2themes/d2themescatalog"
	"github.com/d2lang/d2/lib/geo"
	"github.com/d2lang/d2/lib/label"
	"github.com/d2lang/d2/lib/shape"
	"github.com/d2lang/d2/lib/textmeasure"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	linespng "github.com/jacoelho/lines/render/png"
)

type nativeFiles struct {
	Data      any
	Image     []byte
	Extension string
}

func mediumFor(f fixture, face *typeface.Typeface, c *capture) diagram.Medium {
	m := outline.Medium(face)
	if !f.NativeMetrics {
		m.Measure = measure
		m.Gap, m.Padding = diagram.Size{Width: 40, Height: 40}, diagram.Size{Width: 10, Height: 10}
	} else {
		c.Metadata.NodeTextSize = nil
		c.Metadata.TextMetricMode = "native_outline_medium_go_font"
		c.Metadata.EdgeTextMetric = "outline.Medium Go-font width and role line height"
		if c.Engine == "lines" {
			c.Metadata.SizingPolicy = "Native Lines outline.Medium text metrics and RoomFor shape fitting, 16x10 padding and 24x24 gap"
			c.Metadata.PortPolicy = "Native outline.Medium text measurement, Slants, MarkerSize, Padding and Gap"
		}
	}
	c.Metadata.NodePadding = &[2]int{m.Padding.Width, m.Padding.Height}
	c.Metadata.LinesGap = [2]int{m.Gap.Width, m.Gap.Height}
	c.Input.Nodes = slices.Clone(f.Nodes)
	c.Input.Edges = slices.Clone(f.Edges)
	block := func(text string, role diagram.TextRole) diagram.Size {
		if text == "" {
			return diagram.Size{}
		}
		return lettering.Measure(m, strings.Split(text, "\n"), role)
	}
	for i := range c.Input.Nodes {
		n := &c.Input.Nodes[i]
		text := block(n.Label, diagram.LabelText)
		n.LabelWidth, n.LabelHeight = text.Width, text.Height
		n.InitialWidth, n.InitialHeight = initialSize(n.Shape, text, m.Padding)
	}
	for i := range c.Input.Edges {
		e := &c.Input.Edges[i]
		text := block(e.Label, diagram.EdgeText)
		e.LabelWidth, e.LabelHeight = text.Width, text.Height
	}
	return m
}

func flowShape(name string) flowchart.Shape {
	switch name {
	case "diamond":
		return flowchart.Diamond
	case "circle":
		return flowchart.Circle
	case "hexagon":
		return flowchart.Hexagon
	default:
		return flowchart.Rectangle
	}
}

func flowInput(f fixture) flowchart.Diagram {
	d := flowchart.Diagram{Direction: direction(f.Direction)}
	var content func(string) ([]flowchart.Node, []flowchart.Container)
	content = func(parent string) ([]flowchart.Node, []flowchart.Container) {
		var nodes []flowchart.Node
		var containers []flowchart.Container
		for _, n := range f.Nodes {
			if n.Parent != parent {
				continue
			}
			if n.Container {
				children, groups := content(n.ID)
				containers = append(containers, flowchart.Container{ID: n.ID, Label: n.Label, Direction: direction(n.Direction), Nodes: children, Containers: groups})
			} else {
				nodes = append(nodes, flowchart.Node{ID: n.ID, Label: n.Label, Shape: flowShape(n.Shape)})
			}
		}
		return nodes, containers
	}
	d.Nodes, d.Containers = content("")
	for _, e := range f.Edges {
		to := flowchart.HeadArrow
		if e.Head == "none" {
			to = flowchart.HeadNone
		}
		from := flowchart.TailNone
		if e.Tail != "none" {
			from = flowchart.TailArrow
		}
		d.Edges = append(d.Edges, flowchart.Edge{ID: e.ID, From: e.From, To: e.To, Label: e.Label, Head: to, Tail: from})
	}
	return d
}

type fixedScene struct{ scene diagram.Scene }

func (d fixedScene) Arrange(context.Context, diagram.Medium, diagram.Options) (diagram.Scene, error) {
	return d.scene, nil
}

func captureLines(ctx context.Context, f fixture, c *capture) (nativeFiles, error) {
	c.ErrorStage = "prepare"
	face, err := typeface.Load(nil)
	if err != nil {
		return nativeFiles{}, err
	}
	m := mediumFor(f, face, c)
	c.ErrorStage = "layout"
	scene, err := flowInput(f).Arrange(ctx, m, diagram.Options{Seeds: c.Seeds})
	if err != nil {
		return nativeFiles{}, err
	}
	c.ErrorStage = "native_geometry"
	picture, err := outline.Draw(scene, face)
	if err != nil {
		return nativeFiles{}, err
	}
	byID := make(map[string]outline.Element)
	for _, e := range picture.Elements {
		found := byID[e.ID]
		found.ID, found.Marks, found.Texts = e.ID, append(found.Marks, e.Marks...), append(found.Texts, e.Texts...)
		byID[e.ID] = found
	}
	boxes := make(map[string]diagram.Box)
	for _, b := range scene.Boxes {
		boxes[b.ID] = b
	}
	texts := make(map[string][]textBox)
	for _, t := range scene.Texts {
		kind, placement := "node", "inside_center"
		if t.Role == diagram.EdgeText {
			kind, placement = "edge", "route_label"
		} else if b, ok := boxes[t.Owner]; ok && b.Shape == diagram.Container {
			kind, placement = "container_title", "inside_top_left"
		}
		texts[t.Owner] = append(texts[t.Owner], textBox{Text: strings.Join(t.Lines, "\n"), Kind: kind, PlacementKind: placement, Box: linesRect(t.Rect)})
	}
	for _, input := range f.Nodes {
		b, ok := boxes[input.ID]
		if !ok {
			return nativeFiles{}, fmt.Errorf("lines omitted node %s", input.ID)
		}
		element := byID[input.ID]
		marks := linesMarks(element.Marks)
		if len(marks) == 0 {
			return nativeFiles{}, fmt.Errorf("lines omitted native outline of %s", input.ID)
		}
		outer := marks[0].Path
		if marks[0].Rect != nil {
			outer = rectPath(*marks[0].Rect)
		}
		n := node{
			ID: input.ID, Parent: input.Parent, Label: input.Label, Shape: input.Shape, NativeShape: "lines." + input.Shape, IsContainer: input.Container,
			X: float64(b.Rect.X), Y: float64(b.Rect.Y), Width: float64(b.Rect.Width), Height: float64(b.Rect.Height),
			StrokeWidth: marks[0].StrokeWidth, Outline: outer, BoundaryPoints: flatten(outer, boundaryError), NativeMarks: marks,
			LabelBoxes: texts[input.ID],
		}
		if len(n.LabelBoxes) > 0 {
			n.LabelBox, n.LabelPosition = &n.LabelBoxes[0].Box, n.LabelBoxes[0].PlacementKind
		}
		n.TextRuns, err = linesTextRuns(element.Texts, face)
		if err != nil {
			return nativeFiles{}, err
		}
		c.Nodes = append(c.Nodes, n)
	}
	links := make(map[string]diagram.Line)
	for _, l := range scene.Lines {
		links[l.ID] = l
	}
	for _, input := range f.Edges {
		l, ok := links[input.ID]
		if !ok {
			return nativeFiles{}, fmt.Errorf("lines omitted edge %s", input.ID)
		}
		element := byID[input.ID]
		marks := linesMarks(element.Marks)
		if len(marks) == 0 || len(marks[0].Path) == 0 {
			return nativeFiles{}, fmt.Errorf("lines omitted native shaft of %s", input.ID)
		}
		e := edge{ID: input.ID, From: input.From, To: input.To, Label: input.Label, RenderPath: marks[0].Path, StrokeWidth: marks[0].StrokeWidth, NativeMarks: marks, LabelBoxes: texts[input.ID]}
		for _, p := range l.Points {
			e.Points = append(e.Points, point{float64(p.X), float64(p.Y)})
		}
		shaft := flatten(e.RenderPath, boundaryError)
		e.TailAttachment, e.HeadAttachment = shaft[0], shaft[len(shaft)-1]
		markerIndex := 1
		e.TailMarker = marker{Kind: "none", NativeKind: "none", Tip: e.TailAttachment}
		e.HeadMarker = marker{Kind: "none", NativeKind: "none", Tip: e.HeadAttachment}
		if l.Tail == diagram.ArrowMarker {
			e.TailMarker = linesArrow(marks[markerIndex])
			e.TailAttachment = e.TailMarker.Tip
			markerIndex++
		}
		if l.Head == diagram.ArrowMarker {
			e.HeadMarker = linesArrow(marks[markerIndex])
			e.HeadAttachment = e.HeadMarker.Tip
		}
		if len(e.LabelBoxes) > 0 {
			e.LabelBox, e.LabelPosition = &e.LabelBoxes[0].Box, e.LabelBoxes[0].PlacementKind
		}
		e.TextRuns, err = linesTextRuns(element.Texts, face)
		if err != nil {
			return nativeFiles{}, err
		}
		c.Edges = append(c.Edges, e)
	}
	kinds := map[diagram.DefectKind]string{
		diagram.BoxesOverlap: "boxes_overlap", diagram.BoxCoversLabel: "box_covers_label", diagram.LabelsOverlap: "labels_overlap",
		diagram.EdgeCrossesLabel: "edge_crosses_label", diagram.EdgeThroughBox: "edge_through_box", diagram.EdgesOverlap: "edges_overlap",
	}
	for _, d := range scene.Defects {
		kind := kinds[d.Kind]
		c.Warnings = append(c.Warnings, warning{Kind: kind, Elements: slices.Clone(d.IDs), Message: kind})
	}
	image, err := linespng.Render(ctx, fixedScene{scene}, linespng.Options{Scale: 2})
	if _, unclear := errors.AsType[*diagram.DefectsError](err); err != nil && !unclear {
		return nativeFiles{}, fmt.Errorf("native PNG: %w", err)
	}
	c.ErrorStage = ""
	return nativeFiles{Data: map[string]any{"scene": scene, "picture": picture}, Image: image.Data, Extension: "png"}, nil
}

func linesMarks(in []outline.Mark) []mark {
	var out []mark
	for _, m := range in {
		v := mark{Filled: !m.Fill.None(), Stroked: !m.Stroke.None(), StrokeWidth: m.Width}
		if m.Rect != nil {
			b := linesRect(*m.Rect)
			b.X, b.Y = b.X-outline.Margin, b.Y-outline.Margin
			v.Rect = &b
		}
		for _, segment := range m.Path {
			cmd := command{Verb: string(byte(segment.Verb))}
			for _, p := range segment.Points {
				cmd.Points = append(cmd.Points, point{p.X - outline.Margin, p.Y - outline.Margin})
			}
			v.Path = append(v.Path, cmd)
		}
		out = append(out, v)
	}
	return out
}

func linesArrow(m mark) marker {
	return marker{Kind: "triangle", NativeKind: "lines.ArrowMarker", Tip: m.Path[0].Points[0], Width: 9, Height: 9, Bounds: bounds(flatten(m.Path, boundaryError)), Marks: []mark{m}}
}

func linesTextRuns(in []outline.Line, face *typeface.Typeface) ([]textRun, error) {
	var out []textRun
	for _, line := range in {
		t := textRun{Text: line.Text, X: line.X - outline.Margin, Baseline: line.Baseline - outline.Margin, Width: float64(line.Width) / 64, FontSize: line.Size, FontFamily: "Go", FontStyle: "normal", FontWeight: "normal", Anchor: "start", AnchorX: line.X - outline.Margin}
		if line.Weight == typeface.Bold {
			t.FontWeight = "bold"
		}
		// Match the requested native PNG at scale 2, including font hinting.
		ink, _, err := textInk(face, line.Text, line.Size, 2, line.Weight, point{t.X, t.Baseline})
		if err != nil {
			return nil, err
		}
		t.InkBox = ink
		out = append(out, t)
	}
	return out, nil
}

// textInk returns the bounds of the painted glyphs and the pen position after them. It measures at scale times
// the font size, with the 64 units per pixel of the font package.
func textInk(face *typeface.Typeface, text string, size, scale int, weight typeface.Weight, start point) (*rect, float64, error) {
	units, pen := float64(scale*64), start.X
	var corners []point
	for _, run := range face.Runs(text) {
		fontFace, err := face.Face(run, scale*size, weight)
		if err != nil {
			return nil, 0, err
		}
		ink, advance := font.BoundString(fontFace, run.Text)
		corners = append(corners,
			point{pen + float64(ink.Min.X)/units, start.Y + float64(ink.Min.Y)/units},
			point{pen + float64(ink.Max.X)/units, start.Y + float64(ink.Max.Y)/units})
		pen += float64(advance) / units
	}
	return bounds(corners), pen, nil
}

var goFamily = sync.OnceValues(func() (*d2fonts.FontFamily, error) {
	return d2fonts.AddFontFamily("QualityGo", goregular.TTF, goitalic.TTF, gobold.TTF, gobold.TTF)
})

func captureTALA(ctx context.Context, f fixture, engine string, c *capture) (nativeFiles, error) {
	c.ErrorStage = "prepare"
	face, err := typeface.Load(nil)
	if err != nil {
		return nativeFiles{}, err
	}
	mediumFor(f, face, c)
	family, err := goFamily()
	if err != nil {
		return nativeFiles{}, err
	}
	g := d2graph.NewGraph()
	if f.Direction != "free" {
		g.Root.Direction.Value = f.Direction
	}
	if engine == "tala_orthogonal" {
		g.Root.Layout = &d2graph.Scalar{Value: d2target.LayoutOrthogonal}
	}
	objects := make(map[string]*d2graph.Object)
	for _, n := range c.Input.Nodes {
		shapeName := n.Shape
		if n.Container {
			shapeName = d2target.ShapeRectangle
		}
		o := &d2graph.Object{
			Graph: g, ID: n.ID, IDVal: n.ID, Box: geo.NewBox(geo.NewPoint(0, 0), n.InitialWidth, n.InitialHeight), Children: make(map[string]*d2graph.Object),
			Attributes: d2graph.Attributes{
				Label: d2graph.Scalar{Value: n.Label}, Shape: d2graph.Scalar{Value: shapeName}, Direction: d2graph.Scalar{Value: n.Direction},
				LabelDimensions: d2target.TextDimensions{Width: n.LabelWidth, Height: n.LabelHeight},
				Style:           d2graph.Style{FontSize: &d2graph.Scalar{Value: "14"}, Bold: &d2graph.Scalar{Value: "false"}},
			},
		}
		objects[n.ID] = o
		g.Objects = append(g.Objects, o)
	}
	for _, n := range c.Input.Nodes {
		o, parent := objects[n.ID], g.Root
		if n.Parent != "" {
			parent = objects[n.Parent]
		}
		o.Parent = parent
		parent.Children[strings.ToLower(o.ID)] = o
		parent.ChildrenArray = append(parent.ChildrenArray, o)
	}
	edges := make(map[string]*d2graph.Edge)
	indexes := make(map[[2]string]int)
	for _, e := range c.Input.Edges {
		pair := [2]string{e.From, e.To}
		wire := &d2graph.Edge{
			Src: objects[e.From], Dst: objects[e.To], SrcArrow: e.Tail != "none", DstArrow: e.Head != "none", Index: indexes[pair],
			Attributes: d2graph.Attributes{
				Label: d2graph.Scalar{Value: e.Label}, LabelDimensions: d2target.TextDimensions{Width: e.LabelWidth, Height: e.LabelHeight},
				Style: d2graph.Style{FontSize: &d2graph.Scalar{Value: "12"}, Bold: &d2graph.Scalar{Value: "false"}},
			},
		}
		indexes[pair]++
		edges[e.ID] = wire
		g.Edges = append(g.Edges, wire)
	}
	if f.NativeMetrics {
		// Match d2lib's ordinary prepareGraph phase, keeping this track's
		// shared logical inputs and font but allowing native D2 shape sizing.
		if err := g.ApplyTheme(d2themescatalog.NeutralDefault.ID); err != nil {
			return nativeFiles{}, err
		}
		ruler, err := textmeasure.NewRuler()
		if err != nil {
			return nativeFiles{}, err
		}
		if err := g.SetDimensions(nil, ruler, family, nil); err != nil {
			return nativeFiles{}, fmt.Errorf("native D2 dimensions: %w", err)
		}
		for i := range c.Input.Nodes {
			n := &c.Input.Nodes[i]
			o := objects[n.ID]
			n.LabelWidth, n.LabelHeight = o.LabelDimensions.Width, o.LabelDimensions.Height
			n.InitialWidth, n.InitialHeight = o.Width, o.Height
		}
		for i := range c.Input.Edges {
			e := &c.Input.Edges[i]
			wire := edges[e.ID]
			e.LabelWidth, e.LabelHeight = wire.LabelDimensions.Width, wire.LabelDimensions.Height
		}
		c.Metadata.TextMetricMode = "native_d2_go_font"
		c.Metadata.EdgeTextMetric = "D2 Graph.SetDimensions and textmeasure.Ruler with the registered Go font"
		c.Metadata.NodePadding = nil
		c.Metadata.SizingPolicy = "Native D2 Graph.SetDimensions -> SizeToContent -> per-shape GetDimensionsToFit and default padding; no authored width/height constraints"
		c.Metadata.Preparation = "Ordinary D2 graph; ApplyTheme(NeutralDefault), SetDimensions with Go font, d2talalayout.Layout, d2exporter.Export, native SVG"
	}
	opts := d2talalayout.DefaultOptions()
	opts.Seeds, opts.MaxConcurrency = []int64{1, 2, 3}, min(3, runtime.GOMAXPROCS(0))
	c.ErrorStage = "layout"
	if err := d2talalayout.Layout(ctx, g, &opts); err != nil {
		return nativeFiles{}, err
	}
	c.ErrorStage = "native_geometry"
	target, err := d2exporter.Export(ctx, g, family, nil)
	if err != nil {
		return nativeFiles{}, err
	}
	if err := d2target.ValidateRenderTarget(target); err != nil {
		return nativeFiles{}, err
	}
	shapes := make(map[string]d2target.Shape)
	for _, s := range target.Shapes {
		shapes[s.ID] = s
	}
	connections := make(map[string]d2target.Connection)
	for _, e := range target.Connections {
		connections[e.ID] = e
	}
	for _, input := range f.Nodes {
		o := objects[input.ID]
		s, ok := shapes[o.AbsID()]
		if !ok {
			return nativeFiles{}, fmt.Errorf("D2 export omitted node %s", input.ID)
		}
		outer := d2Outline(&s)
		n := node{
			ID: input.ID, Parent: input.Parent, Label: input.Label, Shape: input.Shape, NativeShape: s.Type, IsContainer: input.Container,
			X: o.TopLeft.X, Y: o.TopLeft.Y, Width: o.Width, Height: o.Height,
			StrokeWidth: s.StrokeWidth, BorderRadius: float64(s.BorderRadius), Outline: outer, BoundaryPoints: flatten(outer, boundaryError),
			LabelPosition: s.LabelPosition, LabelBoxes: []textBox{},
		}
		if s.Label != "" {
			position := label.FromString(s.LabelPosition)
			geometry := s.Geometry()
			topLeft := s.LabelTopLeft(position, s.LabelBox(position, geometry))
			n.LabelBox = &rect{topLeft.X, topLeft.Y, float64(s.LabelWidth), float64(s.LabelHeight)}
			kind := "node"
			if input.Container {
				kind = "container_title"
			}
			n.LabelBoxes = append(n.LabelBoxes, textBox{Text: s.Label, Kind: kind, PlacementKind: s.LabelPosition, Box: *n.LabelBox})
			n.TextRuns, err = d2TextRuns(s.Text, *n.LabelBox, face)
			if err != nil {
				return nativeFiles{}, fmt.Errorf("node %s text: %w", input.ID, err)
			}
		}
		c.Nodes = append(c.Nodes, n)
	}
	for _, input := range f.Edges {
		wire := edges[input.ID]
		rendered, ok := connections[wire.AbsID()]
		if !ok {
			return nativeFiles{}, fmt.Errorf("D2 export omitted edge %s", input.ID)
		}
		e := edge{
			ID: input.ID, From: input.From, To: input.To, Label: input.Label, IsCurve: wire.IsCurve,
			Points: geoPoints(wire.Route), ExportedPoints: geoPoints(rendered.Route), StrokeWidth: rendered.StrokeWidth,
			LabelPosition: rendered.LabelPosition, LabelPercentage: &rendered.LabelPercentage, LabelBoxes: []textBox{},
		}
		last := len(rendered.Route) - 1
		e.TailAttachment, e.HeadAttachment = point{rendered.Route[0].X, rendered.Route[0].Y}, point{rendered.Route[last].X, rendered.Route[last].Y}
		srcAdj, dstAdj := rendered.ArrowheadAdjustments(shapes)
		for cmd := range rendered.PathCommands(srcAdj, dstAdj) {
			p := command{Verb: string(cmd.Kind), Points: []point{{cmd.End.X, cmd.End.Y}}}
			if cmd.Kind == 'C' || cmd.Kind == 'S' {
				p.Verb = "C"
				p.Points = []point{{cmd.Control1.X, cmd.Control1.Y}, {cmd.Control2.X, cmd.Control2.Y}, {cmd.End.X, cmd.End.Y}}
			}
			e.RenderPath = append(e.RenderPath, p)
		}
		e.TailMarker, err = d2Marker(rendered.SrcArrow, e.RenderPath, false, rendered.StrokeWidth, e.TailAttachment)
		if err != nil {
			return nativeFiles{}, fmt.Errorf("edge %s tail marker: %w", input.ID, err)
		}
		e.HeadMarker, err = d2Marker(rendered.DstArrow, e.RenderPath, true, rendered.StrokeWidth, e.HeadAttachment)
		if err != nil {
			return nativeFiles{}, fmt.Errorf("edge %s head marker: %w", input.ID, err)
		}
		if rendered.Label != "" {
			if topLeft := rendered.GetLabelTopLeft(); topLeft != nil {
				e.LabelBox = &rect{topLeft.X, topLeft.Y, float64(rendered.LabelWidth), float64(rendered.LabelHeight)}
				e.LabelBoxes = append(e.LabelBoxes, textBox{Text: rendered.Label, Kind: "edge", PlacementKind: rendered.LabelPosition, Box: *e.LabelBox})
				nativeTextBox := *e.LabelBox
				nativeTextBox.X, nativeTextBox.Y = math.Round(nativeTextBox.X), math.Round(nativeTextBox.Y)
				e.TextRuns, err = d2TextRuns(rendered.Text, nativeTextBox, face)
				if err != nil {
					return nativeFiles{}, fmt.Errorf("edge %s text: %w", input.ID, err)
				}
			}
		}
		c.Edges = append(c.Edges, e)
	}
	svg, err := d2svg.RenderContext(ctx, target, nil)
	if err != nil {
		return nativeFiles{}, fmt.Errorf("native SVG: %w", err)
	}
	c.ErrorStage = ""
	return nativeFiles{Data: map[string]any{"graph": g, "target": target}, Image: svg, Extension: "svg"}, nil
}

func geoPoints(in []*geo.Point) []point {
	out := make([]point, len(in))
	for i, p := range in {
		out[i] = point{p.X, p.Y}
	}
	return out
}

// d2Marker matches the pinned SVG renderer's newArrowheadArt and
// markerPlacements. Tangents come from the emitted shaft, including degenerate
// cubic controls; raw route endpoints alone do not determine SVG orient=auto.
func d2Marker(kind d2target.Arrowhead, path []command, target bool, stroke float64, attachment point) (marker, error) {
	m := marker{Kind: string(kind), NativeKind: "d2." + string(kind), Tip: attachment}
	if kind == d2target.NoArrowhead {
		return m, nil
	}
	if kind != d2target.TriangleArrowhead {
		return m, fmt.Errorf("capture has no native paint implementation for %s", kind)
	}
	first, startAngle, last, endAngle := d2MarkerPlacements(path)
	origin, angle := first, startAngle
	w, h := kind.Dimensions(stroke)
	refX, refY := 1.5*stroke, h/2
	local := []point{{w, 0}, {0, h / 2}, {w, h}}
	if target {
		origin, angle = last, endAngle
		refX, local = w-1.5*stroke, []point{{0, 0}, {w, h / 2}, {0, h}}
	}
	vertices := make([]point, len(local))
	for i, p := range local {
		x, y := p.X-refX, p.Y-refY
		vertices[i] = point{origin.X + math.Cos(angle)*x - math.Sin(angle)*y, origin.Y + math.Sin(angle)*x + math.Cos(angle)*y}
	}
	m.Tip, m.Width, m.Height = vertices[1], w, h
	m.Bounds, m.Marks = bounds(vertices), []mark{{Path: closedPath(vertices), Filled: true}}
	return m, nil
}

func d2MarkerPlacements(path []command) (first point, startAngle float64, previous point, endAngle float64) {
	haveStart := false
	for _, cmd := range path {
		if cmd.Verb == "M" {
			first, previous = cmd.Points[0], cmd.Points[0]
			continue
		}
		for _, p := range cmd.Points {
			if p != previous {
				endAngle = math.Atan2(p.Y-previous.Y, p.X-previous.X)
				if !haveStart {
					startAngle, haveStart = endAngle, true
				}
			}
			previous = p
		}
	}
	return first, startAngle, previous, endAngle
}

// d2TextRuns matches the pinned renderer's plain-text SVG placement. The
// fixtures use the explicitly embedded regular Go font and ASCII text, so
// neither fallback selection nor complex-script shaping changes these runs.
// Measuring at 64x retains the font's outline precision instead of introducing
// a rasterizer-specific hinting/rounding policy into the SVG ink geometry.
func d2TextRuns(text d2target.Text, box rect, face *typeface.Typeface) ([]textRun, error) {
	if text.Italic || text.Language != "" {
		return nil, fmt.Errorf("capture requires plain nonitalic text")
	}
	weight, weightName := typeface.Regular, "normal"
	if text.Bold {
		weight, weightName = typeface.Bold, "bold"
	}
	var out []textRun
	lines := strings.Split(text.Label, "\n")
	for i, line := range lines {
		if line == "" && len(lines) > 1 {
			line = " "
		}
		anchor := box.X + box.Width/2
		t := textRun{Text: line, Baseline: box.Y + float64(text.FontSize) + float64(i)*box.Height/float64(len(lines)), FontSize: text.FontSize, FontFamily: "QualityGo", FontWeight: weightName, FontStyle: "normal", Anchor: "middle", AnchorX: anchor}
		ink, width, err := textInk(face, line, text.FontSize, 64, weight, point{})
		if err != nil {
			return nil, err
		}
		t.Width, t.X = width, anchor-width/2
		t.InkBox = ink
		if t.InkBox != nil {
			t.InkBox.X, t.InkBox.Y = t.InkBox.X+t.X, t.InkBox.Y+t.Baseline
		}
		out = append(out, t)
	}
	return out, nil
}

func d2Outline(s *d2target.Shape) []command {
	paths := shape.GetPathCommands(s.Geometry())
	if len(paths) > 0 {
		var out []command
		for _, p := range paths[0] {
			cmd := command{}
			switch p.Kind {
			case geo.PathCommandMove:
				cmd.Verb, cmd.Points = "M", []point{{p.End.X, p.End.Y}}
			case geo.PathCommandLine:
				cmd.Verb, cmd.Points = "L", []point{{p.End.X, p.End.Y}}
			case geo.PathCommandCubic:
				cmd.Verb, cmd.Points = "C", []point{{p.Control1.X, p.Control1.Y}, {p.Control2.X, p.Control2.Y}, {p.End.X, p.End.Y}}
			case geo.PathCommandClose:
				cmd.Verb = "Z"
			}
			out = append(out, cmd)
		}
		return out
	}
	b := rect{float64(s.Pos.X), float64(s.Pos.Y), float64(s.Width), float64(s.Height)}
	if s.Type == d2target.ShapeOval || s.Type == d2target.ShapeCircle {
		return sampledEllipse(b)
	}
	if s.BorderRadius > 0 {
		return sampledRoundedRect(b, min(float64(s.BorderRadius), b.Width/2, b.Height/2))
	}
	return rectPath(b)
}

func sampledEllipse(b rect) []command {
	radius := max(b.Width, b.Height) / 2
	segments := max(16, int(math.Ceil(math.Pi/math.Acos(max(-1, 1-boundaryError/max(1, radius))))))
	vertices := make([]point, segments)
	for i := range segments {
		a := float64(i) / float64(segments) * 2 * math.Pi
		vertices[i] = point{b.X + b.Width/2 + b.Width/2*math.Cos(a), b.Y + b.Height/2 + b.Height/2*math.Sin(a)}
	}
	return closedPath(vertices)
}

func sampledRoundedRect(b rect, radius float64) []command {
	segments := max(2, int(math.Ceil((math.Pi/2)/(2*math.Acos(max(-1, 1-boundaryError/max(1, radius)))))))
	centres := []point{{b.X + b.Width - radius, b.Y + radius}, {b.X + b.Width - radius, b.Y + b.Height - radius}, {b.X + radius, b.Y + b.Height - radius}, {b.X + radius, b.Y + radius}}
	var vertices []point
	for corner, centre := range centres {
		for i := 0; i <= segments; i++ {
			a := float64(corner-1)*math.Pi/2 + float64(i)/float64(segments)*math.Pi/2
			vertices = append(vertices, point{centre.X + radius*math.Cos(a), centre.Y + radius*math.Sin(a)})
		}
	}
	return closedPath(vertices)
}
