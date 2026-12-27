// Package scene_test checks what the outputs make of a scene that no kind has arranged.
package scene_test

import (
	"context"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

type arranged diagram.Scene

func (a arranged) Arrange(context.Context, diagram.Medium, diagram.Options) (diagram.Scene, error) {
	return diagram.Scene(a), nil
}

func written(t *testing.T, s diagram.Scene) string {
	t.Helper()
	image, err := svg.Render(t.Context(), arranged(s), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return string(image.Data)
}

func rows(t *testing.T, s diagram.Scene) []string {
	t.Helper()
	d, err := terminal.Render(t.Context(), arranged(s), terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d.Lines
}

func TestEveryTextIsDrawn(t *testing.T) {
	at := func(owner, text string, y int) diagram.Text {
		return diagram.Text{Owner: owner, Lines: []string{text}, Rect: diagram.Rect{X: 1, Y: y, Width: 8, Height: 1}, Role: diagram.MemberText}
	}
	s := diagram.Scene{
		Size:  diagram.Size{Width: 12, Height: 12},
		Boxes: []diagram.Box{{ID: "box", Rect: diagram.Rect{Width: 12, Height: 3}}},
		Lines: []diagram.Line{{ID: "axis", Points: []diagram.Point{{X: 0, Y: 11}, {X: 11, Y: 11}}}},
		Texts: []diagram.Text{at("box", "inside", 1), at("box", "below", 4), at("axis", "months", 6), at("nobody", "stray", 8), at("", "free", 9)},
	}
	document, cells := written(t, s), strings.Join(rows(t, s), "\n")
	for _, text := range s.Texts {
		if n := strings.Count(document, ">"+text.Lines[0]+"<"); n != 1 {
			t.Errorf("SVG has %q %d times, want once", text.Lines[0], n)
		}
		if n := strings.Count(cells, text.Lines[0]); n != 1 {
			t.Errorf("the terminal has %q %d times, want once in\n%s", text.Lines[0], n, cells)
		}
	}
}

func lineThroughBox(boxLayer, lineLayer int) diagram.Scene {
	return diagram.Scene{
		Size:  diagram.Size{Width: 41, Height: 21},
		Boxes: []diagram.Box{{ID: "box", Layer: boxLayer, Rect: diagram.Rect{X: 10, Y: 5, Width: 21, Height: 11}, Style: diagram.Style{Fill: diagram.RGB(0, 255, 0)}}},
		Lines: []diagram.Line{{
			ID: "line", Layer: lineLayer, Points: []diagram.Point{{X: 0, Y: 10}, {X: 40, Y: 10}}, Style: diagram.Style{Stroke: diagram.RGB(255, 0, 0)},
		}},
	}
}

func TestRoleOfALineSetsItsWidth(t *testing.T) {
	for role, thick := range map[diagram.LineRole]bool{diagram.EdgeLine: true, diagram.DividerLine: false, diagram.GuideLine: false} {
		s := lineThroughBox(0, 0)
		s.Lines[0].Role, s.Lines[0].Stroke = role, diagram.Thick
		if got := strings.Contains(written(t, s), `stroke-width="3.5"`); got != thick {
			t.Errorf("role %d: a thick line is 3.5 wide: %t, want %t", role, got, thick)
		}
	}
}

func TestHigherLayerCoversALowerOne(t *testing.T) {
	for name, c := range map[string]struct {
		box, line int
		visible   bool
	}{
		"same layer":     {0, 0, true},
		"line above":     {1, 2, true},
		"box above":      {1, 0, false},
		"box far above":  {7, 3, false},
		"negative layer": {0, -1, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := lineThroughBox(c.box, c.line)
			document := written(t, s)
			if above := strings.Index(document, `data-id="line"`) > strings.Index(document, `data-id="box"`); above != c.visible {
				t.Errorf("SVG has the line above the box: %v, want %v", above, c.visible)
			}
			middle := []rune(rows(t, s)[10])
			if visible := slices.Contains(middle[15:25], '─'); visible != c.visible {
				t.Errorf("the terminal shows the line inside the box: %v, want %v, in %q", visible, c.visible, string(middle))
			}
			picture, err := png.Draw(t.Context(), arranged(s), png.Options{})
			if err != nil {
				t.Fatal(err)
			}
			r := picture.Nodes["box"]
			found := false
			for y := r.Min.Y; y < r.Max.Y; y++ {
				found = found || picture.Image.RGBAAt((r.Min.X+r.Max.X)/2, y) == color.RGBA{R: 255, A: 255}
			}
			if found != c.visible {
				t.Errorf("PNG shows the line inside the box: %v, want %v", found, c.visible)
			}
		})
	}
}

func TestAccessibleTextsAreInTheDocumentOnly(t *testing.T) {
	s := lineThroughBox(0, 0)
	if document := written(t, s); strings.Contains(document, "<title>") || strings.Contains(document, "role=") {
		t.Error("SVG without accessible texts names a title or a role")
	}
	plain := rows(t, s)
	s.Accessible = diagram.Accessible{Description: "One line"}
	if document := written(t, s); !strings.Contains(document, "<desc>One line</desc>") || strings.Contains(document, "role=") {
		t.Error("SVG with a description alone has a role, or no description")
	}
	s.Accessible = diagram.Accessible{Title: "Cost & time", Description: "One line"}
	document := written(t, s)
	for _, want := range []string{` role="img">`, "<title>Cost &amp; time</title>", "<desc>One line</desc>"} {
		if !strings.Contains(document, want) {
			t.Errorf("SVG has no %s", want)
		}
	}
	if got := rows(t, s); !slices.Equal(got, plain) {
		t.Errorf("the terminal draws %q, want %q", got, plain)
	}
}

func TestLinesThatDivideAreThin(t *testing.T) {
	s := lineThroughBox(0, 0)
	normal := written(t, s)
	s.Lines[0].ID = ""
	if unnamed := written(t, s); strings.Count(unnamed, `stroke-width="1.5"`) != strings.Count(normal, `stroke-width="1.5"`) {
		t.Error("a line without an ID has another width")
	}
	for _, role := range []diagram.LineRole{diagram.DividerLine, diagram.GuideLine} {
		s.Lines[0].Role = role
		if thin := written(t, s); strings.Count(thin, `stroke-width="1"`) != strings.Count(normal, `stroke-width="1"`)+1 {
			t.Errorf("a line with the role %v does not have the width 1", role)
		}
	}
}
