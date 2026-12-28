package wardley_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/wardley"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) wardley.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(wardley.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a Wardley map", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d wardley.Diagram, width int) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = width
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func part(id string, visibility, evolution wardley.Share) wardley.Component {
	return wardley.Component{ID: id, Label: id, At: wardley.Position{Visibility: visibility, Evolution: evolution}}
}

const teaShop = `wardley-beta
title Tea Shop
anchor Business [0.95, 0.63]
component Cup of Tea [0.79, 0.61]
component Kettle [0.43, 0.35] label [-57, 4] (buy) (inertia)
component Power [0.1, 0.7] (market)
Business -> Cup of Tea
Cup of Tea --> Kettle
Kettle -.-> Power; from "2030"
evolve Kettle 0.62
note "Standard power" [0.30, 0.49]
annotation 1,[0.43, 0.49] "Boil"
annotations [0.72, 0.03]
accelerator "Cheap power" [0.2, 0.3]
deaccelerator Old wires [0.2, 0.6]
size [1100, 800]
`

func TestTextBecomesAWardleyMap(t *testing.T) {
	kettle := part("Kettle", 4300, 3500)
	kettle.Sourcing, kettle.Inertia, kettle.EvolvesTo = wardley.Buy, true, new(wardley.Share(6200))
	power := part("Power", 1000, 7000)
	power.Sourcing = wardley.Market
	business := part("Business", 9500, 6300)
	business.Kind = wardley.Anchor
	database := part("Database", 4000, 6000)
	database.Pipeline = []wardley.Variant{
		{ID: "SQL DB", Label: "SQL DB", Evolution: 5000, EvolvesTo: new(wardley.Share(7000))}, {ID: "Database.Files", Label: "Files", Evolution: 2500},
	}
	for name, c := range map[string]struct {
		text string
		want wardley.Diagram
	}{
		"tea shop": {teaShop, wardley.Diagram{
			Title: "Tea Shop", Components: []wardley.Component{business, part("Cup of Tea", 7900, 6100), kettle, power},
			Links: []wardley.Link{
				{From: "Business", To: "Cup of Tea"}, {From: "Cup of Tea", To: "Kettle"},
				{From: "Kettle", To: "Power", Label: "from \"2030\"", Dashed: true},
			},
			Notes:       []wardley.Note{{Text: "Standard power", At: wardley.Position{Visibility: 3000, Evolution: 4900}}},
			Annotations: []wardley.Annotation{{Number: 1, Text: "Boil", At: wardley.Position{Visibility: 4300, Evolution: 4900}}},
			Forces: []wardley.Force{
				{Name: "Cheap power", At: wardley.Position{Visibility: 2000, Evolution: 3000}},
				{Name: "Old wires", At: wardley.Position{Visibility: 2000, Evolution: 6000}, Effect: wardley.Slows},
			},
		}},
		"pipeline before its component": {"wardley\nevolve SQL DB 0.7\nDatabase -> SQL DB\nFiles -> Database\npipeline Database {\n  component \"SQL DB\" [0.50] label [1, 2]\n\n  component Files [0.25] %% old\n}\ncomponent Database [0.40, 0.60]\ncomponent Files [0, 1]\n", wardley.Diagram{
			Components: []wardley.Component{database, part("Files", 0, 10_000)},
			Links:      []wardley.Link{{From: "Database", To: "SQL DB"}, {From: "Files", To: "Database"}},
		}},
		"stages": {"wardley\nevolution Genesis@0.2 -> Custom / Emerging -> Product@0.75 -> Commodity@1.0 / Accepted\n", wardley.Diagram{Stages: []wardley.Stage{
			{Name: "Genesis", End: 2000}, {Name: "Custom\nEmerging"}, {Name: "Product", End: 7500}, {Name: "Commodity\nAccepted", End: 10_000},
		}}},
		"flows and labels": {"wardley\ncomponent a [1, 0]\ncomponent b-c [0, 0]\na +> b-c\na +< b-c\na +<> b-c\na +'x y'> b-c\na +'z'<> b-c\na -> b-c ; w\n", wardley.Diagram{
			Components: []wardley.Component{part("a", 10_000, 0), part("b-c", 0, 0)},
			Links: []wardley.Link{
				{From: "a", To: "b-c", Flow: wardley.Forward}, {From: "a", To: "b-c", Flow: wardley.Backward}, {From: "a", To: "b-c", Flow: wardley.BothWays},
				{From: "a", To: "b-c", Flow: wardley.Forward, Label: "x y"}, {From: "a", To: "b-c", Flow: wardley.BothWays, Label: "z"},
				{From: "a", To: "b-c", Label: "w"},
			},
		}},
		"the last of two components counts, rounded to 1/10,000": {"wardley\ncomponent a [0.5, 0.5] (build)\ncomponent b [0.1, 0.1]\ncomponent a [0.12345, 0.99996]\n", wardley.Diagram{
			Components: []wardley.Component{part("a", 1235, 10_000), part("b", 1000, 1000)},
		}},
		"texts about the map": {"---\ntitle: One\n---\nwardley\naccTitle: Three\naccDescr { Four }\n%% five\n", wardley.Diagram{
			Title: "One", Accessible: diagram.Accessible{Title: "Three", Description: "Four"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	const ab = "wardley\ncomponent a [0.5, 0.5]\ncomponent b [0.4, 0.4]\n"
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"percentage":                     {"wardley\ncomponent a [50, 0.5]\n", 2, 14, mermaid.Unsupported},
		"no position":                    {"wardley\ncomponent a\n", 2, 12, mermaid.Syntax},
		"negative position":              {"wardley\ncomponent a [-0.5, 0.5]\n", 2, 14, mermaid.Syntax},
		"one coordinate":                 {"wardley\ncomponent a [0.5]\n", 2, 17, mermaid.Syntax},
		"unknown sourcing":               {"wardley\ncomponent a [0.5, 0.5] (rent)\n", 2, 24, mermaid.Syntax},
		"link to an unknown component":   {ab + "a -> c\n", 4, 6, mermaid.Syntax},
		"link to itself":                 {ab + "a -> a\n", 4, 6, mermaid.Syntax},
		"trend":                          {ab + "a -.- (0.3, 0.4)\n", 4, 3, mermaid.Unsupported},
		"two labels":                     {ab + "a +'x'> b; y\n", 4, 10, mermaid.Unsupported},
		"two flows":                      {ab + "a +> -> b +<\n", 4, 11, mermaid.Unsupported},
		"evolution of an unknown one":    {ab + "evolve c 0.5\n", 4, 8, mermaid.Syntax},
		"pipeline of an unknown one":     {ab + "pipeline c {\ncomponent d [0.5]\n}\n", 4, 10, mermaid.Syntax},
		"pipeline of an anchor":          {"wardley\nanchor a [0.5, 0.5]\npipeline a {\ncomponent d [0.5]\n}\n", 3, 10, mermaid.Unsupported},
		"pipeline without an end":        {ab + "pipeline a {\ncomponent d [0.5]\n", 4, 1, mermaid.Syntax},
		"empty pipeline":                 {ab + "pipeline a {\n}\n", 5, 1, mermaid.Syntax},
		"visibility in a pipeline":       {ab + "pipeline a {\ncomponent d [0.5, 0.5]\n}\n", 5, 17, mermaid.Syntax},
		"one stage":                      {"wardley\nevolution Genesis\n", 2, 18, mermaid.Syntax},
		"stages that fall":               {"wardley\nevolution a@0.5 -> b@0.4 -> c\n", 2, 11, mermaid.Syntax},
		"note without quotes":            {"wardley\nnote hello [0.5, 0.5]\n", 2, 6, mermaid.Syntax},
		"annotation with a large number": {"wardley\nannotation 99999999999999999999,[0.5, 0.5] \"a\"\n", 2, 12, mermaid.Unsupported},
		"unknown setting":                {"---\nconfig:\n  wardley-beta:\n    color: red\n---\nwardley\n", 4, 5, mermaid.Unsupported},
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
	with := func(change func(c *wardley.Component)) wardley.Diagram {
		c := part("a", 5000, 5000)
		change(&c)
		return wardley.Diagram{Components: []wardley.Component{c, part("b", 1, 1)}}
	}
	linked := func(l wardley.Link) wardley.Diagram {
		return wardley.Diagram{Components: []wardley.Component{part("a", 1, 1), part("b", 1, 1)}, Links: []wardley.Link{l}}
	}
	off := wardley.Position{Visibility: math.MinInt}
	for name, d := range map[string]wardley.Diagram{
		"no ID":               with(func(c *wardley.Component) { c.ID = "" }),
		"ID twice":            with(func(c *wardley.Component) { c.ID = "b" }),
		"ID of a variant":     with(func(c *wardley.Component) { c.Pipeline = []wardley.Variant{{ID: "b"}} }),
		"above the map":       with(func(c *wardley.Component) { c.At.Visibility = 10_001 }),
		"left of the map":     with(func(c *wardley.Component) { c.At.Evolution = -1 }),
		"evolves off the map": with(func(c *wardley.Component) { c.EvolvesTo = new(wardley.Share(math.MaxInt)) }),
		"variant off the map": with(func(c *wardley.Component) { c.Pipeline = []wardley.Variant{{ID: "v", Evolution: -1}} }),
		"variant evolves off it": with(func(c *wardley.Component) {
			c.Pipeline = []wardley.Variant{{ID: "v", EvolvesTo: new(wardley.Share(-1))}}
		}),
		"unknown kind":             with(func(c *wardley.Component) { c.Kind = 2 }),
		"unknown sourcing":         with(func(c *wardley.Component) { c.Sourcing = -1 }),
		"anchor without a label":   with(func(c *wardley.Component) { c.Kind, c.Label = wardley.Anchor, "" }),
		"anchor with inertia":      with(func(c *wardley.Component) { c.Kind, c.Inertia = wardley.Anchor, true }),
		"anchor that is bought":    with(func(c *wardley.Component) { c.Kind, c.Sourcing = wardley.Anchor, wardley.Buy }),
		"anchor with a pipeline":   with(func(c *wardley.Component) { c.Kind, c.Pipeline = wardley.Anchor, []wardley.Variant{{ID: "v"}} }),
		"unknown end of a link":    linked(wardley.Link{From: "a", To: "c"}),
		"link to itself":           linked(wardley.Link{From: "a", To: "a"}),
		"unknown flow":             linked(wardley.Link{From: "a", To: "b", Flow: 4}),
		"stages that do not rise":  {Stages: []wardley.Stage{{End: 5000}, {End: 5000}}},
		"stage off the axis":       {Stages: []wardley.Stage{{End: math.MaxInt}}},
		"stage below the axis":     {Stages: []wardley.Stage{{End: math.MinInt}}},
		"note without a text":      {Notes: []wardley.Note{{}}},
		"note off the map":         {Notes: []wardley.Note{{Text: "a", At: off}}},
		"annotation off the map":   {Annotations: []wardley.Annotation{{At: off}}},
		"force without a name":     {Forces: []wardley.Force{{}}},
		"force off the map":        {Forces: []wardley.Force{{Name: "a", At: off}}},
		"force of an unknown kind": {Forces: []wardley.Force{{Name: "a", Effect: 2}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), d, svg.Options{})
			if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
				t.Errorf("got error %v, want a *diagram.InvalidError", err)
			}
		})
	}
}

func TestTooLargeDiagramIsRefused(t *testing.T) {
	large := wardley.Diagram{Components: []wardley.Component{{ID: "a", Pipeline: make([]wardley.Variant, 4999)}}, Notes: make([]wardley.Note, 1)}
	_, err := svg.Render(t.Context(), large, svg.Options{})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Elements || limit.Got != 5001 {
		t.Errorf("got error %v, want a *diagram.LimitError with 5001 elements", err)
	}
	_, err = svg.Render(t.Context(), read(t, teaShop), svg.Options{Layout: diagram.Options{MaxEdges: 2}})
	if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != diagram.Edges || limit.Got != 3 {
		t.Errorf("got error %v, want a *diagram.LimitError with 3 edges", err)
	}
}

func middle(r diagram.Rect) diagram.Point {
	return diagram.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

func near(got, want int) bool { return -1 <= got-want && got-want <= 1 }

func TestPositionsAreInProportion(t *testing.T) {
	d := wardley.Diagram{Components: []wardley.Component{
		part("low", 0, 0), part("quarter", 2500, 2500), part("half", 5000, 5000), part("high", 10_000, 10_000),
	}}
	for _, width := range []int{0, 500, 1500} {
		nodes := image(t, d, width).Nodes()
		low, quarter, half, high := middle(nodes["low"]), middle(nodes["quarter"]), middle(nodes["half"]), middle(nodes["high"])
		wide, tall := high.X-low.X, low.Y-high.Y
		if wide <= 0 || tall <= 0 {
			t.Fatalf("width %d: got low at %v and high at %v", width, low, high)
		}
		if !near(quarter.X-low.X, wide/4) || !near(half.X-low.X, wide/2) || !near(low.Y-quarter.Y, tall/4) || !near(low.Y-half.Y, tall/2) {
			t.Errorf("width %d: got %v, %v, %v and %v, want them in proportion", width, low, quarter, half, high)
		}
	}
}

func TestStagesWithoutAnEndShareTheRoom(t *testing.T) {
	ends, ok := wardley.Ends([]wardley.Stage{{}, {End: 4000}, {}, {}, {}})
	if want := []wardley.Share{2000, 4000, 6000, 8000, 10_000}; !ok || !reflect.DeepEqual(ends, want) {
		t.Errorf("got %v, %v, want %v", ends, ok, want)
	}
}

func TestVariantsStandInTheBoxOfTheirComponent(t *testing.T) {
	d := read(t, "wardley\ncomponent Database [0.4, 0.2]\npipeline Database {\ncomponent Files [0.25]\ncomponent SQL [0.5]\ncomponent Cloud [0.85]\n}\n")
	s := image(t, d, 0)
	nodes := s.Nodes()
	files, sql, cloud, parent := middle(nodes["Files"]), middle(nodes["SQL"]), middle(nodes["Cloud"]), middle(nodes["Database"])
	if files.Y != sql.Y || sql.Y != cloud.Y || files.X >= sql.X || sql.X >= cloud.X {
		t.Errorf("got the variants at %v, %v and %v, want one row in the order of evolution", files, sql, cloud)
	}
	if parent.Y >= files.Y || !near(parent.X, (files.X+cloud.X)/2) {
		t.Errorf("got the component at %v, want it above the middle of %v and %v", parent, files, cloud)
	}
	boxes := 0
	for _, b := range s.Boxes {
		if inside(files, b.Rect) && inside(sql, b.Rect) && inside(cloud, b.Rect) {
			boxes++
		}
	}
	if boxes != 1 {
		t.Errorf("got %d boxes around the variants, want 1", boxes)
	}
}

func inside(p diagram.Point, r diagram.Rect) bool {
	return r.X < p.X && p.X < r.X+r.Width && r.Y < p.Y && p.Y < r.Y+r.Height
}

func TestEvolutionKeepsTheVisibility(t *testing.T) {
	s := image(t, read(t, teaShop), 0)
	kettle := middle(s.Nodes()["Kettle"])
	arrows := 0
	for _, l := range s.Lines {
		from, to := l.Points[0], l.Points[len(l.Points)-1]
		if l.Stroke == diagram.Dotted {
			arrows++
			if from.Y != kettle.Y || to.Y != kettle.Y || to.X <= from.X || l.Head == diagram.NoMarker {
				t.Errorf("got an arrow from %v to %v, want a level one to the right from %v", from, to, kettle)
			}
		}
	}
	if arrows != 1 {
		t.Errorf("got %d dotted arrows, want 1", arrows)
	}
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

const busy = `wardley
title A map with much in little room
evolution Genesis -> Custom Built -> Product@0.72 -> Commodity / Utility
anchor Customer [0.96, 0.60]
anchor Regulator [0.96, 0.62]
component Phone [0.86, 0.60] (build) (inertia)
component Tablet [0.86, 0.60] (outsource)
component Corner [0, 1] (market)
component Origin [0, 0]
component Summit [1, 1]
component Oven [0.42, 0.55]
pipeline Oven {
component Wood [0.42]
component Gas [0.44]
component Electric [0.46]
}
Customer -> Phone
Regulator +'orders'> Corner
Summit -.-> Tablet; checks
Phone -> Tablet
Oven +<> Corner
Gas -> Origin
evolve Phone 0.61
evolve Gas 0.9
note "A remark that is long enough to need several lines" [0.42, 0.44]
annotation 1,[0.42, 0.44] "First remark"
annotation 2,[0.42, 0.44] "Second remark"
accelerator Demand [0.86, 0.6]
deaccelerator Habit [0, 0]
`

func TestEverythingStaysInsideAndApart(t *testing.T) {
	d := read(t, busy)
	for _, width := range []int{0, 420, 700, 2000} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			s := image(t, d, width)
			if width != 0 && s.Size.Width > width {
				t.Errorf("got the width %d, want at most %d", s.Size.Width, width)
			}
			within := func(what string, r diagram.Rect) {
				if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
					t.Errorf("%s at %v is outside %v", what, r, s.Size)
				}
			}
			for i, x := range s.Texts {
				within(x.Lines[0], x.Rect)
				for _, o := range s.Texts[i+1:] {
					if overlap(x.Rect, o.Rect) {
						t.Errorf("%q covers %q", x.Lines, o.Lines)
					}
				}
			}
			for i, b := range s.Boxes {
				within(b.ID, b.Rect)
				for _, o := range s.Boxes[i+1:] {
					if b.Shape != diagram.Container && o.Shape != diagram.Container && overlap(b.Rect, o.Rect) {
						t.Errorf("%s covers %s", b.ID, o.ID)
					}
				}
			}
			for _, l := range s.Lines {
				for _, p := range l.Points {
					within(l.ID, diagram.Rect{X: p.X, Y: p.Y})
				}
			}
			if len(s.Defects) != 0 {
				t.Errorf("got the defects %v, want none", s.Defects)
			}
			if again := image(t, d, width); !reflect.DeepEqual(again, s) {
				t.Error("a second drawing differs")
			}
		})
	}
}

