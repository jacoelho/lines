package quadrant_test

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/quadrant"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const campaigns = `quadrantChart
    title Reach and engagement of campaigns
    x-axis Low Reach --> High Reach
    y-axis Low Engagement --> High Engagement
    quadrant-1 We should expand
    quadrant-2 Need to promote
    quadrant-3 Re-evaluate
    quadrant-4 May be improved
    Campaign A: [0.3, 0.6]
    Campaign B: [0.45, 0.23]
    Campaign C: [0.57, 0.69]
    Campaign D: [0.78, 0.34]
    Campaign E: [0.40, 0.34]
    Campaign F: [0.35, 0.78]
`

func read(t *testing.T, text string) quadrant.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(quadrant.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a quadrant chart", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d quadrant.Diagram) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rows(t *testing.T, d quadrant.Diagram, o terminal.Options) terminal.Drawing {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, o)
	if err != nil {
		t.Fatal(err)
	}
	return drawn
}

func boxes(s diagram.Scene) map[string]diagram.Rect {
	found := map[string]diagram.Rect{}
	for _, b := range s.Boxes {
		found[b.ID] = b.Rect
	}
	return found
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func TestTextBecomesAChart(t *testing.T) {
	rgb := diagram.RGB
	for name, c := range map[string]struct {
		text string
		want quadrant.Diagram
	}{
		"first example of the docs": {campaigns, quadrant.Diagram{
			Title: "Reach and engagement of campaigns",
			X:     quadrant.Axis{Low: "Low Reach", High: "High Reach"}, Y: quadrant.Axis{Low: "Low Engagement", High: "High Engagement"},
			Quadrants: quadrant.Quadrants{TopRight: "We should expand", TopLeft: "Need to promote", BottomLeft: "Re-evaluate", BottomRight: "May be improved"},
			Points: []quadrant.Point{
				{Label: "Campaign A", X: 0.3, Y: 0.6}, {Label: "Campaign B", X: 0.45, Y: 0.23}, {Label: "Campaign C", X: 0.57, Y: 0.69},
				{Label: "Campaign D", X: 0.78, Y: 0.34}, {Label: "Campaign E", X: 0.4, Y: 0.34}, {Label: "Campaign F", X: 0.35, Y: 0.78},
			},
		}},
		"only the keyword": {"quadrantChart\n", quadrant.Diagram{}},
		"classes and styles of the docs": {`quadrantChart
  Campaign A: [0.9, 0.0] radius: 12
  Campaign B:::class1: [0.8, 0.1] color: #ff3300, radius: 10
  Campaign C: [0.7, 0.2] radius: 25, color: #00ff33, stroke-color: #10f0f0
  Campaign D: [0.6, 0.3] radius: 15, stroke-color: #00ff0f, stroke-width: 5px ,color: #ff33f0
  Campaign E:::class2: [0.5, 0.4]
  Campaign F:::class3: [0.4, 0.5] color: #0000ff
  classDef class1 color: #109060
  classDef class2 color: #908342, radius : 10, stroke-color: #310085, stroke-width: 10px
  classDef class3 color: #f00fff, radius : 10
