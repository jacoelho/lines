package outline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

func TestLabelInAContainerHasNoPatchOfAnotherColour(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse("flowchart LR\n  subgraph g\n    a -->|calls| b\n  end\n  style g fill:#ffeecc", mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	picture := outline.Draw(s, face)
	covers := 0
	for _, e := range picture.Elements {
		if e.ID != s.Lines[0].ID {
			continue
		}
		for _, m := range e.Marks {
			if m.Fill.None() || !m.Stroke.None() {
				continue
			}
			if m.Fill.Color(picture.Colors) == diagram.RGB(0xff, 0xff, 0xff) {
				t.Errorf("the edge has a white patch, want the colour of its container")
			}
			if m.Fill.Color(picture.Colors) == diagram.RGB(0xff, 0xee, 0xcc) {
				covers++
			}
		}
	}
	if covers != 1 {
		t.Errorf("got %d patches in the colour of the container, want 1", covers)
	}
}

func drawnElement(t *testing.T, text, label string) (outline.Element, outline.Colors) {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	picture := outline.Draw(s, face)
	for _, e := range picture.Elements {
		if slices.ContainsFunc(e.Texts, func(l outline.Line) bool { return l.Text == label }) {
			return e, picture.Colors
		}
	}
	t.Fatalf("no element shows %q", label)
	return outline.Element{}, nil
}

func TestLabelAtTheBorderOfADarkBoxStandsOnTheBackgroundAlone(t *testing.T) {
	message, colors := drawnElement(t, "sequenceDiagram\n  box Purple g\n    participant a\n  end\n  a->>b: across", "across")
	white, purple, dark := diagram.RGB(0xff, 0xff, 0xff), diagram.RGB(0x80, 0, 0x80), diagram.RGB(0x1c, 0x23, 0x33)
	if got := message.Texts[0].Paint.Color(colors); got != dark {
		t.Errorf("the label has the colour %v, want %v", got, dark)
	}
	var patches []diagram.Color
	for _, m := range message.Marks {
		if c := m.Fill.Color(colors); !m.Fill.None() && (c == white || c == purple) {
			patches = append(patches, c)
		}
	}
	if !slices.Equal(patches, []diagram.Color{white}) {
		t.Errorf("the patches behind the label are %v, want one in %v", patches, white)
	}
}

func TestPatchesOfALabelDoNotGrowWithTheRegionsAroundIt(t *testing.T) {
	marks := func(regions int) int {
		text := "sequenceDiagram\n" + strings.Repeat("rect rgba(255, 0, 0, 0.1)\n", regions) + "a->>b: x\n" + strings.Repeat("end\n", regions)
		message, _ := drawnElement(t, text, "x")
		return len(message.Marks)
	}
	if one, many := marks(1), marks(50); many != one {
		t.Errorf("got %d marks in 50 regions, want the %d of one region", many, one)
	}
}

func TestNestedAgentRolesHaveDistinctOutlinesAndLighterFills(t *testing.T) {
	const source = "agentflow TB\nflow f[Tools]\na[Lookup]@{ shape: tool } --> b[Decide]@{ shape: decision }\nend"
	strokes := map[diagram.Color]bool{}
	for _, name := range []string{"Lookup", "Decide"} {
		e, colors := drawnElement(t, source, name)
		body := e.Marks[0]
		fill, stroke := body.Fill.Color(colors), body.Stroke.Color(colors)
		r, g, b, _ := fill.RGB()
		if fill == stroke || min(r, g, b) < 190 || strokes[stroke] {
			t.Errorf("%s has fill %v, outline %v", name, fill, stroke)
		}
		strokes[stroke] = true
	}
}
