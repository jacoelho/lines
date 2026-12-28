package architecture_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/architecture"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const (
	first = `architecture
    group api(cloud)[API]

    service db(database)[Database] in api
    service disk1(disk)[Storage] in api
    service disk2(disk)[Storage] in api
    service server(server)[Server] in api

    db:L -- R:server
    disk1:T -- B:server
    disk2:T -- B:db
`
	column = `architecture
    group api(cloud)[API]
    service db1(database)[DB1] in api
    service db2(database)[DB2] in api
    service db3(database)[DB3] in api
    service mcp(server)[MCP] in api
    db1:R --> L:mcp
    db2:R --> L:mcp
    db3:R --> L:mcp
    align column db1 db2 db3
`
	row = `architecture
    service src1(server)[Source 1]
    service src2(server)[Source 2]
    service src3(server)[Source 3]
    service proc(server)[Processor]
    src1:B --> T:proc
    src2:B --> T:proc
    src3:B --> T:proc
    align row src1 src2 src3
`
	grid = `architecture
    group sources(cloud)[Sources]
        service src_a(server)[Source A] in sources
        service src_b(server)[Source B] in sources
        service src_c(server)[Source C] in sources

    group storage(database)[Storage]
        service db_one(database)[DB One] in storage
        service db_two(database)[DB Two] in storage
        service db_three(database)[DB Three] in storage

    group output(disk)[Output]
        service brief(disk)[Brief] in output
        service analyst(server)[Analyst] in output
        service delivery(cloud)[Delivery] in output

    src_a:B --> T:db_one
    src_b:B --> T:db_two
    src_c:B --> T:db_three
    db_two:B --> T:brief
    brief:R --> L:analyst
    analyst:R --> L:delivery

    align row src_a src_b src_c
    align row db_one db_two db_three
    align row brief analyst delivery

    align column src_a db_one
    align column src_b db_two brief
    align column src_c db_three
`
	junctions = `architecture
    service left_disk(disk)[Disk]
    service top_disk(disk)[Disk]
    service bottom_disk(disk)[Disk]
    service top_gateway(internet)[Gateway]
    service bottom_gateway(internet)[Gateway]
    junction junctionCenter
    junction junctionRight

    left_disk:R -- L:junctionCenter
    top_disk:B -- T:junctionCenter
    bottom_disk:T -- B:junctionCenter
    junctionCenter:R -- L:junctionRight
    top_gateway:B -- T:junctionRight
    bottom_gateway:T -- B:junctionRight
`
	icons = `architecture
    group api(logos:aws-lambda)[API]

    service db(logos:aws-aurora)[Database] in api
    service disk1(logos:aws-glacier)[Storage] in api
    service disk2(logos:aws-s3)[Storage] in api
    service server(logos:aws-ec2)[Server] in api

    db:L -- R:server
    disk1:T -- B:server
    disk2:T -- B:db
`
	randomized = "---\nconfig:\n  architecture:\n    randomize: true\n---\narchitecture-beta\n    service db(database)[Database]\n    service server(server)[Server]\n    db:R -- L:server\n"
	chain      = "---\nconfig:\n  architecture:\n    idealEdgeLengthMultiplier: 3\n---\narchitecture-beta\n    service a(server)[A]\n    service b(server)[B]\n    service c(server)[C]\n    a:R -- L:b\n    b:R -- L:c\n"
)

func read(t *testing.T, text string) architecture.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(architecture.Diagram)
	if !ok {
		t.Fatalf("got a %T, want an architecture diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d architecture.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d architecture.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func cover(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(outer, inner diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func middle(r diagram.Rect) diagram.Point {
	return diagram.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

// leftToRight reports whether boxes stand on one line from left to right.
func leftToRight(s diagram.Scene, ids ...string) bool {
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		a, b := nodes[ids[i]], nodes[id]
		if middle(a).Y != middle(b).Y || a.X+a.Width >= b.X {
			return false
		}
	}
	return true
}

// topToBottom reports whether boxes stand on one line from top to bottom.
func topToBottom(s diagram.Scene, ids ...string) bool {
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		a, b := nodes[ids[i]], nodes[id]
		if middle(a).X != middle(b).X || a.Y+a.Height >= b.Y {
			return false
		}
	}
	return true
}

