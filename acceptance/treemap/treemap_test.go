package treemap_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/treemap"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const products = `treemap
"Products"
    "Electronics"
        "Phones": 50
        "Computers": 30
        "Accessories": 20
    "Clothing"
        "Men's": 40
        "Women's": 40
`

func read(t *testing.T, text string) treemap.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(treemap.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a treemap", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d treemap.Diagram) diagram.Scene {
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

func rows(t *testing.T, d diagram.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func words(s diagram.Scene) []string {
	var all []string
	for _, x := range s.Texts {
		all = append(all, x.Lines...)
	}
	return all
}

func area(r diagram.Rect) int { return r.Width * r.Height }

// near allows for the gaps between tiles.
func near(a, b int) bool { return math.Abs(float64(a-b)) <= 0.1*float64(max(a, b)) }

func holds(outer, inner diagram.Rect) bool {
	return outer.X <= inner.X && inner.X+inner.Width <= outer.X+outer.Width && outer.Y <= inner.Y && inner.Y+inner.Height <= outer.Y+outer.Height
}

func covers(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func leaf(label string, value float64) treemap.Node { return treemap.Node{Label: label, Value: value} }

func TestTextBecomesATreemap(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want treemap.Diagram
	}{
		"nested sections": {products, treemap.Diagram{Nodes: []treemap.Node{{Label: "Products", Children: []treemap.Node{
			{Label: "Electronics", Children: []treemap.Node{leaf("Phones", 50), leaf("Computers", 30), leaf("Accessories", 20)}},
			{Label: "Clothing", Children: []treemap.Node{leaf("Men's", 40), leaf("Women's", 40)}},
		}}}}},
		"a row belongs to the nearest section with less indentation": {"treemap\n\"A\"\n\t\t\"B\"\n\t\t\t\"b\": 1\n\t\"C\": 2\n\"D\": 3\n", treemap.Diagram{Nodes: []treemap.Node{
			{Label: "A", Children: []treemap.Node{{Label: "B", Children: []treemap.Node{leaf("b", 1)}}, leaf("C", 2)}}, leaf("D", 3),
		}}},
		"values and quotes": {"treemap-beta\n'A \"x\"', 1,000\n\"B\" : .5\n\"B\":2.\n", treemap.Diagram{Nodes: []treemap.Node{leaf(`A "x"`, 1000), leaf("B", 0.5), leaf("B", 2)}}},
		"comments":          {"treemap %% a\n%% b\n\"A %% x\": 1 %% c\n", treemap.Diagram{Nodes: []treemap.Node{leaf("A %% x", 1)}}},
		"title and descriptions": {"---\ntitle: Other\n---\ntreemap\ntitle Budget\naccTitle: Short\naccDescr: Long\n\"A\": 1\n", treemap.Diagram{
			Title: "Budget", Accessible: diagram.Accessible{Title: "Short", Description: "Long"}, Nodes: []treemap.Node{leaf("A", 1)},
		}},
		"settings": {"---\nconfig:\n  treemap:\n    showValues: false\n    valueFormat: \"$.2f\"\n    diagramPadding: 200\n---\ntreemap\n\"A\": 1\n", treemap.Diagram{
			Values: treemap.ValuesHidden, Format: treemap.Format{Prefix: "$", Plain: true, Decimals: treemap.Fixed(2)}, Nodes: []treemap.Node{leaf("A", 1)},
		}},
		"classes defined later add up": {"treemap\n\"S\":::a\n  \"A\": 1:::a\nclassDef a fill:#991b1b,color:#ffffff;\nclassDef a stroke:red,stroke-width:2px\n", treemap.Diagram{Nodes: []treemap.Node{{
			Label:    "S",
			Style:    diagram.Style{Fill: diagram.RGB(0x99, 0x1b, 0x1b), Text: diagram.RGB(255, 255, 255), Stroke: diagram.RGB(255, 0, 0), Weight: diagram.NormalWeight},
			Children: []treemap.Node{{Label: "A", Value: 1, Style: diagram.Style{Fill: diagram.RGB(0x99, 0x1b, 0x1b), Text: diagram.RGB(255, 255, 255), Stroke: diagram.RGB(255, 0, 0), Weight: diagram.NormalWeight}}},
		}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"no row":                 {"treemap\n\n", 1, 1, mermaid.Syntax},
		"text after the keyword": {"treemap \"A\": 1\n", 1, 9, mermaid.Syntax},
		"nothing above zero":     {"treemap\n\"A\": 0\n", 1, 1, mermaid.Syntax},
		"section without a leaf": {"treemap\n\"A\": 1\n\"B\"\n", 3, 1, mermaid.Syntax},
		"row inside a leaf":      {"treemap\n\"A\": 1\n  \"B\": 2\n", 3, 3, mermaid.Syntax},
		"name without quotes":    {"treemap\nLeaf: 3\n", 2, 1, mermaid.Syntax},
		"empty name":             {"treemap\n\"\": 3\n", 2, 1, mermaid.Syntax},
		"markdown":               {"treemap\n\"`A`\": 3\n", 2, 1, mermaid.Unsupported},
		"no value":               {"treemap\n\"A\":\n", 2, 5, mermaid.Syntax},
		"negative":               {"treemap\n\"A\": -1\n", 2, 6, mermaid.Syntax},
		"underscore":             {"treemap\n\"A\": 1_000\n", 2, 6, mermaid.Unsupported},
		"two points":             {"treemap\n\"A\": 1.2.3\n", 2, 6, mermaid.Unsupported},
		"too large":              {"treemap\n\"A\": 1000000000000001\n", 2, 6, mermaid.Unsupported},
		"text after the value":   {"treemap\n\"A\": 1 x\n", 2, 8, mermaid.Syntax},
		"class without a name":   {"treemap\n\"A\": 1:::\n", 2, 10, mermaid.Syntax},
		"unknown format":         {"---\nconfig:\n  treemap:\n    valueFormat: \".3s\"\n---\ntreemap\n\"A\": 1\n", 4, 5, mermaid.Unsupported},
		"unknown setting":        {"---\nconfig:\n  treemap:\n    color: red\n---\ntreemap\n\"A\": 1\n", 4, 5, mermaid.Unsupported},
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

func nested(levels int) []treemap.Node {
	nodes := []treemap.Node{leaf("leaf", 1)}
	for range levels - 1 {
		nodes = []treemap.Node{{Label: "section", Children: nodes}}
	}
	return nodes
}

func TestInvalidDiagramIsRefused(t *testing.T) {
	section := func(n treemap.Node) treemap.Diagram {
		return treemap.Diagram{Nodes: []treemap.Node{leaf("A", 1), {Label: "S", Children: []treemap.Node{n}}}}
	}
	for name, c := range map[string]struct {
		diagram treemap.Diagram
		id      string
	}{
		"empty":              {treemap.Diagram{}, ""},
		"zero":               {treemap.Diagram{Nodes: []treemap.Node{leaf("A", 0)}}, ""},
		"no label":           {section(leaf("", 1)), "2.1"},
		"negative":           {section(leaf("B", -1)), "2.1"},
		"not a number":       {section(leaf("B", math.NaN())), "2.1"},
		"infinite":           {section(leaf("B", math.Inf(1))), "2.1"},
		"value and children": {section(treemap.Node{Label: "B", Value: 1, Children: []treemap.Node{leaf("C", 1)}}), "2.1"},
		"unknown values":     {treemap.Diagram{Values: 9, Nodes: []treemap.Node{leaf("A", 1)}}, ""},
		"decimals":           {treemap.Diagram{Format: treemap.Format{Decimals: treemap.Fixed(10)}, Nodes: []treemap.Node{leaf("A", 1)}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.diagram, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestSizeIsLimited(t *testing.T) {
	text := func(levels int) string {
		written := "treemap\n"
		for i := range levels - 1 {
			written += strings.Repeat(" ", i) + "\"section\"\n"
		}
		return written + strings.Repeat(" ", levels) + "\"leaf\": 1\n"
	}
	if _, err := svg.Render(t.Context(), read(t, text(32)), svg.Options{}); err != nil {
		t.Errorf("got error %v for 32 levels", err)
	}
	_, parsed := mermaid.Parse(text(33), mermaid.Options{})
	_, drawn := svg.Render(t.Context(), treemap.Diagram{Nodes: nested(33)}, svg.Options{})
	for _, err := range []error{parsed, drawn} {
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Levels || limit.Got != 33 {
			t.Errorf("got error %v, want a *diagram.LimitError with 33 levels", err)
		}
	}
	_, err := svg.Render(t.Context(), treemap.Diagram{Nodes: make([]treemap.Node, 5001)}, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
}

func TestAreasMeasureValues(t *testing.T) {
	nodes := image(t, read(t, products)).Nodes()
	electronics, clothing := nodes["1.1"], nodes["1.2"]
	phones, computers, accessories, men, women := nodes["1.1.1"], nodes["1.1.2"], nodes["1.1.3"], nodes["1.2.1"], nodes["1.2.2"]
	if !near(80*area(electronics), 100*area(clothing)) {
		t.Errorf("got the sections %v and %v, want 100 and 80 parts", electronics, clothing)
	}
	if !near(30*area(phones), 50*area(computers)) || !near(20*area(computers), 30*area(accessories)) || !near(area(men), area(women)) {
		t.Errorf("got the tiles %v, %v, %v and %v, %v, want 50, 30 and 20 parts and two equal ones", phones, computers, accessories, men, women)
	}
	flat := image(t, read(t, "treemap\n\"A\": 6\n\"B\": 6\n\"C\": 4\n\"D\": 3\n\"E\": 2\n\"F\": 2\n\"G\": 1\n")).Nodes()
	for i, value := range []int{6, 6, 4, 3, 2, 2, 1} {
		id := fmt.Sprint(i + 1)
		if tile := flat[id]; !near(24*area(tile), value*960*600) {
			t.Errorf("the tile %s is %v, want %d of 24 parts of the whole", id, tile, value)
		} else if max(tile.Width, tile.Height) > 3*min(tile.Width, tile.Height) {
			t.Errorf("the tile %s is %v, want one that is not flat", id, tile)
		}
	}
}

func TestLargestNodeComesFirst(t *testing.T) {
	d := read(t, "treemap\n\"Category A\"\n  \"A1\": 10\n  \"A2\": 20\n\"Category B\"\n  \"B1\": 15\n  \"B2\": 25\n")
	nodes := image(t, d).Nodes()
	if nodes["2"].X >= nodes["1"].X {
		t.Errorf("Category B is at %v, want it left of Category A at %v", nodes["2"], nodes["1"])
	}
	var got []string
	for _, line := range rows(t, d, 0) {
		fields := strings.Fields(strings.ReplaceAll(line, "Category ", ""))
		got = append(got, fields[0]+" "+fields[len(fields)-1])
	}
	if want := []string{"B 40", "B2 25", "B1 15", "A 30", "A2 20", "A1 10"}; !slices.Equal(got, want) {
		t.Errorf("got the rows %q, want %q", got, want)
	}
}

func TestValuesFollowTheirFormat(t *testing.T) {
	const sums = "\"Budget\"\n  \"Operations\"\n    \"Salaries\": 700000\n    \"Equipment\": 300000\n  \"Share\": 0.35\n"
	for format, want := range map[string][]string{
		",":     {"1,000,000.35", "1,000,000", "700,000", "0.35"},
		"$0,0":  {"$1,000,000.35", "$700,000"},
		"$":     {"$1000000.35", "$700000"},
		".1f":   {"1000000.0", "700000.0"},
		".1%":   {"70000000.0%", "35.0%"},
		"$,.2f": {"$1,000,000.35", "$700,000.00", "$0.35"},
	} {
		t.Run(format, func(t *testing.T) {
			d := read(t, "---\nconfig:\n  treemap:\n    valueFormat: '"+format+"'\n---\ntreemap\n"+sums)
			shown, table := words(image(t, d)), strings.Fields(strings.Join(rows(t, d, 0), "\n"))
			for _, value := range want {
				if !slices.Contains(shown, value) || !slices.Contains(table, value) {
					t.Errorf("%q is missing in %q or %q", value, shown, table)
				}
			}
		})
	}
	hidden := read(t, "---\nconfig:\n  treemap:\n    showValues: false\n---\ntreemap\n\"A\": 17\n")
	if got := words(image(t, hidden)); !slices.Equal(got, []string{"A"}) {
		t.Errorf("got the texts %q, want only the name", got)
	}
	if got := strings.Join(rows(t, hidden, 0), "\n"); strings.Contains(got, "17") {
		t.Errorf("got\n%s\nwant no value", got)
	}
}

func TestTileWithoutRoomIsInTheKey(t *testing.T) {
	d := treemap.Diagram{Nodes: []treemap.Node{
		leaf("Large", 1000), leaf("Small tile with a long name", 6), leaf("Nothing", 0),
		{Label: "Small section", Children: []treemap.Node{leaf("Part", 1)}},
	}}
	s := image(t, d)
	texts := map[string]int{}
	for _, x := range s.Texts {
		texts[strings.Join(x.Lines, " ")]++
	}
	for _, name := range []string{"Large", "Small tile with a long name", "Nothing", "Small section", "Part"} {
		if texts[name] != 1 {
			t.Errorf("%q is drawn %d times, want once: %v", name, texts[name], texts)
		}
	}
	if texts["1"] < 2 {
		t.Errorf("got the texts %v, want the number 1 on the tile and in the key", texts)
	}
}

func many() treemap.Diagram {
	d := treemap.Diagram{Title: "Teams"}
	for i := range 12 {
		section := treemap.Node{Label: fmt.Sprintf("Department number %d of the company", i)}
		for k := range i + 1 {
			section.Children = append(section.Children, leaf(fmt.Sprintf("Team %d with a long name", k), float64((k*7+i)%13)))
		}
		d.Nodes = append(d.Nodes, section)
	}
	return d
}

func labels(nodes []treemap.Node) []string {
	var all []string
	for _, n := range nodes {
		all = append(append(all, n.Label), labels(n.Children)...)
	}
	return all
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]treemap.Diagram{
		"products": read(t, products),
		"many":     many(),
		"deep":     {Nodes: nested(32)},
		"one":      {Nodes: []treemap.Node{leaf("A", 1)}},
		"extremes": {Nodes: []treemap.Node{leaf("Tiny", 1e-300), leaf("Least", math.SmallestNonzeroFloat64), leaf(strings.Repeat("long name ", 90), 1e15), leaf(strings.Repeat("x", 300), 9e14)}},
		"tiny":     {Nodes: []treemap.Node{leaf("A", math.SmallestNonzeroFloat64), leaf("B", math.SmallestNonzeroFloat64)}},
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, d)
			whole := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}
			nodes := s.Nodes()
			for i, b := range s.Boxes {
				if !holds(whole, b.Rect) || b.Parent != "" && !holds(nodes[b.Parent], b.Rect) {
					t.Errorf("%s at %v is outside %v or %v", b.ID, b.Rect, s.Size, nodes[b.Parent])
				}
				for _, o := range s.Boxes[i+1:] {
					if covers(b.Rect, o.Rect) && !strings.HasPrefix(o.ID, b.ID+".") {
						t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
					}
				}
			}
			for i, x := range s.Texts {
				if !holds(whole, x.Rect) {
					t.Errorf("%q at %v is outside %v", x.Lines, x.Rect, s.Size)
				}
				for _, o := range s.Texts[i+1:] {
					if covers(x.Rect, o.Rect) {
						t.Errorf("%q covers %q", x.Lines, o.Lines)
					}
				}
			}
			shown := strings.Join(words(s), " ")
			for _, width := range []int{0, 30, 80} {
				table := strings.Join(rows(t, d, width), "\n")
				for _, label := range labels(d.Nodes) {
					first, _, _ := strings.Cut(label, " ")
					if !strings.Contains(shown, strings.TrimSpace(label)) || !strings.Contains(table, first) {
						t.Errorf("at width %d the drawings do not name %q", width, label)
					}
				}
			}
			if again := image(t, d); !reflect.DeepEqual(again, s) {
				t.Error("a second drawing differs")
			}
		})
	}
}

func TestTerminalTableFitsItsWidth(t *testing.T) {
	for _, width := range []int{40, 80} {
		for _, line := range rows(t, many(), width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestBranchesHaveTheirOwnColour(t *testing.T) {
	series := map[string]int{}
	for _, b := range image(t, read(t, products)).Boxes {
		series[b.ID] = b.Style.Series
	}
	if series["1.1.1"] != series["1.1.3"] || series["1.2.1"] != series["1.2.2"] || series["1.1.1"] == series["1.2.1"] {
		t.Errorf("got the series %v, want one for Electronics and one for Clothing", series)
	}
}

func TestTilesArePaleOnEveryBackground(t *testing.T) {
	d := read(t, "treemap\n\"S\":::dark\n  \"A\": 1\nclassDef dark fill:#000000\n")
	themed := diagram.Themed{Diagram: d, Theme: diagram.Theme{
		ContainerFill: diagram.RGB(250, 250, 250), Series: [diagram.SeriesColors]diagram.Color{diagram.RGB(200, 100, 50)},
	}}
	drawn, err := png.Draw(t.Context(), themed, png.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	tile := drawn.Nodes["1.1"]
	got := drawn.Image.RGBAAt(tile.Min.X+10, tile.Min.Y+10)
	for _, part := range []struct{ got, want uint8 }{{got.R, 230}, {got.G, 190}, {got.B, 170}} {
		if max(part.got, part.want)-min(part.got, part.want) > 2 {
			t.Fatalf("got the colour %v, want two fifths of (200, 100, 50) on (250, 250, 250)", got)
		}
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, many(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestLargeTilesGiveValuesFullContrast(t *testing.T) {
	s := image(t, read(t, "treemap\n\"Operations\"\n  \"Equipment\": 42\n"))
	for _, x := range s.Texts {
		if strings.Join(x.Lines, " ") == "42" {
			if x.Role == diagram.MutedText {
				t.Error("value is muted despite room on the tile")
			}
			return
		}
	}
	t.Fatal("missing tile value")
}
