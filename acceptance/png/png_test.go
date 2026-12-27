package png_test

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	stdpng "image/png"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/png"
)

func TestPNGShowsTheSamePictureAsTheSVG(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Right,
		Nodes: []flowchart.Node{
			{ID: "hot", Label: "Orders", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}},
			{ID: "plain", Label: "Stock"},
		},
	}
	vector := renderSVG(t, d)
	x, y, width, height := rectangle(t, parseSVG(t, vector.Data), "hot")

	for option, scale := range map[int]int{0: 2, 3: 3} {
		t.Run(fmt.Sprintf("scale %d", option), func(t *testing.T) {
			img := renderPNG(t, d, png.Options{Scale: option})
			if img.Size != vector.Size {
				t.Errorf("PNG has size %+v, want %+v as the SVG", img.Size, vector.Size)
			}
			pixels, err := stdpng.Decode(bytes.NewReader(img.Data))
			if err != nil {
				t.Fatalf("PNG does not decode: %v", err)
			}
			if got, want := pixels.Bounds().Size(), image.Pt(img.Size.Width*scale, img.Size.Height*scale); got != want {
				t.Errorf("PNG has %v pixels, want %v, %d for each unit", got, want, scale)
			}
			redAt := func(x, y float64) bool {
				at := image.Pt(int(x*float64(scale)), int(y*float64(scale)))
				return at.In(pixels.Bounds()) && color.NRGBAModel.Convert(pixels.At(at.X, at.Y)) == color.NRGBA{R: 255, A: 255}
			}
			for _, corner := range []struct{ x, y, inX, inY float64 }{
				{x, y, 3, 3},
				{x + width, y, -3, 3},
				{x, y + height, 3, -3},
				{x + width, y + height, -3, -3},
			} {
				if !redAt(corner.x+corner.inX, corner.y+corner.inY) {
					t.Errorf("pixel 3 units inside the corner (%v,%v) is not red, want the fill of the node", corner.x, corner.y)
				}
				if redAt(corner.x-corner.inX, corner.y-corner.inY) {
					t.Errorf("pixel 3 units outside the corner (%v,%v) is red, want it outside the node", corner.x, corner.y)
				}
			}
			text := 0
			for dy := 3.0; dy < height-3; dy++ {
				for dx := 3.0; dx < width-3; dx++ {
					if !redAt(x+dx, y+dy) {
						text++
					}
				}
			}
			if text == 0 {
				t.Error("inside of the red node is red everywhere, want the pixels of its label")
			}
		})
	}
}

func rectangle(t *testing.T, root *element, id string) (x, y, width, height float64) {
	t.Helper()
	for _, group := range root.withID(id) {
		for _, e := range group.all() {
			if e.name != "rect" {
				continue
			}
			for name, value := range map[string]*float64{"x": &x, "y": &y, "width": &width, "height": &height} {
				number, err := strconv.ParseFloat(e.attrs[name], 64)
				if err != nil {
					t.Fatalf("<rect> of %s has %s=%q, want a number", id, name, e.attrs[name])
				}
				*value = number
			}
			return x, y, width, height
		}
	}
	t.Fatalf("SVG has no <rect> in an element with data-id %q", id)
	return 0, 0, 0, 0
}

func TestPNGUsesTheFontOfTheCallerAndNamesMissingGlyphs(t *testing.T) {
	width := func(label string, fonts ...[]byte) int {
		return renderPNG(t, oneNode("n", label), png.Options{Fonts: fonts}).Size.Width
	}
	narrow, wide := strings.Repeat("i", 20), strings.Repeat("W", 20)
	if i, w := width(narrow), width(wide); w <= i {
		t.Errorf("with the default font 20 W take %d units and 20 i take %d, want W wider", w, i)
	}
	if i, w := width(narrow, gomono.TTF), width(wide, gomono.TTF); w != i {
		t.Errorf("with Go Mono 20 W take %d units and 20 i take %d, want them equal", w, i)
	}

	_, err := png.Render(t.Context(), oneNode("db", "数据库"), png.Options{})
	missing, ok := errors.AsType[*png.GlyphError](err)
	if !ok {
		t.Fatalf("label 数据库 with the default font gives error %v (%T), want *png.GlyphError", err, err)
	}
	if missing.ID != "db" || missing.Rune != '数' {
		t.Errorf("error names %q and %q, want db and 数", missing.ID, missing.Rune)
	}
}

func oneNode(id, label string) flowchart.Diagram {
	return flowchart.Diagram{Direction: diagram.Down, Nodes: []flowchart.Node{{ID: id, Label: label}}}
}

func TestPNGAboveThePixelLimitIsRefused(t *testing.T) {
	d := flowchart.Diagram{
		Direction: diagram.Down,
		Nodes:     []flowchart.Node{{ID: "api"}, {ID: "db"}},
		Edges:     []flowchart.Edge{{From: "api", To: "db"}},
	}
	size := renderPNG(t, d, png.Options{Scale: 1}).Size

	refused := func(o png.Options) {
		t.Helper()
		img, err := png.Render(t.Context(), d, o)
		tooLarge, ok := errors.AsType[*diagram.LimitError](err)
		if !ok {
			t.Fatalf("scale %d with pixel limit %d gives %d bytes and error %v (%T), want *diagram.LimitError",
				o.Scale, o.MaxPixels, len(img.Data), err, err)
		}
		want := diagram.LimitError{
			Quantity: diagram.Pixels, Got: size.Width * o.Scale * size.Height * o.Scale, Max: cmp.Or(o.MaxPixels, 100_000_000),
		}
		if *tooLarge != want {
			t.Errorf("scale %d with pixel limit %d is refused with %+v, want %+v", o.Scale, o.MaxPixels, *tooLarge, want)
		}
	}

	scale := 1
	for size.Width*scale*size.Height*scale <= 100_000_000 {
		scale++
	}
	refused(png.Options{Scale: scale})

	pixels := size.Width * 2 * size.Height * 2
	if img := renderPNG(t, d, png.Options{Scale: 2, MaxPixels: pixels}); len(img.Data) == 0 {
		t.Errorf("scale 2 with the limit at its %d pixels gives no data, want a PNG", pixels)
	}
	refused(png.Options{Scale: 2, MaxPixels: pixels - 1})
}