func TestEveryTextIsDrawn(t *testing.T) {
	d := read(t, busy)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	shown := map[string]string{"SVG": string(page.Data)}
	for _, width := range []int{0, 60, 50} {
		for _, characters := range []terminal.Characters{terminal.Unicode, terminal.ASCII} {
			drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width, Characters: characters})
			if err != nil {
				t.Errorf("terminal with %d columns: %v", width, err)
				continue
			}
			for _, line := range drawn.Lines {
				if n := len([]rune(line)); width > 0 && n > width {
					t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
				}
			}
			shown[fmt.Sprint("terminal ", width, characters)] = strings.Join(drawn.Lines, "\n")
		}
	}
	for name, text := range shown {
		for word := range strings.FieldsSeq("much little room Genesis Custom Built Product Commodity Utility Visibility Evolution Customer Regulator Phone build inertia Tablet outsource Corner market Origin Summit Oven Wood Gas Electric orders checks remark long enough several lines First Second Demand Habit") {
			if !strings.Contains(text, word) {
				t.Errorf("%s does not show %q in\n%s", name, word, text)
			}
		}
	}
}

func TestTerminalShowsOnlyNotesWithABorder(t *testing.T) {
	d := read(t, "wardley\nanchor A customer with a long name [0.9, 0.5]\naccelerator A force with a long name too [0.5, 0.5]\nannotation 1,[0.1, 0.5] \"a\"\n")
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(drawn.Lines, "\n"); strings.ContainsAny(text, "┌┐┘") {
		t.Errorf("got a border around a text without one in\n%s", text)
	}
}

