package mindmap_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/mindmap"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func read(t *testing.T, text string) mindmap.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(mindmap.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a mind map", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d mindmap.Diagram, width int) diagram.Scene {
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

func rows(t *testing.T, d diagram.Diagram, width int) []string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Lines
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// checkApart checks that all is inside the drawing, that boxes and texts are apart, and that a line crosses no box but
// those at its ends.
func checkApart(t *testing.T, s diagram.Scene) {
	t.Helper()
	inside := func(what string, r diagram.Rect) {
		if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
			t.Errorf("%s at %v is outside %v", what, r, s.Size)
		}
	}
	for i, b := range s.Boxes {
		inside(b.ID, b.Rect)
		for _, o := range s.Boxes[i+1:] {
			if overlap(b.Rect, o.Rect) {
				t.Errorf("%s at %v covers %s at %v", b.ID, b.Rect, o.ID, o.Rect)
			}
		}
	}
	for i, x := range s.Texts {
		inside(x.Lines[0], x.Rect)
		for _, o := range s.Texts[i+1:] {
			if overlap(x.Rect, o.Rect) {
				t.Errorf("%q covers %q", x.Lines, o.Lines)
			}
		}
	}
	for _, l := range s.Lines {
		for i, to := range l.Points {
			inside(l.ID, diagram.Rect{X: to.X, Y: to.Y})
			if i == 0 {
				continue
			}
			from := l.Points[i-1]
			if from.X != to.X && from.Y != to.Y {
				t.Errorf("%s has the slanted part %v to %v", l.ID, from, to)
			}
			part := diagram.Rect{X: min(from.X, to.X), Y: min(from.Y, to.Y), Width: max(from.X, to.X) - min(from.X, to.X), Height: max(from.Y, to.Y) - min(from.Y, to.Y)}
			for _, b := range s.Boxes {
				if b.ID != l.From && b.ID != l.To && overlap(part, b.Rect) {
					t.Errorf("%s crosses %s", l.ID, b.ID)
				}
			}
		}
	}
}

// checkWords checks that a terminal drawing has every word of the texts.
func checkWords(t *testing.T, lines []string, texts ...string) {
	t.Helper()
	shown := strings.Join(lines, "\n")
	for _, text := range texts {
		for word := range strings.FieldsSeq(text) {
			if !strings.Contains(shown, word) {
				t.Errorf("the terminal does not show %q of %q:\n%s", word, text, shown)
			}
		}
	}
}

func checkRefused(t *testing.T, text string, line, column int, reason mermaid.Reason) {
	t.Helper()
	_, err := mermaid.Parse(text, mermaid.Options{})
	refused, ok := errors.AsType[*mermaid.Error](err)
	if !ok || refused.Reason != reason || refused.Line != line || refused.Column != column {
		t.Errorf("got error %v, want %v at line %d, column %d", err, reason, line, column)
	}
}

