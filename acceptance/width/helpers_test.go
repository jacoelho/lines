package width_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/terminal"
)

func render(t *testing.T, d diagram.Diagram, o terminal.Options) terminal.Drawing {
	t.Helper()
	out, err := terminal.Render(t.Context(), d, o)
	if err != nil {
		t.Fatalf("terminal.Render failed: %v", err)
	}
	return out
}

func nodeCells(t *testing.T, out terminal.Drawing, id string) diagram.Rect {
	t.Helper()
	r, ok := out.Nodes[id]
	if !ok || r.Width < 1 || r.Height < 1 {
		t.Fatalf("Nodes[%q] is %+v, want the cells of the node; Nodes is %+v", id, r, out.Nodes)
	}
	return r
}

func cells(lines []string, r diagram.Rect) []string {
	rows := make([]string, 0, r.Height)
	for y := r.Y; y < r.Y+r.Height; y++ {
		var line []rune
		if y >= 0 && y < len(lines) {
			line = []rune(lines[y])
		}
		row := make([]rune, 0, r.Width)
		for x := r.X; x < r.X+r.Width; x++ {
			if x >= 0 && x < len(line) {
				row = append(row, line[x])
			} else {
				row = append(row, ' ')
			}
		}
		rows = append(rows, string(row))
	}
	return rows
}
