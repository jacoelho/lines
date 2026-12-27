package info_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func TestInfoIsOneRoundedNode(t *testing.T) {
	node := []flowchart.Node{{ID: "info", Label: "Mermaid 13", Shape: flowchart.Rounded}}
	for name, c := range map[string]struct {
		text string
		want flowchart.Diagram
	}{
		"alone":              {"info", flowchart.Diagram{Nodes: node}},
		"show":               {"info showInfo %% c\n%% d\n", flowchart.Diagram{Nodes: node}},
		"show on a line":     {"info\n\n  showInfo\n", flowchart.Diagram{Nodes: node}},
		"title":              {"info title Version\n", flowchart.Diagram{Title: "Version", Nodes: node}},
		"title in the front": {"---\ntitle: Front\n---\ninfo\n", flowchart.Diagram{Title: "Front", Nodes: node}},
		"title and description": {"info\nshowInfo\ntitle Version\naccTitle: Short\naccDescr: Long\n", flowchart.Diagram{
			Title: "Version", Accessible: diagram.Accessible{Title: "Short", Description: "Long"}, Nodes: node,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := mermaid.Parse(c.text, mermaid.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(d.Diagram, diagram.Diagram(c.want)) {
				t.Errorf("got %+v, want %+v", d.Diagram, c.want)
			}
		})
	}
}

func TestInfoShowsTheVersion(t *testing.T) {
	d, err := mermaid.Parse("info", mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"╭────────────╮", "│ Mermaid 13 │", "╰────────────╯"}; !slices.Equal(drawn.Lines, want) {
		t.Errorf("got %q, want %q", drawn.Lines, want)
	}
	page, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page.Data), ">Mermaid 13<") {
		t.Error("the SVG does not show the version")
	}
}

func TestRefusedTextNamesItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		line, column int
	}{
		"word":              {"info hello\n", 1, 6},
		"word after show":   {"info showInfo now\n", 1, 15},
		"show twice":        {"info showInfo\nshowInfo\n", 2, 1},
		"show after title":  {"info\ntitle A\nshowInfo\n", 3, 1},
		"word after a line": {"info\nshow\n", 2, 1},
	} {
		_, err := mermaid.Parse(c.text, mermaid.Options{})
		refused, ok := errors.AsType[*mermaid.Error](err)
		if !ok || refused.Reason != mermaid.Syntax || refused.Line != c.line || refused.Column != c.column {
			t.Errorf("%s: got error %v, want a syntax error at line %d, column %d", name, err, c.line, c.column)
		}
	}
}
