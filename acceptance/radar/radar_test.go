package radar_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/radar"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const grades = `---
title: "Grades"
---
radar-beta
  axis m["Math"], s["Science"], e["English"]
  axis h["History"], g["Geography"], a["Art"]
  curve a["Alice"]{85, 90, 80, 70, 75, 90}
  curve b["Bob"]{70, 75, 85, 80, 90, 85}

  max 100
  min 0
`

const restaurants = `radar-beta
  title Restaurant Comparison
  axis food["Food Quality"], service["Service"], price["Price"]
  axis ambiance["Ambiance"]

  curve a["Restaurant A"]{4, 3, 2, 4}
  curve b["Restaurant B"]{3, 4, 3, 3}
  curve c["Restaurant C"]{2, 3, 4, 2}
  curve d["Restaurant D"]{2, 2, 4, 3}

  graticule polygon
  max 5
`

func read(t *testing.T, text string) radar.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(radar.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a radar chart", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d radar.Diagram) diagram.Scene {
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

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func TestTextBecomesAChart(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want radar.Diagram
	}{
		"grades": {grades, radar.Diagram{
			Title: "Grades", Axes: []string{"Math", "Science", "English", "History", "Geography", "Art"}, Max: 100,
			Curves: []radar.Curve{
				{Label: "Alice", Values: []float64{85, 90, 80, 70, 75, 90}}, {Label: "Bob", Values: []float64{70, 75, 85, 80, 90, 85}},
			},
		}},
		"restaurants": {restaurants, radar.Diagram{
			Title: "Restaurant Comparison", Axes: []string{"Food Quality", "Service", "Price", "Ambiance"}, Max: 5, Grid: radar.Polygons,
			Curves: []radar.Curve{
				{Label: "Restaurant A", Values: []float64{4, 3, 2, 4}}, {Label: "Restaurant B", Values: []float64{3, 4, 3, 3}},
				{Label: "Restaurant C", Values: []float64{2, 3, 4, 2}}, {Label: "Restaurant D", Values: []float64{2, 2, 4, 3}},
			},
		}},
		"values with the names of their axes": {
			"radar\naxis axis1, axis2, axis3\ncurve id4{ axis3: 30, axis1: 20, axis2: 10 }\n",
			radar.Diagram{Axes: []string{"axis1", "axis2", "axis3"}, Curves: []radar.Curve{{Label: "id4", Values: []float64{20, 10, 30}}}},
		},
		"axes after the curves, over many lines": {
			"radar:\ncurve a{ %% note\n1,\n2.5\n}, b['two']{x 3,\ny: 4} %% note\naxis y, x\n",
			radar.Diagram{Axes: []string{"y", "x"}, Curves: []radar.Curve{{Label: "a", Values: []float64{1, 2.5}}, {Label: "two", Values: []float64{4, 3}}}},
		},
		"many statements on a line": {
			"radar-beta : axis a, b curve c{1,2} ticks 3, min 1 max 9 showLegend false graticule polygon\n",
			radar.Diagram{
				Axes: []string{"a", "b"}, Curves: []radar.Curve{{Label: "c", Values: []float64{1, 2}}},
				Rings: 3, Min: 1, Max: 9, Legend: radar.LegendHidden, Grid: radar.Polygons,
			},
		},
		"the last option counts": {
			"radar-beta:\nshowLegend false\nmax 1\naxis a\nmax 4, showLegend true\ntitle one\ntitle two %% note\n",
			radar.Diagram{Title: "two", Axes: []string{"a"}, Max: 4},
		},
		"accessible text and names that begin as a word of the grammar": {
			"radar\naccTitle: short\naccDescr { long\ntext }\naxis maxi, min-1, radar\n",
			radar.Diagram{Accessible: diagram.Accessible{Title: "short", Description: "long\ntext"}, Axes: []string{"maxi", "min-1", "radar"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestRefusedRadarChartNamesItsPlace(t *testing.T) {
	const axes = "radar\naxis A, B, C\n"
	for text, want := range map[string]struct {
		line, column int
		reason       mermaid.Reason
	}{
		"radar\n":                               {1, 1, mermaid.Syntax},
		"radar\ncurve a{1}\n":                   {1, 1, mermaid.Syntax},
		axes + "curve c{1, 2}\n":                {3, 7, mermaid.Unsupported},
		axes + "curve c{1, 2, 3, 4}\n":          {3, 7, mermaid.Unsupported},
		axes + "curve c{A: 1, B: 2}\n":          {3, 7, mermaid.Syntax},
		axes + "curve c{A: 1, B: 2, D: 3}\n":    {3, 21, mermaid.Unsupported},
		axes + "curve c{A: 1, B: 2, A: 3}\n":    {3, 21, mermaid.Unsupported},
		axes + "curve c{A: 1, 2, C: 3}\n":       {3, 15, mermaid.Syntax},
		axes + "curve c{1, 2, 3}, c{1, 2, 3}\n": {3, 19, mermaid.Unsupported},
		axes + "curve c{}\n":                    {3, 9, mermaid.Syntax},
		axes + "curve c{1, 2,\n":                {3, 8, mermaid.Syntax},
		axes + "curve c{1, 2, -3}\n":            {3, 15, mermaid.Syntax},
		axes + "curve c{1, 2, 1e3}\n":           {3, 16, mermaid.Syntax},
		axes + "curve c\n":                      {3, 8, mermaid.Syntax},
		axes + "axis A\n":                       {3, 6, mermaid.Unsupported},
		axes + "axis D,\n":                      {3, 8, mermaid.Syntax},
		axes + "axis D[text]\n":                 {3, 8, mermaid.Syntax},
		axes + "axis D[\"text\"\n":              {3, 14, mermaid.Syntax},
		axes + "ticks 0\n":                      {3, 7, mermaid.Unsupported},
		axes + "ticks 33\n":                     {3, 7, mermaid.Unsupported},
		axes + "ticks 2.5\n":                    {3, 7, mermaid.Unsupported},
		axes + "min 5\nmax 5\n":                 {4, 5, mermaid.Unsupported},
		axes + "max 0\n":                        {3, 5, mermaid.Unsupported},
		axes + "graticule square\n":             {3, 11, mermaid.Syntax},
		axes + "showLegend maybe\n":             {3, 12, mermaid.Syntax},
		axes + "Max 5\n":                        {3, 1, mermaid.Syntax},
		axes + "max 5; min 1\n":                 {3, 6, mermaid.Syntax},
	} {
		_, err := mermaid.Parse(text, mermaid.Options{})
		refused, ok := errors.AsType[*mermaid.Error](err)
		if !ok {
			t.Errorf("%q: got %v, want an Error", text, err)
			continue
		}
		if refused.Line != want.line || refused.Column != want.column || refused.Reason != want.reason {
			t.Errorf("%q: got %d:%d %v, want %d:%d %v", text, refused.Line, refused.Column, refused.Reason, want.line, want.column, want.reason)
		}
	}
}

// centre is where the lines of all axes begin.
func centre(s diagram.Scene) diagram.Point {
	for _, l := range s.Lines {
		if l.Role == diagram.GuideLine {
			return l.Points[0]
		}
	}
	return diagram.Point{}
}

func value(t *testing.T, s diagram.Scene, curve, axis int) (x, y float64) {
	t.Helper()
	id := fmt.Sprintf("curve-%d.%d", curve, axis)
	for _, b := range s.Boxes {
		if b.ID == id {
			c := centre(s)
			return float64(b.Rect.X + b.Rect.Width/2 - c.X), float64(b.Rect.Y + b.Rect.Height/2 - c.Y)
		}
	}
	t.Fatalf("no box %s", id)
	return 0, 0
}

func TestValuesStandOnTheirAxisInProportion(t *testing.T) {
	s := image(t, read(t, grades))
	_, end := value(t, image(t, radar.Diagram{Axes: []string{"a"}, Curves: []radar.Curve{{Label: "c", Values: []float64{1}}}}), 1, 1)
	radius := -end
	for curve, values := range [][]float64{{85, 90, 80, 70, 75, 90}, {70, 75, 85, 80, 90, 85}} {
		for axis, v := range values {
			x, y := value(t, s, curve+1, axis+1)
			if distance := math.Hypot(x, y); math.Abs(distance-radius*v/100) > 1 {
				t.Errorf("curve %d, axis %d: got distance %v, want %v", curve+1, axis+1, distance, radius*v/100)
			}
			turn := math.Mod(math.Atan2(x, -y)/(2*math.Pi)+1, 1)
			if math.Abs(turn-float64(axis)/6) > 0.01 {
				t.Errorf("curve %d, axis %d: got turn %v, want %v", curve+1, axis+1, turn, float64(axis)/6)
			}
		}
	}

	s = image(t, read(t, restaurants))
	for axis, want := range [][2]float64{{0, -4}, {3, 0}, {0, 2}, {-4, 0}} {
		x, y := value(t, s, 1, axis+1)
		if x != want[0]*radius/5 || y != want[1]*radius/5 {
			t.Errorf("axis %d: got %v,%v, want %v times a fifth of %v", axis+1, x, y, want, radius)
		}
	}
}

func TestRangeOfAChart(t *testing.T) {
	at := func(d radar.Diagram, axis int) float64 {
		d.Axes = []string{"a", "b", "c", "d"}
		x, y := value(t, image(t, d), 1, axis)
		return math.Hypot(x, y)
	}
	curves := []radar.Curve{{Label: "c", Values: []float64{0, 10, 20, 40}}}
	outer := at(radar.Diagram{Curves: curves}, 4)
	for name, c := range map[string]struct {
		d    radar.Diagram
		want [4]float64
	}{
		"the largest value is at the outer ring": {radar.Diagram{Curves: curves}, [4]float64{0, 0.25, 0.5, 1}},
		"values outside are at the ends":         {radar.Diagram{Curves: curves, Min: 10, Max: 30}, [4]float64{0, 0, 0.5, 1}},
		"no value above the least":               {radar.Diagram{Curves: curves, Min: 40}, [4]float64{}},
	} {
		for i, want := range c.want {
			if got := at(c.d, i+1); math.Abs(got-want*outer) > 1 {
				t.Errorf("%s: axis %d: got %v, want %v", name, i+1, got, want*outer)
			}
		}
	}
}

func many(axes, curves int) radar.Diagram {
	var d radar.Diagram
	for i := range axes {
		d.Axes = append(d.Axes, fmt.Sprintf("Axis number %d with words", i+1))
	}
	for k := range curves {
		c := radar.Curve{Label: fmt.Sprintf("Curve number %d", k+1)}
		for i := range axes {
			c.Values = append(c.Values, float64((k*7+i*3)%11))
		}
		d.Curves = append(d.Curves, c)
	}
	return d
}

func TestTextsStandApartAndInside(t *testing.T) {
	long := read(t, grades)
	long.Title, long.Axes[1], long.Curves[0].Label = strings.Repeat("title ", 40), strings.Repeat("long ", 60), strings.Repeat("name ", 60)
	for name, d := range map[string]radar.Diagram{
		"grades": read(t, grades), "restaurants": read(t, restaurants), "long": long, "forty axes": many(40, 2), "one axis": many(1, 1), "two axes": many(2, 3),
		"no curves": many(5, 0),
	} {
		s := image(t, d)
		for i, a := range s.Texts {
			if r := a.Rect; r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
				t.Errorf("%s: %q at %v is outside of %v", name, a.Lines, r, s.Size)
			}
			for _, b := range s.Texts[:i] {
				if overlap(a.Rect, b.Rect) {
					t.Errorf("%s: %q covers %q", name, a.Lines, b.Lines)
				}
			}
		}
		for _, b := range s.Boxes {
			if r := b.Rect; r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
				t.Errorf("%s: %s at %v is outside of %v", name, b.ID, r, s.Size)
			}
		}
	}
}

func TestCurvesOfOneColorHaveTheirNumber(t *testing.T) {
	s := image(t, many(6, 10))
	var beside, legend []string
	for _, text := range s.Texts {
		switch {
		case strings.HasPrefix(text.Owner, "curve-"):
			beside = append(beside, strings.Join(text.Lines, " "))
		case strings.HasPrefix(text.Owner, "legend-"):
			legend = append(legend, strings.Join(text.Lines, " "))
		}
	}
	for k := range 10 {
		number := fmt.Sprint(k + 1)
		shared := diagram.Style{Series: k + 1}
		color, _ := shared.SeriesColor()
		last, _ := diagram.Style{Series: 10}.SeriesColor()
		if color != last {
			continue
		}
		if !strings.Contains(" "+strings.Join(beside, " ")+" ", " "+number+" ") || !strings.HasPrefix(legend[k], number+" ") {
			t.Errorf("curve %s: got %q in the chart and %q in the legend", number, beside, legend[k])
		}
	}
}

func TestEveryLabelIsWrittenAtEveryWidth(t *testing.T) {
	d := read(t, restaurants)
	labels := []string{"Restaurant Comparison", "Food Quality", "Service", "Price", "Ambiance", "Restaurant A", "Restaurant B", "Restaurant C", "Restaurant D"}
	drawn, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range labels {
		if !strings.Contains(string(drawn.Data), label) {
			t.Errorf("the image has no %q", label)
		}
	}
	for _, width := range []int{0, 24, 36, 40, 80, 200} {
		drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(drawn.Lines, "\n")
		for _, label := range labels {
			for word := range strings.FieldsSeq(label) {
				if !strings.Contains(text, word) {
					t.Errorf("width %d: no %q in\n%s", width, word, text)
				}
			}
		}
		if width >= 36 && drawn.Size.Width > width {
			t.Errorf("width %d: got %d columns\n%s", width, drawn.Size.Width, text)
		}
	}
}

func TestATerminalComparesTheValuesOfAnAxis(t *testing.T) {
	d := read(t, "radar\naxis A, B\ncurve one{10, 0}\ncurve two{5, 20}\n")
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: 40})
	if err != nil {
		t.Fatal(err)
	}
	var bars []int
	for _, line := range drawn.Lines[:4] {
		bars = append(bars, strings.Count(line, "█"))
	}
	if bars[1] == 0 || bars[0] != 2*bars[1] || bars[2] != 0 || bars[3] != 2*bars[0] {
		t.Errorf("got bars %v for 10, 5, 0 and 20\n%s", bars, strings.Join(drawn.Lines, "\n"))
	}
	d.Legend = radar.LegendHidden
	if drawn, err = terminal.Render(t.Context(), d, terminal.Options{}); err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(drawn.Lines, "\n"); strings.Contains(text, "one") {
		t.Errorf("got the name of a curve without a legend\n%s", text)
	}
}

func TestATerminalKeepsTheRowsOfAnAxisTogether(t *testing.T) {
	d := read(t, "radar\naxis A[\"an axis whose name takes many lines\"], B\ncurve c1{1, 1}, c2{1, 1}, c3{1, 1}\n")
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: 30})
	if err != nil {
		t.Fatal(err)
	}
	for i, curve := range []string{"c1", "c2", "c3"} {
		if !strings.Contains(drawn.Lines[i], curve) {
			t.Errorf("no %s in line %d\n%s", curve, i+1, strings.Join(drawn.Lines, "\n"))
		}
	}
}

func TestInvalidChartIsRefused(t *testing.T) {
	one := func(v ...float64) []radar.Curve { return []radar.Curve{{Label: "c", Values: v}} }
	a := []string{"a"}
	for id, charts := range map[string][]radar.Diagram{
		"": {
			{}, {Axes: a, Min: 1, Max: 1}, {Axes: a, Min: -1}, {Axes: a, Max: math.NaN()}, {Axes: a, Max: math.Inf(1)}, {Axes: a, Rings: -1},
			{Axes: a, Rings: radar.MaxRings + 1}, {Axes: a, Grid: 9}, {Axes: a, Legend: -1},
		},
		"axis-2": {{Axes: []string{"a", ""}}},
		"curve-1": {
			{Axes: a, Curves: one()}, {Axes: a, Curves: one(1, 2)}, {Axes: a, Curves: one(-1)}, {Axes: a, Curves: one(math.NaN())},
			{Axes: a, Curves: one(radar.MaxValue * 2)}, {Axes: a, Curves: []radar.Curve{{Values: []float64{1}}}},
		},
	} {
		for _, d := range charts {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != id {
				t.Errorf("%+v: got %v, want an InvalidError for %q", d, err, id)
			}
		}
	}
	for _, d := range []radar.Diagram{many(radar.MaxAxes+1, 0), many(1, 5_001), many(100, 51)} {
		_, err := svg.Render(t.Context(), d, svg.Options{})
		if _, ok := errors.AsType[*diagram.LimitError](err); !ok {
			t.Errorf("%d axes and %d curves: got %v, want a LimitError", len(d.Axes), len(d.Curves), err)
		}
	}
}

func TestLargestChartsAreDrawn(t *testing.T) {
	for _, d := range []radar.Diagram{
		many(100, 50), many(5, 1_000),
		{Axes: []string{"a"}, Rings: radar.MaxRings, Min: radar.MaxValue, Curves: []radar.Curve{{Label: "c", Values: []float64{radar.MaxValue}}}},
	} {
		if d.Min == radar.MaxValue {
			d.Min = radar.MaxValue / 2
		}
		if _, err := svg.Render(t.Context(), d, svg.Options{}); err != nil {
			t.Error(err)
		}
		if _, err := terminal.Render(t.Context(), d, terminal.Options{Width: 60}); err != nil {
			t.Error(err)
		}
	}
}

func TestDrawingRepeatsAndStops(t *testing.T) {
	d := many(7, 12)
	if first, second := image(t, d), image(t, d); !reflect.DeepEqual(first, second) {
		t.Error("the second drawing differs from the first")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}
