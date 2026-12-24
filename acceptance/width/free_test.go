package width_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/terminal"
)

func TestGraphWithoutDirectionFitsTheTerminal(t *testing.T) {
	const width = 67
	node := func(i int) flowchart.Node {
		return flowchart.Node{ID: fmt.Sprint(i), Label: fmt.Sprintf("module%d/package%d", i, i)}
	}
	var plain, contained flowchart.Diagram
	for i := range 12 {
		plain.Nodes = append(plain.Nodes, node(i))
		if i > 0 {
			plain.Edges = append(plain.Edges, flowchart.Edge{From: fmt.Sprint((i - 1) / 3), To: fmt.Sprint(i)})
		}
	}
	contained.Edges = plain.Edges
	for g := range 2 {
		id := fmt.Sprintf("group%d", g)
		inner := flowchart.Container{ID: id, Nodes: plain.Nodes[g*6 : g*6+6]}
		contained.Containers = append(contained.Containers, flowchart.Container{ID: "around " + id, Containers: []flowchart.Container{inner}})
	}
	for name, d := range map[string]flowchart.Diagram{"plain": plain, "in containers": contained} {
		t.Run(name, func(t *testing.T) {
			if natural := render(t, d, terminal.Options{}); natural.Size.Width <= width {
				t.Fatalf("the natural drawing has %d columns, too few to check a width of %d", natural.Size.Width, width)
			}
			out := render(t, d, terminal.Options{Width: width})
			if got := max(out.Size.Width, columns(out.Lines)); got > width {
				t.Errorf("the drawing has %d columns, want at most %d:\n%s", got, width, strings.Join(out.Lines, "\n"))
			}
			for _, n := range plain.Nodes {
				if got := strings.Join(labelLines(t, out, n.ID), ""); got != n.Label {
					t.Errorf("node %s shows %q, want %q", n.ID, got, n.Label)
				}
			}
		})
	}
}

func TestWidthThatIsEnoughKeepsTheNaturalDrawing(t *testing.T) {
	for seed := range uint64(20) {
		r := rand.New(rand.NewPCG(seed, 3))
		var d flowchart.Diagram
		for i := range 5 + r.IntN(10) {
			d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprint(i), Label: fmt.Sprintf("module %d", i)})
			if i > 0 {
				d.Edges = append(d.Edges, flowchart.Edge{From: fmt.Sprint(r.IntN(i)), To: fmt.Sprint(i)})
			}
		}
		natural := render(t, d, terminal.Options{})
		width := natural.Size.Width
		if out := render(t, d, terminal.Options{Width: width}); !slices.Equal(out.Lines, natural.Lines) {
			t.Errorf("seed %d: width %d gives\n%s\nwant the lines of width 0\n%s", seed, width, strings.Join(out.Lines, "\n"), strings.Join(natural.Lines, "\n"))
		}
	}
}

func TestTitleThatEndsInASlashTakesNoMoreLines(t *testing.T) {
	word := strings.Repeat("x", 40)
	rows := func(title string) int {
		d := flowchart.Diagram{Title: title, Nodes: []flowchart.Node{{ID: "a"}}}
		return len(render(t, d, terminal.Options{Width: 20}).Lines)
	}
	if got, want := rows("see "+word+"/"), rows("see "+word); got != want {
		t.Errorf("the drawing has %d lines, want %d as without the slash", got, want)
	}
}

func TestLabelsBreakInsideWordsOnlyAfterSlashesAndWhereSpacesAreNotEnough(t *testing.T) {
	for _, c := range []struct {
		name, label string
		width       int
		want        []string
	}{
		{"path", "ccl/changefeedccl/cdctest", 24, []string{"ccl/changefeedccl/", "cdctest"}},
		{"space is enough", "see https://example.com/docs", 30, []string{"see", "https://example.com/docs"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Label: c.label}}}
			out := render(t, d, terminal.Options{Width: c.width})
			if out.Size.Width > c.width {
				t.Errorf("the drawing has %d columns, want at most %d", out.Size.Width, c.width)
			}
			if got := labelLines(t, out, "n"); !slices.Equal(got, c.want) {
				t.Errorf("label %q at width %d has the lines %q, want %q", c.label, c.width, got, c.want)
			}
		})
	}
}

// labelLines returns the lines of text inside the border of a node.
func labelLines(t *testing.T, out terminal.Drawing, id string) []string {
	t.Helper()
	var text []string
	rows := cells(out.Lines, nodeCells(t, out, id))
	for _, row := range rows[1 : len(rows)-1] {
		if line := strings.Trim(row, "│├┤ "); line != "" {
			text = append(text, line)
		}
	}
	return text
}
