package flowchart_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
)

func TestDecisionBranchesLeaveOppositeTips(t *testing.T) {
	for _, direction := range []string{"LR", "RL", "TB", "BT"} {
		t.Run(direction, func(t *testing.T) {
			ship, buy := "Ship", "Buy more"
			if direction == "TB" || direction == "BT" {
				ship, buy = "Ship the order", "Buy more stock"
			}
			d := parse(t, "flowchart "+direction+"\n A[Order] --> B{In stock?}\n B -->|Yes| C["+ship+"]\n B -->|No| D["+buy+"]")
			s := arrangeImage(t, d)
			if line(t, s, "B", "C").Points[0] == line(t, s, "B", "D").Points[0] {
				t.Error("both branches leave the same tip")
			}
			nodes := s.Nodes()
			b := nodes["B"]
			for _, id := range []string{"C", "D"} {
				target := nodes[id]
				points := line(t, s, "B", id).Points
				x, y := target.X+target.Width/2, target.Y+target.Height/2
				want := diagram.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
				if direction == "LR" || direction == "RL" {
					if y < want.Y {
						want.Y = b.Y
					} else {
						want.Y = b.Y + b.Height
					}
				} else {
					if x < want.X {
						want.X = b.X
					} else {
						want.X = b.X + b.Width
					}
				}
				if points[0] != want || len(points) != 3 {
					t.Errorf("to %s got %v, want one bend from %v (diamond %v, target %v)", id, points, want, b, target)
				}
			}
		})
	}
}

func TestOppositeArrowsOnHexagon(t *testing.T) {
	d := parse(t, "flowchart LR\n address[Address] --> pay{{Payment}}\n pay -->|refused| retry[Try another card]\n retry --> pay")
	s := arrangeImage(t, d)
	a, b := line(t, s, "pay", "retry").Points, line(t, s, "retry", "pay").Points
	pay := s.Nodes()["pay"]
	if len(a) != 2 || len(b) != 2 || a[0].Y != a[1].Y || b[0].Y != b[1].Y || a[0].Y == b[0].Y || a[0].Y+b[0].Y != 2*pay.Y+pay.Height {
		t.Errorf("expected mirrored straight arrows at %v, got %v and %v", pay, a, b)
	}
}