func checkCancelled(t *testing.T, d diagram.Diagram) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svg.Render(ctx, d, svg.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

const opening = "mindmap\n  root((mindmap))\n    Origins\n      Long history\n      ::icon(fa fa-book)\n      Popularisation\n        British popular psychology author Tony Buzan\n    Research\n      On effectiveness<br/>and features\n      On Automatic creation\n        Uses\n            Creative techniques\n            Strategic planning\n            Argument mapping\n    Tools\n      Pen and paper\n      Mermaid\n"

func plain(text string, below ...mindmap.Topic) mindmap.Topic {
	return mindmap.Topic{Text: text, Topics: below}
}

func shaped(text string, shape mindmap.Shape) mindmap.Topic {
	return mindmap.Topic{Text: text, Shape: shape}
}

func texts(topic mindmap.Topic) []string {
	all := []string{topic.Text}
	for _, below := range topic.Topics {
		all = append(all, texts(below)...)
	}
	return all
}

func TestTextBecomesAMindMap(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want mindmap.Diagram
	}{
		"nested topics": {opening, mindmap.Diagram{Root: mindmap.Topic{Text: "mindmap", Shape: mindmap.Circle, Topics: []mindmap.Topic{
			plain("Origins", plain("Long history"), plain("Popularisation", plain("British popular psychology author Tony Buzan"))),
			plain("Research", plain("On effectiveness\nand features"), plain("On Automatic creation", plain("Uses", plain("Creative techniques"), plain("Strategic planning"), plain("Argument mapping")))),
			plain("Tools", plain("Pen and paper"), plain("Mermaid")),
		}}}},
		"shapes": {"mindmap\n  a\n    b[B]\n    (C)\n    d((D))\n    e))E((\n    f)F(\n    g{{G}}\n", mindmap.Diagram{Root: plain("a",
			shaped("B", mindmap.Square), shaped("C", mindmap.Rounded), shaped("D", mindmap.Circle),
			shaped("E", mindmap.Bang), shaped("F", mindmap.Cloud), shaped("G", mindmap.Hexagon),
		)}},
		"unclear indents":          {"mindmap\nRoot\n    A\n        B\n      C\n", mindmap.Diagram{Root: plain("Root", plain("A", plain("B"), plain("C")))}},
		"root beside the keyword":  {"mindmap Root\n    A\n", mindmap.Diagram{Root: plain("Root", plain("A"))}},
		"empty lines and comments": {"mindmap\n\n  A\n%% note\n\n    B[b] %% note\n", mindmap.Diagram{Root: plain("A", shaped("b", mindmap.Square))}},
		"classes":                  {"mindmap\n  A\n    B\n    :::urgent large\n    C\n", mindmap.Diagram{Root: plain("A", plain("B"), plain("C"))}},
		"quoted text":              {"mindmap\n  a[\"f(x) [1]\nnext\"]\n", mindmap.Diagram{Root: shaped("f(x) [1]\nnext", mindmap.Square)}},
		"Markdown":                 {"mindmap\n  a[\"`**Root** with\n  *two* lines, 2 * 3`\"]\n", mindmap.Diagram{Root: shaped("Root with\ntwo lines, 2 * 3", mindmap.Square)}},
		"words of other kinds":     {"mindmap\n  title A\n    accTitle: B\n", mindmap.Diagram{Root: plain("title A", plain("accTitle: B"))}},
		"title and settings":       {"---\ntitle: Plan\nconfig:\n  layout: tidy-tree\n  mindmap:\n    colorBy: depth\n    maxNodeWidth: 90\n---\nmindmap\n  A\n", mindmap.Diagram{Title: "Plan", Coloring: mindmap.ByDepth, Root: plain("A")}},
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
		"no topic":               {"mindmap\n\n", 1, 1, mermaid.Syntax},
		"second root":            {"mindmap\n  a\n  b\n", 3, 3, mermaid.Syntax},
		"root indented less":     {"mindmap\n    a\n      b\n  c\n", 4, 3, mermaid.Syntax},
		"icon before a topic":    {"mindmap\n  ::icon(fa)\n  a\n", 2, 3, mermaid.Syntax},
		"shape without an end":   {"mindmap\n  a[text\n", 2, 4, mermaid.Syntax},
		"shape with a wrong end": {"mindmap\n  a[text)\n", 2, 9, mermaid.Syntax},
		"shape without a text":   {"mindmap\n  a[]\n", 2, 4, mermaid.Syntax},
		"text after a shape":     {"mindmap\n  a[b] c\n", 2, 8, mermaid.Syntax},
		"unknown setting":        {"---\nconfig:\n  mindmap:\n    size: 2\n---\nmindmap\n  a\n", 4, 5, mermaid.Unsupported},
		"unknown colouring":      {"---\nconfig:\n  mindmap:\n    colorBy: mood\n---\nmindmap\n  a\n", 4, 5, mermaid.Unsupported},
	} {
		t.Run(name, func(t *testing.T) { checkRefused(t, c.text, c.line, c.column, c.reason) })
	}
}

func TestInvalidMindMapIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		d  mindmap.Diagram
		id string
	}{
		"empty":           {mindmap.Diagram{}, "0"},
		"no text":         {mindmap.Diagram{Root: plain("a", plain("b"), plain("c", plain("")))}, "0.1.0"},
		"unknown shape":   {mindmap.Diagram{Root: plain("a", shaped("b", 99))}, "0.0"},
		"unknown colours": {mindmap.Diagram{Coloring: -1, Root: plain("a")}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), c.d, svg.Options{})
			if invalid, ok := errors.AsType[*diagram.InvalidError](err); !ok || invalid.ID != c.id {
				t.Errorf("got error %v, want a *diagram.InvalidError for %q", err, c.id)
			}
		})
	}
}

func chain(levels int) mindmap.Topic {
	topic := plain("end")
	for range levels {
		topic = plain("x", topic)
	}
	return topic
}

func TestMindMapIsBounded(t *testing.T) {
	wide := plain("root", slices.Repeat([]mindmap.Topic{plain("x")}, 5000)...)
	for name, c := range map[string]struct {
		root mindmap.Topic
		want diagram.LimitError
	}{
		"topics": {wide, diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
		"levels": {chain(201), diagram.LimitError{Quantity: diagram.Levels, Got: 201, Max: 200}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), mindmap.Diagram{Root: c.root}, svg.Options{})
			if got, ok := errors.AsType[*diagram.LimitError](err); !ok || *got != c.want {
				t.Errorf("got error %v, want %v", err, &c.want)
			}
		})
	}
	if _, err := svg.Render(t.Context(), mindmap.Diagram{Root: chain(200)}, svg.Options{}); err != nil {
		t.Errorf("200 levels: %v", err)
	}
}

