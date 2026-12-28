package sankey_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sankey"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const branches = "sankey\nA,B,10\nB,C,4\nB,D,6\n"

func read(t *testing.T, text string) sankey.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(sankey.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Sankey diagram", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d sankey.Diagram) diagram.Scene {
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

// ribbon is the height of a flow at both ends.
type ribbon struct{ left, right diagram.Rect }

func ribbonOf(t *testing.T, s diagram.Scene, id string) ribbon {
	t.Helper()
	i := slices.IndexFunc(s.Areas, func(a diagram.Area) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("no ribbon %s", id)
	}
	a := s.Areas[i]
	middle := len(a.Edges) / 2
	top, bottom, back := a.Edges[middle-1].To, a.Edges[middle].To, a.Edges[len(a.Edges)-1].To
	return ribbon{
		left:  diagram.Rect{X: a.Start.X, Y: a.Start.Y, Height: back.Y - a.Start.Y},
		right: diagram.Rect{X: top.X, Y: top.Y, Height: bottom.Y - top.Y},
	}
}

func near(a, b, by int) bool { return max(a-b, b-a) <= by }

func TestTextBecomesASankeyDiagram(t *testing.T) {
	flow := []sankey.Link{{From: "A", To: "B", Value: 1}}
	for name, c := range map[string]struct {
		text string
		want sankey.Diagram
	}{
		"rows, blanks and empty lines": {"sankey-beta\n\n  A b , C,  1.5 \n\nC,D,0\n", sankey.Diagram{
			Links: []sankey.Link{{From: "A b", To: "C", Value: 1.5}, {From: "C", To: "D"}},
		}},
		"quotes":                  {"sankey\n\"Heat, \"\"homes\"\"\" , \"B\",\"2\"\n", sankey.Diagram{Links: []sankey.Link{{From: `Heat, "homes"`, To: "B", Value: 2}}}},
		"comments":                {"sankey %% a\n%% source,target,value\nA,B,1 %% b\n  %% c\n", sankey.Diagram{Links: flow}},
		"percent signs in quotes": {"sankey\n\"5%% up\",B,1\n", sankey.Diagram{Links: []sankey.Link{{From: "5%% up", To: "B", Value: 1}}}},
		"semicolons and words of other kinds are text": {"sankey\naccTitle: A;,title,1\n", sankey.Diagram{Links: []sankey.Link{{From: "accTitle: A;", To: "title", Value: 1}}}},
		"exponents and bare points": {"sankey\nA,B,1e3\nA,B,.5\nA,B,2.\n", sankey.Diagram{Links: []sankey.Link{
			{From: "A", To: "B", Value: 1000}, {From: "A", To: "B", Value: 0.5}, {From: "A", To: "B", Value: 2},
		}}},
		"title and settings": {"---\ntitle: Energy\nconfig:\n  sankey:\n    showValues: false\n    prefix: $\n    suffix: \" TWh\"\n    linkColor: gradient\n    width: 800\n---\nsankey\nA,B,1\n", sankey.Diagram{
			Title: "Energy", Amounts: sankey.AmountsHidden, Prefix: "$", Suffix: " TWh", Links: flow,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestNodesTakeTheColoursOfTheSettings(t *testing.T) {
	d := read(t, "---\nconfig:\n  sankey:\n    nodeColors:\n      Power station: \"#4e79a7\"\n      'Grid': red\n---\nsankey\nPower station,Grid,1\nGrid,Homes,1\n")
	s := image(t, d)
	want := map[string]diagram.Color{"Power station": diagram.RGB(0x4e, 0x79, 0xa7), "Grid": diagram.RGB(255, 0, 0), "Homes": {}}
	for _, b := range s.Boxes {
		if b.Style.Fill != want[b.ID] {
			t.Errorf("%s has the colour %v, want %v", b.ID, b.Style.Fill, want[b.ID])
		}
	}
	for i, l := range d.Links {
		if got := s.Areas[i].Style.Fill; got != want[l.From] {
			t.Errorf("the ribbon from %s has the colour %v, want %v", l.From, got, want[l.From])
		}
	}
}

func TestColoursOfTheSettingsReadNamesAsTheRowsDo(t *testing.T) {
	red := diagram.RGB(255, 0, 0)
	for name, c := range map[string]struct {
		colors, row string
		want        map[string]diagram.Color
	}{
		"entity":     {" {\"A#38;B\": red}", "A#38;B,C,5", map[string]diagram.Color{"A&B": red}},
		"line break": {"\n      A<br/>B: red", "A<br/>B,C,5", map[string]diagram.Color{"A\nB": red}},
		"one line":   {" {Power station: red}", "Power station,C,5", map[string]diagram.Color{"Power station": red}},
		"empty":      {"", "A,B,1", nil},
	} {
		t.Run(name, func(t *testing.T) {
			d := read(t, "---\nconfig:\n  sankey:\n    nodeColors:"+c.colors+"\n---\nsankey\n"+c.row+"\n")
			if !maps.Equal(d.Colors, c.want) {
				t.Errorf("got the colours %v, want %v", d.Colors, c.want)
			}
		})
	}
}

func TestOnlyNodesAreFoundByName(t *testing.T) {
	d := read(t, "sankey\nA,B,1\nA->B,C,5\n")
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for name, nodes := range map[string]map[string]diagram.Rect{"image": image(t, d).Nodes(), "terminal": drawn.Nodes} {
		if got := slices.Sorted(maps.Keys(nodes)); !slices.Equal(got, []string{"A", "A->B", "B", "C"}) {
			t.Errorf("%s: got the nodes %q", name, got)
		}
	}
	if row := drawn.Nodes["A->B"].Y; !strings.HasPrefix(drawn.Lines[row], "A->B") {
		t.Errorf("the node A->B is said to be in the row %q", drawn.Lines[row])
	}
}

func TestTooManyPassedColumnsAreRefused(t *testing.T) {
	var d sankey.Diagram
	for i := range 2000 {
		d.Links = append(d.Links, sankey.Link{From: fmt.Sprint(i), To: fmt.Sprint(i + 1), Value: 1}, sankey.Link{From: "0", To: "2000", Value: 1})
	}
	_, err := svg.Render(t.Context(), d, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Layers || limit.Got != 2000*1999 {
		t.Errorf("got error %v, want a *diagram.LimitError with 3998000 layers", err)
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"no row":                  {"sankey\n\n", 1, 1, mermaid.Syntax},
		"text after the keyword":  {"sankey A,B,1\n", 1, 8, mermaid.Syntax},
		"two columns":             {"sankey\nA,1\n", 2, 4, mermaid.Syntax},
		"four columns":            {"sankey\nA,B,1,2\n", 2, 6, mermaid.Syntax},
		"no name":                 {"sankey\nA,,1\n", 2, 3, mermaid.Syntax},
		"empty quotes":            {"sankey\n\"\",B,1\n", 2, 1, mermaid.Syntax},
		"quote without an end":    {"sankey\n\"A,B,1\n", 2, 1, mermaid.Syntax},
		"text after a quote":      {"sankey\n\"A\" x,B,1\n", 2, 5, mermaid.Syntax},
		"no number":               {"sankey\nA,B,12abc\n", 2, 5, mermaid.Syntax},
		"negative":                {"sankey\nA,B,-1\n", 2, 5, mermaid.Syntax},
		"infinite":                {"sankey\nA,B,Inf\n", 2, 5, mermaid.Syntax},
		"too large":               {"sankey\nA,B,1e16\n", 2, 5, mermaid.Unsupported},
		"link to itself":          {"sankey\nA,B,1\nB,B,1\n", 3, 1, mermaid.Unsupported},
		"loop":                    {"sankey\nA,B,1\nB,C,1\nC,A,1\nC,D,1\n", 4, 1, mermaid.Unsupported},
		"unknown setting":         {"---\nconfig:\n  sankey:\n    color: red\n---\nsankey\nA,B,1\n", 4, 5, mermaid.Unsupported},
		"unknown value of amount": {"---\nconfig:\n  sankey:\n    showValues: some\n---\nsankey\nA,B,1\n", 4, 5, mermaid.Unsupported},
		"setting after a row":     {"sankey\nA,B,1 %%{init: {}}%%\n", 2, 7, mermaid.Unsupported},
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

func TestInvalidDiagramIsRefused(t *testing.T) {
	link := func(from, to string, value float64) sankey.Link { return sankey.Link{From: from, To: to, Value: value} }
	for name, d := range map[string]sankey.Diagram{
		"empty":           {},
		"no name":         {Links: []sankey.Link{link("", "B", 1)}},
		"negative":        {Links: []sankey.Link{link("A", "B", -1)}},
		"not a number":    {Links: []sankey.Link{link("A", "B", math.NaN())}},
		"infinite":        {Links: []sankey.Link{link("A", "B", math.Inf(1))}},
		"loop":            {Links: []sankey.Link{link("A", "B", 1), link("B", "A", 1)}},
		"unknown amounts": {Amounts: 9, Links: []sankey.Link{link("A", "B", 1)}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
	_, err := svg.Render(t.Context(), read(t, branches), svg.Options{Layout: diagram.Options{MaxEdges: 2}})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Got != 3 {
		t.Errorf("got error %v, want a *diagram.LimitError with 3 links", err)
	}
}

func TestRibbonsMeasureTheirValuesAndFillTheirNodes(t *testing.T) {
	s := image(t, read(t, branches))
	nodes := s.Nodes()
	a, b, c, d := nodes["A"], nodes["B"], nodes["C"], nodes["D"]
	if a.Height != b.Height || !near(10*c.Height, 4*b.Height, 10) || !near(10*d.Height, 6*b.Height, 10) {
		t.Errorf("got heights %d, %d, %d and %d, want 10, 10, 4 and 6 parts", a.Height, b.Height, c.Height, d.Height)
	}
	if a.X >= b.X || b.X >= c.X || c.X != d.X {
		t.Errorf("got the nodes at %d, %d, %d and %d, want three columns", a.X, b.X, c.X, d.X)
	}
	whole, upper, lower := ribbonOf(t, s, "A->B"), ribbonOf(t, s, "B->C"), ribbonOf(t, s, "B->D")
	if c.Y > d.Y {
		upper, lower = lower, upper
	}
	if whole.left.X != a.X+a.Width || whole.right.X != b.X || whole.left.Height != a.Height || whole.right.Height != b.Height {
		t.Errorf("the ribbon %+v does not join all of %v and %v", whole, a, b)
	}
	if upper.left.Y != b.Y || upper.left.Y+upper.left.Height != lower.left.Y || lower.left.Y+lower.left.Height != b.Y+b.Height {
		t.Errorf("the ribbons %+v and %+v do not share the side of %v", upper.left, lower.left, b)
	}
}

func TestAmountOfANodeIsTheLargerSide(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want string
	}{
		"sum of what leaves":  {"sankey\nGrid,Over,104.453\nGrid,Homes,113.726\nGrid,H2,27.14\n", "245.319"},
		"sum of two":          {"sankey\nPumped heat,Homes,193.026\nPumped heat,Offices,70.672\n", "263.698"},
		"tenths":              {"sankey\nA,B,0.1\nA,C,0.2\n", "0.3"},
		"more goes in":        {"sankey\nA,B,7\nB,C,2\n", "7"},
		"beside a tiny value": {"sankey\nA,B,0.1\nA,C,0.2\nD,E,0.00000000000000000001\n", "0.3"},
		"tiny":                {"sankey\nA,B,1e-300\n", "1e-300"},
		"large":               {"sankey\nA,B,1e15\n", "1000000000000000"},
		"null settings":       {"%%{init: {\"sankey\": {\"prefix\": null, \"suffix\": null}}}%%\nsankey\nA,B,10\n", "10"},
		"around the number":   {"---\nconfig:\n  sankey:\n    prefix: $\n    suffix: k\n---\nsankey\nA,B,1200\n", "$1200k"},
	} {
		t.Run(name, func(t *testing.T) {
			d := read(t, c.text)
			if got := words(image(t, d)); !slices.Contains(got, c.want) {
				t.Errorf("got the texts %q, want %q", got, c.want)
			}
			if got := strings.Join(rows(t, d, 0), "\n"); !strings.Contains(got, c.want) {
				t.Errorf("got\n%s\nwant %q", got, c.want)
			}
		})
	}
	hidden := read(t, "---\nconfig:\n  sankey:\n    showValues: false\n---\nsankey\nA,B,17\n")
	if got := words(image(t, hidden)); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("got the texts %q, want only the names", got)
	}
	if got := strings.Join(rows(t, hidden, 0), "\n"); strings.Contains(got, "17") {
		t.Errorf("got\n%s\nwant no amount", got)
	}
}

func TestNodeWithoutAWayOnStandsInTheLastColumn(t *testing.T) {
	nodes := image(t, read(t, "sankey\nA,Out,1\nA,B,1\nB,C,1\nC,D,1\n")).Nodes()
	if nodes["Out"].X != nodes["D"].X {
		t.Errorf("Out stands at %d, want it in the column of D at %d", nodes["Out"].X, nodes["D"].X)
	}
}

func TestRibbonPassesBesideTheNodesBetweenItsEnds(t *testing.T) {
	s := image(t, read(t, "sankey\nSolar,Grid,5\nGas,Grid,5\nGas,Heat,5\nGrid,Homes,10\nHeat,Homes,3\nSolar,Homes,4\n"))
	i := slices.IndexFunc(s.Areas, func(a diagram.Area) bool { return a.ID == "Solar->Homes" })
	for _, name := range []string{"Grid", "Heat"} {
		node, passed := s.Nodes()[name], 0
		low, high := math.MaxInt, 0
		for _, e := range s.Areas[i].Edges {
			if e.To.X == node.X || e.To.X == node.X+node.Width {
				passed++
				low, high = min(low, e.To.Y), max(high, e.To.Y)
			}
		}
		if passed != 4 || low < node.Y+node.Height && node.Y < high {
			t.Errorf("the ribbon passes %d corners from %d to %d, want 4 beside %s at %v", passed, low, high, name, node)
		}
	}
}

func TestLinksWithTheSameNodesStaySeparate(t *testing.T) {
	s := image(t, read(t, "sankey\nA,B,1\nA,B,3\n"))
	if len(s.Areas) != 2 || s.Areas[0].ID == s.Areas[1].ID {
		t.Fatalf("got the areas %+v, want two with their own ID", s.Areas)
	}
	thin, thick := ribbonOf(t, s, s.Areas[0].ID), ribbonOf(t, s, s.Areas[1].ID)
	if !near(3*thin.left.Height, thick.left.Height, 3) {
		t.Errorf("got ribbons %d and %d high, want 1 to 3", thin.left.Height, thick.left.Height)
	}
}

func TestTerminalShowsEveryFlowUnderItsSource(t *testing.T) {
	lines := rows(t, read(t, "sankey\nCoal,Power,75.5\nGas,Power,151\nPower,Grid,100\n"), 0)
	var got []string
	for _, line := range lines {
		fields := strings.Fields(line)
		got = append(got, fmt.Sprintf("%t %s %s", strings.HasPrefix(line, " "), fields[0], fields[len(fields)-1]))
	}
	want := []string{
		"false Coal 75.5", "true Power 75.5", "false Gas 151", "true Power 151", "false Power 226.5", "true Grid 100", "false Grid 100",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func dense() sankey.Diagram {
	d := sankey.Diagram{Title: "Dense", Suffix: " units"}
	for i := range 12 {
		for k := range 6 {
			for layer := range 3 {
				from, to := fmt.Sprintf("node %d of layer %d", i, layer), fmt.Sprintf("node %d of layer %d", (i*k)%12, layer+1)
				d.Links = append(d.Links, sankey.Link{From: from, To: to, Value: float64((i*7 + k*3) % 11)})
			}
		}
	}
	return d
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]sankey.Diagram{
		"dense":      dense(),
		"zero":       {Links: []sankey.Link{{From: "A", To: "B"}}},
		"extremes":   {Links: []sankey.Link{{From: "A", To: "B", Value: 1e-300}, {From: "A", To: strings.Repeat("long name ", 30), Value: 1e15}}},
		"long chain": read(t, "sankey\nA,B,1\nB,C,1\nC,D,1\nD,E,1\nA,E,5\n"),
	} {
		t.Run(name, func(t *testing.T) {
			s := image(t, d)
			within := func(what string, r diagram.Rect) {
				if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
					t.Errorf("%s at %v is outside %v", what, r, s.Size)
				}
			}
			for i, b := range s.Boxes {
				within(b.ID, b.Rect)
				for _, o := range s.Boxes[i+1:] {
					if b.Rect.X < o.Rect.X+o.Rect.Width && o.Rect.X < b.Rect.X+b.Rect.Width && b.Rect.Y < o.Rect.Y+o.Rect.Height && o.Rect.Y < b.Rect.Y+b.Rect.Height {
						t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
					}
				}
			}
			for i, x := range s.Texts {
				within(x.Lines[0], x.Rect)
				for _, o := range s.Texts[i+1:] {
					if x.Rect.X < o.Rect.X+o.Rect.Width && o.Rect.X < x.Rect.X+x.Rect.Width && x.Rect.Y < o.Rect.Y+o.Rect.Height && o.Rect.Y < x.Rect.Y+x.Rect.Height {
						t.Errorf("%q covers %q", x.Lines, o.Lines)
					}
				}
			}
			nodes := s.Nodes()
			for i, l := range d.Links {
				r := ribbonOf(t, s, s.Areas[i].ID)
				for _, end := range []struct{ side, node diagram.Rect }{{r.left, nodes[l.From]}, {r.right, nodes[l.To]}} {
					if end.side.Height < 1 || end.side.Y < end.node.Y || end.side.Y+end.side.Height > end.node.Y+end.node.Height {
						t.Errorf("%s ends at %v, outside its node at %v", s.Areas[i].ID, end.side, end.node)
					}
				}
			}
			for _, width := range []int{0, 30, 80} {
				shown := strings.Join(rows(t, d, width), "\n")
				for _, l := range d.Links {
					if first, _, _ := strings.Cut(l.To, " "); !strings.Contains(shown, first) {
						t.Errorf("at width %d the terminal does not name %s", width, l.To)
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
		for _, line := range rows(t, read(t, "sankey\nHeating and cooling of homes,Losses to the outside air,12.5\n"), width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestRibbonsLetWhatIsBelowThemShowThrough(t *testing.T) {
	d := sankey.Diagram{Links: []sankey.Link{{From: "A", To: "B", Value: 1}}}
	themed := diagram.Themed{Diagram: d, Theme: diagram.Theme{Background: diagram.RGB(0, 0, 0), Series: [diagram.SeriesColors]diagram.Color{diagram.RGB(200, 100, 50)}}}
	drawn, err := png.Draw(t.Context(), themed, png.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	a, b := drawn.Nodes["A"], drawn.Nodes["B"]
	got := drawn.Image.RGBAAt(b.Min.X-5, (a.Min.Y+a.Max.Y)/2)
	if !near(int(got.R), 80, 2) || !near(int(got.G), 40, 2) || !near(int(got.B), 20, 2) || got.A != 0xff {
		t.Errorf("got the ribbon colour %v, want two fifths of (200, 100, 50) on black", got)
	}
	page, err := svg.Render(t.Context(), themed, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(page.Data), `fill-opacity="0.4"`); n != 1 {
		t.Errorf("got %d translucent fills in the SVG, want 1", n)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, dense(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestShortFlowsHaveRoomForRibbons(t *testing.T) {
	s := image(t, read(t, branches))
	if s.Size.Width*4 < 5*s.Size.Height || s.Size.Width > 2*s.Size.Height {
		t.Errorf("expected a landscape flow, got %v", s.Size)
	}
}

func TestShortFlowKeepsTheWidthLimit(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = 260
	s, err := read(t, "sankey\nA,B,10\n").Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Size.Width > m.MaxWidth {
		t.Errorf("width %d exceeds the limit %d", s.Size.Width, m.MaxWidth)
	}
}
