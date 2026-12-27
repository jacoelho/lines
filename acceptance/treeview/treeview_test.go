package treeview_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/treeview"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

const drawn = `treeView
├── packages/
│   ├── mermaid/
│   │   ├── src/
│   │   │   ├── parser.ts
│   │   │   └── renderer.ts
│   │   └── package.json
│   └── parser/
│       └── src/
└── README.md
`

const indented = `treeView
    packages/
        mermaid/
            src/
                parser.ts
                renderer.ts
            package.json
        parser/
            src/
    README.md
`

func file(name string) treeview.Node { return treeview.Node{Name: name} }

func directory(name string, children ...treeview.Node) treeview.Node {
	return treeview.Node{Name: name, Directory: true, Children: children}
}

var packages = []treeview.Node{
	directory("packages",
		directory("mermaid", directory("src", file("parser.ts"), file("renderer.ts")), file("package.json")),
		directory("parser", directory("src"))),
	file("README.md"),
}

func read(t *testing.T, text string) treeview.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, ok := d.Diagram.(treeview.Diagram)
	if !ok {
		t.Fatalf("got a %T, want a tree view", d.Diagram)
	}
	return drawn
}

func image(t *testing.T, d treeview.Diagram) diagram.Scene {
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

func rows(t *testing.T, d diagram.Diagram, width int) string {
	t.Helper()
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(drawn.Lines, "\n")
}

func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// checkPlaces refuses a scene with something outside its size or a text on another one.
func checkPlaces(t *testing.T, s diagram.Scene) {
	t.Helper()
	inside := func(what string, r diagram.Rect) {
		if r.X < 0 || r.Y < 0 || r.X+r.Width > s.Size.Width || r.Y+r.Height > s.Size.Height {
			t.Errorf("%s at %v is outside %v", what, r, s.Size)
		}
	}
	for _, b := range s.Boxes {
		inside(b.ID, b.Rect)
	}
	for _, l := range s.Lines {
		for _, p := range l.Points {
			inside("line "+l.ID, diagram.Rect{X: p.X, Y: p.Y})
		}
	}
	for i, x := range s.Texts {
		inside(strings.Join(x.Lines, " "), x.Rect)
		for _, y := range s.Texts[i+1:] {
			if overlap(x.Rect, y.Rect) {
				t.Errorf("%q at %v covers %q at %v", x.Lines, x.Rect, y.Lines, y.Rect)
			}
		}
	}
}

func TestTextBecomesATree(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want treeview.Diagram
	}{
		"drawn":                     {drawn, treeview.Diagram{Roots: packages}},
		"drawn with heavy lines":    {strings.NewReplacer("├", "┣", "└", "┗", "│", "┃", "─", "━").Replace(drawn), treeview.Diagram{Roots: packages}},
		"drawn with hard blanks":    {strings.ReplaceAll(drawn, "│   ", "│\xc2\xa0\xc2\xa0 "), treeview.Diagram{Roots: packages}},
		"drawn with a margin":       {strings.ReplaceAll(drawn, "\n", "\n        "), treeview.Diagram{Roots: packages}},
		"drawn below its root":      {"treeView\nlib/\n├── a\n│\n└── b\n    └── c\n", treeview.Diagram{Roots: []treeview.Node{directory("lib", file("a"), treeview.Node{Name: "b", Children: []treeview.Node{file("c")}})}}},
		"drawn two columns wide":    {"treeView\n├ a/\n│ └ b\n└ c\n", treeview.Diagram{Roots: []treeview.Node{directory("a", file("b")), file("c")}}},
		"indented":                  {indented, treeview.Diagram{Roots: packages}},
		"irregular indents":         {"treeView\n   a\n     b\n    c\n\td\n  e\n", treeview.Diagram{Roots: []treeview.Node{{Name: "a", Children: []treeview.Node{file("b"), file("c"), file("d")}}, file("e")}}},
		"names":                     {"treeView-beta\n  My  Documents/\n    'a \"b\"/'\n    \"## c\" %% note\n    a%%b #35;1\n    title x\n", treeview.Diagram{Roots: []treeview.Node{directory("My  Documents", directory("a \"b\""), file("## c"), file("a%%b #1"), file("title x"))}}},
		"name that starts as title": {"treeView\n  title.txt\n", treeview.Diagram{Roots: []treeview.Node{file("title.txt")}}},
		"remarks": {"treeView\n  a.ts ## first ## one %% kept\n  b.ts icon(logos:react) :::highlight ## second\n  \"c.ts\" icon(none) icon()\n  d:::highlight\n", treeview.Diagram{Roots: []treeview.Node{
			{Name: "a.ts", Description: "first ## one %% kept"}, {Name: "b.ts", Emphasis: treeview.Highlighted, Description: "second"}, file("c.ts"), file("d:::highlight"),
		}}},
		"statements before the tree": {"treeView\n  title Project\n  accTitle: Files\n  accDescr {\n    two\n    lines\n  }\n  %% note\n  a\n", treeview.Diagram{
			Title: "Project", Accessible: diagram.Accessible{Title: "Files", Description: "two\nlines"}, Roots: []treeview.Node{file("a")},
		}},
		"settings that are looks": {"---\ntitle: Front\nconfig:\n  treeView:\n    showIcons: true\n    defaultIconPack: material-icon-theme\n    filenameIcons:\n      Dockerfile: docker\n    extensionIcons:\n      .ts: typescript\n      .txt: none\n    rowIndent: 80\n  themeVariables:\n    treeView:\n      labelColor: '#FF0000'\n---\ntreeView\n  a\n", treeview.Diagram{
			Title: "Front", Roots: []treeview.Node{file("a")},
		}},
		"no nodes": {"treeView\n", treeview.Diagram{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := read(t, c.text); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTextIsRefusedWhereItIsWrong(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want mermaid.Error
	}{
		"text after the keyword":         {"treeView src/", mermaid.Error{Reason: mermaid.Syntax, Line: 1, Column: 10, Text: "src/"}},
		"branch without a name":          {"treeView\n├── a\n│   └── \n└── b", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 5, Text: "└──"}},
		"indent without a branch":        {"treeView\n├── a/\n    b", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 5, Text: "b"}},
		"name after an upright":          {"treeView\n├── a/\n│   b", mermaid.Error{Reason: mermaid.Syntax, Line: 3, Column: 1, Text: "│   b"}},
		"open quote":                     {"treeView\n  \"a", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 3, Text: `"a`}},
		"empty name":                     {"treeView\n  \"\"", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 3, Text: `""`}},
		"open icon":                      {"treeView\n  a icon(b", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 5, Text: "icon(b"}},
		"remark joined to a quote":       {"treeView\n  \"a\"## b", mermaid.Error{Reason: mermaid.Syntax, Line: 2, Column: 6, Text: "## b"}},
		"class without a meaning":        {"treeView\n  a :::new", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 5, Text: ":::new"}},
		"two nodes on a line":            {"treeView\n  \"a\" b", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 7, Text: "b"}},
		"remark on a line of its own":    {"treeView\n  a\n  ## b", mermaid.Error{Reason: mermaid.Unsupported, Line: 3, Column: 3, Text: "## b"}},
		"setting that nobody knows":      {"---\nconfig:\n  treeView:\n    folders: true\n---\ntreeView\n  a", mermaid.Error{Reason: mermaid.Unsupported, Line: 4, Column: 5, Text: "folders: true"}},
		"directive that would be a name": {"treeView\n  \"a\" %%{init: {}}%%", mermaid.Error{Reason: mermaid.Unsupported, Line: 2, Column: 7, Text: "%%{init: {}}%%"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mermaid.Parse(c.text, mermaid.Options{})
			if got, ok := errors.AsType[*mermaid.Error](err); !ok || *got != c.want {
				t.Errorf("got %v, want %v", err, &c.want)
			}
		})
	}
}