func TestNoteMovesToTheNearestFreePlace(t *testing.T) {
	d := read(t, `wardley
anchor Customer [0.90, 0.95]
component "Mobile App" [0.80, 0.85] (build)
component "Web App" [0.75, 0.80] (build)
component "API Gateway" [0.70, 0.65] (buy)
component "Cloud Platform" [0.30, 0.95] (market)
Customer -> "Mobile App"
Customer -> "Web App"
"Mobile App" -> "API Gateway"
"Web App" -> "API Gateway"
evolve "API Gateway" 0.85
annotation 1,[0.78, 0.82] "User touchpoints"
note "Build mobile-first experience" [0.85, 0.90]
`)
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: 80})
	if err != nil {
		t.Fatal(err)
	}
	row := func(text string) int {
		return slices.IndexFunc(drawn.Lines, func(line string) bool { return strings.Contains(line, text) })
	}
	if note := row("mobile-first"); note < 0 || note > row("Gateway") {
		t.Errorf("got the note in row %d, want it near the customer in\n%s", note, strings.Join(drawn.Lines, "\n"))
	}
}

func TestCrowdedMapsAreDrawnOrReported(t *testing.T) {
	var d wardley.Diagram
	for i := range 500 {
		c := part(fmt.Sprint("component ", i), 5000, 5000)
		c.EvolvesTo = new(wardley.Share(i % 10_001))
		d.Components = append(d.Components, c)
		d.Notes = append(d.Notes, wardley.Note{Text: "note", At: c.At})
		if i > 0 {
			d.Links = append(d.Links, wardley.Link{From: d.Components[i/2].ID, To: c.ID, Label: "link"})
		}
	}
	if s := image(t, d, 0); len(s.Defects) == 0 {
		t.Error("got no defect for components that cover each other")
	}
}

