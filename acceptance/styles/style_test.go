package styles_test

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/terminal"
)

func TestEveryShapeIsDrawnAndSignedInTheTerminal(t *testing.T) {
	tests := []struct {
		name   string
		shape  flowchart.Shape
		want   diagram.Shape
		signed bool
	}{
		{"rectangle", flowchart.Rectangle, diagram.Rectangle, false},
		{"rounded", flowchart.Rounded, diagram.Rounded, false},
		{"stadium", flowchart.Stadium, diagram.Stadium, true},
		{"subroutine", flowchart.Subroutine, diagram.Subroutine, true},
		{"cylinder", flowchart.Cylinder, diagram.Cylinder, true},
		{"circle", flowchart.Circle, diagram.Circle, true},
		{"diamond", flowchart.Diamond, diagram.Diamond, true},
		{"hexagon", flowchart.Hexagon, diagram.Hexagon, true},
		{"parallelogram", flowchart.Parallelogram, diagram.Parallelogram, true},
		{"lean left", flowchart.LeanLeft, diagram.LeanLeft, true},
		{"trapezoid", flowchart.Trapezoid, diagram.Trapezoid, true},
		{"inverted trapezoid", flowchart.InvertedTrapezoid, diagram.InvertedTrapezoid, true},
		{"double circle", flowchart.DoubleCircle, diagram.DoubleCircle, true},
		{"asymmetric", flowchart.Asymmetric, diagram.Asymmetric, true},
		{"ellipse", flowchart.Ellipse, diagram.Ellipse, true},
		{"document", flowchart.Document, diagram.Document, true},
		{"documents", flowchart.Documents, diagram.Documents, true},
		{"stacked rectangle", flowchart.StackedRectangle, diagram.StackedRectangle, true},
		{"triangle", flowchart.Triangle, diagram.Triangle, true},
		{"flipped triangle", flowchart.FlippedTriangle, diagram.FlippedTriangle, true},
		{"sloped rectangle", flowchart.SlopedRectangle, diagram.SlopedRectangle, true},
		{"delay", flowchart.Delay, diagram.Delay, true},
		{"horizontal cylinder", flowchart.HorizontalCylinder, diagram.HorizontalCylinder, true},
		{"lined cylinder", flowchart.LinedCylinder, diagram.LinedCylinder, true},
		{"data store", flowchart.DataStore, diagram.DataStore, true},
		{"card", flowchart.Card, diagram.Card, true},
		{"lined rectangle", flowchart.LinedRectangle, diagram.LinedRectangle, true},
		{"divided rectangle", flowchart.DividedRectangle, diagram.DividedRectangle, true},
		{"window pane", flowchart.WindowPane, diagram.WindowPane, true},
		{"lined document", flowchart.LinedDocument, diagram.LinedDocument, true},
		{"tagged document", flowchart.TaggedDocument, diagram.TaggedDocument, true},
		{"tagged rectangle", flowchart.TaggedRectangle, diagram.TaggedRectangle, true},
		{"paper tape", flowchart.PaperTape, diagram.PaperTape, true},
		{"stored data", flowchart.StoredData, diagram.StoredData, true},
		{"display", flowchart.Display, diagram.Display, true},
		{"loop limit", flowchart.LoopLimit, diagram.LoopLimit, true},
		{"left brace", flowchart.LeftBrace, diagram.LeftBrace, true},
		{"right brace", flowchart.RightBrace, diagram.RightBrace, true},
		{"braces", flowchart.Braces, diagram.Braces, true},
		{"cloud", flowchart.Cloud, diagram.Cloud, true},
		{"bang", flowchart.Bang, diagram.Bang, true},
	}
	documents, signs := map[string]string{}, map[string]string{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := flowchart.Diagram{Direction: diagram.Down, Nodes: []flowchart.Node{{ID: "n", Label: "Valid", Shape: tt.shape}}}

			s := arrange(t, d, imageMedium())
			if len(s.Boxes) != 1 || s.Boxes[0].Shape != tt.want {
				t.Errorf("scene has boxes %+v, want one with shape %d", s.Boxes, tt.want)
			}

			document := string(renderSVG(t, d).Data)
			if other, ok := documents[document]; ok {
				t.Errorf("SVG is equal to that of %s, want a different one", other)
			}
			documents[document] = tt.name

			out := render(t, d, terminal.Options{})
			rows := cells(out.Lines, nodeCells(t, out, "n"))
			text := strings.Join(rows, "\n")
			for i, corner := range corners(rows) {
				if !isBoxDrawing(corner) {
					t.Errorf("corner %d is %q, want a box with characters from U+2500 to U+257F in\n%s", i, corner, text)
				}
			}
			sign, ok := signBefore(rows, "Valid")
			if !ok {
				t.Fatalf("no row of the box ends with Valid in\n%s", text)
			}
			if (sign != "") != tt.signed {
				t.Errorf("sign before Valid is %q, want a sign: %v, in\n%s", sign, tt.signed, text)
			}
			if tt.shape == flowchart.Diamond && sign != "◇" {
				t.Errorf("sign of a diamond is %q, want ◇", sign)
			}
			if other, ok := signs[sign]; ok && sign != "" {
				t.Errorf("sign %q is also that of %s, want a different one", sign, other)
			}
			signs[sign] = tt.name
		})
	}
}