func TestTerminalDrawsWhatCanBeReadAgain(t *testing.T) {
	want := strings.Join([]string{
		"packages/",
		"├── mermaid/",
		"│   ├── src/",
		"│   │   ├── parser.ts",
		"│   │   └── renderer.ts",
		"│   └── package.json",
		"└── parser/",
		"    └── src/",
		"README.md",
	}, "\n")
	got := rows(t, treeview.Diagram{Roots: packages}, 0)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if again := read(t, "treeView\n"+got); !reflect.DeepEqual(again.Roots, packages) {
		t.Errorf("read again: got %+v, want %+v", again.Roots, packages)
	}
}

func TestTerminalMarksAHighlightedNode(t *testing.T) {
	d := read(t, "treeView\n  src/\n    App.tsx :::highlight ## main component\n    index.ts ## entry point\n")
	want := "src/\n├── * App.tsx  main component\n└── index.ts  entry point"
	if got := rows(t, d, 0); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDescriptionWrapsBesideOrBelowItsName(t *testing.T) {
	d := read(t, "treeView\n  src/\n    main.go ## starts the program and waits for a signal\n    a_file_with_a_long_name.go ## holds everything\n")
	want := strings.Join([]string{
		"src/",
		"├── main.go  starts the",
		"│            program and waits",
		"│            for a signal",
		"└── a_file_with_a_long_name.go",
		"        holds everything",
	}, "\n")
	if got := rows(t, d, 30); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func textAt(t *testing.T, s diagram.Scene, line string) diagram.Text {
	t.Helper()
	i := slices.IndexFunc(s.Texts, func(x diagram.Text) bool { return x.Lines[0] == line })
	if i < 0 {
		t.Fatalf("%q is not drawn", line)
	}
	return s.Texts[i]
}

func TestRowsFollowTheTree(t *testing.T) {
	s := image(t, treeview.Diagram{Roots: packages})
	var names []string
	depths := []int{0, 1, 2, 3, 3, 2, 1, 2, 0}
	step := textAt(t, s, "mermaid/").Rect.X - textAt(t, s, "packages/").Rect.X
	if step <= 0 || len(s.Texts) != len(depths) {
		t.Fatalf("got a step of %d and %d texts, want %d", step, len(s.Texts), len(depths))
	}
	for i, x := range s.Texts {
		names = append(names, x.Lines[0])
		if got := (x.Rect.X - s.Texts[0].Rect.X) / step; got != depths[i] {
			t.Errorf("%q is at depth %d, want %d", x.Lines, got, depths[i])
		}
		if i > 0 && x.Rect.Y < s.Texts[i-1].Rect.Y+s.Texts[i-1].Rect.Height {
			t.Errorf("%q is not below %q", x.Lines, s.Texts[i-1].Lines)
		}
	}
	if want := strings.Fields("packages/ mermaid/ src/ parser.ts renderer.ts package.json parser/ src/ README.md"); !slices.Equal(names, want) {
		t.Errorf("got %q, want %q", names, want)
	}
	if len(s.Lines) != 7 {
		t.Errorf("got %d guides, want one for each of the 7 nodes with a parent", len(s.Lines))
	}
}

func TestGuidesEndBeforeTheNamesOfTheChildren(t *testing.T) {
	s := image(t, read(t, "treeView\n a/\n  b :::highlight\n  c/\n   d\n"))
	for i, name := range []string{"b", "c/", "d"} {
		x, points := textAt(t, s, name).Rect, s.Lines[i].Points
		end := points[len(points)-1]
		if end.X >= x.X || end.Y <= x.Y || end.Y >= x.Y+x.Height {
			t.Errorf("the guide to %q ends at %v, and the name is at %v", name, end, x)
		}
	}
	if b := s.Boxes; len(b) != 1 || !overlap(b[0].Rect, textAt(t, s, "b").Rect) || overlap(b[0].Rect, textAt(t, s, "c/").Rect) {
		t.Errorf("got the boxes %+v, want one behind b", b)
	}
}

func wide() treeview.Diagram {
	return treeview.Diagram{Title: "A title of words", Roots: []treeview.Node{
		{Name: "", Directory: true, Description: "the top of the whole file system", Children: []treeview.Node{
			{Name: "a name with many words and a/path/in/it", Emphasis: treeview.Highlighted, Description: "first remark\nline", Children: []treeview.Node{file("deep"), {Name: "two\nlines", Emphasis: treeview.Highlighted}}},
			directory("last"),
		}},
	}}
}

func TestEveryTextIsDrawnInItsPlace(t *testing.T) {
	d := wide()
	checkPlaces(t, image(t, d))
	for _, width := range []int{0, 12, 25, 40, 100} {
		got := strings.Fields(strings.NewReplacer("/", " ", "*", " ").Replace(rows(t, d, width)))
		for word := range strings.FieldsSeq("A title of words the top whole file system name with many and a path in it first remark line deep two lines last") {
			if !slices.Contains(got, word) {
				t.Errorf("width %d: %q is not drawn in\n%s", width, word, rows(t, d, width))
			}
		}
	}
	document, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{">/<", ">the top of the whole file system<", ">deep<", ">two<", ">lines<", ">last/<"} {
		if !strings.Contains(string(document.Data), part) {
			t.Errorf("%s is not in the document", part)
		}
	}
}

func TestValueThatIsNoTreeIsRefused(t *testing.T) {
	loop := []treeview.Node{{Name: "a"}}
	loop[0].Children = loop
	many := make([]treeview.Node, 5001)
	for i := range many {
		many[i].Name = strconv.Itoa(i)
	}
	for name, c := range map[string]struct {
		d    treeview.Diagram
		want error
	}{
		"no name":            {treeview.Diagram{Roots: []treeview.Node{directory("a", file(""))}}, &diagram.InvalidError{ID: "node-2", Reason: "a node that is no directory has a name"}},
		"unknown emphasis":   {treeview.Diagram{Roots: []treeview.Node{{Name: "a", Emphasis: -1}}}, &diagram.InvalidError{ID: "a", Reason: "treeview.Emphasis has no value -1"}},
		"too many nodes":     {treeview.Diagram{Roots: many}, &diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
		"node inside itself": {treeview.Diagram{Roots: loop}, &diagram.LimitError{Quantity: diagram.Elements, Got: 5001, Max: 5000}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := svg.Render(t.Context(), c.d, svg.Options{}); err == nil || err.Error() != c.want.Error() {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestArrangingStopsWithItsContext(t *testing.T) {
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
	if _, err := (treeview.Diagram{Roots: packages}).Arrange(ctx, m, diagram.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}

func TestSecondDrawingIsTheSame(t *testing.T) {
	if first, second := image(t, wide()), image(t, wide()); !reflect.DeepEqual(first, second) {
		t.Error("the second scene differs from the first")
	}
}
