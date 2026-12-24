package layers_test

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

func TestSeparatePartsStandAcrossTheFlowAndEveryRunIsEqual(t *testing.T) {
	tests := []struct {
		name  string
		sizes []int
		want  []int
	}{
		{name: "parts-432", sizes: []int{4, 3, 2}, want: []int{2, 4, 3}},
		{name: "parts-324", sizes: []int{3, 2, 4}, want: []int{2, 3, 4}},
		{name: "parts-534", sizes: []int{5, 3, 4}, want: []int{5, 3, 4}},
	}
	for _, tt := range tests {
		for suffix, direction := range map[string]diagram.Direction{"-down": diagram.Down, "-right": diagram.Right} {
			t.Run(tt.name+suffix, func(t *testing.T) {
				s := arrange(t, chains(direction, tt.sizes), imageMedium())
				parts := partsAcross(drawing.FromScene(s), direction)
				if got := sizesOf(parts); !slices.Equal(got, tt.want) {
					t.Errorf("parts stand across the flow as chains of %v, want %v", got, tt.want)
				}
				for i := 1; i < len(parts); i++ {
					if a, b := parts[i-1], parts[i]; a.end > b.start {
						t.Errorf("part of %d covers %v to %v and part of %d covers %v to %v across the flow, want them apart",
							a.size, a.start, a.end, b.size, b.start, b.end)
					}
				}
			})
		}
	}

	t.Run("20 runs", func(t *testing.T) {
		first := arrange(t, chains(diagram.Down, []int{4, 3, 2}), imageMedium())
		for run := 2; run <= 20; run++ {
			if s := arrange(t, chains(diagram.Down, []int{4, 3, 2}), imageMedium()); !reflect.DeepEqual(s, first) {
				t.Fatalf("run %d gives %+v, want the scene of run 1 %+v", run, s, first)
			}
		}
	})

	t.Run("node added to a drawn flowchart", func(t *testing.T) {
		d := flowchart.Diagram{
			Direction: diagram.Down,
			Nodes:     nodes("web", "api", "auth", "users", "orders", "stock", "db", "queue", "mail", "log"),
			Edges: edges("web->api", "api->auth", "auth->users", "api->orders", "api->stock", "orders->db",
				"stock->db", "orders->queue", "queue->mail", "api->log"),
		}
		arrange(t, d, imageMedium())
		d.Nodes = append(d.Nodes, flowchart.Node{ID: "cache"})
		d.Edges = append(d.Edges, flowchart.Edge{From: "stock", To: "cache"})
		s := arrange(t, d, imageMedium())
		if len(s.Boxes) != 11 {
			t.Errorf("scene has %d boxes after the edit, want 11", len(s.Boxes))
		}
		checkNoOverlap(t, s)
	})
}

func chains(direction diagram.Direction, sizes []int) flowchart.Diagram {
	d := flowchart.Diagram{Direction: direction}
	next := 'a'
	for _, size := range sizes {
		for i := range size {
			d.Nodes = append(d.Nodes, flowchart.Node{ID: string(next)})
			if i > 0 {
				d.Edges = append(d.Edges, flowchart.Edge{From: string(next - 1), To: string(next)})
			}
			next++
		}
	}
	return d
}

type part struct {
	size       int
	start, end float64
}

func sizesOf(parts []part) []int {
	sizes := make([]int, len(parts))
	for i, p := range parts {
		sizes[i] = p.size
	}
	return sizes
}

func partsAcross(d drawing.Drawing, direction diagram.Direction) []part {
	partOf := map[string]int{}
	for i, b := range d.Boxes {
		partOf[b.ID] = i
	}
	for _, e := range d.Edges {
		from, to := partOf[e.From], partOf[e.To]
		for id, p := range partOf {
			if p == from {
				partOf[id] = to
			}
		}
	}
	found := map[int]part{}
	for _, b := range d.Boxes {
		start, length := b.X, b.Width
		if direction == diagram.Right {
			start, length = b.Y, b.Height
		}
		p, seen := found[partOf[b.ID]]
		if !seen {
			p = part{start: start, end: start + length}
		}
		p.size++
		p.start, p.end = min(p.start, start), max(p.end, start+length)
		found[partOf[b.ID]] = p
	}
	parts := make([]part, 0, len(found))
	for _, p := range found {
		parts = append(parts, p)
	}
	slices.SortFunc(parts, func(a, b part) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.end, b.end), cmp.Compare(a.size, b.size))
	})
	return parts
}
