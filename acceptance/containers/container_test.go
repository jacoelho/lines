package containers_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"

	"github.com/jacoelho/lines/acceptance/drawing"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func TestContainersHoldTheirContentCloselyAndEdgesCrossTheirBorders(t *testing.T) {
	nested := flowchart.Diagram{
		Direction: diagram.Right,
		Nodes:     nodes("user", "log"),
		Containers: []flowchart.Container{{
			ID: "cloud",
			Containers: []flowchart.Container{{
				ID:    "vpc",
				Nodes: nodes("cache"),
				Containers: []flowchart.Container{{
					ID:    "net",
					Nodes: []flowchart.Node{{ID: "api"}, {ID: "db", Label: "Orders", Shape: flowchart.Cylinder}},
				}},
			}},
		}},
		Edges: []flowchart.Edge{
			{From: "user", To: "db"},
			{From: "user", To: "vpc"},
			{From: "api", To: "db"},
			{From: "api", To: "cache", Line: flowchart.Dotted},
			{From: "cache", To: "log", Line: flowchart.Thick},
		},
	}
	services := flowchart.Diagram{
		Direction: diagram.Right,
		Containers: []flowchart.Container{
			{ID: "web", Nodes: nodes("shop", "admin")},
			{ID: "back", Nodes: nodes("api", "auth", "orders")},
			{ID: "data", Nodes: nodes("db", "cache")},
		},
		Edges: edges("api->auth", "api->orders", "shop->api", "admin->api", "orders->db", "auth->cache"),
	}

	t.Run("nested", func(t *testing.T) {
		s := arrange(t, nested, imageMedium(), diagram.Options{})
		checkParents(t, s, map[string]string{
			"user": "", "log": "", "cloud": "", "vpc": "cloud", "net": "vpc", "cache": "vpc", "api": "net", "db": "net",
		})
		for id, to := range map[string]string{"user->db": "db", "user->vpc": "vpc"} {
			l, r := lineOf(t, s, id), rectOf(t, s, to)
			if end := l.Points[len(l.Points)-1]; !onBorder(end, r) {
				t.Errorf("%s ends at %v, want the border of %s %+v", id, end, to, r)
			}
		}
		for _, id := range []string{"cloud", "vpc", "net"} {
			checkMargins(t, s, id)
		}
		drawing.CheckCompact(t, "nested", drawing.FromScene(s))
	})

	t.Run("services", func(t *testing.T) {
		s := arrange(t, services, imageMedium(), diagram.Options{})
		checkParents(t, s, map[string]string{
			"web": "", "back": "", "data": "", "shop": "web", "admin": "web",
			"api": "back", "auth": "back", "orders": "back", "db": "data", "cache": "data",
		})
		for _, id := range []string{"web", "back", "data"} {
			checkMargins(t, s, id)
		}
		drawing.CheckCompact(t, "services", drawing.FromScene(s))
	})
}

func checkParents(t *testing.T, s diagram.Scene, want map[string]string) {
	t.Helper()
	parents := parentsOf(s)
	for id, parent := range want {
		r := rectOf(t, s, id)
		if parents[id] != parent {
			t.Errorf("%s has Parent %q, want %q", id, parents[id], parent)
		}
		if parent == "" {
			continue
		}
		p := rectOf(t, s, parent)
		if r.X <= p.X || r.Y <= p.Y || r.X+r.Width >= p.X+p.Width || r.Y+r.Height >= p.Y+p.Height {
			t.Errorf("%s covers %+v, want it inside %s %+v without touching its border", id, r, parent, p)
		}
	}
}

func parentsOf(s diagram.Scene) map[string]string {
	parents := map[string]string{}
	for _, b := range s.Boxes {
		parents[b.ID] = b.Parent
	}
	return parents
}

