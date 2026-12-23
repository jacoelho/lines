package class_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/svg"
)

func arrange(t *testing.T, text string) lines.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), lines.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEmptyPartsKeepTheirPlace(t *testing.T) {
	for name, text := range map[string]string{
		"no members":   "classDiagram\n  class Shape",
		"methods only": "classDiagram\n  class Shape {\n    +area() int\n  }",
		"both":         "classDiagram\n  class Shape {\n    +int side\n    +area() int\n  }",
	} {
		t.Run(name, func(t *testing.T) {
			s := arrange(t, text)
			b := s.Boxes[0].Rect
			heights := []int{b.Y}
			for _, l := range s.Lines {
				heights = append(heights, l.Points[0].Y)
			}
			heights = append(heights, b.Y+b.Height)
			slices.Sort(heights)
			if len(heights) != 4 {
				t.Fatalf("got %d lines across the class, want 2", len(heights)-2)
			}
			for i := range heights[1:] {
				if heights[i+1]-heights[i] < 8 {
					t.Errorf("part %d is %d units high, want at least 8", i+1, heights[i+1]-heights[i])
				}
			}
		})
	}
}

func TestOnlyTheNameIsBold(t *testing.T) {
	d, err := mermaid.Parse("classDiagram\n  class Shape {\n    <<interface>>\n    +area() int\n  }", mermaid.Options{})
	if err != nil {
		t.Fatal(err)
	}
	image, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.Lines(image.Data) {
		if !bytes.Contains(line, []byte("<text ")) {
			continue
		}
		bold, name := bytes.Contains(line, []byte(`font-weight="bold"`)), bytes.Contains(line, []byte(">Shape<"))
		if bold != name {
			t.Errorf("bold is %v in %s", bold, line)
		}
	}
}
