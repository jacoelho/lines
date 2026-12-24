package styles_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Gap:     diagram.Size{Width: 20, Height: 20},
		Padding: diagram.Size{Width: 16, Height: 12},
	}
}

func arrange(t *testing.T, d diagram.Diagram, m diagram.Medium, o diagram.Options) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, o)
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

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

func renderSVG(t *testing.T, d diagram.Diagram) svg.Image {
	t.Helper()
	img, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatalf("svg.Render failed: %v", err)
	}
	return img
}

type element struct {
	name     string
	attrs    map[string]string
	text     string
	parent   *element
	children []*element
}

func parseSVG(t *testing.T, data []byte) *element {
	t.Helper()
	var root, open *element
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("SVG is not valid XML: %v\n%s", err, data)
		}
		switch token := token.(type) {
		case xml.StartElement:
			e := &element{name: token.Name.Local, attrs: map[string]string{}, parent: open}
			for _, a := range token.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			switch {
			case open != nil:
				open.children = append(open.children, e)
			case root != nil:
				t.Fatalf("SVG has a second root element <%s>", e.name)
			default:
				root = e
			}
			open = e
		case xml.EndElement:
			open = open.parent
		case xml.CharData:
			if open != nil {
				open.text += string(token)
			}
		}
	}
	if root == nil || root.name != "svg" {
		t.Fatalf("SVG has no <svg> root element:\n%s", data)
	}
	return root
}

func (e *element) all() []*element {
	found := []*element{e}
	for _, c := range e.children {
		found = append(found, c.all()...)
	}
	return found
}

func (e *element) withID(id string) []*element {
	var found []*element
	for _, c := range e.all() {
		if c.attrs["data-id"] == id {
			found = append(found, c)
		}
	}
	return found
}