func TestSymbolsAreDrawnWithoutAText(t *testing.T) {
	drawn := map[string]flowchart.Shape{}
	for _, shape := range []flowchart.Shape{
		flowchart.Hourglass, flowchart.Bolt, flowchart.CrossedCircle, flowchart.Bar, flowchart.StartDot, flowchart.EndDot,
	} {
		d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Shape: shape}}}
		if s := arrange(t, d, imageMedium()); len(s.Boxes) != 1 || len(s.Texts) != 0 {
			t.Errorf("shape %d: got %d boxes and texts %+v, want one box and no text", shape, len(s.Boxes), s.Texts)
		}
		for _, picture := range []string{string(renderSVG(t, d).Data), strings.Join(render(t, d, terminal.Options{}).Lines, "\n")} {
			if other, ok := drawn[picture]; ok {
				t.Errorf("shapes %d and %d have the same picture\n%s", shape, other, picture)
			}
			drawn[picture] = shape
		}

		d.Nodes[0].Label = "now"
		_, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
		if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != "n" {
			t.Errorf("shape %d with a label: got error %v, want a *diagram.InvalidError for n", shape, err)
		}
	}
}

func TestPlainTextHasNoBorder(t *testing.T) {
	d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Label: "Valid", Shape: flowchart.PlainText}}}
	if got := strings.TrimSpace(strings.Join(render(t, d, terminal.Options{}).Lines, "\n")); got != "Valid" {
		t.Errorf("got\n%s\nwant only Valid", got)
	}
}

func TestHiddenEdgeOnlyHoldsItsNodesInPlace(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Down, Nodes: []flowchart.Node{{ID: "a"}, {ID: "b"}},
		Edges: []flowchart.Edge{{ID: "e", From: "a", To: "b", Line: flowchart.Hidden}},
	}
	s := arrange(t, d, imageMedium())
	if len(s.Lines) != 0 {
		t.Errorf("got lines %+v, want none", s.Lines)
	}
	if a, b := s.Boxes[0].Rect, s.Boxes[1].Rect; b.Y < a.Y+a.Height {
		t.Errorf("got b at %+v, want it below a at %+v", b, a)
	}

	d.Edges[0].Label = "why"
	_, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
	if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != "e" {
		t.Errorf("with a label: got error %v, want a *diagram.InvalidError for e", err)
	}
}

func TestLookOfALinkInTheTerminal(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Right, Nodes: []flowchart.Node{{ID: "a"}, {ID: "b"}},
		Edges: []flowchart.Edge{{ID: "e", From: "a", To: "b", Line: flowchart.Dotted, Style: diagram.Style{Dash: diagram.NoDash, Weight: diagram.ThickWeight}}},
	}
	if got := strings.Join(render(t, d, terminal.Options{}).Lines, "\n"); !strings.Contains(got, "━━") {
		t.Errorf("got\n%s\nwant a heavy line without gaps", got)
	}
}

func TestUnknownLooksAreRefused(t *testing.T) {
	for _, style := range []diagram.Style{{Dash: 7}, {Weight: 7}} {
		for id, d := range map[string]flowchart.Diagram{
			"n": {Nodes: []flowchart.Node{{ID: "n", Style: style}}},
			"e": {Nodes: []flowchart.Node{{ID: "n"}}, Edges: []flowchart.Edge{{ID: "e", From: "n", To: "n", Style: style}}},
		} {
			_, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != id {
				t.Errorf("%+v on %s: got error %v, want a *diagram.InvalidError for it", style, id, err)
			}
		}
	}
}

func signBefore(rows []string, label string) (string, bool) {
	for _, row := range rows {
		line := []rune(row)
		if len(line) < 2 {
			continue
		}
		if sign, ok := strings.CutSuffix(strings.TrimSpace(string(line[1:len(line)-1])), label); ok {
			return strings.TrimSpace(sign), true
		}
	}
	return "", false
}

