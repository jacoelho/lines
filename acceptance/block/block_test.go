package block_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/block"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

// The examples of the documentation page.
const (
	wideMiddle = `block
columns 1
  db(("DB"))
  blockArrowId6<["&nbsp;&nbsp;&nbsp;"]>(down)
  block:ID
    A
    B["A wide one in the middle"]
    C
  end
  space
  D
  ID --> D
  C --> D
  style B fill:#969,stroke:#333,stroke-width:4px
`
	oneRow = `block
  a b c
`
	wrapped = `block
  columns 3
  a b c d
`
	spans = `block
  columns 3
  a["A label"] b:2 c:2 d
`
	composite = `block
    block
      D
    end
    A["A: I am a wide one"]
`
	groups = `block
  columns 3
  a:3
  block:group1:2
    columns 2
    h i j k
  end
  g
  block:group2:3
    %% columns auto (default)
    l m n o p q r
  end
`
	stacked = `block
  block
    columns 1
    a["A label"] b c d
  end
`
	rounded = `block
    id1("This is the text in the box")
`
	stadium = `block
    id1(["This is the text in the box"])
`
	subroutine = `block
    id1[["This is the text in the box"]]
`
	cylinder = `block
    id1[("Database")]
`
	circle = `block
    id1(("This is the text in the circle"))
`
	asymmetric = `block
  id1>"This is the text in the box"]
`
	rhombus = `block
    id1{"This is the text in the box"}
`
	hexagon = `block
    id1{{"This is the text in the box"}}
`
	slanted = `block
  id1[/"This is the text in the box"/]
  id2[\"This is the text in the box"\]
  A[/"Christmas"\]
  B[\"Go shopping"/]
`
	doubleCircle = `block
    id1((("This is the text in the circle")))
`
	arrows = `block
  blockArrowId<["Label"]>(right)
  blockArrowId2<["Label"]>(left)
  blockArrowId3<["Label"]>(up)
  blockArrowId4<["Label"]>(down)
  blockArrowId5<["Label"]>(x)
  blockArrowId6<["Label"]>(y)
  blockArrowId7<["Label"]>(x, down)
`
	spaces = `block
  columns 3
  a space b
  c   d   e
`
	wideSpace = `block
  ida space:3 idb idc
`
	linked = `block
  A space B
  A-->B
`
	linkedWithText = `block
  A space:2 B
  A-- "X" -->B
`
	edgesAndStyles = `block
columns 1
  db(("DB"))
  blockArrowId6<["&nbsp;&nbsp;&nbsp;"]>(down)
  block:ID
    A
    B["A wide one in the middle"]
    C
  end
  space
  D
  ID --> D
  C --> D
  style B fill:#939,stroke:#333,stroke-width:4px
`
	styledBlocks = `block
  id1 space id2
  id1("Start")-->id2("Stop")
  style id1 fill:#636,stroke:#333,stroke-width:4px
  style id2 fill:#bbf,stroke:#f66,stroke-width:2px,color:#fff,stroke-dasharray: 5 5
`
	classes = `block
  A space B
  A-->B
  classDef blue fill:#6e6ce6,stroke:#333,stroke-width:4px;
  class A blue
  style B fill:#bbf,stroke:#f66,stroke-width:2px,color:#fff,stroke-dasharray: 5 5
`
	architecture = `block
  columns 3
  Frontend blockArrowId6<[" "]>(right) Backend
  space:2 down<[" "]>(down)
  Disk left<[" "]>(left) Database[("Database")]

  classDef front fill:#696,stroke:#333;
  classDef back fill:#969,stroke:#333;
  class Frontend front
  class Backend,Database back
`
	process = `block
  columns 3
  Start(("Start")) space:2
  down<[" "]>(down) space:2
  Decision{{"Make Decision"}} right<["Yes"]>(right) Process1["Process A"]
  downAgain<["No"]>(down) space r3<["Done"]>(down)
  Process2["Process B"] r2<["Done"]>(right) End(("End"))

  style Start fill:#969;
  style End fill:#696;
`
	corrected = `block
  A space B
  A --> B
`
	misplaced = `  block
    A
    style A fill#969;
`
	styled = `block
  A
  style A fill:#969,stroke:#333;

`
)

