package frames_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/png"
	"github.com/jacoelho/lines/svg"
	"github.com/jacoelho/lines/terminal"
)

func imageMedium() lines.Medium {
	return lines.Medium{
		Measure: func(text string, _ lines.TextRole) lines.Size {
			return lines.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Padding: lines.Size{Width: 16, Height: 12},
		Gap:     lines.Size{Width: 20, Height: 20},
	}
}

func parse(t *testing.T, text string) lines.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("Parse failed: %v\n%s", err, text)
	}
	return d
}

func arrange(t *testing.T, d lines.Diagram) lines.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), imageMedium(), lines.Options{})
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

type outputs struct {
	svg      svg.Image
	png      png.Image
	terminal terminal.Drawing
}

func renderAll(t *testing.T, d lines.Diagram) outputs {
	t.Helper()
	var o outputs
	var err error
	if o.svg, err = svg.Render(t.Context(), d, svg.Options{}); err != nil {
		t.Errorf("svg.Render failed: %v", err)
	}
	if o.png, err = png.Render(t.Context(), d, png.Options{}); err != nil {
		t.Errorf("png.Render failed: %v", err)
	}
	if o.terminal, err = terminal.Render(t.Context(), d, terminal.Options{}); err != nil {
		t.Errorf("terminal.Render failed: %v", err)
	}
	return o
}

func inside(inner, outer lines.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// messages leaves out the lifelines, which are straight down. A message never is.
func messages(s lines.Scene) []lines.Line {
	return slices.DeleteFunc(slices.Clone(s.Lines), func(l lines.Line) bool {
		x := l.Points[0].X
		straightDown := !slices.ContainsFunc(l.Points, func(p lines.Point) bool { return p.X != x })
		return straightDown || l.From == "" || l.To == ""
	})
}

func heights(l lines.Line) (top, bottom int) {
	top, bottom = l.Points[0].Y, l.Points[0].Y
	for _, p := range l.Points {
		top, bottom = min(top, p.Y), max(bottom, p.Y)
	}
	return top, bottom
}

func centre(r lines.Rect) int { return r.X + r.Width/2 }

// columns returns the boxes of each participant from top to bottom.
func columns(s lines.Scene, ids ...string) map[string][]lines.Rect {
	found := map[string][]lines.Rect{}
	for _, b := range s.Boxes {
		if slices.Contains(ids, b.ID) {
			found[b.ID] = append(found[b.ID], b.Rect)
		}
	}
	for _, rects := range found {
		slices.SortFunc(rects, func(a, b lines.Rect) int { return a.Y - b.Y })
	}
	return found
}

type row struct {
	owner, text string
	y           int
}

// rows returns each line of text with its own height, also when a text has several lines.
func rows(s lines.Scene) []row {
	var all []row
	for _, t := range s.Texts {
		for i, line := range t.Lines {
			all = append(all, row{t.Owner, line, t.Rect.Y + i*t.Rect.Height/len(t.Lines)})
		}
	}
	return all
}

func rowWith(t *testing.T, s lines.Scene, text string) row {
	t.Helper()
	for _, r := range rows(s) {
		if strings.Contains(r.text, text) {
			return r
		}
	}
	t.Fatalf("no text contains %q", text)
	return row{}
}

func svgText(t *testing.T, data []byte) string {
	t.Helper()
	var text strings.Builder
	depth := 0
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return text.String()
		}
		if err != nil {
			t.Fatalf("SVG is not valid XML: %v", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if token.Name.Local == "text" {
				depth++
			}
		case xml.EndElement:
			if token.Name.Local == "text" {
				depth--
				text.WriteByte('\n')
			}
		case xml.CharData:
			if depth > 0 {
				text.Write(token)
			}
		}
	}
}

func same(t *testing.T, what string, got, want map[string]int) {
	t.Helper()
	keys := maps.Clone(want)
	maps.Copy(keys, got)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if got[key] != want[key] {
			t.Errorf("%s %q: got %d, want %d", what, key, got[key], want[key])
		}
	}
}

func words(texts []string) map[string]int {
	set := map[string]int{}
	for word := range strings.FieldsSeq(strings.Join(texts, " ")) {
		set[word] = 1
	}
	return set
}
