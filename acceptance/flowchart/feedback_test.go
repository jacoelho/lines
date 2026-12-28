package flowchart_test

import (
	"github.com/jacoelho/lines/diagram"
	"testing"
)

func TestTwoReturnsLeaveTheForwardChainStraight(t *testing.T) {
	for _, dir := range []string{"TB", "BT", "LR", "RL"} {
		t.Run(dir, func(t *testing.T) {
			d := parse(t, "flowchart "+dir+"\n edit[Edit] --> test{Tests pass?}\n test -->|no| edit\n test -->|yes| review[Review] --> merge[Merge]\n review -->|changes| edit")
			s := arrangeImage(t, d)
			if len(s.Defects) != 0 {
				t.Fatalf("return path defects: %v", s.Defects)
			}
			across := func(p diagram.Point) int {
				if dir == "TB" || dir == "BT" {
					return p.X
				}
				return p.Y
			}
			nodes := s.Nodes()
			centre := func(id string) int {
				b := nodes[id]
				return across(diagram.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
			}
			axis := centre("edit")
			for _, pair := range [][2]string{{"edit", "test"}, {"test", "review"}, {"review", "merge"}} {
				points := line(t, s, pair[0], pair[1]).Points
				if centre(pair[1]) != axis || len(points) != 2 || across(points[0]) != axis || across(points[1]) != axis {
					t.Errorf("want %v along axis %d, got %v", pair, axis, points)
				}
			}
			short, long := line(t, s, "test", "edit").Points, line(t, s, "review", "edit").Points
			if len(short) != 4 || len(long) != 4 || across(short[1])+across(long[1]) != 2*axis || across(short[1]) == axis {
				t.Errorf("want opposite return paths around %d, got %v and %v", axis, short, long)
			}
		})
	}
}