func lineOf(t *testing.T, s diagram.Scene, id string) diagram.Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no line has the ID %q", id)
	return diagram.Line{}
}

// at returns the side of a box on which a point is.
func at(p diagram.Point, r diagram.Rect) architecture.Side {
	switch {
	case p.X == r.X:
		return architecture.Left
	case p.X == r.X+r.Width:
		return architecture.Right
	case p.Y == r.Y:
		return architecture.Top
	case p.Y == r.Y+r.Height:
		return architecture.Bottom
	}
	return 0
}

func TestTextBecomesADiagram(t *testing.T) {
	two := []architecture.Service{{ID: "a"}, {ID: "b"}}
	edge := func(from, to architecture.Side) architecture.Edge {
		return architecture.Edge{From: architecture.End{ID: "a", Side: from}, To: architecture.End{ID: "b", Side: to}}
	}
	labelled := edge(architecture.Right, architecture.Left)
	labelled.Label, labelled.Tail, labelled.Head = "x y", true, true
	pointed := edge(architecture.Top, architecture.Bottom)
	pointed.Head = true
	bordered := edge(architecture.Bottom, architecture.Top)
	bordered.From.AtGroup, bordered.To.AtGroup = true, true
	for name, c := range map[string]struct {
		text string
		want architecture.Diagram
	}{
		"groups inside groups": {
			"architecture-beta\ngroup g(cloud)[G]\ngroup h[H] in g\nservice s(logos:aws-s3)[S] in h\njunction j in g\n",
			architecture.Diagram{Groups: []architecture.Group{{ID: "g", Label: "G", Icon: "cloud", Junctions: []architecture.Junction{{ID: "j"}}, Groups: []architecture.Group{
				{ID: "h", Label: "H", Services: []architecture.Service{{ID: "s", Label: "S", Icon: "logos:aws-s3"}}},
			}}}},
		},
		"titles":        {"architecture title On one line\naccTitle: Short\naccDescr: Long\n", architecture.Diagram{Title: "On one line", Accessible: diagram.Accessible{Title: "Short", Description: "Long"}}},
		"title outside": {"---\ntitle: Outside\n---\narchitecture\n", architecture.Diagram{Title: "Outside"}},
		"quoted labels": {"architecture\nservice a[\"x [y] %% z\"] %% note\nservice b['c']\n", architecture.Diagram{Services: []architecture.Service{{ID: "a", Label: "x [y] %% z"}, {ID: "b", Label: "c"}}}},
		"signs in labels": {"architecture\nservice a[API (v2) %% x]\nservice b[Bob's] %% it's\nservice c[\"1\\\" [x]\"]\na:R -['q [r]']- L:b\n", architecture.Diagram{
			Services: []architecture.Service{{ID: "a", Label: "API (v2) %% x"}, {ID: "b", Label: "Bob's"}, {ID: "c", Label: "1\" [x]"}},
			Edges: []architecture.Edge{{
				From: architecture.End{ID: "a", Side: architecture.Right}, To: architecture.End{ID: "b", Side: architecture.Left}, Label: "q [r]",
			}},
		}},
		"edge first":      {"architecture\na:R--L:b\nservice a\nservice b\n", architecture.Diagram{Services: two, Edges: []architecture.Edge{edge(architecture.Right, architecture.Left)}}},
		"arrows and text": {"architecture\nservice a\nservice b\na:R <-[x y]-> L:b\na : T --> B : b\n", architecture.Diagram{Services: two, Edges: []architecture.Edge{labelled, pointed}}},
		"borders": {"architecture\ngroup g\ngroup h\nservice a in g\nservice b in h\na{group}:B -- T:b{group}\n", architecture.Diagram{
			Groups: []architecture.Group{{ID: "g", Services: two[:1]}, {ID: "h", Services: two[1:]}}, Edges: []architecture.Edge{bordered},
		}},
		"names like sides": {"architecture\nservice L\nservice T-1\nL:L -- L:T-1\n", architecture.Diagram{
			Services: []architecture.Service{{ID: "L"}, {ID: "T-1"}},
			Edges:    []architecture.Edge{{From: architecture.End{ID: "L", Side: architecture.Left}, To: architecture.End{ID: "T-1", Side: architecture.Left}}},
		}},
		"alignments": {"architecture\nservice a\nservice b\njunction c\nalign row a b\nalign column b c\n", architecture.Diagram{
			Services: two, Junctions: []architecture.Junction{{ID: "c"}},
			Alignments: []architecture.Alignment{{Axis: architecture.Row, Members: []string{"a", "b"}}, {Axis: architecture.Column, Members: []string{"b", "c"}}},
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
	const two = "architecture\ngroup g\nservice a in g\nservice b in g\nservice c\njunction j in g\n"
	for name, c := range map[string]struct {
		text         string
		line, column int
		reason       mermaid.Reason
	}{
		"unknown statement":          {"architecture\n  server a\n", 2, 10, mermaid.Syntax},
		"ID used twice":              {"architecture\nservice a\ngroup a\n", 3, 7, mermaid.Syntax},
		"ID that ends in a hyphen":   {"architecture\nservice a-\n", 2, 10, mermaid.Syntax},
		"group after its use":        {"architecture\nservice a in g\ngroup g\n", 2, 14, mermaid.Syntax},
		"service as a group":         {two + "service d in a\n", 7, 14, mermaid.Syntax},
		"group in itself":            {"architecture\ngroup g in g\n", 2, 12, mermaid.Syntax},
		"text as an icon":            {"architecture\nservice a \"text\"[A]\n", 2, 11, mermaid.Unsupported},
		"empty label":                {"architecture\nservice a[]\n", 2, 10, mermaid.Syntax},
		"empty label of an edge":     {two + "a:R -[]- L:c\n", 7, 6, mermaid.Syntax},
		"label in Markdown":          {"architecture\nservice a[\"`*A*`\"]\n", 2, 10, mermaid.Unsupported},
		"label of a junction":        {"architecture\njunction a[A]\n", 2, 11, mermaid.Syntax},
		"unknown end":                {two + "a:L -- R:d\n", 7, 10, mermaid.Syntax},
		"group as an end":            {two + "g:L -- R:c\n", 7, 1, mermaid.Syntax},
		"edge to itself":             {two + "c:L -- R:c\n", 7, 10, mermaid.Syntax},
		"unknown side":               {two + "a:X -- R:c\n", 7, 3, mermaid.Syntax},
		"no side":                    {two + "a -- c\n", 7, 3, mermaid.Syntax},
		"arrow the wrong way":        {two + "a:L >-- R:c\n", 7, 5, mermaid.Syntax},
		"border of no group":         {two + "a:L -- R:c{group}\n", 7, 11, mermaid.Syntax},
		"border at a junction":       {two + "j{group}:L -- R:c\n", 7, 2, mermaid.Syntax},
		"border around both ends":    {two + "a{group}:L -- R:b\n", 7, 2, mermaid.Syntax},
		"unknown axis":               {two + "align diagonal a b\n", 7, 7, mermaid.Syntax},
		"one member":                 {two + "align row a\n", 7, 1, mermaid.Syntax},
		"member twice":               {two + "align row a b a\n", 7, 15, mermaid.Syntax},
		"group as a member":          {two + "align row a g\n", 7, 13, mermaid.Syntax},
		"order against an edge":      {two + "a:R -- L:b\nalign row b a\n", 8, 1, mermaid.Unsupported},
		"order against an alignment": {two + "align row a b\nalign row b a\n", 8, 1, mermaid.Unsupported},
		"unknown setting":            {"---\nconfig:\n  architecture:\n    direction: up\n---\narchitecture\n", 4, 5, mermaid.Unsupported},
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
	services := []architecture.Service{{ID: "a"}, {ID: "b"}}
	end := func(id string) architecture.End { return architecture.End{ID: id, Side: architecture.Left} }
	aligned := func(a ...architecture.Alignment) architecture.Diagram {
		return architecture.Diagram{Services: services, Alignments: a}
	}
	joined := func(from, to architecture.End) architecture.Diagram {
		return architecture.Diagram{Services: services, Groups: []architecture.Group{{ID: "g"}}, Edges: []architecture.Edge{{From: from, To: to}}}
	}
	for name, c := range map[string]struct {
		d  architecture.Diagram
		id string
	}{
		"ID used twice":      {architecture.Diagram{Services: services, Junctions: []architecture.Junction{{ID: "a"}}}, "a"},
		"no ID":              {architecture.Diagram{Services: []architecture.Service{{Label: "A"}}}, ""},
		"unknown end":        {joined(end("a"), end("c")), "a->c"},
		"group as an end":    {joined(end("a"), end("g")), "a->g"},
		"edge to itself":     {joined(end("a"), end("a")), "a->a"},
		"no side":            {joined(end("a"), architecture.End{ID: "b"}), "a->b"},
		"border of no group": {joined(end("a"), architecture.End{ID: "b", Side: architecture.Left, AtGroup: true}), "a->b"},
		"one member":         {aligned(architecture.Alignment{Members: []string{"a"}}), ""},
		"unknown member":     {aligned(architecture.Alignment{Members: []string{"a", "c"}}), "c"},
		"member twice":       {aligned(architecture.Alignment{Members: []string{"a", "a"}}), "a"},
		"unknown axis":       {aligned(architecture.Alignment{Axis: 7, Members: []string{"a", "b"}}), ""},
		"first alignment opposes edge": {architecture.Diagram{
			Services:   services,
			Edges:      []architecture.Edge{{From: architecture.End{ID: "a", Side: architecture.Right}, To: end("b")}},
			Alignments: []architecture.Alignment{{Members: []string{"b", "a"}}},
		}, "a"},
		"order that is a circle": {aligned(architecture.Alignment{Members: []string{"a", "b"}}, architecture.Alignment{Members: []string{"b", "a"}}), "a"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func TestLargeDiagramIsRefused(t *testing.T) {
	deep := architecture.Group{ID: "g"}
	for i := range 101 {
		deep = architecture.Group{ID: fmt.Sprint("g", i), Groups: []architecture.Group{deep}}
	}
	for name, c := range map[string]struct {
		d    architecture.Diagram
		want diagram.Quantity
	}{
		"services": {architecture.Diagram{Services: make([]architecture.Service, 5001)}, diagram.Elements},
		"levels":   {architecture.Diagram{Groups: []architecture.Group{deep}}, diagram.Levels},
		"edges":    {architecture.Diagram{Edges: make([]architecture.Edge, 5001)}, diagram.Edges},
	} {
		_, err := svg.Render(t.Context(), c.d, svg.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != c.want {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for %v", name, err, c.want)
		}
	}
}

func TestSidesDecideWhereServicesStand(t *testing.T) {
	s := image(t, read(t, first), 0)
	if !leftToRight(s, "server", "db") || !topToBottom(s, "server", "disk1") || !topToBottom(s, "db", "disk2") {
		t.Errorf("got the boxes %v", s.Nodes())
	}
	for _, l := range s.Lines {
		if l.Tail != 0 || l.Head != 0 || len(l.Points) != 2 {
			t.Errorf("the line %q has the markers %v and %v and the points %v, want a straight line without arrows", l.ID, l.Tail, l.Head, l.Points)
		}
	}
	if s = image(t, read(t, chain), 0); !leftToRight(s, "a", "b", "c") {
		t.Errorf("got the chain %v, want it from left to right", s.Nodes())
	}
}

func TestAlignedServicesShareTheirTarget(t *testing.T) {
	s := image(t, read(t, column), 0)
	nodes := s.Nodes()
	if !topToBottom(s, "db1", "db2", "db3") || !leftToRight(s, "db2", "mcp") {
		t.Errorf("got the boxes %v", nodes)
	}
	for _, id := range []string{"db1", "db2", "db3"} {
		l := lineOf(t, s, id+"->mcp")
		if at(l.Points[0], nodes[id]) != architecture.Right || at(l.Points[len(l.Points)-1], nodes["mcp"]) != architecture.Left {
			t.Errorf("the line %q goes over %v", l.ID, l.Points)
		}
		if l.Tail != 0 || l.Head != diagram.ArrowMarker {
			t.Errorf("the line %q has the markers %v and %v, want an arrow at its end", l.ID, l.Tail, l.Head)
		}
	}
}

func TestRowsAndColumnsMakeAGrid(t *testing.T) {
	s := image(t, read(t, grid), 0)
	for _, line := range [][]string{{"src_a", "src_b", "src_c"}, {"db_one", "db_two", "db_three"}, {"brief", "analyst", "delivery"}} {
		if !leftToRight(s, line...) {
			t.Errorf("%v do not stand in a row: %v", line, s.Nodes())
		}
	}
	for _, line := range [][]string{{"src_a", "db_one"}, {"src_b", "db_two", "brief"}, {"src_c", "db_three"}} {
		if !topToBottom(s, line...) {
			t.Errorf("%v do not stand in a column: %v", line, s.Nodes())
		}
	}
}

func TestJunctionJoinsFourSides(t *testing.T) {
	s := image(t, read(t, junctions), 0)
	if !leftToRight(s, "left_disk", "junctionCenter", "junctionRight") || !topToBottom(s, "top_disk", "junctionCenter", "bottom_disk") ||
		!topToBottom(s, "top_gateway", "junctionRight", "bottom_gateway") {
		t.Errorf("got the boxes %v", s.Nodes())
	}
	for _, x := range s.Texts {
		if strings.HasPrefix(x.Owner, "junction") {
			t.Errorf("a junction shows the text %q", x.Lines)
		}
	}
}

func TestEdgesMayRunTogetherAtAJunction(t *testing.T) {
	s := image(t, read(t, "architecture\njunction j\nservice a\nservice b\nservice c\nj:R --> L:a\nj:R --> L:b\nj:R --> L:c\n"), 0)
	if len(s.Defects) > 0 {
		t.Errorf("got the defects %v, want none", s.Defects)
	}
}

func TestEdgeEndsAtTheBorderOfAGroup(t *testing.T) {
	s := image(t, read(t, "architecture\ngroup groupOne(cloud)[One]\ngroup groupTwo(cloud)[Two]\n"+
		"service server[Server] in groupOne\nservice subnet[Subnet] in groupTwo\nserver{group}:B --> T:subnet{group}\n"), 0)
	nodes, l := s.Nodes(), lineOf(t, s, "groupOne->groupTwo")
	one, two, from, to := nodes["groupOne"], nodes["groupTwo"], l.Points[0], l.Points[len(l.Points)-1]
	if from != (diagram.Point{X: middle(nodes["server"]).X, Y: one.Y + one.Height}) || to != (diagram.Point{X: middle(nodes["subnet"]).X, Y: two.Y}) {
		t.Errorf("the line goes from %v to %v, want it from the bottom of %v to the top of %v", from, to, one, two)
	}
}

// system has nested groups, an empty one, long names, texts at edges, unlike sides and a part without edges.
func system() architecture.Diagram {
	end := func(id string, side architecture.Side) architecture.End { return architecture.End{ID: id, Side: side} }
	return architecture.Diagram{
		Title: "System",
		Groups: []architecture.Group{
			{ID: "shop", Label: "A shop with quite a long name", Icon: "cloud",
				Services: []architecture.Service{{ID: "web", Label: "Storefront", Icon: "internet"}, {ID: "api", Label: "Orders API", Icon: "server"}},
				Groups:   []architecture.Group{{ID: "data", Label: "Data", Services: []architecture.Service{{ID: "db", Label: "Orders of all customers", Icon: "logos:aws-aurora"}}}},
			},
			{ID: "spare", Label: "Spare"},
		},
		Services:  []architecture.Service{{ID: "mail"}, {ID: "bills"}, {ID: "alone", Label: "Alone"}},
		Junctions: []architecture.Junction{{ID: "split"}},
		Edges: []architecture.Edge{
			{From: end("web", architecture.Right), To: end("api", architecture.Left), Head: true, Label: "calls"},
			{From: end("api", architecture.Bottom), To: end("db", architecture.Top), Label: "reads and writes", Tail: true, Head: true},
			{From: architecture.End{ID: "api", Side: architecture.Right, AtGroup: true}, To: end("split", architecture.Left), Label: "events"},
			{From: end("split", architecture.Top), To: end("mail", architecture.Left), Head: true},
			{From: end("split", architecture.Bottom), To: end("bills", architecture.Left), Head: true},
			{From: end("web", architecture.Top), To: end("bills", architecture.Bottom)},
		},
	}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]architecture.Diagram{
		"first": read(t, first), "column": read(t, column), "row": read(t, row), "grid": read(t, grid), "junctions": read(t, junctions),
		"icons": read(t, icons), "randomized": read(t, randomized), "chain": read(t, chain), "system": system(), "empty": {Title: "Nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 200, 500} {
				s := image(t, d, width)
				if len(s.Defects) > 0 {
					t.Errorf("got the defects %v, want none", s.Defects)
				}
				checkInside(t, s)
				checkEnds(t, d, s)
				if !reflect.DeepEqual(image(t, d, width), s) {
					t.Error("a second drawing differs")
				}
			}
		})
	}
}

func checkInside(t *testing.T, s diagram.Scene) {
	t.Helper()
	size, rects := diagram.Rect{Width: s.Size.Width, Height: s.Size.Height}, s.Nodes()
	for i, b := range s.Boxes {
		if !holds(size, b.Rect) || b.Parent != "" && !holds(rects[b.Parent], b.Rect) {
			t.Errorf("%q at %v is outside of the drawing %v or of its group %v", b.ID, b.Rect, s.Size, rects[b.Parent])
		}
		for _, o := range s.Boxes[i+1:] {
			if b.Parent == o.Parent && cover(b.Rect, o.Rect) {
				t.Errorf("%q at %v covers %q at %v", b.ID, b.Rect, o.ID, o.Rect)
			}
		}
	}
	for i, x := range s.Texts {
		if box, owned := rects[x.Owner]; !holds(size, x.Rect) || owned && !holds(box, x.Rect) {
			t.Errorf("%q at %v is outside of the drawing or of its box", x.Lines, x.Rect)
		}
		for _, o := range s.Texts[i+1:] {
			if cover(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			if p.X < 0 || p.Y < 0 || p.X > s.Size.Width || p.Y > s.Size.Height {
				t.Errorf("the line %q goes to %v, outside %v", l.ID, p, s.Size)
			}
		}
	}
}

func checkEnds(t *testing.T, d architecture.Diagram, s diagram.Scene) {
	t.Helper()
	rects := s.Nodes()
	if len(s.Lines) != len(d.Edges) {
		t.Fatalf("got %d lines, want %d", len(s.Lines), len(d.Edges))
	}
	for i, e := range d.Edges {
		l := s.Lines[i]
		if from, to := at(l.Points[0], rects[l.From]), at(l.Points[len(l.Points)-1], rects[l.To]); from != e.From.Side || to != e.To.Side {
			t.Errorf("the line %q meets the sides %v and %v, want %v and %v", l.ID, from, to, e.From.Side, e.To.Side)
		}
	}
}

func TestEveryTextIsInTheOutputs(t *testing.T) {
	want := []string{
		"System", "shop", "Storefront", "Orders", "Data", "customers", "aws-aurora", "Spare", "mail", "bills", "Alone",
		"calls", "reads", "events",
	}
	page, err := svg.Render(t.Context(), system(), svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	narrow := rows(t, system(), 90)
	for _, name := range []string{"cloud", "internet", "server"} {
		if !strings.Contains(narrow, name) || strings.Contains(string(page.Data), ">"+name+"</text>") {
			t.Errorf("want %q as a word only in the terminal", name)
		}
	}
	for _, word := range want {
		for name, shown := range map[string]string{"SVG": string(page.Data), "terminal": rows(t, system(), 0), "narrow terminal": narrow} {
			if !strings.Contains(shown, word) {
				t.Errorf("the %s does not show %q:\n%s", name, word, shown)
			}
		}
	}
	for line := range strings.SplitSeq(narrow, "\n") {
		if n := len([]rune(line)); n > 90 {
			t.Errorf("the row %q has %d columns, want at most 90", line, n)
		}
	}
}

func TestUnknownIconsKeepTheirNames(t *testing.T) {
	s := image(t, read(t, "architecture\ngroup g(logos:server)[Group]\nservice s(queue)[Queue] in g\nservice a(bus)[A] in g\n"), 0)
	muted := map[string]string{}
	for _, x := range s.Texts {
		if x.Role == diagram.MutedText {
			muted[x.Owner] = strings.Join(x.Lines, " ")
		}
	}
	if want := map[string]string{"g": "server", "a": "bus"}; !reflect.DeepEqual(muted, want) {
		t.Errorf("got the icons %v, want %v", muted, want)
	}
}

func TestBuiltInIconsArePicturesInsideTheirBoxes(t *testing.T) {
	d := read(t, first+"service web(internet)[Web] in api\n")
	d.Title = "The architecture of a shop"
	scene := image(t, d, 0)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	pixels, err := png.Draw(t.Context(), d, png.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]diagram.IconKind{
		"api": diagram.CloudIcon, "db": diagram.DatabaseIcon, "disk1": diagram.DiskIcon,
		"disk2": diagram.DiskIcon, "server": diagram.ServerIcon, "web": diagram.InternetIcon,
	}
	for _, b := range scene.Boxes {
		i := b.Icon
		if i == nil || i.Kind != want[b.ID] {
			t.Errorf("%q has icon %v, want %v", b.ID, i, want[b.ID])
			continue
		}
		delete(want, b.ID)
		r := diagram.Rect{X: b.Rect.X + i.At.X, Y: b.Rect.Y + i.At.Y, Width: i.Size, Height: i.Size}
		if !holds(b.Rect, r) {
			t.Errorf("icon at %v outside %q", r, b.ID)
		}
		for _, label := range scene.Texts {
			if cover(r, label.Rect) || label.Role == diagram.MutedText {
				t.Errorf("unexpected label %q at %v with icon at %v", label.Lines, label.Rect, r)
			}
		}
		_, group, _ := strings.Cut(string(page.Data), `<g data-id="`+b.ID+`">`)
		group, _, _ = strings.Cut(group, "</g>")
		if !strings.Contains(group, "<path ") {
			t.Errorf("missing SVG icon in %s", group)
		}
		r = outline.Place(r)
		background := pixels.Image.RGBAAt(r.X, r.Y)
		ink := 0
		for y := range r.Height {
			for x := range r.Width {
				if pixels.Image.RGBAAt(r.X+x, r.Y+y) != background {
					ink++
				}
			}
		}
		if ink == 0 {
			t.Errorf("empty PNG icon for %q", b.ID)
		}
	}
	if len(want) > 0 {
		t.Errorf("missing icons for %v", want)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, system(), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

// cancelledAfter is a context that is cancelled when it has been asked some times.
type cancelledAfter struct {
	context.Context
	left      int
	cancelled bool
}

func (c *cancelledAfter) Err() error {
	if c.left == 0 {
		c.cancelled = true
		return context.Canceled
	}
	c.left--
	return nil
}

func TestCancelledAttemptToNarrowIsNoDrawing(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = 200
	for asked := 0; ; asked++ {
		ctx := &cancelledAfter{Context: t.Context(), left: asked}
		_, err := system().Arrange(ctx, m, diagram.Options{})
		if !ctx.cancelled {
			return
		}
		if err == nil {
			t.Fatalf("a drawing cancelled at question %d has no error", asked)
		}
	}
}

func TestManyAlignmentsAndEdgesOfTheSameServices(t *testing.T) {
	d := architecture.Diagram{Services: []architecture.Service{{ID: "a"}, {ID: "b"}}}
	for range 5000 {
		d.Alignments = append(d.Alignments, architecture.Alignment{Members: []string{"a", "b"}})
		d.Edges = append(d.Edges, architecture.Edge{
			From: architecture.End{ID: "a", Side: architecture.Right}, To: architecture.End{ID: "b", Side: architecture.Left},
		})
	}
	if i := d.BrokenAlignment(); i != -1 {
		t.Errorf("alignment %d is refused, want none", i)
	}
}

func TestDiagramIsDrawnConcurrently(t *testing.T) {
	d := system()
	want := rows(t, d, 0)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
			if err != nil || strings.Join(drawn.Lines, "\n") != want {
				t.Errorf("a concurrent drawing differs, with error %v", err)
			}
		})
	}
	all.Wait()
}

func TestIndependentServicesStackOnlyWhenTheyExceedTheWidth(t *testing.T) {
	d := architecture.Diagram{Services: []architecture.Service{{ID: "one"}, {ID: "two"}}}
	free := image(t, d, 0)
	a, b := free.Nodes()["one"], free.Nodes()["two"]
	if a.Y != b.Y || a.X >= b.X {
		t.Fatalf("unconstrained services should stand side by side, got %v and %v", a, b)
	}
	exact := image(t, d, free.Size.Width)
	if exact.Size != free.Size || exact.Nodes()["two"] != b {
		t.Errorf("exact fit moved the second service from %v to %v", b, exact.Nodes()["two"])
	}
	narrow := image(t, d, free.Size.Width-1)
	if narrow.Size.Width >= free.Size.Width || narrow.Nodes()["two"].Y <= narrow.Nodes()["one"].Y {
		t.Errorf("expected a narrower stack, got %v with nodes %v", narrow.Size, narrow.Nodes())
	}
}
