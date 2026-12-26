package outline_test

import (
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
	picture, err := outline.Draw(s, face)
	if err != nil {
		t.Fatal(err)
	}
	covers := 0
	for _, e := range picture.Elements {
		if e.ID != s.Lines[0].ID {
			continue
		}
		for _, m := range e.Marks {
			if m.Fill.None() || !m.Stroke.None() {
				continue
			}
			if m.Fill.Color(nil) == diagram.RGB(0xff, 0xff, 0xff) {
				t.Errorf("the edge has a white patch, want the colour of its container")
			}
			if m.Fill.Color(nil) == diagram.RGB(0xff, 0xee, 0xcc) {
				covers++
			}
		}
	}
	if covers != 1 {
		t.Errorf("got %d patches in the colour of the container, want 1", covers)
	}
}
