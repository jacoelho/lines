package layout

import (
	"slices"
	"strconv"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

func TestFanConnections(t *testing.T) {
	for _, dir := range []diagram.Direction{diagram.Down, diagram.Right, diagram.Up, diagram.Left} {
		for _, inward := range []bool{false, true} {
			for _, n := range []int{5, 8} {
				p := &graph.Problem{Direction: dir, Gap: graph.Size{Width: 24, Height: 24}}
				for i := range n + 1 {
					p.Items = append(p.Items, graph.Item{ID: strconv.Itoa(i), Parent: graph.NoItem, Size: graph.Size{Width: 48, Height: 48}})
					if i > 0 {
						l := graph.Link{ID: "e" + strconv.Itoa(i), From: 0, To: graph.ItemIndex(i), HeadSize: graph.Size{Width: 9, Height: 9}}
						if inward {
							l.From, l.To = l.To, l.From
						}
						p.Links = append(p.Links, l)
					}
				}
				d, err := Arrange(t.Context(), p, nil)
				if err != nil || len(d.Defects) > 0 {
					t.Fatalf("fan %v: %v %v", dir, err, d.Defects)
				}
				h := d.Rects[0]
				flat := dir == diagram.Left || dir == diagram.Right
				if flat {
					h = graph.Rect{X: h.Y, Y: h.X, Width: h.Height, Height: h.Width}
				}
				face := h.Bottom()
				if (dir == diagram.Left || dir == diagram.Up) != inward {
					face = h.Y
				}
				var ports, ends []int
				for _, path := range d.Points {
					a, b := path[0], path[len(path)-1]
					if inward {
						a, b = b, a
					}
					if flat {
						a.X, a.Y, b.X, b.Y = a.Y, a.X, b.Y, b.X
					}
					if a.Y != face {
						t.Fatalf("direction %v inward %v: expected face %d, got %v", dir, inward, face, path)
					}
					ports = append(ports, a.X)
					ends = append(ends, b.X)
				}
				slices.Sort(ports)
				if slices.Min(ends)+slices.Max(ends) != h.X+h.Right() || ports[0]+ports[n-1] != h.X+h.Right() {
					t.Fatalf("off centre: %v %v %v", h, ports, ends)
				}
				for i := 1; i < n; i++ {
					if ports[i] <= ports[i-1] || ports[i]-ports[i-1] != ports[1]-ports[0] {
						t.Fatalf("uneven connections: %v", ports)
					}
				}
			}
		}
	}
}
