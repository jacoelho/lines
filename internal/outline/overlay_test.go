package outline_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
	"github.com/jacoelho/lines/mermaid"
)

func TestRadarOverlaysLeaveTheGridVisible(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	const radar = "radar-beta\naxis a, b, c\ncurve one{1, 3, 5}\n"
	for _, tc := range []struct {
		source string
		count  int
		light  bool
	}{
		{radar, 1, false},
		{radar + "curve two{2, 3, 4}\n", 2, true},
	} {
		d, err := mermaid.Parse(tc.source, mermaid.Options{})
		if err != nil {
			t.Fatal(err)
		}
		scene, err := d.Arrange(t.Context(), outline.Medium(face), diagram.Options{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range outline.Draw(scene, face).Elements {
			for _, m := range e.Marks {
				if m.Fill.Transparency == 0 {
					continue
				}
				n++
				if (m.Fill.Transparency >= 75) != tc.light || m.Fill.Transparency >= 90 {
					t.Errorf("%s: unexpected transparency %d", tc.source, m.Fill.Transparency)
				}
			}
		}
		if n != tc.count {
			t.Errorf("%s: got %d translucent fills, want %d", tc.source, n, tc.count)
		}
	}
}
