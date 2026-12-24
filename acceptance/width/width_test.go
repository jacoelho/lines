package width_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func TestFlowTurnsToFitTheTerminalAndNotTheImage(t *testing.T) {
	d := flowchart.Diagram{Direction: diagram.Right}
	for i := range 12 {
		d.Nodes = append(d.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i), Label: strings.Repeat(string(rune('a'+i)), 12)})
		if i > 0 {
			d.Edges = append(d.Edges, flowchart.Edge{From: d.Nodes[i-1].ID, To: d.Nodes[i].ID})
		}
	}

	natural := render(t, d, terminal.Options{})
	if natural.Size.Width < 144 {
		t.Errorf("drawing at width 0 has %d columns, want at least 144", natural.Size.Width)
	}
	checkOneRow(t, natural, d)

	fitted := render(t, d, terminal.Options{Width: 120})
	if got := max(fitted.Size.Width, columns(fitted.Lines)); got > 120 {
		t.Errorf("drawing at width 120 has %d columns, want at most 120", got)
	}
	for i := 1; i < len(d.Nodes); i++ {
		before, node := nodeCells(t, fitted, d.Nodes[i-1].ID), nodeCells(t, fitted, d.Nodes[i].ID)
		if before.Y+before.Height > node.Y {
			t.Errorf("at width 120 node %d covers %+v and node %d covers %+v, want each below the one before", i-1, before, i, node)
		}
	}

	img, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatalf("svg.Render failed: %v", err)
	}
	if img.Size.Width <= img.Size.Height {
		t.Errorf("SVG has size %+v, want it wider than high", img.Size)
	}
}

func checkOneRow(t *testing.T, out terminal.Drawing, d flowchart.Diagram) {
	t.Helper()
	for i := 1; i < len(d.Nodes); i++ {
		first, before, node := nodeCells(t, out, d.Nodes[0].ID), nodeCells(t, out, d.Nodes[i-1].ID), nodeCells(t, out, d.Nodes[i].ID)
		if node.Y >= first.Y+first.Height || first.Y >= node.Y+node.Height || before.X+before.Width > node.X {
			t.Errorf("node %d covers %+v after %+v, want all nodes in one row from left to right in\n%s",
				i, node, before, strings.Join(out.Lines, "\n"))
		}
	}
}

func columns(lines []string) int {
	widest := 0
	for _, line := range lines {
		widest = max(widest, utf8.RuneCountInString(line))
	}
	return widest
}

func TestLabelsWrapBeforeTheFlowTurnsAndWordsStayWhole(t *testing.T) {
	t.Run("two nodes with long labels", func(t *testing.T) {
		words := map[string]string{
			"left":  "able bold cold dark easy fast good high",
			"right": "idle just keen late mild neat open pure",
		}
		d := flowchart.Diagram{
			Direction: diagram.Right,
			Nodes:     []flowchart.Node{{ID: "left", Label: words["left"]}, {ID: "right", Label: words["right"]}},
			Edges:     []flowchart.Edge{{From: "left", To: "right"}},
		}
		out := render(t, d, terminal.Options{Width: 60})
		if got := max(out.Size.Width, columns(out.Lines)); got > 60 {
			t.Errorf("drawing has %d columns, want at most 60", got)
		}
		checkOneRow(t, out, d)
		for id, label := range words {
			shown := strings.Join(cells(out.Lines, nodeCells(t, out, id)), "\n")
			for word := range strings.FieldsSeq(label) {
				if !strings.Contains(shown, word) {
					t.Errorf("node %s has lost the word %q, it shows\n%s", id, word, shown)
				}
			}
		}
	})

	t.Run("word longer than the width", func(t *testing.T) {
		word := strings.Repeat("abcdefghij", 5)
		d := flowchart.Diagram{Direction: diagram.Right, Nodes: []flowchart.Node{{ID: "n", Label: word}}}
		out, natural := render(t, d, terminal.Options{Width: 20}), render(t, d, terminal.Options{})
		if !slices.ContainsFunc(out.Lines, func(line string) bool { return strings.Contains(line, word) }) {
			t.Errorf("no line holds the whole word %s in\n%s", word, strings.Join(out.Lines, "\n"))
		}
		if !slices.Equal(out.Lines, natural.Lines) {
			t.Errorf("width 20 gives\n%s\nwant the lines of width 0\n%s", strings.Join(out.Lines, "\n"), strings.Join(natural.Lines, "\n"))
		}
		if out.Size.Width < 50 {
			t.Errorf("Size.Width is %d, want at least 50", out.Size.Width)
		}
	})
}