func TestBranchesStandOnBothSidesInOrder(t *testing.T) {
	nodes := image(t, read(t, "mindmap\n  r[Root]\n    a[A]\n      a1[A1]\n      a2[A2]\n    b[B]\n    c[C]\n      c1[C1]\n    d[D]\n"), 0).Nodes()
	root := nodes["0"]
	var right, left []string
	for _, id := range []string{"0.0", "0.1", "0.2", "0.3"} {
		switch {
		case nodes[id].X >= root.X+root.Width:
			right = append(right, id)
		case nodes[id].X+nodes[id].Width <= root.X:
			left = append(left, id)
		}
	}
	if !slices.Equal(right, []string{"0.0", "0.1"}) || !slices.Equal(left, []string{"0.2", "0.3"}) {
		t.Errorf("got %q on the right and %q on the left, want half on each side", right, left)
	}
	for _, pair := range [][2]string{{"0.0", "0.1"}, {"0.2", "0.3"}, {"0.0.0", "0.0.1"}} {
		if a, b := nodes[pair[0]], nodes[pair[1]]; a.Y+a.Height > b.Y {
			t.Errorf("%s at %v is not above %s at %v", pair[0], a, pair[1], b)
		}
	}
	if nodes["0.0.0"].X < nodes["0.0"].X+nodes["0.0"].Width || nodes["0.2.0"].X+nodes["0.2.0"].Width > nodes["0.2"].X {
		t.Error("a topic does not stand further out than the one that it branches out from")
	}
}

func TestBranchesLeaveSeparatePointsOnTheRoot(t *testing.T) {
	s := image(t, read(t, "mindmap\n  root((Plan))\n    A\n    B\n    C\n    D\n"), 0)
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	starts := map[outline.Point]string{}
	for _, e := range outline.Draw(s, face).Elements {
		if !strings.HasPrefix(e.ID, "0->") {
			continue
		}
		path := e.Marks[0].Path
		if len(path) != 2 || path[0].Verb != outline.MoveTo || path[1].Verb != outline.CurveTo {
			t.Fatalf("%s is not a single curve: %v", e.ID, path)
		}
		start, curve := path[0].Points[0], path[1].Points
		if start.Y != curve[0].Y || curve[1].Y != curve[2].Y {
			t.Errorf("%s does not meet both topics horizontally", e.ID)
		}
		if other, ok := starts[start]; ok {
			t.Errorf("%s covers the start of %s", e.ID, other)
		}
		starts[start] = e.ID
	}
	if len(starts) != 4 {
		t.Errorf("got %d distinct branches, want 4", len(starts))
	}
}

