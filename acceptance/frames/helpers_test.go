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

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
	"github.com/jacoelho/lines/render/terminal"
)

func imageMedium() diagram.Medium {
	return diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: 8 * utf8.RuneCountInString(text), Height: 20}
		},
		Padding: diagram.Size{Width: 16, Height: 12},
		Gap:     diagram.Size{Width: 20, Height: 20},
	}
}

func parse(t *testing.T, text string) diagram.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("Parse failed: %v\n%s", err, text)
	}
	return d.Diagram
}

func arrange(t *testing.T, d diagram.Diagram) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return wordsInFrames(s)
}

// wordsInFrames gives the word on each tab to the frame that holds the tab.
func wordsInFrames(s diagram.Scene) diagram.Scene {
	frames := map[string]string{}
	s.Boxes = slices.DeleteFunc(slices.Clone(s.Boxes), func(b diagram.Box) bool {
		if b.Shape == diagram.Tab {
			frames[b.ID] = b.Parent
		}
		return b.Shape == diagram.Tab
	})
	s.Texts = slices.Clone(s.Texts)
	for i, text := range s.Texts {
		if frame, onTab := frames[text.Owner]; onTab {
			s.Texts[i].Owner = frame
		}
	}
	return s
}

type outputs struct {
	svg      svg.Image
	png      png.Image
	terminal terminal.Drawing
}

func renderAll(t *testing.T, d diagram.Diagram) outputs {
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

func inside(inner, outer diagram.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// messages leaves out the lifelines, which are straight down. A message never is.
func messages(s diagram.Scene) []diagram.Line {
	return slices.DeleteFunc(slices.Clone(s.Lines), func(l diagram.Line) bool {
		x := l.Points[0].X
		straightDown := !slices.ContainsFunc(l.Points, func(p diagram.Point) bool { return p.X != x })
		return straightDown || l.From == "" || l.To == ""
	})
}

func heights(l diagram.Line) (top, bottom int) {
	top, bottom = l.Points[0].Y, l.Points[0].Y
	for _, p := range l.Points {
		top, bottom = min(top, p.Y), max(bottom, p.Y)
	}
	return top, bottom
}

func centre(r diagram.Rect) int { return r.X + r.Width/2 }

// columns returns the boxes of each participant from top to bottom.
func columns(s diagram.Scene, ids ...string) map[string][]diagram.Rect {
	found := map[string][]diagram.Rect{}
	for _, b := range s.Boxes {
		if slices.Contains(ids, b.ID) {
			found[b.ID] = append(found[b.ID], b.Rect)
		}
	}
	for _, rects := range found {
		slices.SortFunc(rects, func(a, b diagram.Rect) int { return a.Y - b.Y })
	}
	return found
}

type row struct {
	owner, text string
	y           int
}

// rows returns each line of text with its own height, also when a text has several lines.
func rows(s diagram.Scene) []row {
	var all []row
	for _, t := range s.Texts {
		for i, line := range t.Lines {
			all = append(all, row{t.Owner, line, t.Rect.Y + i*t.Rect.Height/len(t.Lines)})
		}
	}
	return all
}

func rowWith(t *testing.T, s diagram.Scene, text string) row {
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
