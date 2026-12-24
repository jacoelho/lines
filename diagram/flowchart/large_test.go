package flowchart_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/svg"
)

func TestDenseGraphKeepsBoxesAndTextsReadable(t *testing.T) {
	for name, dir := range map[string]diagram.Direction{"free": diagram.Free, "down": diagram.Down} {
		t.Run(name, func(t *testing.T) {
			image, err := svg.Render(t.Context(), network(200, dir), svg.Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range image.Warnings {
				if w.Defect != diagram.EdgesOverlap {
					t.Errorf("got the warning %v, want only edges that overlap", w)
				}
			}
		})
	}
}
