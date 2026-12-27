package diagram_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
)

func TestErrorsSayWhatIsWrong(t *testing.T) {
	defect := func(k diagram.DefectKind) diagram.Defect { return diagram.Defect{Kind: k, IDs: []string{"a", "b"}} }
	for want, err := range map[string]error{
		"5001 edges, the limit is 5000": &diagram.LimitError{Quantity: diagram.Edges, Got: 5001, Max: 5000},
		`"\x1b[31m": ID is used twice`:  &diagram.InvalidError{ID: "\x1b[31m", Reason: "ID is used twice"},
		`1 defect: boxes "\x1b[31m" and "b" overlap`: &diagram.DefectsError{
			Defects: []diagram.Defect{{Kind: diagram.BoxesOverlap, IDs: []string{"\x1b[31m", "b"}}},
		},
		`1 defect: edge "a" runs through box "b"`: &diagram.DefectsError{Defects: []diagram.Defect{defect(diagram.EdgeThroughBox)}},
		`2 defects: boxes "a" and "b" overlap; edges "a" and "b" overlap`: &diagram.DefectsError{
			Defects: []diagram.Defect{defect(diagram.BoxesOverlap), defect(diagram.EdgesOverlap)},
		},
		`1 defect: labels of "a" overlap each other`: &diagram.DefectsError{
			Defects: []diagram.Defect{{Kind: diagram.LabelsOverlap, IDs: []string{"a", "a"}}},
		},
		`3 defects: label of "a" is under box "b"; labels of "a" and "b" overlap; label of "a" is crossed by edge "b"`: &diagram.DefectsError{
			Defects: []diagram.Defect{defect(diagram.BoxCoversLabel), defect(diagram.LabelsOverlap), defect(diagram.EdgeCrossesLabel)},
		},
	} {
		if got := err.Error(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
