package svg_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/jacoelho/lines/diagram"
)

func arrange(t *testing.T, d diagram.Diagram, m diagram.Medium, o diagram.Options) diagram.Scene {
	t.Helper()
	s, err := d.Arrange(t.Context(), m, o)
	if err != nil {
		t.Fatalf("Arrange failed: %v", err)
	}
	return s
}

func rectOf(t *testing.T, s diagram.Scene, id string) diagram.Rect {
	t.Helper()
	for _, b := range s.Boxes {
		if b.ID == id {
			return b.Rect
		}
	}
	t.Fatalf("scene has no box %q, boxes are %+v", id, s.Boxes)
	return diagram.Rect{}
}

func lineOf(t *testing.T, s diagram.Scene, id string) diagram.Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.ID == id {
			if len(l.Points) < 2 {
				t.Fatalf("line %q has points %v, want at least 2", id, l.Points)
			}
			return l
		}
	}
	t.Fatalf("scene has no line %q, lines are %+v", id, s.Lines)
	return diagram.Line{}
}

func onBorder(p diagram.Point, r diagram.Rect) bool {
	right, bottom := r.X+r.Width, r.Y+r.Height
	if p.X < r.X || p.X > right || p.Y < r.Y || p.Y > bottom {
		return false
	}
	return p.X == r.X || p.X == right || p.Y == r.Y || p.Y == bottom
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