func TestSourcedComponentsStayNearTheirPosition(t *testing.T) {
	at := wardley.Share(5000)
	wanted := middle(image(t, wardley.Diagram{Components: []wardley.Component{part("alone", at, at)}}, 0).Nodes()["alone"])
	var d wardley.Diagram
	for i := range 120 {
		c := part(fmt.Sprint("c", i), at, at)
		c.Sourcing = wardley.Buy
		d.Components = append(d.Components, c)
	}
	s := image(t, d, 0)
	for _, b := range s.Boxes {
		if p := middle(b.Rect); max(p.X-wanted.X, wanted.X-p.X) > 215 || max(p.Y-wanted.Y, wanted.Y-p.Y) > 215 {
			t.Errorf("%s stands at %v, far from %v", b.ID, p, wanted)
		}
	}
	if !slices.ContainsFunc(s.Defects, func(d diagram.Defect) bool { return d.Kind == diagram.BoxesOverlap }) {
		t.Error("got no defect for components that cover each other")
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, teaShop), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestPipelineAtTheEndOfTheAxisFitsTheWidth(t *testing.T) {
	d := read(t, "wardley\ncomponent A [0.5, 0.5]\npipeline A {\n component old [0.2]\n component new [1.0]\n}\n")
	for _, width := range []int{60, 80} {
		out, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range out.Lines {
			if got := utf8.RuneCountInString(line); got > width {
				t.Errorf("a line has %d columns, want at most %d", got, width)
			}
		}
	}
}

func TestForcePointsAlongOrAgainstEvolution(t *testing.T) {
	for _, effect := range []wardley.Effect{wardley.Accelerates, wardley.Slows} {
		d := wardley.Diagram{Forces: []wardley.Force{{Name: "A force", Effect: effect, At: wardley.Position{Evolution: 5000, Visibility: 5000}}}}
		s := image(t, d, 0)
		if len(s.Areas) != 1 {
			t.Fatalf("got %d areas, want one arrow", len(s.Areas))
		}
		var label diagram.Rect
		for _, txt := range s.Texts {
			if len(txt.Lines) == 1 && txt.Lines[0] == "A force" {
				label = txt.Rect
			}
		}
		if label.Width == 0 {
			t.Fatal("missing force name")
		}
		arrow := s.Areas[0]
		tip := arrow.Start
		for _, e := range arrow.Edges {
			if (effect == wardley.Accelerates && e.To.X > tip.X) || (effect == wardley.Slows && e.To.X < tip.X) {
				tip = e.To
			}
		}
		if !near(tip.Y, middle(label).Y) || (effect == wardley.Accelerates && tip.X <= label.X+label.Width) || (effect == wardley.Slows && tip.X >= label.X) {
			t.Errorf("effect %v has tip at %v and label at %v", effect, tip, label)
		}
	}
}