func TestEveryEdgeStyleIsDrawnAndOnlyThemeColoursAreVariables(t *testing.T) {
	strokes := map[flowchart.Line]diagram.Stroke{
		flowchart.Solid: diagram.Solid, flowchart.Dotted: diagram.Dotted, flowchart.Thick: diagram.Thick,
	}
	heads := map[flowchart.Head]diagram.Marker{
		flowchart.HeadArrow: diagram.ArrowMarker, flowchart.HeadCircle: diagram.CircleMarker,
		flowchart.HeadCross: diagram.CrossMarker, flowchart.HeadNone: diagram.NoMarker,
	}
	tails := map[flowchart.Tail]diagram.Marker{
		flowchart.TailArrow: diagram.ArrowMarker, flowchart.TailCircle: diagram.CircleMarker,
		flowchart.TailCross: diagram.CrossMarker, flowchart.TailNone: diagram.NoMarker,
	}
	documents := map[string]string{}
	for line, stroke := range strokes {
		for head, headMarker := range heads {
			for tail, tailMarker := range tails {
				name := fmt.Sprintf("line %d head %d tail %d", line, head, tail)
				t.Run(name, func(t *testing.T) {
					d := flowchart.Diagram{
						Direction: diagram.Down,
						Nodes:     []flowchart.Node{{ID: "a"}, {ID: "b"}},
						Edges:     []flowchart.Edge{{From: "a", To: "b", Line: line, Head: head, Tail: tail}},
					}

					s := arrange(t, d, imageMedium())
					if len(s.Lines) != 1 {
						t.Fatalf("scene has %d lines, want 1", len(s.Lines))
					}
					if l := s.Lines[0]; l.Stroke != stroke || l.Head != headMarker || l.Tail != tailMarker {
						t.Errorf("scene has stroke %d, head %d and tail %d, want %d, %d and %d",
							l.Stroke, l.Head, l.Tail, stroke, headMarker, tailMarker)
					}

					data := renderSVG(t, d).Data
					if other, ok := documents[string(data)]; ok {
						t.Errorf("SVG is equal to that of %s, want a different one", other)
					}
					documents[string(data)] = name
					checkColoursAreVariables(t, parseSVG(t, data))

					render(t, d, terminal.Options{})
				})
			}
		}
	}

	t.Run("node with its own fill", func(t *testing.T) {
		d := flowchart.Diagram{
			Direction: diagram.Down,
			Nodes:     []flowchart.Node{{ID: "hot", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}, {ID: "plain"}},
		}
		var fills []string
		for _, e := range elementsOf(t, d, "hot") {
			if e.name == "rect" {
				fills = append(fills, e.fill())
			}
		}
		if len(fills) == 0 {
			t.Fatal("element of node hot holds no <rect>")
		}
		if !strings.EqualFold(fills[0], "#ff0000") {
			t.Errorf("node hot has fill %q, want #ff0000", fills[0])
		}
	})
}

func (e *element) fill() string {
	for ; e != nil; e = e.parent {
		for declaration := range strings.SplitSeq(e.attrs["style"], ";") {
			if key, value, _ := strings.Cut(declaration, ":"); strings.TrimSpace(key) == "fill" {
				return strings.TrimSpace(value)
			}
		}
		if value, ok := e.attrs["fill"]; ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

var (
	themeColour = regexp.MustCompile(`var\(--lines-[A-Za-z0-9_-]+, #[0-9a-fA-F]{6}\)`)
	fixedColour = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\(`)
	reference   = regexp.MustCompile(`url\([^)]*\)`)
)

func checkColoursAreVariables(t *testing.T, root *element) {
	t.Helper()
	found := 0
	check := func(where, value string) {
		found += len(themeColour.FindAllString(value, -1))
		rest := reference.ReplaceAllString(themeColour.ReplaceAllString(value, ""), "")
		if colour := fixedColour.FindString(rest); colour != "" {
			t.Errorf("%s has the fixed colour %q in %q, want var(--lines-NAME, #rrggbb)", where, colour, value)
		}
	}
	for _, e := range root.all() {
		if e.name == "style" {
			check("<style>", e.text)
		}
		for _, name := range []string{"fill", "stroke", "color", "stop-color", "style"} {
			if value, ok := e.attrs[name]; ok {
				check("<"+e.name+"> "+name, value)
			}
		}
		for _, name := range []string{"fill", "stroke"} {
			switch value := e.attrs[name]; value {
			case "", "none", "transparent", "inherit", "currentColor", "context-fill", "context-stroke":
			default:
				if !themeColour.MatchString(value) && !reference.MatchString(value) {
					t.Errorf("<%s> has %s=%q, want var(--lines-NAME, #rrggbb)", e.name, name, value)
				}
			}
		}
	}
	if found == 0 {
		t.Error("SVG has no colour written var(--lines-NAME, #rrggbb), want its theme colours in that form")
	}
}

func TestHiddenEdgeTakesNoRoomAtTheBorder(t *testing.T) {
	s := arrange(t, flowchart.Diagram{
		Nodes: []flowchart.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		Edges: []flowchart.Edge{{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "a", Line: flowchart.Hidden}},
	}, imageMedium())
	left, right := s.Size.Width, 0
	for _, b := range s.Boxes {
		left, right = min(left, b.Rect.X), max(right, b.Rect.X+b.Rect.Width)
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			left, right = min(left, p.X), max(right, p.X)
		}
	}
	if left != 0 || right != s.Size.Width {
		t.Errorf("the drawing covers %d to %d of a width of %d", left, right, s.Size.Width)
	}
}

func TestWideDottedEdgeKeepsItsDotsInTheTerminal(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Right,
		Nodes:     []flowchart.Node{{ID: "a"}, {ID: "b"}},
		Edges:     []flowchart.Edge{{From: "a", To: "b", Line: flowchart.Dotted}},
	}
	want := render(t, d, terminal.Options{}).Lines
	d.Edges[0].Style.Weight = diagram.ThickWeight
	if got := render(t, d, terminal.Options{}).Lines; !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
