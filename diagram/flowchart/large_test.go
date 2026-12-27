package flowchart_test

import (
	"errors"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/svg"
)

func TestDenseGraphKeepsBoxesAndTextsReadable(t *testing.T) {
	for name, dir := range map[string]diagram.Direction{"free": diagram.Free, "down": diagram.Down} {
		t.Run(name, func(t *testing.T) {
			_, err := svg.Render(t.Context(), network(200, dir), svg.Options{})
			if unclear, ok := errors.AsType[*diagram.DefectsError](err); ok {
				for _, defect := range unclear.Defects {
					if defect.Kind != diagram.EdgesOverlap {
						t.Errorf("got the defect %q, want only edges that overlap", defect)
					}
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
