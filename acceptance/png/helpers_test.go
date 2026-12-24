package png_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
)

func renderSVG(t *testing.T, d diagram.Diagram) svg.Image {
	t.Helper()
	img, err := svg.Render(t.Context(), d, svg.Options{})
	if err != nil {
		t.Fatalf("svg.Render failed: %v", err)
	}
	return img
}

func renderPNG(t *testing.T, d diagram.Diagram, o png.Options) png.Image {
	t.Helper()
	img, err := png.Render(t.Context(), d, o)
	if err != nil {
		t.Fatalf("png.Render with scale %d and pixel limit %d failed: %v", o.Scale, o.MaxPixels, err)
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
