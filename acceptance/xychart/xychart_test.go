package xychart_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/xychart"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const sales = `xychart
    title "Sales Revenue"
    x-axis [jan, feb, mar, apr, may, jun, jul, aug, sep, oct, nov, dec]
    y-axis "Revenue (in $)" 4000 --> 11000
    bar [5000, 6000, 7500, 8200, 9500, 10500, 11000, 10200, 9200, 8500, 7000, 6000]
    line [5000, 6000, 7500, 8200, 9500, 10500, 11000, 10200, 9200, 8500, 7000, 6000]
`

func read(t *testing.T, text string) xychart.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(xychart.Diagram)
	if !ok {
		t.Fatalf("got a %T, want an XY chart", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d xychart.Diagram) diagram.Scene {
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

func rows(t *testing.T, d xychart.Diagram, o terminal.Options) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, o)
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func plot(kind xychart.Kind, name string, values ...float64) xychart.Plot {
	p := xychart.Plot{Kind: kind, Name: name}
	for _, v := range values {
		p.Points = append(p.Points, xychart.Point{Value: v})
	}
	return p
}

func box(t *testing.T, s diagram.Scene, id string) diagram.Rect {
	t.Helper()
	i := slices.IndexFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == id })
	if i < 0 {
		t.Fatalf("no box %s", id)
	}
	return s.Boxes[i].Rect
}

func text(t *testing.T, s diagram.Scene, words string) diagram.Rect {
	t.Helper()
	i := slices.IndexFunc(s.Texts, func(x diagram.Text) bool { return strings.Join(x.Lines, " ") == words })
	if i < 0 {
		t.Fatalf("no text %q", words)
	}
	return s.Texts[i].Rect
}

func middle(r diagram.Rect) diagram.Point {
	return diagram.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

func near(a, b, by int) bool { return max(a-b, b-a) <= by }

func TestTextBecomesAChart(t *testing.T) {
	one := []xychart.Plot{plot(xychart.Bar, "", 1)}
	for name, c := range map[string]struct {
		text string
		want xychart.Diagram
	}{
		"signs and points": {"xychart-beta\n  line [+1.3, .6, 2.4, -.34]\n", xychart.Diagram{Plots: []xychart.Plot{plot(xychart.Line, "", 1.3, 0.6, 2.4, -0.34)}}},
		"both axes": {"xychart\n  x-axis Month [jan, \"feb, mar\"]\n  y-axis \"In $\" -5 --> 1.5\n  bar [1]\n", xychart.Diagram{
			X: xychart.XAxis{Title: "Month", Categories: []string{"jan", "feb, mar"}}, Y: xychart.YAxis{Title: "In $", Range: xychart.Range{From: -5, To: 1.5}}, Plots: one,
		}},
		"range of numbers": {"xychart\n  x-axis Time in s 0-->10\n  line [1, 2]\n", xychart.Diagram{
			X: xychart.XAxis{Title: "Time in s", Range: xychart.Range{To: 10}}, Plots: []xychart.Plot{plot(xychart.Line, "", 1, 2)},
		}},
		"titles alone":            {"xychart\n  x-axis Year 2026\n  y-axis Users\n  bar [1]\n", xychart.Diagram{X: xychart.XAxis{Title: "Year 2026"}, Y: xychart.YAxis{Title: "Users"}, Plots: one}},
		"names":                   {"xychart\n  bar North  east [1]\n  bar \"[a]\" [1]\n", xychart.Diagram{Plots: []xychart.Plot{plot(xychart.Bar, "North east", 1), plot(xychart.Bar, "[a]", 1)}}},
		"statements on one":       {"xychart; title A&B; bar [1]\n", xychart.Diagram{Title: "A&B", Plots: one}},
		"comments after the text": {"xychart %% a\n  title \"5%% up\" %% b\n  bar [1] %% c\n", xychart.Diagram{Title: "5%% up", Plots: one}},
		"last title and axis win": {"xychart\n  title A\n  x-axis X [a]\n  title B\n  x-axis 1 --> 3\n  bar [1, 2]\n", xychart.Diagram{
			Title: "B", X: xychart.XAxis{Range: xychart.Range{From: 1, To: 3}}, Plots: []xychart.Plot{plot(xychart.Bar, "", 1, 2)},
		}},
		"labels": {"xychart\n  line [25 \"Launch\", 45]\n", xychart.Diagram{Plots: []xychart.Plot{
			{Kind: xychart.Line, Points: []xychart.Point{{Value: 25, Label: "Launch"}, {Value: 45}}},
		}}},
		"orientation and values from settings": {"---\nconfig:\n  xyChart:\n    chartOrientation: horizontal\n    showDataLabel: true\n    xAxis:\n      labelFontSize: 9\n---\nxychart\n  bar [1]\n", xychart.Diagram{
			Orientation: xychart.Horizontal, Values: xychart.ValuesShown, Plots: one,
		}},
		"the first line wins over the setting": {"---\ntitle: Front\nconfig:\n  xyChart:\n    chartOrientation: horizontal\n---\nxychart vertical\n  bar [1]\n", xychart.Diagram{Title: "Front", Plots: one}},
		"accessible":                           {"xychart\n  accTitle: A\n  accDescr: B\n  bar [1]\n", xychart.Diagram{Accessible: diagram.Accessible{Title: "A", Description: "B"}, Plots: one}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedChartNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"no plot":                    {"xychart\n  title A\n", 1, 1, mermaid.Syntax},
		"unknown orientation":        {"xychart sideways\n  bar [1]\n", 1, 9, mermaid.Syntax},
		"unknown statement":          {"xychart\n  area [1]\n", 2, 3, mermaid.Syntax},
		"no values":                  {"xychart\n  bar []\n", 2, 8, mermaid.Syntax},
		"comma at the end":           {"xychart\n  bar [1,]\n", 2, 10, mermaid.Syntax},
		"text among values":          {"xychart\n  bar [1, a]\n", 2, 11, mermaid.Syntax},
		"exponent":                   {"xychart\n  bar [1e3]\n", 2, 9, mermaid.Syntax},
		"value above the most":       {"xychart\n  bar [1000000000000001]\n", 2, 8, mermaid.Unsupported},
		"two plots on a line":        {"xychart\n  bar [1] line [2]\n", 2, 11, mermaid.Syntax},
		"categories on the Y axis":   {"xychart\n  y-axis [a, b]\n  bar [1]\n", 2, 10, mermaid.Syntax},
		"range that falls":           {"xychart\n  y-axis 5 --> 1\n  bar [1]\n", 2, 10, mermaid.Unsupported},
		"range without an end":       {"xychart\n  y-axis A 5 -->\n  bar [1]\n", 2, 12, mermaid.Syntax},
		"more values than places":    {"xychart\n  x-axis [a, b]\n  bar [1, 2, 3]\n", 3, 14, mermaid.Unsupported},
		"categories after the plot":  {"xychart\n  bar [1, 2, 3]\n  x-axis [a, b]\n", 2, 14, mermaid.Unsupported},
		"different counts in range":  {"xychart\n  x-axis 1 --> 5\n  bar [1, 2]\n  bar [1]\n", 4, 3, mermaid.Unsupported},
		"unknown value of a setting": {"---\nconfig:\n  xyChart:\n    showDataLabel: some\n---\nxychart\n  bar [1]\n", 4, 5, mermaid.Unsupported},
		"setting after a plot":       {"xychart\n  bar [1] %%{init: {}}%%\n", 2, 11, mermaid.Unsupported},
		"setting that hides names":   {"---\nconfig:\n  xyChart:\n    showLegend: false\n---\nxychart\n  bar [1]\n", 4, 5, mermaid.Unsupported},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			refused, ok := errors.AsType[*mermaid.Error](err)
			if !ok || refused.Reason != c.reason || refused.Line != c.line || refused.Column != c.column {
				t.Errorf("got error %v, want %v at line %d, column %d", err, c.reason, c.line, c.column)
			}
		})
	}
}

func TestInvalidChartIsRefused(t *testing.T) {
	with := func(change func(*xychart.Diagram)) xychart.Diagram {
		d := xychart.Diagram{Plots: []xychart.Plot{plot(xychart.Bar, "", 1, 2)}}
		change(&d)
		return d
	}
	for name, d := range map[string]xychart.Diagram{
		"empty":               {},
		"plot without values": {Plots: []xychart.Plot{{}}},
		"not a number":        {Plots: []xychart.Plot{plot(xychart.Bar, "", math.NaN())}},
		"infinite":            {Plots: []xychart.Plot{plot(xychart.Bar, "", math.Inf(-1))}},
		"too large":           {Plots: []xychart.Plot{plot(xychart.Bar, "", 2e15)}},
		"unknown kind":        {Plots: []xychart.Plot{plot(9, "", 1)}},
		"unknown orientation": with(func(d *xychart.Diagram) { d.Orientation = 9 }),
		"unknown values":      with(func(d *xychart.Diagram) { d.Values = 9 }),
		"too few categories":  with(func(d *xychart.Diagram) { d.X.Categories = []string{"a"} }),
		"range and categories": with(func(d *xychart.Diagram) {
			d.X = xychart.XAxis{Categories: []string{"a", "b"}, Range: xychart.Range{To: 1}}
		}),
		"range that falls":     with(func(d *xychart.Diagram) { d.Y.Range = xychart.Range{From: 1, To: -1} }),
		"range without an end": with(func(d *xychart.Diagram) { d.Y.Range = xychart.Range{To: math.Inf(1)} }),
		"range too narrow":     with(func(d *xychart.Diagram) { d.X.Range = xychart.Range{From: 1e15 - 1, To: 1e15} }),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
	many := xychart.Diagram{Plots: []xychart.Plot{plot(xychart.Bar, "", make([]float64, 3_000)...), plot(xychart.Line, "", make([]float64, 2_001)...)}}
	_, err := svg.Render(t.Context(), many, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements || limit.Got != 5_001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
}

func TestBarsAndPointsMeasureTheirValues(t *testing.T) {
	s := image(t, read(t, sales))
	whole := box(t, s, "1:7").Height
	const least, most = 4000, 11000
	for id, value := range map[string]int{"1:1": 5000, "1:2": 6000, "1:11": 7000} {
		if got := box(t, s, id).Height; !near((most-least)*got, (value-least)*whole, most-least) {
			t.Errorf("bar %s is %d high, want %d/%d of %d", id, got, value-least, most-least, whole)
		}
	}
	floor := box(t, s, "1:7").Y + whole
	for i := range 12 {
		bar, point := box(t, s, "1:"+strconv.Itoa(i+1)), middle(box(t, s, "2:"+strconv.Itoa(i+1)))
		if bar.Y+bar.Height != floor {
			t.Errorf("bar %d ends at %d, want %d", i+1, bar.Y+bar.Height, floor)
		}
		if !near(point.Y, bar.Y, 1) || !near(point.X, middle(bar).X, 1) {
			t.Errorf("point %d is at %v, want the middle of the top of %v", i+1, point, bar)
		}
	}
	if name := middle(text(t, s, "nov")); !near(name.X, middle(box(t, s, "1:11")).X, 1) || name.Y <= floor {
		t.Errorf("nov stands at %v, want it below the bar %v", name, box(t, s, "1:11"))
	}
}

func TestHorizontalBarsLeadToTheRightFromTheTop(t *testing.T) {
	d := read(t, "xychart horizontal\n  x-axis [a, b]\n  bar [10, 40]\n  bar [-20, 20]\n")
	s := image(t, d)
	a, b, below := box(t, s, "1:1"), box(t, s, "1:2"), box(t, s, "2:1")
	if a.X != b.X || !near(4*a.Width, b.Width, 4) || a.Y >= b.Y {
		t.Errorf("got bars %v and %v, want them from one line, 1 to 4, the first above", a, b)
	}
	if below.X+below.Width != a.X || !near(below.Width, 2*a.Width, 2) || below.Y < a.Y+a.Height {
		t.Errorf("got the bar %v for -20, want it to end at %d, below %v", below, a.X, a)
	}
	if name := text(t, s, "a"); name.X+name.Width > below.X {
		t.Errorf("the category %v covers the bar %v", name, below)
	}
}

func TestLineCountsFromOne(t *testing.T) {
	s := image(t, read(t, "xychart\n  line [+1.3, .6, 2.4, -.34]\n"))
	var heights []int
	for i := range 4 {
		place, point := strconv.Itoa(i+1), middle(box(t, s, "1:"+strconv.Itoa(i+1)))
		heights = append(heights, -point.Y)
		number := slices.IndexFunc(s.Texts, func(x diagram.Text) bool { return x.Lines[0] == place && near(middle(x.Rect).X, point.X, 1) })
		if number < 0 {
			t.Errorf("no number %s below point %d", place, i+1)
		}
	}
	if heights[2] <= heights[0] || heights[0] <= heights[1] || heights[1] <= heights[3] {
		t.Errorf("got heights %v, want point 3 the highest, then 1, 2 and 4", heights)
	}
	for _, b := range s.Boxes {
		if b.Shape == diagram.Bar {
			t.Errorf("got the bar %+v in a chart of a line", b)
		}
	}
}

func TestRangeSpreadsTheValues(t *testing.T) {
	s := image(t, read(t, "xychart\n  x-axis 0 --> 10\n  y-axis 100 --> 200\n  line [100, 150, 200]\n"))
	for id, number := range map[string]string{"1:1": "0", "1:3": "10"} {
		if point, below := middle(box(t, s, id)), middle(text(t, s, number)); !near(point.X, below.X, 1) {
			t.Errorf("point %s is at %d, want it above the number %s at %d", id, point.X, number, below.X)
		}
	}
	left, mid, right := middle(box(t, s, "1:1")), middle(box(t, s, "1:2")), middle(box(t, s, "1:3"))
	if !near(2*mid.X, left.X+right.X, 2) || !near(2*mid.Y, left.Y+right.Y, 2) {
		t.Errorf("point 2 is at %v, want the middle of %v and %v", mid, left, right)
	}
}

func TestSmallBarValuesLineUpWithWholeNumberTicks(t *testing.T) {
	for _, header := range []string{"xychart", "xychart horizontal"} {
		s := image(t, read(t, header+"\n x-axis [Mon, Tue, Wed, Thu, Fri]\n bar [5, 8, 6, 9, 4]"))
		for i, value := range []string{"5", "8", "6", "9", "4"} {
			bar := box(t, s, "1:"+strconv.Itoa(i+1))
			mark := middle(text(t, s, value))
			if header == "xychart" && mark.Y != bar.Y || header == "xychart horizontal" && mark.X != bar.X+bar.Width {
				t.Errorf("%s: tick %s at %v misses end of bar %v", header, value, mark, bar)
			}
		}
	}
}

func TestAxisHasRoundNumbers(t *testing.T) {
	for name, c := range map[string]struct {
		plots []xychart.Plot
		want  []string
	}{
		"bars start at 0":       {[]xychart.Plot{plot(xychart.Bar, "", 72, 95)}, []string{"0", "20", "40", "60", "80", "100"}},
		"line does not":         {[]xychart.Plot{plot(xychart.Line, "", 72, 95)}, []string{"70", "75", "80", "85", "90", "95"}},
		"fractions":             {[]xychart.Plot{plot(xychart.Bar, "", 0.3)}, []string{"0.0", "0.1", "0.2", "0.3"}},
		"both sides":            {[]xychart.Plot{plot(xychart.Bar, "", -10, 10)}, []string{"-10", "-5", "0", "5", "10"}},
		"nothing but zero":      {[]xychart.Plot{plot(xychart.Bar, "", 0)}, []string{"-1.0", "-0.5", "0.0", "0.5", "1.0"}},
		"equal values":          {[]xychart.Plot{plot(xychart.Line, "", 50, 50)}, []string{"45", "50", "55"}},
		"largest possible bars": {[]xychart.Plot{plot(xychart.Bar, "", 1e15)}, []string{"0", "200000000000000", "400000000000000", "600000000000000", "800000000000000", "1000000000000000"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := xychart.Diagram{Plots: c.plots, X: xychart.XAxis{Categories: []string{"a", "b"}}}
			var got []string
			for _, x := range image(t, d).Texts {
				if x.Role == diagram.MutedText {
					got = append(got, x.Lines[0])
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestValuesOutsideTheRangeAreCutAtItsEnd(t *testing.T) {
	s := image(t, read(t, "xychart\n  y-axis 10 --> 20\n  bar [30, 20, 5]\n  line [15, 25, 15]\n"))
	if over, full := box(t, s, "1:1"), box(t, s, "1:2"); over.Y != full.Y || over.Height != full.Height {
		t.Errorf("the bar beyond the range is %v, want the height of %v", over, full)
	}
	for _, id := range []string{"1:3", "2:2"} {
		if slices.ContainsFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == id }) {
			t.Errorf("%s is drawn, but its value is outside the range", id)
		}
	}
	top := box(t, s, "1:2").Y
	peak := math.MaxInt
	for _, l := range s.Lines {
		if strings.HasPrefix(l.ID, "2:") {
			for _, p := range l.Points {
				peak = min(peak, p.Y)
			}
		}
	}
	if peak != top {
		t.Errorf("the line rises to %d, want it cut at %d", peak, top)
	}
}

func TestLabelsStandBesideTheirPoints(t *testing.T) {
	s := image(t, read(t, "xychart\n  x-axis [Q1, Q2, Q3, Q4]\n  line [25 \"Launch\", 45, 72, 90 \"Target Hit\"]\n"))
	for label, id := range map[string]string{"Launch": "1:1", "Target Hit": "1:4"} {
		r, point := text(t, s, label), box(t, s, id)
		if !near(middle(r).X, middle(point).X, 1) || !near(middle(r).Y, middle(point).Y, r.Height+point.Height) {
			t.Errorf("%q stands at %v, want it beside %v", label, r, point)
		}
	}
}

const numbersShown = "---\nconfig:\n  xyChart:\n    showDataLabel: true\n---\n"

func linesOfAxesStandClear(t *testing.T, s diagram.Scene) {
	t.Helper()
	for _, x := range s.Texts {
		for _, l := range s.Lines {
			a, b, r := l.Points[0], l.Points[1], x.Rect
			if (l.Role == diagram.GuideLine || l.Role == diagram.DividerLine) &&
				min(a.X, b.X) < r.X+r.Width && r.X < max(a.X, b.X)+1 && min(a.Y, b.Y) < r.Y+r.Height && r.Y < max(a.Y, b.Y)+1 {
				t.Errorf("the line from %v to %v crosses %q at %v", a, b, x.Lines, r)
			}
		}
	}
}

func TestLinesOfTheAxisDoNotCrossNumbers(t *testing.T) {
	for _, header := range []string{"xychart", "xychart horizontal"} {
		s := image(t, read(t, numbersShown+header+"\n  bar [91, 92, 93, 94, 95, 96, 97, 98, 99, 100]\n"))
		linesOfAxesStandClear(t, s)
	}
}

func TestNumberMovesIntoTheBarWhenALineCrossesIt(t *testing.T) {
	s := image(t, read(t, numbersShown+"xychart\n  y-axis 0 --> 100\n  bar [50, 50, 3]\n  line [90, 53, 90]\n"))
	var numbers []diagram.Rect
	for _, x := range s.Texts {
		if strings.HasPrefix(x.Owner, "1:") {
			numbers = append(numbers, x.Rect)
		}
	}
	first, second := box(t, s, "1:1"), box(t, s, "1:2")
	if len(numbers) != 3 || numbers[0].Y+numbers[0].Height > first.Y || numbers[1].Y < second.Y || numbers[1].Y+numbers[1].Height > second.Y+second.Height {
		t.Errorf("got numbers at %v, want the first above %v and the second inside %v", numbers, first, second)
	}
}

// The background of the drawing stands behind the label, so that the bar does not hide it.
func TestLabelOfAPointIsReadableOnABar(t *testing.T) {
	d := read(t, "xychart\n  bar [100, 100]\n  line [50, 50 \"goal\"]\n")
	drawn, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	data := string(drawn.Data)
	i := strings.Index(data, ">goal<")
	if i < 0 {
		t.Fatal("the label is not drawn")
	}
	start := strings.LastIndex(data[:i], "<path")
	if start < 0 || !strings.Contains(data[start:i], "--lines-background") {
		t.Errorf("got %q before the label, want a filled background", data[max(start, 0):i])
	}
}

func TestPlotsOfOneColourHaveTheirNamesInTheChart(t *testing.T) {
	const plots = 11
	d := xychart.Diagram{}
	for i := range plots {
		d.Plots = append(d.Plots, plot(xychart.Line, "Plot "+strconv.Itoa(i+1), float64(i), float64(2*i)))
	}
	s := image(t, d)
	for i := range plots {
		found := 0
		for _, x := range s.Texts {
			if strings.Join(x.Lines, " ") == "Plot "+strconv.Itoa(i+1) {
				found++
			}
		}
		want := 1
		if i+1 >= diagram.SeriesColors {
			want = 2
		}
		if found != want {
			t.Errorf("the name of plot %d is there %d times, want %d", i+1, found, want)
		}
	}
}

func TestTerminalNamesThePlacesOfARange(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"dates":      {"xychart\n  x-axis 20240101 --> 20240103\n  bar [1, 2, 3]\n", []string{"20240101", "20240102", "20240103"}},
		"near zero":  {"xychart\n  x-axis -0.1 --> 0.2\n  bar [1, 2, 3, 4]\n", []string{"-0.1", "0", "0.1", "0.2"}},
		"three in 1": {"xychart\n  x-axis 0 --> 1\n  bar [1, 2, 3, 4]\n", []string{"0", "0.333", "0.667", "1"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, row := range rows(t, read(t, c.text), terminal.Options{}) {
				got = append(got, strings.Fields(row)[0])
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got the places %q, want %q", got, c.want)
			}
		})
	}
}

func TestOnlyNamedPlotsAreInTheLegend(t *testing.T) {
	s := image(t, xychart.Diagram{Plots: []xychart.Plot{plot(xychart.Bar, "", 1), plot(xychart.Line, "Goal", 2)}})
	if slices.ContainsFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == "1" }) {
		t.Error("the plot without a name has a mark in the legend")
	}
	i := slices.IndexFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == "2" })
	point := slices.IndexFunc(s.Boxes, func(b diagram.Box) bool { return b.ID == "2:1" })
	if i < 0 || point < 0 || s.Boxes[i].Style != s.Boxes[point].Style || s.Boxes[i].Shape != s.Boxes[point].Shape {
		t.Errorf("the legend does not show Goal as its points look: %+v", s.Boxes)
	}
	if name := text(t, s, "Goal"); name.X < s.Boxes[i].Rect.X {
		t.Errorf("the name %v stands before its mark %v", name, s.Boxes[i].Rect)
	}
}

func many(orientation xychart.Orientation) xychart.Diagram {
	d := xychart.Diagram{Title: "Many", Orientation: orientation, Values: xychart.ValuesShown, X: xychart.XAxis{Title: "Place"}, Y: xychart.YAxis{Title: "Size"}}
	for i := range 40 {
		d.X.Categories = append(d.X.Categories, "category number "+strconv.Itoa(i))
	}
	for k := range 6 {
		p := xychart.Plot{Name: "plot " + strconv.Itoa(k), Kind: xychart.Kind(k % 2)}
		for i := range 40 - k {
			p.Points = append(p.Points, xychart.Point{Value: float64((i*7+k*3)%11-5) * 1e14, Label: "label " + strconv.Itoa(100*k+i)})
		}
		d.Plots = append(d.Plots, p)
	}
	return d
}

func TestEverythingIsInsideTheImage(t *testing.T) {
	for _, d := range []xychart.Diagram{
		many(xychart.Vertical), many(xychart.Horizontal),
		{Plots: []xychart.Plot{plot(xychart.Line, "", 1)}},
		{Plots: []xychart.Plot{plot(xychart.Bar, strings.Repeat("long name ", 100), 1e-300, 1e15)}, X: xychart.XAxis{Categories: []string{"", strings.Repeat("w", 300)}}},
	} {
		s := image(t, d)
		inside := func(what string, r diagram.Rect) {
			if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
				t.Errorf("%s at %v is outside %v", what, r, s.Size)
			}
		}
		for _, b := range s.Boxes {
			inside(b.ID, b.Rect)
		}
		for _, x := range s.Texts {
			inside(x.Lines[0], x.Rect)
		}
		for _, l := range s.Lines {
			for _, p := range l.Points {
				inside("line "+l.ID, diagram.Rect{X: p.X, Y: p.Y})
			}
		}
	}
}

func TestNamesUnderTheAxisStandApart(t *testing.T) {
	for _, orientation := range []xychart.Orientation{xychart.Vertical, xychart.Horizontal} {
		var names []diagram.Rect
		s := image(t, many(orientation))
		for i := range 40 {
			names = append(names, text(t, s, "category number "+strconv.Itoa(i)))
		}
		for i, r := range names[1:] {
			if o := names[i]; r.X < o.X+o.Width && r.Y < o.Y+o.Height {
				t.Errorf("category %d at %v touches the one before it at %v", i+1, r, o)
			}
		}
	}
}

func TestTerminalShowsEveryNumber(t *testing.T) {
	lines := rows(t, read(t, "xychart\n  title Visits\n  x-axis Day [Mon, Tue]\n  y-axis Count\n  bar North [40, 20.5 \"rain\"]\n  line Goal [10]\n"), terminal.Options{})
	bars := map[string]int{}
	for _, line := range lines {
		fields := strings.Fields(strings.ReplaceAll(line, "█", " "))
		if len(fields) > 0 {
			bars[strings.Join(fields, " ")] = strings.Count(line, "█")
		}
	}
	for row, want := range map[string]int{"Visits": 0, "Day Count": 0, "Mon North 40": 40, "Goal 10": 10, "Tue North 20.5 rain": 21} {
		if got, found := bars[row]; !found || !near(got, want, 1) {
			t.Errorf("row %q has %d cells of bar, want %d, in\n%s", row, got, want, strings.Join(lines, "\n"))
		}
	}
}

func TestRowsFitTheWidth(t *testing.T) {
	for _, width := range []int{70, 90, 200} {
		for _, d := range []xychart.Diagram{many(xychart.Vertical), read(t, sales)} {
			lines := rows(t, d, terminal.Options{Width: width, Characters: terminal.ASCII})
			for _, line := range lines {
				if n := utf8.RuneCountInString(line); n > width {
					t.Errorf("width %d: %q has %d cells", width, line, n)
				}
			}
			if all := strings.Join(lines, "\n"); d.Title == "Many" && strings.Count(all, "label") != 6*40-15 {
				t.Errorf("width %d: got %d labels, want 225", width, strings.Count(all, "label"))
			}
		}
	}
}

func TestChartIsNotDrawnAfterItsContext(t *testing.T) {
	d := read(t, "xychart\n  bar [1, 2]\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}

func TestOneChartIsDrawnTheSameByManyAtOnce(t *testing.T) {
	d := read(t, "xychart\n  title Orders\n  x-axis [Mon, Tue, Wed]\n  bar North [3, 5, 2]\n  line Target [4, 4 \"higher\", 5]\n")
	const drawings = 8
	var drawn [drawings]string
	var wait sync.WaitGroup
	for i := range drawings {
		wait.Go(func() {
			image, err := svg.Render(t.Context(), d, svg.Options{})
			if err != nil {
				t.Error(err)
			}
			drawn[i] = string(image.Data)
		})
	}
	wait.Wait()
	for i, got := range drawn[1:] {
		if got != drawn[0] {
			t.Errorf("drawing %d differs from the first", i+2)
		}
	}
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func TestTextsOfAChartStandApart(t *testing.T) {
	for name, text := range map[string]string{
		"number and label of a short bar": numbersShown + "xychart\n bar [1 \"low\", 100]",
		"in rows":                         numbersShown + "xychart horizontal\n bar [1 \"low\", 100]",
		"below the axis":                  numbersShown + "xychart\n bar [-1 \"low\", -100, 3]",
		"long labels side by side":        "xychart\n line [" + strings.Repeat("50 \"New office in Lisbon\", ", 11) + "50]",
		"label at the first place":        "xychart\n line [0 \"New office in Lisbon\", 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110]",
		"numbers of both axes":            "xychart\n x-axis 1700000000 --> 1700003600\n line [" + strings.Repeat("5, ", 59) + "7]",
		"labels of many plots":            "xychart\n" + strings.Repeat(" line [5 \"same\", 5]\n", 6),
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, read(t, text))
			for i, x := range s.Texts {
				for _, y := range s.Texts[i+1:] {
					if overlap(x.Rect, y.Rect) {
						t.Errorf("%q at %v covers %q at %v", x.Lines, x.Rect, y.Lines, y.Rect)
					}
				}
			}
		})
	}
}

func TestTextsAndLinesLeaveEachOtherReadable(t *testing.T) {
	for name, text := range map[string]string{
		"dot of another line":    "xychart\n y-axis 0 --> 100\n line [50 \"New office\"]\n line [54]",
		"dots on both sides":     "xychart\n y-axis 0 --> 100\n line [50, 50 \"New office\", 50]\n line [54, 54, 54]\n line [46, 46, 46]",
		"label at the zero line": numbersShown + "xychart\n bar [-1, 100]\n line [10 \"x\", 3 \"goal\"]\n bar [-2 \"low\", 4]\n line [-3 \"a\", -4 \"b\"]",
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, read(t, text))
			for _, x := range s.Texts {
				for _, b := range s.Boxes {
					if b.Shape == diagram.StartDot && overlap(x.Rect, b.Rect) {
						t.Errorf("%q at %v covers the dot %s at %v", x.Lines, x.Rect, b.ID, b.Rect)
					}
				}
			}
			linesOfAxesStandClear(t, s)
		})
	}
}

func TestAxisWithoutARangeHoldsAllValues(t *testing.T) {
	for _, values := range []string{"0.1, 0.30000000000000004", "1, 2.000000001", "1000000.0015, 1000000.0045"} {
		t.Run(values, func(t *testing.T) {
			nodes := image(t, read(t, "xychart\n line ["+values+"]")).Nodes()
			for _, id := range []string{"1:1", "1:2"} {
				if _, drawn := nodes[id]; !drawn {
					t.Errorf("value %s has no dot", id)
				}
			}
		})
	}
}

func TestEveryTextBelongsToADrawnElement(t *testing.T) {
	s := image(t, read(t, numbersShown+"xychart\n y-axis 10 --> 20\n bar [5, 15]\n line [30 \"one\"]"))
	known := s.Nodes()
	for _, l := range s.Lines {
		known[l.ID] = diagram.Rect{}
	}
	for _, x := range s.Texts {
		if _, drawn := known[x.Owner]; x.Owner != "" && !drawn {
			t.Errorf("%q belongs to %q, which is not drawn", x.Lines, x.Owner)
		}
	}
}

func TestNumberMovesOutOfTheWayOfTheAxisInRows(t *testing.T) {
	text := "xychart horizontal\n"
	for i := range 11 {
		text += " line \"Team " + strconv.Itoa(i) + "\" [1" + strings.Repeat(", 3", 11) + "]\n"
	}
	s := image(t, read(t, text))
	for i, x := range s.Texts {
		for _, y := range s.Texts[i+1:] {
			if overlap(x.Rect, y.Rect) {
				t.Errorf("%q at %v covers %q at %v", x.Lines, x.Rect, y.Lines, y.Rect)
			}
		}
	}
}

func TestSmallNegativeBarLeadsDown(t *testing.T) {
	nodes := image(t, read(t, "xychart\n bar [-0.001, 100]\n bar [-20]")).Nodes()
	if zero := nodes["2:1"].Y; nodes["1:1"].Y < zero {
		t.Errorf("the bar of -0.001 is at %v, above zero at %d", nodes["1:1"], zero)
	}
}

func TestNumbersAreWrittenPlainly(t *testing.T) {
	if row := rows(t, read(t, "xychart\n bar [-0, 1]"), terminal.Options{})[0]; strings.Contains(row, "-0") {
		t.Errorf("got %q, want 0 without a sign", row)
	}
	for _, x := range image(t, read(t, "xychart\n line [1, 5, 9]")).Texts {
		if slices.Equal(x.Lines, []string{"1.0"}) {
			t.Error("the first place is 1.0, want 1")
		}
	}
}

func TestAccessibleTextKeepsItsCommentSign(t *testing.T) {
	for text, want := range map[string]diagram.Accessible{
		"xychart\n accTitle: 50%% done\n bar [1]":                          {Title: "50%% done"},
		"xychart\n accDescr: 50%% done\n bar [1]":                          {Description: "50%% done"},
		"xychart\n title A; accDescr { 5%% x }\n bar [1]\n %% }\n bar [2]": {Description: "5%% x"},
	} {
		if got := read(t, text); got.Accessible != want {
			t.Errorf("%q: got %+v, want %+v", text, got.Accessible, want)
		}
	}
}

func TestSettingsThatHideNothingAreAccepted(t *testing.T) {
	for _, c := range []string{"showTitle: true", "showLegend: true", "xAxis:\n      showLabel: true", "yAxis:\n      showTitle: true"} {
		read(t, "---\nconfig:\n  xyChart:\n    "+c+"\n---\nxychart\n bar [1]")
	}
}

func TestLaterTitleOfAnAxisKeepsItsPlaces(t *testing.T) {
	got := read(t, "xychart\n x-axis Old [jan, feb]\n x-axis Month\n y-axis Old 0 --> 10\n y-axis Users\n bar [1, 2]")
	want := read(t, "xychart\n x-axis Month [jan, feb]\n y-axis Users 0 --> 10\n bar [1, 2]")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLaterPlacesOfAnAxisReplaceTheEarlier(t *testing.T) {
	got := read(t, "xychart\n x-axis 1 --> 3\n x-axis [jan, feb]\n x-axis [mar, apr]\n bar [1, 2]")
	want := read(t, "xychart\n x-axis [mar, apr]\n bar [1, 2]")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestTerminalKeepsTheEndsOfARange(t *testing.T) {
	for _, ends := range [][2]string{{"1000000", "9999999"}, {"1.25", "10"}, {"0", "9.99"}} {
		text := strings.Join(rows(t, read(t, "xychart\n x-axis "+ends[0]+" --> "+ends[1]+"\n bar [7, 8]"), terminal.Options{}), "\n")
		for _, end := range ends {
			if !strings.Contains(text, end) {
				t.Errorf("%s is not in\n%s", end, text)
			}
		}
	}
}

func TestArrangingStopsWithItsContext(t *testing.T) {
	d := xychart.Diagram{Values: xychart.ValuesShown}
	for _, kind := range []xychart.Kind{xychart.Bar, xychart.Line} {
		for range 300 {
			d.Plots = append(d.Plots, xychart.Plot{Kind: kind, Name: "name", Points: []xychart.Point{{Value: 5, Label: "label"}}})
		}
	}
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	m := outline.Medium(face)
	measure := m.Measure
	m.Measure = func(text string, role diagram.TextRole) diagram.Size {
		cancel()
		return measure(text, role)
	}
	if _, err := d.Arrange(ctx, m, diagram.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}

func TestKeywordsEndWithoutASpace(t *testing.T) {
	want := read(t, "xychart horizontal\n title \"T\"\n x-axis [jan]\n bar [1]")
	for _, text := range []string{
		"xychart horizontal; title\"T\"; x-axis[jan]; bar[1]",
		"xychart HORIZONTAL\n Title \"T\"\n X-Axis [jan]\n BAR [1]",
	} {
		if got := read(t, text); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
}
