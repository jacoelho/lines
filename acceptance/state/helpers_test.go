package state_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Padding: diagram.Size{Width: 16, Height: 12},
		Gap:     diagram.Size{Width: 20, Height: 20},
	}
}

func parse(t *testing.T, text string) diagram.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("Parse failed: %v\n%s", err, text)
	}
	return d.Diagram
}

func arrange(t *testing.T, d diagram.Diagram) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

func arrangeImage(t *testing.T, d diagram.Diagram) diagram.Scene {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

type outputs struct {
	svg      svg.Image
	png      png.Image
	terminal terminal.Drawing
}

func renderAll(t *testing.T, d diagram.Diagram) outputs {
	t.Helper()
	var o outputs
	var err error
	if o.svg, err = svg.Render(t.Context(), d, svg.Options{}); err != nil {
		t.Errorf("svg.Render failed: %v", err)
	}
	if o.png, err = png.Render(t.Context(), d, png.Options{}); err != nil {
		t.Errorf("png.Render failed: %v", err)
	}
	if o.terminal, err = terminal.Render(t.Context(), d, terminal.Options{}); err != nil {
		t.Errorf("terminal.Render failed: %v", err)
	}
	return o
}

func box(t *testing.T, s diagram.Scene, id string) diagram.Box {
	t.Helper()
	var found []diagram.Box
	for _, b := range s.Boxes {
		if b.ID == id {
			found = append(found, b)
		}
	}
	if len(found) != 1 {
		t.Fatalf("got %d boxes with ID %q, want 1", len(found), id)
	}
	return found[0]
}

func inside(inner, outer diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func same(t *testing.T, what string, got, want map[string]int) {
	t.Helper()
	keys := maps.Clone(want)
	maps.Copy(keys, got)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if got[key] != want[key] {
			t.Errorf("%s %q: got %d, want %d", what, key, got[key], want[key])
		}
	}
}

func words(texts []string) map[string]int {
	set := map[string]int{}
	for word := range strings.FieldsSeq(strings.Join(texts, " ")) {
		set[word] = 1
	}
	return set
}
