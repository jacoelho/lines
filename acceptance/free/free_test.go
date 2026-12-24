package free_test

import (
	"math"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

func TestDiagramsWithoutADirectionArePlacedInTwoDimensions(t *testing.T) {
	mesh := flowchart.Diagram{
		Nodes: nodes("web", "api", "auth", "orders", "stock", "db", "queue", "mail", "users"),
		Edges: edges("web->api", "api->auth", "api->orders", "api->stock", "orders->db", "stock->db",
			"orders->queue", "queue->mail", "auth->users", "users->db"),
	}
	groups := flowchart.Diagram{
		Nodes: nodes("a1", "a2", "a3", "a4", "b1", "b2", "b3", "b4"),
		Edges: edges("a1->a2", "a1->a3", "a1->a4", "a2->a3", "a2->a4", "a3->a4",
			"b1->b2", "b1->b3", "b1->b4", "b2->b3", "b2->b4", "b3->b4", "a1->b1"),
	}

	t.Run("mesh", func(t *testing.T) {
		s := arrange(t, mesh, imageMedium(), diagram.Options{})
		checkNoOverlap(t, s)
		checkNoDirectionFits(t, s, mesh.Edges, 8)
		checkJoinedNodesAreNear(t, s, mesh)
		drawing.CheckCompact(t, "mesh", drawing.FromScene(s))
	})
	t.Run("groups", func(t *testing.T) {
		s := arrange(t, groups, imageMedium(), diagram.Options{})
		checkNoOverlap(t, s)
		checkNoDirectionFits(t, s, groups.Edges, 10)
		checkJoinedNodesAreNear(t, s, groups)
		drawing.CheckCompact(t, "groups", drawing.FromScene(s))
	})
	t.Run("hub", func(t *testing.T) {
		s := arrange(t, hub(diagram.Free), imageMedium(), diagram.Options{})
		checkNoOverlap(t, s)
		drawing.CheckCompact(t, "hub-free", drawing.FromScene(s))
	})
}

func checkNoDirectionFits(t *testing.T, s diagram.Scene, edges []flowchart.Edge, most int) {
	t.Helper()
	fits := map[string]int{}
	for _, e := range edges {
		from, to := rectOf(t, s, e.From), rectOf(t, s, e.To)
		if from.X+from.Width <= to.X {
			fits["right"]++
		}
		if to.X+to.Width <= from.X {
			fits["left"]++
		}
		if from.Y+from.Height <= to.Y {
			fits["down"]++
		}
		if to.Y+to.Height <= from.Y {
			fits["up"]++
		}
	}
	for direction, n := range fits {
		if n > most {
			t.Errorf("direction %s fits %d of %d edges, want at most %d", direction, n, len(edges), most)
		}
	}
}

func checkJoinedNodesAreNear(t *testing.T, s diagram.Scene, d flowchart.Diagram) {
	t.Helper()
	joined := map[[2]string]bool{}
	for _, e := range d.Edges {
		joined[[2]string{e.From, e.To}] = true
		joined[[2]string{e.To, e.From}] = true
	}
	var near, far, nearPairs, farPairs float64
	for i, a := range d.Nodes {
		for _, b := range d.Nodes[:i] {
			p, q := rectOf(t, s, a.ID), rectOf(t, s, b.ID)
			distance := math.Hypot(float64(2*p.X+p.Width-2*q.X-q.Width)/2, float64(2*p.Y+p.Height-2*q.Y-q.Height)/2)
			if joined[[2]string{a.ID, b.ID}] {
				near, nearPairs = near+distance, nearPairs+1
			} else {
				far, farPairs = far+distance, farPairs+1
			}
		}
	}
	if near/nearPairs >= far/farPairs {
		t.Errorf("mean distance is %.1f between joined nodes and %.1f between others, want joined nodes nearer", near/nearPairs, far/farPairs)
	}
}
