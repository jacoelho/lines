package pie_test

import (
	"errors"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/pie"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const pets = "pie title Pets adopted by volunteers\n  \"Dogs\" : 386\n  \"Cats\" : 85\n  \"Rats\" : 15\n"

func read(t *testing.T, text string) pie.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(pie.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a pie chart", d.Diagram)
	}
	return drawn
}

func rows(t *testing.T, d pie.Diagram, o terminal.Options) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, o)
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func TestTextBecomesSlices(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want pie.Diagram
	}{
		"title in the first line": {pets, pie.Diagram{
			Title: "Pets adopted by volunteers", Slices: []pie.Slice{{Label: "Dogs", Value: 386}, {Label: "Cats", Value: 85}, {Label: "Rats", Value: 15}},
		}},
		"values and a title below": {"pie showData\n  title Two; parts\n\n  'A' : 0\n  \"B#quot;\":2.50\n", pie.Diagram{
			Title: "Two; parts", Values: pie.ValuesShown, Slices: []pie.Slice{{Label: "A"}, {Label: "B\"", Value: 2.5}},
		}},
		"both in the first line": {"pie showData title T\n  \"A\" : 1\n", pie.Diagram{
			Title: "T", Values: pie.ValuesShown, Slices: []pie.Slice{{Label: "A", Value: 1}},
		}},
		"slice in the first line":   {"pie \"A\" : 01.5\n", pie.Diagram{Slices: []pie.Slice{{Label: "A", Value: 1.5}}}},
		"comments after the text":   {"pie title T %% a\n  \"A %% b\" : 1 %% c\n", pie.Diagram{Title: "T", Slices: []pie.Slice{{Label: "A %% b", Value: 1}}}},
		"comments after the header": {"pie showData %% a\n  'A' : 1\n", pie.Diagram{Values: pie.ValuesShown, Slices: []pie.Slice{{Label: "A", Value: 1}}}},
		"escaped tab":               {`pie "a\tb" : 1`, pie.Diagram{Slices: []pie.Slice{{Label: "a b", Value: 1}}}},
		"escapes in both quotes":    {`pie 'it\'s' : 1` + "\n" + `"a\"b\\c\nd" : 2`, pie.Diagram{Slices: []pie.Slice{{Label: "it's", Value: 1}, {Label: "a\"b\\c\nd", Value: 2}}}},
		"empty title":               {"---\ntitle: Front\n---\npie\n  title\n  \"A\" : 1\n", pie.Diagram{Title: "Front", Slices: []pie.Slice{{Label: "A", Value: 1}}}},
		"last highlight wins": {"---\nconfig:\n  pie:\n    highlightSlice: C\n---\n%%{init: {'pie': {'highlightSlice': 'B#35;'}}}%%\npie\n  \"A\" : 1\n  \"B#35;\" : 1\n", pie.Diagram{
			Slices: []pie.Slice{{Label: "A", Value: 1}, {Label: "B#", Value: 1, Emphasis: pie.Highlighted}},
		}},
		"highlight without a name": {"---\nconfig:\n  pie:\n    highlightSlice: null\n---\npie\n  \"A\" : 1\n", pie.Diagram{
			Slices: []pie.Slice{{Label: "A", Value: 1}},
		}},
		"highlighted slice": {"---\nconfig:\n  pie:\n    highlightSlice: B\n    textPosition: 0.5\n---\npie\n  \"A\" : 1\n  \"B\" : 1\n", pie.Diagram{
			Slices: []pie.Slice{{Label: "A", Value: 1}, {Label: "B", Value: 1, Emphasis: pie.Highlighted}},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			got := read(t, c.text)
			if got.Title != c.want.Title || got.Values != c.want.Values || !slices.Equal(got.Slices, c.want.Slices) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAccessibleTitleKeepsItsCommentSign(t *testing.T) {
	got, err := mermaid.Parse("pie showData%% note\n  accTitle: 50%% done\n  \"a\" : 1 %% note\n", mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := pie.Diagram{Values: pie.ValuesShown, Accessible: diagram.Accessible{Title: "50%% done"}, Slices: []pie.Slice{{Label: "a", Value: 1}}}
	if !reflect.DeepEqual(got.Diagram, want) {
		t.Errorf("got %+v, want %+v", got.Diagram, want)
	}
}

func TestRefusedPieNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"negative value":           {"pie\n  \"A\" : -1\n", 2, 9, mermaid.Syntax},
		"no quotes":                {"pie\n  A : 1\n", 2, 3, mermaid.Syntax},
		"no colon":                 {"pie\n  \"A\" 1\n", 2, 7, mermaid.Syntax},
		"point without a digit":    {"pie\n  \"A\" : .5\n", 2, 9, mermaid.Syntax},
		"leading zeros":            {"pie\n  \"A\" : 007\n", 2, 10, mermaid.Syntax},
		"exponent":                 {"pie\n  \"A\" : 1e3\n", 2, 10, mermaid.Syntax},
		"value above the most":     {"pie\n  \"A\" : 1000000000000001\n", 2, 9, mermaid.Unsupported},
		"label twice":              {"pie\n  \"A\" : 1\n  \"A\" : 2\n", 3, 3, mermaid.Syntax},
		"no slices":                {"pie\n", 1, 1, mermaid.Syntax},
		"only zero":                {"pie\n  \"A\" : 0\n", 1, 1, mermaid.Syntax},
		"unknown highlight":        {"---\nconfig:\n  pie:\n    highlightSlice: C\n---\npie\n  \"A\" : 1\n", 4, 5, mermaid.Syntax},
		"setting after the header": {"pie %%{init: {'pie': {'highlightSlice': 'A'}}}%%\n  \"A\" : 1\n", 1, 5, mermaid.Unsupported},
		"setting after a title":    {"pie\n  title T %%{init: {}}%%\n  \"A\" : 1\n", 2, 11, mermaid.Unsupported},
		"setting after a slice":    {"pie\n  \"A\" : 1 %%{init: {\n  'theme': 'dark'}}%%\n", 2, 11, mermaid.Unsupported},
		"Markdown in a name":       {"pie\n  \"`**A**`\" : 1\n", 2, 3, mermaid.Unsupported},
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

func TestInvalidPieIsRefused(t *testing.T) {
	one := func(value float64) pie.Diagram { return pie.Diagram{Slices: []pie.Slice{{Label: "A", Value: value}}} }
	for name, d := range map[string]pie.Diagram{
		"empty": {}, "zero": one(0), "negative": one(-1), "not a number": one(math.NaN()), "infinite": one(math.Inf(1)), "too large": one(2e15),
		"no label":         {Slices: []pie.Slice{{Value: 1}}},
		"label twice":      {Slices: []pie.Slice{{Label: "A", Value: 1}, {Label: "A", Value: 1}}},
		"unknown emphasis": {Slices: []pie.Slice{{Label: "A", Value: 1, Emphasis: 9}}},
		"unknown values":   {Values: 9, Slices: []pie.Slice{{Label: "A", Value: 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
	many := pie.Diagram{Slices: make([]pie.Slice, 5_001)}
	_, err := svg.Render(t.Context(), many, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements || limit.Got != 5_001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
}

func TestSharesAreInEveryDrawing(t *testing.T) {
	image, err := svg.Render(t.Context(), read(t, pets), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cells := strings.Join(rows(t, read(t, pets), terminal.Options{}), "\n")
	for _, want := range []string{"Pets adopted by volunteers", "Dogs", "Cats", "Rats", "79%", "17%", "3%"} {
		if !strings.Contains(string(image.Data), ">"+want+"<") {
			t.Errorf("SVG has no %q", want)
		}
		if !strings.Contains(cells, want) {
			t.Errorf("the terminal has no %q in\n%s", want, cells)
		}
	}
	if strings.Contains(cells, "386") {
		t.Errorf("a value is drawn without showData in\n%s", cells)
	}
	shown := read(t, "pie showData\n  \"A\" : 42.96\n  \"B\" : 5\n")
	if cells := strings.Join(rows(t, shown, terminal.Options{}), "\n"); !strings.Contains(cells, "42.96") {
		t.Errorf("a value is missing with showData in\n%s", cells)
	}
}

func TestBarsAreAsLongAsTheShares(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "a", Value: 25}, {Label: "b", Value: 75}, {Label: "c", Value: 0.001}, {Label: "d"}}}
	for _, width := range []int{0, 20, 40, 200} {
		var bars []int
		for _, line := range rows(t, d, terminal.Options{Width: width}) {
			bars = append(bars, strings.Count(line, "█"))
			if width > 0 && len([]rune(line)) > width {
				t.Errorf("width %d: line %q has %d cells", width, line, len([]rune(line)))
			}
		}
		if len(bars) != 4 || bars[1] < 10 || max(bars[1]-3*bars[0], 3*bars[0]-bars[1]) > 2 || bars[2] != 1 || bars[3] != 0 {
			t.Errorf("width %d: got bars of %v cells, want 1 to 3, then 1 and 0", width, bars)
		}
	}
}

func TestSlicesStartAtTheTopAndGoClockwise(t *testing.T) {
	blue, orange := diagram.RGB(0, 0, 255), diagram.RGB(255, 128, 0)
	d := pie.Diagram{Slices: []pie.Slice{{Label: "A", Value: 25}, {Label: "B", Value: 75}}}
	drawn, err := png.Draw(t.Context(), diagram.Themed{Diagram: d, Theme: diagram.Theme{Series: [diagram.SeriesColors]diagram.Color{blue, orange}}}, png.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	covered := func(c diagram.Color) (cells, left, right, top, bottom int) {
		r, g, b, _ := c.RGB()
		left, top = math.MaxInt, math.MaxInt
		size := drawn.Image.Bounds()
		for y := range size.Dy() {
			for x := range size.Dx() * 2 / 3 {
				if p := drawn.Image.RGBAAt(x, y); p.R == r && p.G == g && p.B == b {
					cells++
					left, right, top, bottom = min(left, x), max(right, x), min(top, y), max(bottom, y)
				}
			}
		}
		return cells, left, right, top, bottom
	}
	small, l, r, top, bottom := covered(blue)
	large, L, R, Top, Bottom := covered(orange)
	if ratio := float64(large) / float64(small); ratio < 2.9 || ratio > 3.2 {
		t.Errorf("the areas have the ratio %.2f, want 3", ratio)
	}
	if l < (L+R)/2 || bottom > (Top+Bottom)/2+1 || r < R-3 || top > Top+3 {
		t.Errorf("the first slice covers x %d to %d and y %d to %d, want the upper right quarter of x %d to %d and y %d to %d", l, r, top, bottom, L, R, Top, Bottom)
	}
}

func TestSmallShareIsNotDrawnAsNothing(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "a", Value: 999}, {Label: "b", Value: 1}, {Label: "c"}}}
	lines := rows(t, d, terminal.Options{})
	if !strings.HasSuffix(lines[1], "<1%") || !strings.HasSuffix(lines[2], " 0%") {
		t.Errorf("got %q, want <1%% for b and 0%% for c", lines)
	}
}

func TestNoLaterSliceHasTheColourOfAnEarlierOne(t *testing.T) {
	fill := regexp.MustCompile(`<path d="[^"]*" fill="([^"]*)"`)
	for n := 2; n <= 18; n++ {
		var d pie.Diagram
		for i := range n {
			d.Slices = append(d.Slices, pie.Slice{Label: strconv.Itoa(i), Value: 1})
		}
		image, err := svg.Render(t.Context(), d, svg.Options{})
		if err != nil {
			t.Fatal(err)
		}
		fills := fill.FindAllStringSubmatch(string(image.Data), -1)
		if len(fills) != n {
			t.Fatalf("got %d slices, want %d", len(fills), n)
		}
		first := map[string]int{}
		for i, f := range fills {
			if j, used := first[f[1]]; used && j < 8 {
				t.Errorf("of %d slices, %d has the colour %s of %d", n, i, f[1], j)
			} else if !used {
				first[f[1]] = i
			}
		}
		if len(first) != min(n, 9) {
			t.Errorf("%d slices have %d colours, want %d", n, len(first), min(n, 9))
		}
	}
}

func TestSliceWithoutAValueHasNoMark(t *testing.T) {
	image, err := svg.Render(t.Context(), read(t, "pie\n  \"A\" : 3\n  \"B\" : 2\n  \"None\" : 0\n"), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if drawn := string(image.Data); strings.Count(drawn, `fill="var(--lines-series-2`) != 2 || strings.Contains(drawn, "series-3") || !strings.Contains(drawn, ">0%<") {
		t.Error("want the colour of B in the circle and the table, and only the share 0% for the slice without a value")
	}
}

func TestLabelsAroundTheCircleStopAtOneSize(t *testing.T) {
	d := pie.Diagram{}
	values := []float64{2000}
	for i := range 31 {
		values = append(values, float64(80-i))
	}
	for i, value := range values {
		d.Slices = append(d.Slices, pie.Slice{Label: "service number " + strconv.Itoa(i), Value: value})
	}
	scene, err := d.Arrange(t.Context(), units, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	beside := map[string]bool{}
	for _, text := range scene.Texts {
		if written := strings.Join(text.Lines, " "); text.Role == diagram.LabelText && strings.HasSuffix(written, "%") {
			beside[text.Owner] = true
		}
	}
	last := -1
	for i, slice := range d.Slices {
		if beside[slice.Label] {
			if i != last+1 {
				t.Errorf("slice %d has a label beside the circle, but slice %d, which is larger, has none", i, last+1)
			}
			last = i
		}
	}
	if last < 1 || last == len(values)-1 {
		t.Errorf("the slices up to %d have a label, want some but not all", last)
	}
}

func TestOneSliceIsAWholeCircle(t *testing.T) {
	image, err := svg.Render(t.Context(), read(t, "pie\n  \"All\" : 3\n  \"None\" : 0\n"), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	paths := regexp.MustCompile(`<path d="([^"]*)"`).FindAllStringSubmatch(string(image.Data), -1)
	if len(paths) != 1 || strings.Contains(paths[0][1], "L") || strings.Count(paths[0][1], "C") != 4 {
		t.Errorf("got outlines %v, want one circle", paths)
	}
}

func TestEverySliceIsInsideTheDrawing(t *testing.T) {
	d := pie.Diagram{Title: "Many", Values: pie.ValuesShown}
	for i := range 60 {
		s := pie.Slice{Label: "slice " + strconv.Itoa(i), Value: float64(i%7) * 1e14}
		if i%5 == 0 {
			s.Emphasis = pie.Highlighted
		}
		d.Slices = append(d.Slices, s)
	}
	for _, o := range []terminal.Options{{}, {Width: 10}, {Width: 30, Characters: terminal.ASCII, Coloring: terminal.Colored}} {
		if lines := rows(t, d, o); len(lines) < 61 {
			t.Errorf("got %d lines, want at least 61", len(lines))
		}
	}
	image, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`[MLC ](-?[0-9.]+) (-?[0-9.]+)`).FindAllStringSubmatch(string(image.Data), -1) {
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		if x < 0 || y < 0 || x > float64(image.Size.Width) || y > float64(image.Size.Height) {
			t.Fatalf("point %s %s is outside %v", m[1], m[2], image.Size)
		}
	}
	for i := range 60 {
		if !strings.Contains(string(image.Data), ">slice "+strconv.Itoa(i)+"<") {
			t.Errorf("SVG has no slice %d", i)
		}
	}
}

func TestLabelsAroundTheCircleStandApart(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "Large", Value: 900}}}
	for i := range 11 {
		d.Slices = append(d.Slices, pie.Slice{Label: "small slice " + strconv.Itoa(i), Value: float64(120 - 10*i)})
	}
	image, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn := string(image.Data)
	if strings.Count(drawn, ">54%<") != 2 || !strings.Contains(drawn, ">Large<") {
		t.Error("want the largest share in the circle and beside its name in the table")
	}
	type place struct{ x, y float64 }
	var labels []place
	for _, m := range regexp.MustCompile(`<text x="([0-9.]+)" y="([0-9.]+)"[^>]*>small slice`).FindAllStringSubmatch(drawn, -1) {
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		for _, o := range labels {
			if math.Abs(o.x-x) < 60 && math.Abs(o.y-y) < 14 {
				t.Errorf("the labels at %v and %v overlap", o, place{x, y})
			}
		}
		labels = append(labels, place{x, y})
	}
	if len(labels) <= 11 {
		t.Errorf("got %d names of small slices, want the 11 in the table and some beside the circle", len(labels))
	}
}

func TestTextsHaveTheColoursForTheBackgroundAndSlices(t *testing.T) {
	ink, muted := diagram.RGB(0xee, 0xee, 0xee), diagram.RGB(0xaa, 0xaa, 0xaa)
	theme := diagram.Theme{Background: diagram.RGB(0, 0, 0), Text: ink, MutedText: muted}
	d := pie.Diagram{Title: "All", Values: pie.ValuesShown}
	for i := range diagram.SeriesColors {
		theme.Series[i] = diagram.RGB(uint8(30*i), uint8(30*i), uint8(30*i))
		d.Slices = append(d.Slices, pie.Slice{Label: "slice " + strconv.Itoa(i), Value: float64(7 + i)})
	}
	image, err := svg.Render(t.Context(), diagram.Themed{Diagram: d, Theme: theme}, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	texts := regexp.MustCompile(`<text [^>]*fill="([^"]*)"[^>]*>([^<]*)`).FindAllStringSubmatch(string(image.Data), -1)
	if want := 1 + 4*diagram.SeriesColors; len(texts) != want {
		t.Fatalf("got %d texts, want %d", len(texts), want)
	}
	inside := 0
	for _, text := range texts {
		if share, err := strconv.Atoi(strings.TrimSuffix(text[2], "%")); err == nil && strings.HasSuffix(text[2], "%") && !strings.Contains(text[1], "#aaaaaa") {
			light := strings.Contains(text[1], "#eeeeee")
			dark := strings.Contains(text[1], "#000000") || strings.Contains(text[1], "#1c2333")
			if share < 11 && !light || share >= 11 && !dark {
				t.Errorf("%s has unreadable percentage ink %s", text[2], text[1])
			}
			inside++
		} else if !strings.Contains(text[1], "#eeeeee") && !strings.Contains(text[1], "#aaaaaa") {
			t.Errorf("%q has the colour %s, want one of the theme", text[2], text[1])
		}
	}
	if inside != diagram.SeriesColors {
		t.Errorf("got %d labels on slices, want %d", inside, diagram.SeriesColors)
	}
}

func TestPercentagesFitTheirSlicesAndLongSharedColourLabelsStayOutside(t *testing.T) {
	d := pie.Diagram{}
	for i := range 10 {
		d.Slices = append(d.Slices, pie.Slice{Label: "customer support team " + strconv.Itoa(i), Value: 1})
	}
	scene, err := d.Arrange(t.Context(), units, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	centre := scene.Areas[0].Start
	inside, outside := 0, 0
	for _, text := range scene.Texts {
		r := text.Rect
		if r.X < 0 || r.Y < 0 || r.X+r.Width > scene.Size.Width || r.Y+r.Height > scene.Size.Height {
			t.Errorf("the text %q at %v is outside the drawing", text.Lines, r)
		}
		if text.Role != diagram.LabelText || !strings.HasSuffix(text.Lines[len(text.Lines)-1], "10%") {
			continue
		}
		if text.Lines[0] == "10%" {
			for _, x := range []int{r.X, r.X + r.Width} {
				for _, y := range []int{r.Y, r.Y + r.Height} {
					dx, dy := float64(x-centre.X), float64(y-centre.Y)
					turn := math.Mod(math.Atan2(dx, -dy)/(2*math.Pi)+1, 1)
					if math.Hypot(dx, dy) >= 140 || text.Owner != d.Slices[int(turn*10)].Label {
						t.Errorf("corner %d,%d outside slice %s", x, y, text.Owner)
					}
				}
			}
			inside++
			continue
		}
		outside++
		x := centre.X - max(r.X, min(centre.X, r.X+r.Width))
		y := centre.Y - max(r.Y, min(centre.Y, r.Y+r.Height))
		if distance := math.Hypot(float64(x), float64(y)); distance < 140 {
			t.Errorf("the text %q is %.1f from the centre of a circle with the radius 140", text.Lines, distance)
		}
	}
	if inside != 8 || outside != 2 {
		t.Errorf("got %d inside and %d outside, want 8 percentages inside and 2 named labels outside", inside, outside)
	}
}

var units = diagram.Medium{
	Measure: func(text string, _ diagram.TextRole) diagram.Size {
		return diagram.Size{Width: 8 * len(text), Height: 20}
	},
	Gap: diagram.Size{Width: 60, Height: 60}, Padding: diagram.Size{Width: 20, Height: 12},
	MarkerSize: func(diagram.Marker) diagram.Size { return diagram.Size{Width: 12, Height: 12} },
}

func TestThinSliceIsVisible(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "a", Value: 500}, {Label: "b", Value: 0.1}, {Label: "c", Value: 499.9}}}
	red := diagram.RGB(0xff, 0, 0)
	drawn, err := png.Draw(t.Context(), diagram.Themed{Diagram: d, Theme: diagram.Theme{Series: [diagram.SeriesColors]diagram.Color{1: red}}}, png.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	square, found := drawn.Nodes["b"], 0
	for y := range drawn.Image.Rect.Dy() {
		for x := range square.Min.X {
			if c := drawn.Image.RGBAAt(x, y); c.R > 0xf0 && c.G < 0x40 && c.B < 0x40 {
				found++
			}
		}
	}
	if found < 100 {
		t.Errorf("got %d pixels in the colour of the thin slice, want at least one for each unit of most of the radius", found)
	}
}

func TestNamesStayOnOneLineWhenTheDrawingFits(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "Waiting for a build to finish", Value: 3}, {Label: "Review", Value: 5}}}
	if lines := rows(t, d, terminal.Options{Width: 80}); len(lines) != 2 {
		t.Errorf("got %q, want one row for each slice", lines)
	}
	lines := rows(t, d, terminal.Options{Width: 30})
	if len(lines) < 3 {
		t.Errorf("got %q, want a name on several lines", lines)
	}
}

func TestRowsFitTheWidthWhenShorterNamesAllowIt(t *testing.T) {
	for name, c := range map[string]struct {
		diagram pie.Diagram
		width   int
	}{
		"whole numbers": {pie.Diagram{Values: pie.ValuesShown, Slices: []pie.Slice{{Label: "alpha beta", Value: 300}, {Label: "Review", Value: 55}}}, 30},
		"long numbers":  {pie.Diagram{Values: pie.ValuesShown, Slices: []pie.Slice{{Label: "Key features", Value: 1234567.25}, {Label: "Other", Value: 1234567.25}}}, 37},
	} {
		for _, line := range rows(t, c.diagram, terminal.Options{Width: c.width}) {
			if got := utf8.RuneCountInString(line); got > c.width {
				t.Errorf("%s: %q takes %d cells, want at most %d", name, line, got, c.width)
			}
		}
	}
}

func TestLabelsStandOutsideAHighlightedNeighbour(t *testing.T) {
	const radius, shift = 140, 12
	d := pie.Diagram{}
	for i, value := range []float64{17, 11, 16, 19, 3, 12, 30, 4, 14, 15} {
		d.Slices = append(d.Slices, pie.Slice{Label: "customer team " + strconv.Itoa(i), Value: value})
	}
	d.Slices[5].Emphasis = pie.Highlighted
	scene, err := d.Arrange(t.Context(), units, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	centre, labels := scene.Areas[0].Start, 0
	for _, text := range scene.Texts {
		if written := strings.Join(text.Lines, " "); !strings.HasPrefix(written, "customer team") || !strings.HasSuffix(written, "%") {
			continue
		}
		labels++
		r := text.Rect
		x := centre.X - max(r.X, min(centre.X, r.X+r.Width))
		y := centre.Y - max(r.Y, min(centre.Y, r.Y+r.Height))
		if distance := math.Hypot(float64(x), float64(y)); distance < radius+shift {
			t.Errorf("the text %q is %.1f from the centre, inside the reach of the highlighted slice", text.Lines, distance)
		}
	}
	if labels == 0 {
		t.Error("no label stands around the circle")
	}
}

func TestSliceOfOnePercentHasALabelAtEveryPlace(t *testing.T) {
	for before := range 99 {
		d := pie.Diagram{Slices: []pie.Slice{{Label: "a", Value: float64(before)}, {Label: "b", Value: 1}, {Label: "c", Value: float64(99 - before)}}}
		scene, err := d.Arrange(t.Context(), units, diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		shares := 0
		for _, text := range scene.Texts {
			if text.Owner == "b" && text.Lines[0] == "1%" {
				shares++
			}
		}
		if shares != 2 {
			t.Errorf("after %d%% the slice has its share %d times, want beside the circle and in the table", before, shares)
		}
	}
}

func TestLinesOfAHighlightedNameStartTogether(t *testing.T) {
	d := pie.Diagram{Slices: []pie.Slice{{Label: "A long first line\nend", Value: 1, Emphasis: pie.Highlighted}, {Label: "B", Value: 1}}}
	image, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	places := regexp.MustCompile(`<text x="([0-9.]+)"[^>]*>(?:A long first line|end)<`).FindAllStringSubmatch(string(image.Data), -1)
	if len(places) != 2 {
		t.Fatalf("got %d lines, want 2", len(places))
	}
	first, _ := strconv.ParseFloat(places[0][1], 64)
	second, _ := strconv.ParseFloat(places[1][1], 64)
	if math.Abs(first-second) >= 1 {
		t.Errorf("the lines start at %v and %v, want one start", first, second)
	}
}

func TestDefaultSlicePercentagesShareReadableWhiteInk(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range [][]float64{{60, 30, 10}, {1, 1, 1, 1, 1, 1, 1, 1, 1}} {
		var d pie.Diagram
		for i, v := range values {
			d.Slices = append(d.Slices, pie.Slice{Label: strconv.Itoa(i), Value: v})
		}
		s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := outline.ReviewContrast(s); got.Below != 0 {
			t.Errorf("unreadable labels %+v", got)
		}
		pic := outline.Draw(s, face)
		count := 0
		for _, e := range pic.Elements {
			for _, text := range e.Texts {
				if strings.Contains(text.Text, "%") && text.Paint.Color(pic.Colors) == diagram.RGB(255, 255, 255) {
					count++
				}
			}
		}
		if count != len(values) {
			t.Errorf("got %d white percentages for %d slices", count, len(values))
		}
	}
}