`, quadrant.Diagram{Points: []quadrant.Point{
			{Label: "Campaign A", X: 0.9, Radius: 12},
			{Label: "Campaign B", X: 0.8, Y: 0.1, Radius: 10, Style: diagram.Style{Fill: rgb(0xff, 0x33, 0)}},
			{Label: "Campaign C", X: 0.7, Y: 0.2, Radius: 25, Style: diagram.Style{Fill: rgb(0, 0xff, 0x33)}},
			{Label: "Campaign D", X: 0.6, Y: 0.3, Radius: 15, Style: diagram.Style{Fill: rgb(0xff, 0x33, 0xf0), Stroke: rgb(0, 0xff, 0x0f), Weight: diagram.ThickWeight}},
			{Label: "Campaign E", X: 0.5, Y: 0.4, Radius: 10, Style: diagram.Style{Fill: rgb(0x90, 0x83, 0x42), Stroke: rgb(0x31, 0, 0x85), Weight: diagram.ThickWeight}},
			{Label: "Campaign F", X: 0.4, Y: 0.5, Radius: 10, Style: diagram.Style{Fill: rgb(0, 0, 0xff)}},
		}}},
		"a class that nothing defines": {"quadrantChart\nA:::c: [0, 1]\n", quadrant.Diagram{Points: []quadrant.Point{{Label: "A", Y: 1}}}},
		"one text of an axis":          {"quadrantChart\nx-axis Low\ny-axis Bottom --->\n", quadrant.Diagram{X: quadrant.Axis{Low: "Low"}, Y: quadrant.Axis{Low: "Bottom"}}},
		"a second statement for the low half keeps the high one": {
			"quadrantChart\nx-axis A --> B\nx-axis C\n", quadrant.Diagram{X: quadrant.Axis{Low: "C", High: "B"}},
		},
		"text between quotes": {
			"quadrantChart\nx-axis \"a --> (b)\" --> \"c; d\"\nquadrant-1 \"[x]: %%\" %% note\n\"p: q\": [1,.5]\n",
			quadrant.Diagram{
				X: quadrant.Axis{Low: "a --> (b)", High: "c; d"}, Quadrants: quadrant.Quadrants{TopRight: "[x]: %%"},
				Points: []quadrant.Point{{Label: "p: q", X: 1, Y: 0.5}},
			},
		},
		"statements on one line and keywords in capitals": {
			"quadrantChart X-Axis A; QUADRANT-3 B; P:[1.0,0]; accTitle: T; U\n",
			quadrant.Diagram{X: quadrant.Axis{Low: "A"}, Quadrants: quadrant.Quadrants{BottomLeft: "B"}, Points: []quadrant.Point{{Label: "P", X: 1}}, Accessible: diagram.Accessible{Title: "T; U"}},
		},
		"a title takes its line": {"quadrantChart\n  title One; two (%% three\n", quadrant.Diagram{Title: "One; two (%% three"}},
		"looks are ignored": {"---\ntitle: Front\nconfig:\n  quadrantChart:\n    chartWidth: 400\n    yAxisPosition: right\n  themeVariables:\n    quadrant1TextFill: \"ff0000\"\n---\nquadrantChart\n  quadrant-2 a-b #35;1\n",
			quadrant.Diagram{Title: "Front", Quadrants: quadrant.Quadrants{TopLeft: "a-b #1"}}},
		"points can share a name and a place": {"quadrantChart\nA: [0, 0]\nA: [0, 0]\n", quadrant.Diagram{Points: []quadrant.Point{{Label: "A"}, {Label: "A"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedQuadrantChartNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		column int // in line 2
		reason mermaid.Reason
	}{
		"coordinate above 1":       {"A: [1.2, 0]", 5, mermaid.Syntax},
		"coordinate below 0":       {"A: [0, -0.1]", 8, mermaid.Syntax},
		"no number":                {"A: [0.1, x]", 10, mermaid.Syntax},
		"one coordinate":           {"A: [0.1]", 8, mermaid.Syntax},
		"style without a value":    {"A: [0.1, 0.2] radius", 21, mermaid.Syntax},
		"class without styles":     {"classDef a", 10, mermaid.Syntax},
		"unknown quadrant":         {"quadrant-5 a", 1, mermaid.Syntax},
		"quadrant without a text":  {"quadrant-1", 11, mermaid.Syntax},
		"axis without a low text":  {"x-axis --> B", 8, mermaid.Syntax},
		"point without a place":    {"A: 0.1, 0.2", 1, mermaid.Syntax},
		"point without a name":     {": [0.1, 0.2]", 1, mermaid.Syntax},
		"bracket without quotes":   {"quadrant-1 a (b)", 14, mermaid.Syntax},
		"two arrows":               {"x-axis A --> B --> C", 16, mermaid.Syntax},
		"Markdown":                 {"quadrant-1 \"`**a**`\"", 12, mermaid.Unsupported},
		"quote without an end":     {"quadrant-1 \"a", 12, mermaid.Syntax},
		"directive after the text": {"quadrant-1 a %%{init: {}}%%", 14, mermaid.Unsupported},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse("quadrantChart\n"+c.text+"\n", mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != 2 || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line 2, column %d", err, c.reason, c.column)
			}
		})
	}
}

func TestStyleThatCannotBeUsedIsIgnored(t *testing.T) {
	for _, style := range []string{"size: 3", "radius: 0", "radius: 101", "radius: 1.5", "color: 12", "stroke-width: 0px"} {
		d, err := mermaid.Parse("quadrantChart\nA: [0.1, 0.2] "+style+", color: #ff0000\n", mermaid.Options{})
		ignored, ok := errors.AsType[*mermaid.IgnoredError](err)
		if !ok || len(ignored.Settings) != 1 || ignored.Settings[0].Text != style || ignored.Settings[0].Column != 15 {
			t.Errorf("%s: got error %v, want one ignored setting at column 15", style, err)
		}
		want := quadrant.Diagram{Points: []quadrant.Point{{Label: "A", X: 0.1, Y: 0.2, Style: diagram.Style{Fill: diagram.RGB(0xff, 0, 0)}}}}
		if !reflect.DeepEqual(d.Diagram, want) {
			t.Errorf("%s: got %+v, want %+v", style, d.Diagram, want)
		}
	}
}

func TestPointsStandAtTheirPlaceInTheSquare(t *testing.T) {
	d := read(t, campaigns)
	s := image(t, d)
	at := boxes(s)
	bottomLeft, topRight := at["quadrant-3"], at["quadrant-1"]
	left, bottom := bottomLeft.X, bottomLeft.Y+bottomLeft.Height
	side := topRight.X + topRight.Width - left
	if height := bottom - topRight.Y; height != side {
		t.Errorf("the chart is %d wide and %d high, want a square", side, height)
	}
	for i, p := range d.Points {
		dot := at[fmt.Sprintf("point-%d", i+1)]
		x, y := float64(dot.X+dot.Width/2-left)/float64(side), float64(bottom-dot.Y-dot.Height/2)/float64(side)
		if math.Abs(x-p.X) > 0.002 || math.Abs(y-p.Y) > 0.002 {
			t.Errorf("%s stands at (%.3f, %.3f), want (%v, %v)", p.Label, x, y, p.X, p.Y)
		}
	}
	for id, corner := range map[string]diagram.Point{
		"quadrant-1": {X: left + side/2, Y: bottom - side}, "quadrant-2": {X: left, Y: bottom - side},
		"quadrant-3": {X: left, Y: bottom - side/2}, "quadrant-4": {X: left + side/2, Y: bottom - side/2},
	} {
		if r := at[id]; r != (diagram.Rect{X: corner.X, Y: corner.Y, Width: side / 2, Height: side / 2}) {
			t.Errorf("%s is %+v, want a quarter of the square from %+v", id, r, corner)
		}
	}
}

func crowd() quadrant.Diagram {
	d := quadrant.Diagram{
		Title: "A crowd", X: quadrant.Axis{Low: "Left side", High: "Right side"}, Y: quadrant.Axis{Low: "Bottom of the chart", High: "Top"},
		Quadrants: quadrant.Quadrants{TopRight: "First quadrant with a long text", TopLeft: "Second", BottomLeft: "Third", BottomRight: "Fourth"},
	}
	for i := range 40 {
		d.Points = append(d.Points, quadrant.Point{Label: fmt.Sprintf("Idea number %d", i+1), X: float64(i*37%41) / 40, Y: float64(i*23%41) / 40, Radius: 3 + i%7})
	}
	return d
}

func TestTextsCoverNothingAndStayInside(t *testing.T) {
	stacked := quadrant.Diagram{Points: slices.Repeat([]quadrant.Point{{Label: "Same place", X: 0.5, Y: 0.5}}, 8)}
	corners := quadrant.Diagram{Points: []quadrant.Point{
		{Label: "Bottom left corner"}, {Label: "Bottom right corner", X: 1}, {Label: "Top left corner", Y: 1}, {Label: "Top right corner", X: 1, Y: 1, Radius: 100},
	}}
	long := quadrant.Diagram{
		Quadrants: quadrant.Quadrants{TopLeft: strings.Repeat("many words ", 90)}, Y: quadrant.Axis{Low: strings.Repeat("many words ", 60), High: "High"},
		X: quadrant.Axis{Low: strings.Repeat("w", 80), High: strings.Repeat("many words ", 60)},
	}
	for name, d := range map[string]quadrant.Diagram{"campaigns": read(t, campaigns), "crowd": crowd(), "one place": stacked, "corners": corners, "long texts": long, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			s := image(t, d)
			whole := func(r diagram.Rect) bool {
				return r.X >= 0 && r.Y >= 0 && r.X+r.Width <= s.Size.Width && r.Y+r.Height <= s.Size.Height
			}
			for _, b := range s.Boxes {
				if !whole(b.Rect) {
					t.Errorf("box %s at %+v leaves the scene of %+v", b.ID, b.Rect, s.Size)
				}
			}
			for i, a := range s.Texts {
				if !whole(a.Rect) {
					t.Errorf("text %q at %+v leaves the scene of %+v", a.Lines, a.Rect, s.Size)
				}
				for _, b := range s.Texts[:i] {
					if overlap(a.Rect, b.Rect) {
						t.Errorf("texts %q and %q cover each other", a.Lines, b.Lines)
					}
				}
				for _, b := range s.Boxes {
					if strings.HasPrefix(b.ID, "point-") && overlap(a.Rect, b.Rect) {
						t.Errorf("text %q covers %s", a.Lines, b.ID)
					}
				}
			}
		})
	}
}

func TestEveryLabelIsWrittenAtEveryWidth(t *testing.T) {
	wanted := []string{
		"campaigns", "Low", "High", "Reach", "Engagement", "expand", "promote", "Re-evaluate", "improved", "Campaign A", "Campaign B", "Campaign C", "Campaign D", "Campaign E", "Campaign F",
	}
	d := read(t, campaigns)
	for _, width := range []int{0, 20, 40, 60, 100} {
		out := rows(t, d, terminal.Options{Width: width})
		text := strings.Join(out.Lines, "\n")
		for _, label := range wanted {
			if !strings.Contains(text, label) {
				t.Errorf("no %q at width %d:\n%s", label, width, text)
			}
		}
		if width >= 40 && out.Size.Width > width {
			t.Errorf("the drawing is %d wide, want at most %d", out.Size.Width, width)
		}
	}
	picture, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range wanted {
		if !strings.Contains(string(picture.Data), label) {
			t.Errorf("no %q in the SVG", label)
		}
	}
}

func TestATerminalKeepsEachPointInItsQuadrant(t *testing.T) {
	d := quadrant.Diagram{Points: []quadrant.Point{
		{Label: "a", X: 0.499, Y: 0.499}, {Label: "b", X: 0.5, Y: 0.5}, {Label: "c", X: 0, Y: 0.5}, {Label: "d", X: 1, Y: 0}, {Label: "e", X: 0.5, Y: 0.49}, {Label: "f", Y: 1},
	}}
	for _, width := range []int{0, 30, 50} {
		at := rows(t, d, terminal.Options{Width: width}).Nodes
		for i, id := range []string{"quadrant-3", "quadrant-1", "quadrant-2", "quadrant-4", "quadrant-4", "quadrant-2"} {
			dot, area := at[fmt.Sprintf("point-%d", i+1)], at[id]
			if dot.X <= area.X || dot.Y <= area.Y || dot.X >= area.X+area.Width-1 || dot.Y >= area.Y+area.Height-1 {
				t.Errorf("width %d: point %s at %+v is not inside %s at %+v", width, d.Points[i].Label, dot, id, area)
			}
		}
	}
}

func TestATerminalListsPointsWithoutRoom(t *testing.T) {
	d := quadrant.Diagram{Points: slices.Repeat([]quadrant.Point{{Label: "Same place", X: 0.25, Y: 0.125}}, 9)}
	text := strings.Join(rows(t, d, terminal.Options{}).Lines, "\n")
	if got := strings.Count(text, "Same place"); got != 9 {
		t.Errorf("got %d of 9 labels:\n%s", got, text)
	}
	if !strings.Contains(text, "9 Same place (0.25, 0.125)") {
		t.Errorf("the list does not say where point 9 is:\n%s", text)
	}
	drawn := crowd()
	text = strings.Join(rows(t, drawn, terminal.Options{Width: 60}).Lines, "\n")
	for i, p := range drawn.Points {
		if i > 9 && !strings.Contains(text, p.Label) {
			t.Errorf("no %q:\n%s", p.Label, text)
		}
	}
}

func TestATerminalDrawsAPointInItsColor(t *testing.T) {
	d := read(t, "quadrantChart\nA: [0.2, 0.2] color: #cc5500\n")
	colored := strings.Join(rows(t, d, terminal.Options{Coloring: terminal.Colored}).Lines, "\n")
	if !strings.Contains(colored, "\x1b[38;2;204;85;0m●") {
		t.Errorf("no point in #cc5500: %q", colored)
	}
	if plain := strings.Join(rows(t, d, terminal.Options{Characters: terminal.ASCII}).Lines, "\n"); !strings.Contains(plain, "* A") {
		t.Errorf("no point in ASCII:\n%s", plain)
	}
}

func TestInvalidChartIsRefused(t *testing.T) {
	one := func(p quadrant.Point) quadrant.Diagram { return quadrant.Diagram{Points: []quadrant.Point{p}} }
	for name, d := range map[string]quadrant.Diagram{
		"no label": one(quadrant.Point{}), "above 1": one(quadrant.Point{Label: "A", X: 1.01}), "below 0": one(quadrant.Point{Label: "A", Y: -0.01}),
		"not a number": one(quadrant.Point{Label: "A", X: math.NaN()}), "infinite": one(quadrant.Point{Label: "A", Y: math.Inf(1)}),
		"negative radius": one(quadrant.Point{Label: "A", Radius: -1}), "radius": one(quadrant.Point{Label: "A", Radius: math.MaxInt}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != "point-1" {
				t.Errorf("got error %v, want a *diagram.InvalidError for point-1", err)
			}
		})
	}
	_, err := svg.Render(t.Context(), quadrant.Diagram{Points: make([]quadrant.Point, 1_001)}, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements || limit.Got != 1_001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 1001 elements", err)
	}
}

func TestDrawingRepeatsAndStops(t *testing.T) {
	d := crowd()
	if a, b := image(t, d), image(t, d); !reflect.DeepEqual(a, b) {
		t.Error("a second drawing differs")
	}
	if a, b := rows(t, d, terminal.Options{}), rows(t, d, terminal.Options{}); !reflect.DeepEqual(a, b) {
		t.Error("a second drawing in a terminal differs")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want the one of the context", err)
	}
}

func TestBorderKeepsTheFillOfAPoint(t *testing.T) {
	fill := func(style string) color.Color {
		d := read(t, "quadrantChart\nA: [0.25, 0.25] radius: 20"+style)
		drawn, err := png.Draw(t.Context(), d, png.Options{Scale: 1})
		if err != nil {
			t.Fatal(err)
		}
		r := drawn.Nodes["point-1"]
		return drawn.Image.At(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	}
	if plain, bordered := fill(""), fill(", stroke-color: #ff0000, stroke-width: 2px"); plain != bordered {
		t.Errorf("a border changes the fill of the point from %v to %v", plain, bordered)
	}
}

func TestLabelsWithoutRoomAreReported(t *testing.T) {
	var text strings.Builder
	text.WriteString("quadrantChart\n")
	for i := range 20 {
		fmt.Fprintf(&text, "Unrated idea %d: [0.5, 0.5]\n", i+1)
	}
	_, err := svg.Render(t.Context(), read(t, text.String()), svg.Options{})
	defects, ok := errors.AsType[*diagram.DefectsError](err)
	if !ok {
		t.Fatalf("got error %v, want the labels that cover each other", err)
	}
	for _, d := range defects.Defects {
		if d.Kind != diagram.LabelsOverlap || len(d.IDs) != 2 {
			t.Errorf("got %+v, want two labels that overlap", d)
		}
	}
	if n := len(defects.Defects); n == 0 || n >= 20 {
		t.Errorf("got %d defects for 20 labels", n)
	}
}
