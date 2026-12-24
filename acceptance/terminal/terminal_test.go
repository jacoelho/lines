package terminal_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/terminal"
)

func TestPrintedNodeIsFoundByItsCells(t *testing.T) {
	flow := func(label string) flowchart.Diagram {
		return flowchart.Diagram{
			Direction: diagram.Right,
			Nodes:     []flowchart.Node{{ID: "api"}, {ID: "db", Label: label}},
			Edges:     []flowchart.Edge{{From: "api", To: "db"}},
		}
	}

	t.Run("Unicode", func(t *testing.T) {
		out := render(t, flow("Orders"), terminal.Options{})
		text := strings.Join(out.Lines, "\n")
		db := nodeCells(t, out, "db")
		if rows := cells(out.Lines, db); !strings.Contains(strings.Join(rows, "\n"), "Orders") {
			t.Errorf("cells of db %+v hold %q, want them to contain Orders in\n%s", db, rows, text)
		}
		for _, id := range []string{"api", "db"} {
			rows := cells(out.Lines, nodeCells(t, out, id))
			for i, corner := range corners(rows) {
				if !isBoxDrawing(corner) {
					t.Errorf("corner %d of %s is %q, want a character from U+2500 to U+257F in\n%s", i, id, corner, text)
				}
			}
			var foreign []rune
			for _, r := range border(rows) {
				if !isBoxDrawing(r) {
					foreign = append(foreign, r)
				}
			}
			if len(foreign) > 1 {
				t.Errorf("border of %s holds %q, want U+2500 to U+257F except where its one edge ends, in\n%s", id, foreign, text)
			}
		}
		x, y := db.X+db.Width/2, db.Y+db.Height/2
		for id, r := range out.Nodes {
			inside := x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
			if inside != (id == "db") {
				t.Errorf("middle cell (%d,%d) of db inside %s %+v is %v, want it in db only", x, y, id, r, inside)
			}
		}
	})

	t.Run("ASCII", func(t *testing.T) {
		out := render(t, flow("数据库"), terminal.Options{Characters: terminal.ASCII})
		text := strings.Join(out.Lines, "\n")
		if i := strings.IndexFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }); i >= 0 {
			t.Errorf("output has a character outside ASCII at byte %d, want none in\n%s", i, text)
		}
		if rows := cells(out.Lines, nodeCells(t, out, "db")); !strings.Contains(strings.Join(rows, "\n"), "???") {
			t.Errorf("cells of db hold %q, want them to contain ??? in\n%s", rows, text)
		}
	})
}

func border(rows []string) []rune {
	var found []rune
	for y, row := range rows {
		line := []rune(row)
		if y == 0 || y == len(rows)-1 {
			found = append(found, line...)
		} else {
			found = append(found, line[0], line[len(line)-1])
		}
	}
	return found
}

func TestBoxWidthFollowsTheWidthOfCharacters(t *testing.T) {
	d := flowchart.Diagram{Direction: diagram.Down, Nodes: []flowchart.Node{{ID: "db", Label: "数据库"}}}
	wide := nodeCells(t, render(t, d, terminal.Options{}), "db").Width
	narrow := nodeCells(t, render(t, d, terminal.Options{TextWidth: utf8.RuneCountInString}), "db").Width
	if wide-narrow != 3 {
		t.Errorf("box is %d cells wide by default and %d with one cell for each character, want a difference of 3", wide, narrow)
	}
}

func TestFlagsTakeTheCellsThatTheCallerCounts(t *testing.T) {
	flag := string([]rune{0x1F1F5, 0x1F1F9})
	for name, count := range map[string]func(string) int{"by default": nil, "by the caller": func(text string) int {
		if strings.HasPrefix(text, flag) {
			return 2
		}
		return len([]rune(text))
	}} {
		out := render(t, flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a", Label: strings.Repeat(flag, 5)}}}, terminal.Options{TextWidth: count})
		for _, line := range out.Lines {
			if strings.Contains(line, flag) && strings.Count(line, "│") != 2 {
				t.Errorf("%s: the row of the flags has lost a border: %q", name, line)
			}
		}
		if got, want := nodeCells(t, out, "a").Width, 14; got != want {
			t.Errorf("%s: the node has %d columns, want %d for ten cells of text", name, got, want)
		}
	}
}

func TestCharactersThatMoveOtherTextDoNotReachTheTerminal(t *testing.T) {
	var label strings.Builder
	moving := []rune{0x202e, 0x2066, 0x200f, 0x2028, 0x2029, 0x1b}
	for _, r := range moving {
		label.WriteString("a" + string(r))
	}
	out := strings.Join(render(t, flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a", Label: label.String()}}}, terminal.Options{}).Lines, "\n")
	for _, r := range moving {
		if strings.ContainsRune(out, r) {
			t.Errorf("the output holds the character %U", r)
		}
	}
	if !strings.Contains(out, "a?a?a?a?a?a?") {
		t.Errorf("the label does not show a ? for each character:\n%s", out)
	}
}

func TestColourIsOptionalAndTerminalOutputNeedsNoFonts(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes:     []flowchart.Node{{ID: "api", Label: "Orders", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}},
	}
	plain := strings.Join(render(t, d, terminal.Options{}).Lines, "\n")
	coloured := strings.Join(render(t, d, terminal.Options{Coloring: terminal.Colored}).Lines, "\n")
	if strings.Contains(plain, "\x1b") {
		t.Errorf("output without Color is %q, want no ESC", plain)
	}
	if !strings.Contains(coloured, "\x1b") {
		t.Errorf("output with Color is %q, want colour codes", coloured)
	}
	codes := regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
	if got := codes.ReplaceAllString(coloured, ""); got != plain {
		t.Errorf("output with Color is %q without its codes, want %q", got, plain)
	}

	imports := goList(t, "-deps", "github.com/jacoelho/lines/render/terminal")
	for _, path := range imports {
		if path == "image/png" || path == "github.com/jacoelho/lines/render/png" || strings.HasPrefix(path, "golang.org/x/image") {
			t.Errorf("terminal imports %s, want no fonts and no PNG code", path)
		}
	}
	if !slices.Contains(imports, "github.com/jacoelho/lines/render/terminal") {
		t.Errorf("go list printed %q, want the terminal package among them", imports)
	}
}
