package flowchart_test

import (
	"testing"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/svg"
)

func TestDenseGraphKeepsBoxesAndTextsReadable(t *testing.T) {
	for name, dir := range map[string]lines.Direction{"free": lines.Free, "down": lines.Down} {
		t.Run(name, func(t *testing.T) {
			image, err := svg.Render(t.Context(), network(200, dir), svg.Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range image.Warnings {
				if w.Defect != lines.EdgesOverlap {
					t.Errorf("got the warning %v, want only edges that overlap", w)
				}
			}
		})
	}
}
