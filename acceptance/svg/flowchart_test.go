package svg_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
)

func TestDirectedFlowchartIsPlacedInLayersAndRoutedInRightAngles(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes:     []flowchart.Node{{ID: "API"}, {ID: "api"}, {ID: "db"}, {ID: "log"}},
		Edges:     []flowchart.Edge{{From: "api", To: "db", Label: "calls"}, {From: "api", To: "log"}},
	}
	m := diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: utf8.RuneCountInString(text), Height: 1}
		},
		Gap:     diagram.Size{Width: 4, Height: 2},
		Padding: diagram.Size{Width: 1, Height: 1},
	}
	s := arrange(t, d, m, diagram.Options{})

	if len(s.Boxes) != 4 {
		t.Errorf("scene has %d boxes, want 4: %+v", len(s.Boxes), s.Boxes)
	}
	for _, id := range []string{"API", "api", "db", "log"} {
		rectOf(t, s, id)
		if got := textOf(s, id); got != id {
			t.Errorf("node %q shows %q, want its ID", id, got)
		}
	}
	if got := textOf(s, "api->db"); got != "calls" {
		t.Errorf("edge api->db shows %q, want %q; texts are %+v", got, "calls", s.Texts)
	}

	upper, lower := rectOf(t, s, "API"), rectOf(t, s, "api")
	for _, id := range []string{"db", "log"} {
		if space := rectOf(t, s, id).Y - (lower.Y + lower.Height); space < 2 {
			t.Errorf("%s begins %d units below api, want at least 2", id, space)
		}
	}

	bends := 0
	for _, id := range []string{"api->db", "api->log"} {
		l := lineOf(t, s, id)
		if start := l.Points[0]; !onBorder(start, lower) || onBorder(start, upper) {
			t.Errorf("line %s starts at %v, want the border of api %+v and not that of API %+v", id, start, lower, upper)
		}
		for i := 1; i < len(l.Points); i++ {
			if p, q := l.Points[i-1], l.Points[i]; p.X != q.X && p.Y != q.Y {
				t.Errorf("line %s slopes from %v to %v, want horizontal and vertical parts only", id, p, q)
			}
		}
		for i := 2; i < len(l.Points); i++ {
			p, q, r := l.Points[i-2], l.Points[i-1], l.Points[i]
			if (p.X == q.X && q.X != r.X) || (p.Y == q.Y && q.Y != r.Y) {
				bends++
			}
		}
	}
	if bends == 0 {
		t.Errorf("no line bends, want at least one of %+v to bend", s.Lines)
	}
}

func textOf(s diagram.Scene, owner string) string {
	var lines []string
	for _, text := range s.Texts {
		if text.Owner == owner {
			lines = append(lines, text.Lines...)
		}
	}
	return strings.Join(lines, " ")
}

func TestLabelsAreEscapedAndElementsKeepTheirIDsInSVG(t *testing.T) {
	labels := map[string]string{"api": "<script>alert(1)</script>", "db": `A & "B"`}
	d := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes:     []flowchart.Node{{ID: "api", Label: labels["api"]}, {ID: "db", Label: labels["db"]}},
		Edges:     []flowchart.Edge{{ID: "calls", From: "api", To: "db"}, {From: "api", To: "db"}, {From: "api", To: "db"}},
	}
	img, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatalf("svg.Render failed: %v", err)
	}
	root := parseSVG(t, img.Data)

	byID := map[string][]*element{}
	var lines []*element
	for _, e := range root.all() {
		if strings.EqualFold(e.name, "script") {
			t.Errorf("SVG has a <%s> element, want the label as text only", e.name)
		}
		if id, ok := e.attrs["data-id"]; ok {
			byID[id] = append(byID[id], e)
		}
		if isTextLine(e) {
			lines = append(lines, e)
		}
	}
	for _, id := range []string{"api", "db", "calls", "api->db", "api->db#2"} {
		if n := len(byID[id]); n != 1 {
			t.Errorf("data-id %q occurs %d times, want once", id, n)
		}
	}
	for id, want := range labels {
		var shown []string
		for _, e := range byID[id] {
			for _, c := range slices.DeleteFunc(e.all(), func(c *element) bool { return !isTextLine(c) }) {
				shown = append(shown, strings.TrimSpace(c.text))
			}
		}
		if got := strings.Join(shown, " "); got != want {
			t.Errorf("node %s reads back as %q, want %q", id, got, want)
		}
	}
	for _, e := range lines {
		text := strings.TrimSpace(e.text)
		length, size := numberAttr(t, e, "textLength"), numberAttr(t, e, "font-size")
		if want := goRegularWidth(t, text, size); math.Abs(length-want) > 1 {
			t.Errorf("text %q at font-size %v has textLength %v, want %.2f within 1", text, size, length, want)
		}
	}
}

func isTextLine(e *element) bool {
	return (e.name == "text" || e.name == "tspan") && strings.TrimSpace(e.text) != ""
}

func numberAttr(t *testing.T, e *element, name string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSuffix(e.attrs[name], "px"), 64)
	if err != nil {
		t.Fatalf("text %q has %s=%q, want a number", e.text, name, e.attrs[name])
	}
	return v
}

func goRegularWidth(t *testing.T, text string, size float64) float64 {
	t.Helper()
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	return float64(font.MeasureString(face, text)) / 64
}
