package flowchart_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

func TestDecisionLabelsAlignOnParallelSegments(t *testing.T) {
	for _, direction := range []string{"LR", "RL", "TB", "BT"} {
		t.Run(direction, func(t *testing.T) {
			d := parse(t, "flowchart "+direction+"\n A[Order] --> B{In stock?}\n B -->|Yes| C[Ship]\n B -->|No| D[Buy more]")
			s := arrangeImage(t, d)
			coordinate := func(target string) int {
				t.Helper()
				branch := line(t, s, "B", target)
				for _, label := range s.Texts {
					if label.Owner != branch.ID {
						continue
					}
					r := label.Rect
					cx, cy := r.X+r.Width/2, r.Y+r.Height/2
					for k, b := range branch.Points[1:] {
						a := branch.Points[k]
						if direction == "LR" || direction == "RL" {
							if a.Y == cy && b.Y == cy && min(a.X, b.X) < r.X && r.X+r.Width < max(a.X, b.X) {
								return cx
							}
						} else if a.X == cx && b.X == cx && min(a.Y, b.Y) < r.Y && r.Y+r.Height < max(a.Y, b.Y) {
							return cy
						}
					}
					t.Fatalf("label %v outside straight segment of %v", r, branch.Points)
				}
				t.Fatalf("missing label on branch to %s", target)
				return 0
			}
			if a, b := coordinate("C"), coordinate("D"); a != b {
				t.Errorf("branch labels centred at %d and %d", a, b)
			}
		})
	}
}

func TestForkCentresBothArrowsInsideContainer(t *testing.T) {
	d := parse(t, "flowchart TB\n subgraph carriers [Carriers]\n post[Post]\n bike[Bike courier]\n end\n label[Print label] --> post & bike\n post --> done((Delivered))\n bike --> done")
	s := arrangeImage(t, d)
	nodes := s.Nodes()
	for _, id := range []string{"post", "bike"} {
		r := nodes[id]
		p := line(t, s, "label", id).Points
		if len(p) != 2 || p[0].X != p[1].X || p[1].X != r.X+r.Width/2 || p[1].Y != r.Y {
			t.Errorf("%s arrow %v should enter centre of %v", id, p, r)
		}
	}
}

func TestForkThatFitsTheWidthLimitKeepsItsLabelsWhole(t *testing.T) {
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := outline.Medium(face)
	m.MaxWidth = 240
	d := parse(t, "flowchart TB\n subgraph carriers [Carriers]\n post[Post]\n bike[Bike courier]\n end\n label[Print label] --> post & bike")
	s, err := d.Arrange(t.Context(), m, diagram.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Size.Width > m.MaxWidth {
		t.Errorf("width %d exceeds the limit %d", s.Size.Width, m.MaxWidth)
	}
	for _, text := range s.Texts {
		if len(text.Lines) != 1 {
			t.Errorf("label wrapped to %q", text.Lines)
		}
	}
}