func checkMargins(t *testing.T, s diagram.Scene, container string) {
	t.Helper()
	parents := parentsOf(s)
	holds := func(id string) bool {
		for range len(parents) {
			if id = parents[id]; id == container {
				return true
			}
		}
		return false
	}

	var held []diagram.Rect
	inner := map[string]bool{}
	for _, b := range s.Boxes {
		if holds(b.ID) {
			held = append(held, b.Rect)
		}
	}
	for _, l := range s.Lines {
		if holds(l.From) && holds(l.To) {
			inner[l.ID] = true
			for _, p := range l.Points {
				held = append(held, diagram.Rect{X: p.X, Y: p.Y})
			}
		}
	}
	for _, text := range s.Texts {
		if inner[text.Owner] {
			held = append(held, text.Rect)
		}
	}
	if len(held) == 0 {
		t.Fatalf("container %s holds nothing", container)
	}

	left, top := held[0].X, held[0].Y
	right, bottom := left, top
	for _, r := range held {
		left, top = min(left, r.X), min(top, r.Y)
		right, bottom = max(right, r.X+r.Width), max(bottom, r.Y+r.Height)
	}
	c := rectOf(t, s, container)
	for _, side := range []struct {
		name        string
		space, most int
	}{
		{"left", left - c.X, 20},
		{"right", c.X + c.Width - right, 20},
		{"below", c.Y + c.Height - bottom, 20},
		{"above", top - c.Y, 40},
	} {
		if side.space > side.most {
			t.Errorf("%s %+v leaves %d units %s what it holds, want at most %d", container, c, side.space, side.name, side.most)
		}
	}
}

func TestEdgeIntoItsOwnContainerStaysWithinItInTheTerminal(t *testing.T) {
	for _, direction := range []diagram.Direction{diagram.Down, diagram.Up, diagram.Right, diagram.Left} {
		d := flowchart.Diagram{
			Direction:  direction,
			Containers: []flowchart.Container{{ID: "box", Nodes: []flowchart.Node{{ID: "inner"}}}},
			Edges:      []flowchart.Edge{{From: "box", To: "inner"}, {From: "inner", To: "box"}},
		}
		out, err := terminal.Render(t.Context(), d, terminal.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := out.Nodes["box"]; got != (diagram.Rect{Width: out.Size.Width, Height: out.Size.Height}) {
			t.Errorf("direction %v: the container takes %+v of a drawing of %+v, want all of it", direction, got, out.Size)
		}
	}
}

func TestContainerDirectionIsItsOwnOrThatOfItsParent(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Right,
		Containers: []flowchart.Container{
			{ID: "one", Direction: diagram.Down, Nodes: nodes("a", "b")},
			{ID: "two", Nodes: nodes("c", "d")},
		},
		Edges: edges("a->b", "c->d"),
	}
	check := func(source string, a, b, c, d diagram.Rect) {
		if a.Y+a.Height > b.Y {
			t.Errorf("%s: a is %+v and b is %+v, want b below a", source, a, b)
		}
		if c.X+c.Width > d.X {
			t.Errorf("%s: c is %+v and d is %+v, want d right of c", source, c, d)
		}
	}

	s := arrange(t, d, imageMedium(), diagram.Options{})
	check("scene", rectOf(t, s, "a"), rectOf(t, s, "b"), rectOf(t, s, "c"), rectOf(t, s, "d"))

	out, err := terminal.Render(t.Context(), d, terminal.Options{})
	if err != nil {
		t.Fatalf("terminal.Render failed: %v", err)
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		if _, ok := out.Nodes[id]; !ok {
			t.Fatalf("terminal has no cells for node %s, Nodes is %+v", id, out.Nodes)
		}
	}
	check("terminal", out.Nodes["a"], out.Nodes["b"], out.Nodes["c"], out.Nodes["d"])

	img, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatalf("svg.Render failed: %v", err)
	}
	ids := dataIDs(t, img.Data)
	for _, id := range []string{"one", "two"} {
		if !ids[id] {
			t.Errorf("SVG has no element with data-id %q, it has %v", id, ids)
		}
	}
}

func dataIDs(t *testing.T, data []byte) map[string]bool {
	t.Helper()
	ids := map[string]bool{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return ids
		}
		if err != nil {
			t.Fatalf("SVG is not valid XML: %v", err)
		}
		if start, ok := token.(xml.StartElement); ok {
			for _, a := range start.Attr {
				if a.Name.Local == "data-id" {
					ids[a.Value] = true
				}
			}
		}
	}
}