func TestOnlyUnshapedParentsGetDefaultFrames(t *testing.T) {
	d := read(t, "mindmap\n  Root\n    A\n      Leaf\n    [B]\n      Leaf\n    C\n      Leaf\n")
	d.Root.Topics[2].Shape = mindmap.Plain
	want := map[string]diagram.Shape{
		"0": diagram.Rounded, "0.0": diagram.Rounded, "0.0.0": diagram.PlainText,
		"0.1": diagram.Rectangle, "0.2": diagram.PlainText,
	}
	for _, box := range image(t, d, 0).Boxes {
		if shape, ok := want[box.ID]; ok {
			if box.Shape != shape {
				t.Errorf("%s has shape %v, want %v", box.ID, box.Shape, shape)
			}
			delete(want, box.ID)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing topics %v", want)
	}
}

func TestMiddleTopicOfThreeHasAStraightBranch(t *testing.T) {
	d := mindmap.Diagram{Root: plain("r", plain("Marketing", plain("one\ntwo\nthree"), plain("media"), shaped("party", mindmap.Bang)))}
	for _, l := range image(t, d, 0).Lines {
		if l.To == "0.0.1" && len(l.Points) != 2 {
			t.Errorf("the line to the middle topic has the points %v, want a straight one", l.Points)
		}
	}
}

func TestLinesOfAPlainTopicAreAlignedAtItsBranch(t *testing.T) {
	d := mindmap.Diagram{Root: shaped("r", mindmap.Square)}
	d.Root.Topics = []mindmap.Topic{plain("a longer line\nshort"), plain("a longer line\nshort")}
	var starts, ends []int
	for _, x := range image(t, d, 0).Texts {
		switch x.Owner {
		case "0.0":
			starts = append(starts, x.Rect.X)
		case "0.1":
			ends = append(ends, x.Rect.X+x.Rect.Width)
		}
	}
	if len(starts) != 2 || starts[0] != starts[1] {
		t.Errorf("the lines on the right start at %v, want the same place", starts)
	}
	if len(ends) != 2 || ends[0] != ends[1] {
		t.Errorf("the lines on the left end at %v, want the same place", ends)
	}
}

func TestTopicsShareColoursByBranchOrDepth(t *testing.T) {
	d := read(t, "mindmap\n  r\n    a\n      a1\n        a2\n    b\n      b1\n")
	for coloring, want := range map[mindmap.Coloring]map[string]int{
		mindmap.ByBranch: {"0": 0, "0.0": 1, "0.0.0": 1, "0.0.0.0": 1, "0.1": 2, "0.1.0": 2},
		mindmap.ByDepth:  {"0": 0, "0.0": 1, "0.0.0": 2, "0.0.0.0": 3, "0.1": 1, "0.1.0": 2},
	} {
		d.Coloring = coloring
		s := image(t, d, 0)
		for _, b := range s.Boxes {
			if b.Style.Series != want[b.ID] {
				t.Errorf("colouring %d: %s has the colour %d, want %d", coloring, b.ID, b.Style.Series, want[b.ID])
			}
		}
		for _, l := range s.Lines {
			if l.Style.Series != want[l.To] {
				t.Errorf("colouring %d: the line to %s has the colour %d, want %d", coloring, l.To, l.Style.Series, want[l.To])
			}
		}
	}
}

func dense() mindmap.Diagram {
	root := shaped("Everything about the subject", mindmap.Circle)
	for i := range 7 {
		branch := shaped("Branch with a longer name", mindmap.Shape(i))
		for k := range i {
			leaf := shaped(strings.Repeat("some words ", k+1), mindmap.Shape((i+k)%7))
			branch.Topics = append(branch.Topics, leaf, plain("inner", leaf, plain("one\ntwo\nthree")))
		}
		root.Topics = append(root.Topics, branch)
	}
	return mindmap.Diagram{Title: "Dense", Root: root}
}

func TestEverythingStaysInsideAndApart(t *testing.T) {
	for name, d := range map[string]mindmap.Diagram{
		"dense":     dense(),
		"opening":   read(t, opening),
		"alone":     {Root: plain("Root")},
		"long word": {Root: plain("a", plain(strings.Repeat("x", 300)), shaped(strings.Repeat("words ", 200), mindmap.Circle))},
	} {
		t.Run(name, func(t *testing.T) {
			for _, width := range []int{0, 400, 1000} {
				s := image(t, d, width)
				checkApart(t, s)
				if again := image(t, d, width); !reflect.DeepEqual(again, s) {
					t.Errorf("at width %d a second drawing differs", width)
				}
			}
			for _, width := range []int{0, 40, 120} {
				if name != "long word" {
					checkWords(t, rows(t, d, width), texts(d.Root)...)
				}
			}
		})
	}
}

func TestTerminalFitsItsWidth(t *testing.T) {
	for _, width := range []int{80, 100, 140} {
		for _, line := range rows(t, read(t, opening), width) {
			if n := len([]rune(line)); n > width {
				t.Errorf("the row %q has %d columns, want at most %d", line, n, width)
			}
		}
	}
}

func TestTerminalDrawsTopicsAsATree(t *testing.T) {
	got := rows(t, read(t, "mindmap\n  Root\n    A\n      B\n      c))C((\n"), 0)
	want := []string{
		"               ┌─ B",
		" Root ──── A ──┤",
		"               │ ┌─────┐",
		"               └─┤ ✸ C │",
		"                 └─────┘",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCancelledDrawingStops(t *testing.T) { checkCancelled(t, dense()) }

func TestMarkdownTextLosesTheSignsAroundItsWords(t *testing.T) {
	for text, want := range map[string]string{
		"__strong__ _em_":     "strong em",
		"**bold *and* both**": "bold and both",
		"**A** or **B**":      "A or B",
		"__A__ or __B__":      "A or B",
		"snake_case_name":     "snake_case_name",
		"2 * 3 * 4":           "2 * 3 * 4",
	} {
		if got := read(t, "mindmap\n  a[\"`"+text+"`\"]\n").Root.Text; got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
}

func TestOddBranchesKeepTheFirstTopicOnItsOwnSide(t *testing.T) {
	s := image(t, read(t, "mindmap\n  root((Holiday))\n    Beach\n    Mountains\n    City\n"), 0)
	nodes := s.Nodes()
	root := nodes["0"]
	if nodes["0.0"].X < root.X+root.Width || nodes["0.1"].X >= root.X || nodes["0.2"].X >= root.X {
		t.Errorf("unbalanced branches %v", nodes)
	}
	for _, line := range s.Lines {
		if line.Stroke == diagram.Thick || line.Layer >= s.Boxes[0].Layer {
			t.Errorf("branch obscures the central outline: %v", line)
		}
	}
}
