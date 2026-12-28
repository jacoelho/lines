package styles_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/block"
	"github.com/jacoelho/lines/diagram/cynefin"
	"github.com/jacoelho/lines/diagram/entity"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/terminal"
)

var night = diagram.Theme{
	Background: diagram.RGB(0, 0, 0), NodeFill: diagram.RGB(0x20, 0x20, 0x20), Text: diagram.RGB(0xee, 0xee, 0xee),
}

func elementsOf(t *testing.T, d diagram.Diagram, id string) []*element {
	t.Helper()
	var found []*element
	for _, group := range parseSVG(t, renderSVG(t, d).Data).withID(id) {
		found = append(found, group.all()...)
	}
	return found
}

func fillOfText(t *testing.T, d diagram.Diagram, id string) string {
	t.Helper()
	for _, e := range elementsOf(t, d, id) {
		if e.name == "text" {
			return e.fill()
		}
	}
	t.Fatalf("no text in %q", id)
	return ""
}

func TestThemeGivesThePageVariablesTheirValues(t *testing.T) {
	d := diagram.Themed{Diagram: flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n"}}}, Theme: night}
	if got, want := fillOfText(t, d, "n"), "var(--lines-text, #eeeeee)"; got != want {
		t.Errorf("text has the colour %q, want %q", got, want)
	}
	d.Theme.NodeText = diagram.RGB(0xff, 0xff, 0)
	if got, want := fillOfText(t, d, "n"), "var(--lines-text, #ffff00)"; got != want {
		t.Errorf("text has the colour %q, want %q", got, want)
	}
	if document := string(renderSVG(t, d).Data); !strings.Contains(document, "var(--lines-background, #000000)") {
		t.Errorf("no background of the theme in\n%s", document)
	}
}

func TestTextStaysReadableOnTheFillOfItsNode(t *testing.T) {
	for _, c := range []struct {
		name  string
		theme diagram.Theme
		style diagram.Style
		want  string
	}{
		{"light text of the theme on a pale fill", night, diagram.Style{Fill: diagram.RGB(0xff, 0xee, 0xff)}, "#1c2333"},
		{"dark text of the theme on a dark fill", diagram.Theme{}, diagram.Style{Fill: diagram.RGB(0, 0, 0x80)}, "#ffffff"},
		{"blue needs black for small text", diagram.Theme{}, diagram.Style{Fill: diagram.RGB(0x25, 0x7d, 0xe0)}, "#000000"},
		{"green needs white for small text", diagram.Theme{}, diagram.Style{Fill: diagram.RGB(0, 0x8a, 0x17)}, "#ffffff"},
		{"text of the theme that can be read", night, diagram.Style{Fill: diagram.RGB(0x80, 0, 0)}, "#eeeeee"},
		{"text with a colour of its own", night, diagram.Style{Fill: diagram.RGB(0xff, 0xff, 0xff), Text: diagram.RGB(0xfa, 0xfa, 0xfa)}, "#fafafa"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := diagram.Themed{Diagram: flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Style: c.style}}}, Theme: c.theme}
			if got := fillOfText(t, d, "n"); got != c.want {
				t.Errorf("text has the colour %q, want %q", got, c.want)
			}
		})
	}
}

func TestTerminalKeepsItsColours(t *testing.T) {
	d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n"}}}
	plain := render(t, d, terminal.Options{Coloring: terminal.Colored})
	if got := render(t, diagram.Themed{Diagram: d, Theme: night}, terminal.Options{Coloring: terminal.Colored}); !reflect.DeepEqual(got.Lines, plain.Lines) {
		t.Errorf("got  %q\nwant %q", got.Lines, plain.Lines)
	}
}