func read(t *testing.T, text string) block.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(block.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a block diagram", d.Diagram)
	}
	return drawn
}

// image arranges a diagram for images of a width, or of any width for 0.
func image(t *testing.T, d block.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d block.Diagram, width int) string {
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

// before reports whether each box ends before the next one starts, from left to right.
func before(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.X+a.Width > b.X {
			return false
		}
	}
	return true
}

// above reports whether each box ends before the next one starts, from top to bottom.
func above(t *testing.T, s diagram.Scene, ids ...string) bool {
	t.Helper()
	nodes := s.Nodes()
	for i, id := range ids[1:] {
		if a, b := nodes[ids[i]], nodes[id]; a.Width == 0 || b.Width == 0 || a.Y+a.Height > b.Y {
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

func TestTextBecomesADiagram(t *testing.T) {
	plain := func(id string) block.Block { return block.Block{ID: id} }
	for name, c := range map[string]struct {
		text string
		want block.Diagram
	}{
		"spans": {spans, block.Diagram{Columns: 3, Cells: []block.Cell{
			block.Block{ID: "a", Label: "A label"}, block.Block{ID: "b", Span: 2},
			block.Block{ID: "c", Span: 2}, plain("d"),
		}}},
		"group with a label": {"block-beta\nblock:g[\"Group\"]:2\ncolumns 1 a\nend\ncolumns 2\n", block.Diagram{Columns: 2, Cells: []block.Cell{
			block.Group{ID: "g", Label: "Group", Columns: 1, Span: 2, Cells: []block.Cell{plain("a")}},
		}}},
		"last number of columns": {"block\ncolumns 3\na space:2\ncolumns auto", block.Diagram{Cells: []block.Cell{plain("a"), block.Space{Cells: 2}}}},
		"second mention": {"block\na:2 b\na(\"New\"):3 --> c", block.Diagram{
			Cells: []block.Cell{block.Block{ID: "a", Label: "New", Shape: flowchart.Rounded, Span: 2}, plain("b"), plain("c")},
			Edges: []flowchart.Edge{{From: "a", To: "c"}},
		}},
		"chain": {"block\na--\"X\"-->b==>c x-.-x a", block.Diagram{
			Cells: []block.Cell{plain("a"), plain("b"), plain("c")},
			Edges: []flowchart.Edge{
				{From: "a", To: "b", Label: "X"}, {From: "b", To: "c", Line: flowchart.Thick},
				{From: "c", To: "a", Line: flowchart.Dotted, Tail: flowchart.TailCross, Head: flowchart.HeadCross},
			},
		}},
		"arrow": {"block\nd<[\"&nbsp;\"]>(x, down)", block.Diagram{Cells: []block.Cell{block.Arrow{ID: "d", Left: true, Right: true, Down: true}}}},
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
		"link with one dash":       {"block\n  A - B\n", 2, 5, mermaid.Syntax},
		"misplaced style":          {misplaced, 3, 17, mermaid.Syntax},
		"label without quotes":     {"block\na[Text]\n", 2, 2, mermaid.Syntax},
		"label without an end":     {"block\na[\"Text\"\n", 2, 9, mermaid.Syntax},
		"link text without quotes": {"block\na -- X --> b\n", 2, 6, mermaid.Syntax},
		"link text between bars":   {"block\na -->|X| b\n", 2, 6, mermaid.Syntax},
		"no columns":               {"block\ncolumns 0\n", 2, 1, mermaid.Syntax},
		"negative columns":         {"block\ncolumns -1\n", 2, 9, mermaid.Syntax},
		"too wide block":           {"block\na b:3\ncolumns 2\n", 2, 4, mermaid.Syntax},
		"too wide in a group":      {"block\nblock\ncolumns 1\na:2\nend\n", 4, 2, mermaid.Syntax},
		"group without an end":     {"block\n  block:g\na\n", 2, 3, mermaid.Syntax},
		"group without blocks":     {"block\nblock:g\n  end\n", 3, 3, mermaid.Syntax},
		"end without a group":      {"block\na end\n", 2, 3, mermaid.Syntax},
		"group used before":        {"block\ng --> a\nblock:g\nb\nend\n", 3, 7, mermaid.Syntax},
		"unknown side":             {"block\na<[\"x\"]>(north)\n", 2, 10, mermaid.Syntax},
		"unknown link end":         {"block\na -->\n", 2, 6, mermaid.Syntax},
		"look of a link":           {"block\na --> b\nlinkStyle 0 stroke:red\n", 3, 1, mermaid.Unsupported},
		"title in the text":        {"block\ntitle Blocks\n", 2, 1, mermaid.Unsupported},
		"unknown setting":          {"---\nconfig:\n  block:\n    rows: 3\n---\nblock\n", 4, 5, mermaid.Unsupported},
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
	a := block.Block{ID: "a"}
	for name, c := range map[string]struct {
		d  block.Diagram
		id string
	}{
		"arrow without a side": {block.Diagram{Cells: []block.Cell{block.Arrow{ID: "x"}}}, "x"},
		"too wide":             {block.Diagram{Columns: 1, Cells: []block.Cell{block.Group{ID: "g", Span: 2}}}, "g"},
		"negative span":        {block.Diagram{Cells: []block.Cell{block.Arrow{ID: "x", Up: true, Span: -1}}}, "x"},
		"negative space":       {block.Diagram{Cells: []block.Cell{block.Space{Cells: -1}}}, ""},
		"negative columns":     {block.Diagram{Cells: []block.Cell{block.Group{ID: "g", Columns: -1}}}, "g"},
		"nil cell":             {block.Diagram{Cells: make([]block.Cell, 1)}, ""},
		"ID used twice":        {block.Diagram{Cells: []block.Cell{a, block.Group{ID: "g", Cells: []block.Cell{a}}}}, "a"},
		"unknown end":          {block.Diagram{Cells: []block.Cell{a}, Edges: []flowchart.Edge{{From: "a", To: "b"}}}, "a->b"},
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
	deep := block.Group{ID: "g"}
	for i := range 101 {
		deep = block.Group{ID: fmt.Sprint("g", i), Cells: []block.Cell{deep}}
	}
	for name, c := range map[string]struct {
		d    block.Diagram
		want diagram.Quantity
	}{
		"empty cells": {block.Diagram{Cells: []block.Cell{block.Space{Cells: 1 << 40}}}, diagram.Elements},
		"spans":       {block.Diagram{Cells: []block.Cell{block.Block{ID: "a", Span: 1 << 40}}}, diagram.Elements},
		"widest span": {block.Diagram{Cells: []block.Cell{block.Block{ID: "a"}, block.Block{ID: "b", Span: math.MaxInt}}}, diagram.Elements},
		"levels":      {block.Diagram{Cells: []block.Cell{deep}}, diagram.Levels},
		"edges":       {block.Diagram{Edges: make([]flowchart.Edge, 5001)}, diagram.Edges},
	} {
		_, err := svg.Render(t.Context(), c.d, svg.Options{})
		if limit, ok := errors.AsType[*diagram.LimitError](err); !ok || limit.Quantity != c.want {
			t.Errorf("%s: got error %v, want a *diagram.LimitError for %v", name, err, c.want)
		}
	}
	text := "block\n" + strings.Repeat("block\n", 101)
	if _, err := mermaid.Parse(text, mermaid.Options{}); err == nil || !strings.Contains(err.Error(), "levels") {
		t.Errorf("got error %v, want one for the levels", err)
	}
}

func TestBlocksFillTheColumns(t *testing.T) {
	n := image(t, read(t, spans), 0).Nodes()
	a, b, c, d := n["a"], n["b"], n["c"], n["d"]
	if a.Y != b.Y || c.Y != d.Y || a.Y >= c.Y || a.X != c.X || b.X+b.Width != d.X+d.Width || b.Width <= d.Width || c.Width <= a.Width {
		t.Errorf("got the boxes %v", n)
	}
	n = image(t, read(t, groups), 0).Nodes()
	if n["a"].X != n["group2"].X || n["a"].Width != n["group2"].Width || n["g"].Height != n["group1"].Height || n["g"].X+n["g"].Width != n["a"].X+n["a"].Width {
		t.Errorf("got the boxes %v", n)
	}
	if !before(t, image(t, read(t, groups), 0), "l", "m", "n", "o", "p", "q", "r") || n["h"].X != n["j"].X || n["h"].Y != n["i"].Y || n["h"].Y >= n["j"].Y {
		t.Errorf("got the boxes %v", n)
	}
}

func TestSecondLinkBetweenNeighboursHasRoomForItsText(t *testing.T) {
	d := read(t, "block\na\nb\na --> b\na -- \"a longer text\" --> b\n")
	s := image(t, d, 0)
	n := s.Nodes()
	if len(s.Defects) > 0 || n["b"].X-n["a"].X-n["a"].Width < s.Texts[len(s.Texts)-1].Rect.Width {
		t.Errorf("got the defects %v and the boxes %v", s.Defects, n)
	}
}

func TestSpaceKeepsItsPlace(t *testing.T) {
	n := image(t, read(t, spaces), 0).Nodes()
	if n["a"].X != n["c"].X || n["b"].X != n["e"].X || n["a"].Y != n["b"].Y || n["c"].Y != n["d"].Y {
		t.Errorf("got the boxes %v", n)
	}
	s := image(t, read(t, linked), 0)
	n = s.Nodes()
	line := lineOf(t, s, "A->B")
	if gap := n["B"].X - n["A"].X - n["A"].Width; gap < n["A"].Width || len(line.Points) != 2 || line.Points[0].Y != line.Points[1].Y {
		t.Errorf("the line %v runs between %v", line, n)
	}
}

func TestGroupAndArrowOfTheFirstExample(t *testing.T) {
	d := read(t, wideMiddle)
	arrow, ok := d.Cells[1].(block.Arrow)
	if !ok || !arrow.Down || arrow.Up || arrow.Left || arrow.Right || arrow.Label != "" {
		t.Errorf("the second block is %+v, want an arrow down", d.Cells[1])
	}
	s := image(t, d, 0)
	n := s.Nodes()
	if !above(t, s, "db", "blockArrowId6", "ID", "D") || !before(t, s, "A", "B", "C") || n["B"].Width <= n["A"].Width || n["D"].Width != n["ID"].Width {
		t.Errorf("got the boxes %v", n)
	}
	for _, id := range []string{"A", "B", "C"} {
		if !holds(n["ID"], n[id]) {
			t.Errorf("%q at %v is outside of its group %v", id, n[id], n["ID"])
		}
	}
	if len(s.Areas) != 1 || s.Areas[0].ID != "blockArrowId6" || len(s.Lines) != 2 || lineOf(t, s, "C->D").Head != diagram.ArrowMarker || lineOf(t, s, "ID->D").To != "D" {
		t.Errorf("got the areas %v and the lines %v", s.Areas, s.Lines)
	}
}

func TestStylesReachTheBlocks(t *testing.T) {
	for _, b := range image(t, read(t, classes), 0).Boxes {
		if want := map[string]diagram.Color{"A": diagram.RGB(0x6e, 0x6c, 0xe6), "B": diagram.RGB(0xbb, 0xbb, 0xff)}[b.ID]; b.Style.Fill != want {
			t.Errorf("%q has the fill %v, want %v", b.ID, b.Style.Fill, want)
		}
	}
	s := image(t, read(t, "block\na<[\"x\"]>(up)\nstyle a fill:#ff0000"), 0)
	if s.Areas[0].Style.Fill != diagram.RGB(255, 0, 0) {
		t.Errorf("the arrow has the style %v", s.Areas[0].Style)
	}
}

// mixed has every shape of a cell, groups in groups, arrows to several sides, an empty row and edges of each kind.
const mixed = `---
title: A mixed table
---
block-beta
columns 3
a["First block with a text"] b<["both"]>(x, down) c{"ok?"}
block:g1["Outer"]:2
 columns 2
 d e
 block:g2["Inner one"]:2
  f space g((("round")))
 end
end
h[/"trap"\]
space:3
k:3 n<["&nbsp;"]>(up) m(["Mail"])
a -- "a long label here" --> h
f -- "short" --> g
d ==> e --> h
c --o k
g <--> k
h --> h
c -- "back again" --> d
g2 --> k
n --- m
`

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]block.Diagram{
		"wideMiddle":     read(t, wideMiddle),
		"oneRow":         read(t, oneRow),
		"wrapped":        read(t, wrapped),
		"spans":          read(t, spans),
		"composite":      read(t, composite),
		"groups":         read(t, groups),
		"stacked":        read(t, stacked),
		"rounded":        read(t, rounded),
		"stadium":        read(t, stadium),
		"subroutine":     read(t, subroutine),
		"cylinder":       read(t, cylinder),
		"circle":         read(t, circle),
		"asymmetric":     read(t, asymmetric),
		"rhombus":        read(t, rhombus),
		"hexagon":        read(t, hexagon),
		"slanted":        read(t, slanted),
		"doubleCircle":   read(t, doubleCircle),
		"arrows":         read(t, arrows),
		"spaces":         read(t, spaces),
		"wideSpace":      read(t, wideSpace),
		"linked":         read(t, linked),
		"linkedWithText": read(t, linkedWithText),
		"edgesAndStyles": read(t, edgesAndStyles),
		"styledBlocks":   read(t, styledBlocks),
		"classes":        read(t, classes),
		"architecture":   read(t, architecture),
		"process":        read(t, process),
		"corrected":      read(t, corrected),
		"styled":         read(t, styled),
		"mixed":          read(t, mixed), "empty": {Title: "Nothing"}, "empty group": {Cells: []block.Cell{block.Group{ID: "g"}}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 300, 700} {
				s := image(t, d, width)
				if len(s.Defects) > 0 {
					t.Errorf("width %d: got the defects %v, want none", width, s.Defects)
				}
				checkInside(t, s)
				for _, a := range s.Areas {
					for _, e := range a.Edges {
						if at := (diagram.Rect{X: e.To.X, Y: e.To.Y}); !holds(s.Nodes()[a.ID], at) {
							t.Errorf("the arrow %q leaves its box at %v", a.ID, at)
						}
					}
				}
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
			t.Errorf("%q at %v is outside of the drawing %v or of its container %v", b.ID, b.Rect, s.Size, rects[b.Parent])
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

func TestEveryTextIsInTheOutputs(t *testing.T) {
	d := read(t, mixed)
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"mixed", "First", "both", "ok?", "Outer", "Inner", "round", "trap", "Mail", "long", "short", "back"} {
		if !strings.Contains(string(page.Data), word) || !strings.Contains(rows(t, d, 0), word) {
			t.Errorf("%q is missing in an output", word)
		}
	}
}

func TestTerminalShowsArrowsAsLines(t *testing.T) {
	want := strings.Join([]string{
		"┌───┐                   ┌────┐",
		"│ a │  ━━━━━ Yes ━━━━▶  │ c  │",
		"└───┘                   └────┘",
		"  ┃                       ▲",
		"  ┃                       ┃",
		"  ┃                       No",
		"  ┃                       ┃",
		"  ▼                       ┃",
	}, "\n")
	d := read(t, "block\ncolumns 3\na b<[\"Yes\"]>(right) c\nd<[\" \"]>(down) space e<[\"No\"]>(up)")
	if got := rows(t, d, 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Characters: terminal.ASCII})
	if err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(drawn.Lines, "\n"); !strings.Contains(all, "= Yes =") || !strings.Contains(all, ">") || strings.Contains(all, "?") {
		t.Errorf("got the ASCII drawing\n%s", all)
	}
}

func TestCancelledDrawingStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, read(t, mixed), svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func TestDiagramIsDrawnConcurrently(t *testing.T) {
	d := read(t, mixed)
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
