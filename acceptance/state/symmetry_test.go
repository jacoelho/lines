package state_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
)

func TestOppositeTransitionsMirrorEachOther(t *testing.T) {
	for _, direction := range []string{"LR", "TB"} {
		t.Run(direction, func(t *testing.T) {
			d := parse(t, "stateDiagram-v2\n direction "+direction+"\n [*] --> Open\n Open --> Closed : close\n Closed --> Open : reopen\n Closed --> [*]")
			s := arrangeImage(t, d)
			nodes := s.Nodes()
			var offsets []int
			for _, l := range s.Lines {
				if l.From != "Open" && l.To != "Open" || l.From != "Closed" && l.To != "Closed" {
					continue
				}
				if len(l.Points) != 2 {
					t.Fatalf("expected straight arrows, got %v", l.Points)
				}
				a, b := l.Points[0], l.Points[1]
				box := nodes[l.From]
				if direction == "LR" {
					if a.Y != b.Y {
						t.Fatalf("not horizontal: %v", l.Points)
					}
					offsets = append(offsets, 2*(a.Y-box.Y)-box.Height)
				} else {
					if a.X != b.X {
						t.Fatalf("not vertical: %v", l.Points)
					}
					offsets = append(offsets, 2*(a.X-box.X)-box.Width)
				}
			}
			if len(offsets) != 2 || offsets[0] == 0 || offsets[0] != -offsets[1] {
				t.Errorf("expected opposite offsets, got %v", offsets)
			}
			var centres []int
			for _, label := range s.Texts {
				if label.Role != diagram.EdgeText {
					continue
				}
				r := label.Rect
				if direction == "LR" {
					centres = append(centres, 2*r.X+r.Width)
				} else {
					centres = append(centres, 2*r.Y+r.Height)
				}
			}
			if len(centres) != 2 || max(centres[0], centres[1])-min(centres[0], centres[1]) > 1 {
				t.Errorf("edge labels are not aligned: %v", centres)
			}
		})
	}
}

func TestWideTransitionLabelsStayOutsideInEitherOrder(t *testing.T) {
	a, b := "Open --> Closed : close", "Closed --> Open : reopen after approval"
	var first [2]diagram.Rect
	for i, links := range []string{a + "\n " + b, b + "\n " + a} {
		d := parse(t, "stateDiagram-v2\n direction TB\n [*] --> Open\n "+links+"\n Closed --> [*]")
		s := arrangeImage(t, d)
		open := s.Nodes()["Open"]
		mid := open.X + open.Width/2
		var labels [2]diagram.Rect
		var offsets [2]int
		for _, l := range s.Lines {
			if l.From != "Open" && l.To != "Open" || l.From != "Closed" && l.To != "Closed" {
				continue
			}
			if len(l.Points) != 2 || l.Points[0].X != l.Points[1].X {
				t.Fatalf("expected vertical arrows, got %v", l.Points)
			}
			k := 0
			if l.From == "Closed" {
				k = 1
			}
			x := l.Points[0].X
			offsets[k] = x - mid
			for _, label := range s.Texts {
				if label.Owner == l.ID {
					r := label.Rect
					if x < mid && r.X+r.Width >= x || x > mid && r.X <= x {
						t.Errorf("label %v not outside arrow at %d", r, x)
					}
					labels[k] = r
				}
			}
		}
		if offsets[0] == 0 || offsets[0] != -offsets[1] {
			t.Errorf("asymmetric offsets %v", offsets)
		}
		if labels[0].Width == 0 || labels[1].Width == 0 || labels[0].Y != labels[1].Y {
			t.Errorf("missing or misaligned labels %v", labels)
		}
		if i == 0 {
			first = labels
		} else if labels != first {
			t.Errorf("declaration order moved labels from %v to %v", first, labels)
		}
	}
}