func TestLabelOfAnEdgeStandsOnTheBackgroundWhenANodeHasItsID(t *testing.T) {
	d := flowchart.Diagram{
		Nodes: []flowchart.Node{{ID: "x", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}, {ID: "a"}, {ID: "b"}},
		Edges: []flowchart.Edge{{ID: "x", From: "a", To: "b", Label: "calls"}},
	}
	red := 0
	for _, e := range elementsOf(t, d, "x") {
		if e.fill() == "#ff0000" {
			red++
		}
	}
	if red != 1 {
		t.Errorf("%d shapes are red, want only the node", red)
	}
	for _, group := range parseSVG(t, renderSVG(t, d).Data).withID("x") {
		written, shapes := "", map[string]bool{}
		for _, e := range group.all() {
			written += e.text
			shapes[e.name] = true
		}
		if want := map[bool]string{true: "calls", false: "x"}[shapes["path"]]; written != want {
			t.Errorf("an element holds the text %q, want %q", written, want)
		}
	}
}

func TestNameOfAnEntityHasTheColourOfAHeader(t *testing.T) {
	d := diagram.Themed{
		Diagram: entity.Diagram{Entities: []entity.Entity{{ID: "bare"}, {ID: "full", Attributes: []entity.Attribute{{Type: "int", Name: "id"}}}}},
		Theme:   diagram.Theme{HeaderFill: diagram.RGB(0, 0, 255), NodeFill: diagram.RGB(255, 0, 0)},
	}
	for _, id := range []string{"bare", "full"} {
		var fills []string
		for _, e := range elementsOf(t, d, id) {
			if e.name != "text" {
				fills = append(fills, e.fill())
			}
		}
		if !slices.Contains(fills, "var(--lines-header-fill, #0000ff)") || slices.Contains(fills, "var(--lines-node-fill, #ff0000)") {
			t.Errorf("%s has the fills %q", id, fills)
		}
	}
}

func TestFailedArrangementHasNoTheme(t *testing.T) {
	d := diagram.Themed{Diagram: flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n"}, {ID: "n"}}}, Theme: night}
	s, err := d.Arrange(t.Context(), diagram.Medium{}, diagram.Options{})
	if err == nil || !reflect.DeepEqual(s, diagram.Scene{}) {
		t.Errorf("got the scene %+v and the error %v, want no scene and an error", s, err)
	}
}

func TestBlockArrowTextUsesTheArrowFill(t *testing.T) {
	for _, c := range []struct {
		style diagram.Style
		want  string
	}{
		{diagram.Style{Fill: diagram.RGB(0, 0, 0)}, "#ffffff"},
		{diagram.Style{Fill: diagram.RGB(0, 0, 0), Text: diagram.RGB(255, 255, 0)}, "#ffff00"},
	} {
		d := block.Diagram{Cells: []block.Cell{block.Arrow{ID: "a", Right: true, Label: "go", Style: c.style}}}
		if got := fillOfText(t, d, "a"); got != c.want {
			t.Errorf("arrow label has %s, want %s", got, c.want)
		}
		filled := 0
		for _, e := range elementsOf(t, d, "a") {
			if e.fill() == "#000000" {
				filled++
			}
		}
		if filled != 1 {
			t.Errorf("got %d black shapes, want only the arrow", filled)
		}
	}
}

func TestDomainTextIsReadableOnItsWashAndItsItems(t *testing.T) {
	d := diagram.Themed{
		Diagram: cynefin.Diagram{Complex: []string{"Item"}, Descriptions: cynefin.DescriptionsHidden},
		Theme:   diagram.Theme{Background: diagram.RGB(0xff, 0xff, 0xff), NodeFill: diagram.RGB(0, 0, 0x80), NodeText: diagram.RGB(0xff, 0xff, 0xff)},
	}
	var fills []string
	for _, e := range elementsOf(t, d, "complex") {
		if e.name == "text" {
			fills = append(fills, e.fill())
		}
	}
	if want := []string{"var(--lines-text, #1c2333)", "var(--lines-text, #ffffff)"}; !slices.Equal(fills, want) {
		t.Errorf("name and item have the colours %q, want %q", fills, want)
	}
}
