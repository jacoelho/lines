package terminal_test

import (
	"errors"
	"os/exec"
	"strings"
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

func corners(rows []string) []rune {
	if len(rows) == 0 || rows[0] == "" {
		return nil
	}
	first, last := []rune(rows[0]), []rune(rows[len(rows)-1])
	return []rune{first[0], first[len(first)-1], last[0], last[len(last)-1]}
}

func isBoxDrawing(r rune) bool { return r >= 0x2500 && r <= 0x257F }

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", append([]string{"list"}, args...)...).Output()
	if err != nil {
		var stderr []byte
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = exit.Stderr
		}
		t.Fatalf("go list %v: %v\n%s", args, err, stderr)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}
