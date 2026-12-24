package styles_test

import (
	"fmt"
	"regexp"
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
	}
	documents, signs := map[string]string{}, map[string]string{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := flowchart.Diagram{Direction: diagram.Down, Nodes: []flowchart.Node{{ID: "n", Label: "Valid", Shape: tt.shape}}}

			s := arrange(t, d, imageMedium(), diagram.Options{})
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

					s := arrange(t, d, imageMedium(), diagram.Options{})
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
		root := parseSVG(t, renderSVG(t, d).Data)
		var fills []string
		for _, group := range root.withID("hot") {
			for _, e := range group.all() {
				if e.name == "rect" {
					fills = append(fills, e.property("fill"))
				}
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

func (e *element) property(name string) string {
	for ; e != nil; e = e.parent {
		for declaration := range strings.SplitSeq(e.attrs["style"], ";") {
			if key, value, _ := strings.Cut(declaration, ":"); strings.TrimSpace(key) == name {
				return strings.TrimSpace(value)
			}
		}
		if value, ok := e.attrs[name]; ok {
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
