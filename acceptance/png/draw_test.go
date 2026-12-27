package png_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	stdpng "image/png"
	"math"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
)

func draw(t *testing.T, d diagram.Diagram, o png.Options) png.Drawing {
	t.Helper()
	drawn, err := png.Draw(t.Context(), d, o)
	if err != nil {
		t.Fatalf("png.Draw failed: %v", err)
	}
	return drawn
}

func parse(t *testing.T, text string) diagram.Diagram {
	t.Helper()
	d, err := mermaid.Parse(text, mermaid.Options{})
	if err != nil {
		t.Fatalf("mermaid.Parse failed: %v", err)
	}
	return d
}

func TestDrawGivesThePixelsOfThePNG(t *testing.T) {
	d := parse(t, "flowchart LR\n subgraph g [Group]\n a[Read] -->|text| b{Valid?}\n end")
	d = diagram.Themed{Diagram: d, Theme: diagram.Theme{Background: diagram.RGB(10, 20, 30)}}
	o := png.Options{Scale: 3}
	drawn, file := draw(t, d, o), renderPNG(t, d, o)
	pixels, err := stdpng.Decode(bytes.NewReader(file.Data))
	if err != nil {
		t.Fatalf("PNG does not decode: %v", err)
	}
	if drawn.Size != file.Size {
		t.Errorf("drawing has size %v, want %v as the PNG", drawn.Size, file.Size)
	}
	if got, want := drawn.Image.Bounds(), pixels.Bounds(); got != want {
		t.Fatalf("drawing covers %v, want %v as the PNG", got, want)
	}
	for y := range pixels.Bounds().Dy() {
		for x := range pixels.Bounds().Dx() {
			if got, want := drawn.Image.RGBAAt(x, y), color.RGBAModel.Convert(pixels.At(x, y)); got != want {
				t.Fatalf("pixel (%d,%d) is %v, want %v as in the PNG", x, y, got, want)
			}
		}
	}
}

func TestDrawSaysWhichPixelsEachNodeCovers(t *testing.T) {
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	d := flowchart.Diagram{
		Direction: diagram.Right,
		Nodes:     []flowchart.Node{{ID: "out", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0), Stroke: diagram.RGB(255, 0, 0)}}},
		Containers: []flowchart.Container{{
			ID: "group", Style: diagram.Style{Fill: diagram.RGB(0, 0, 255), Stroke: diagram.RGB(0, 0, 255)},
			Nodes: []flowchart.Node{{ID: "in"}},
		}},
	}
	for option, scale := range map[int]int{0: 2, 1: 1, 3: 3} {
		drawn := draw(t, d, png.Options{Scale: option})
		if len(drawn.Nodes) != 3 {
			t.Errorf("scale %d: Nodes is %v, want out, group and in", option, drawn.Nodes)
		}
		if in, group := drawn.Nodes["in"], drawn.Nodes["group"]; in.Empty() || !in.In(group) {
			t.Errorf("scale %d: node in covers %v, want pixels inside its container at %v", option, in, group)
		}
		for id, own := range map[string]color.RGBA{"out": red, "group": blue} {
			r := drawn.Nodes[id]
			if r.Empty() {
				t.Fatalf("scale %d: Nodes has no pixels for %s: %v", option, id, drawn.Nodes)
			}
			middle := r.Min.Y + r.Dy()/2
			for _, x := range []int{r.Min.X, r.Max.X - 1} {
				if got := drawn.Image.RGBAAt(x, middle); got != own {
					t.Errorf("scale %d: pixel (%d,%d) at the edge of %s %v is %v, want %v", option, x, middle, id, r, got, own)
				}
			}
			for _, x := range []int{r.Min.X - 1 - scale, r.Max.X + scale} {
				if got := drawn.Image.RGBAAt(x, middle); got == own {
					t.Errorf("scale %d: pixel (%d,%d) outside %s %v has its colour", option, x, middle, id, r)
				}
			}
		}
	}
}

func TestDrawGivesTheUpperBoxOfAParticipant(t *testing.T) {
	drawn := draw(t, parse(t, "sequenceDiagram\n a->>b: hello\n b->>a: bye"), png.Options{})
	if r, half := drawn.Nodes["a"], drawn.Image.Bounds().Dy()/2; r.Empty() || r.Max.Y >= half {
		t.Errorf("participant a covers %v, want its box in the upper half, above %d", r, half)
	}
}

func TestDrawRefusesWhatRenderRefuses(t *testing.T) {
	if drawn, err := png.Draw(t.Context(), oneNode("n", "n"), png.Options{MaxPixels: 1}); drawn.Image != nil {
		t.Error("a drawing above the pixel limit has an image, want none")
	} else if _, ok := errors.AsType[*diagram.LimitError](err); !ok {
		t.Errorf("a drawing above the pixel limit gives error %v, want *diagram.LimitError", err)
	}
	_, err := png.Draw(t.Context(), oneNode("n", "数"), png.Options{})
	if _, ok := errors.AsType[*png.GlyphError](err); !ok {
		t.Errorf("a character that no font has gives error %v, want *png.GlyphError", err)
	}
	_, err = png.Draw(t.Context(), oneNode("n", "n"), png.Options{Scale: 1 << 57, MaxPixels: math.MaxInt})
	if _, ok := errors.AsType[*diagram.LimitError](err); !ok {
		t.Errorf("an area above the largest int gives error %v, want *diagram.LimitError", err)
	}
}

func TestThemeColoursWhatItNames(t *testing.T) {
	const (
		flow     = "flowchart LR\n subgraph g [Group]\n a[Read] -->|label| b[Write]\n end"
		table    = "erDiagram\n ORDER {\n int id\n string name\n }"
		sequence = "sequenceDiagram\n participant a\n Note right of a: remark"
	)
	marked := color.RGBA{R: 160, B: 160, A: 255}
	purple := diagram.RGB(160, 0, 160)
	corner := func(id string) func(png.Drawing) image.Rectangle {
		return func(d png.Drawing) image.Rectangle {
			return image.Rect(6, 6, 18, 18).Add(d.Nodes[id].Min)
		}
	}
	leftEdge := func(id string) func(png.Drawing) image.Rectangle {
		return func(d png.Drawing) image.Rectangle {
			r := d.Nodes[id]
			return image.Rect(r.Min.X, r.Min.Y+r.Dy()/2, r.Min.X+1, r.Min.Y+r.Dy()/2+1)
		}
	}
	between := func(d png.Drawing) image.Rectangle {
		a, b := d.Nodes["a"], d.Nodes["b"]
		return image.Rect(a.Max.X+4, a.Min.Y, b.Min.X-4, a.Max.Y)
	}
	inside := func(id string) func(png.Drawing) image.Rectangle {
		return func(d png.Drawing) image.Rectangle { return d.Nodes[id].Inset(8) }
	}
	lowerHalf := func(d png.Drawing) image.Rectangle {
		r := d.Nodes["ORDER"].Inset(8)
		r.Min.Y += r.Dy() / 3
		return r
	}
	tests := []struct {
		name  string
		text  string
		theme diagram.Theme
		where func(png.Drawing) image.Rectangle
		all   bool // every pixel there has the colour, not only some
	}{
		{"background", flow, diagram.Theme{Background: purple}, func(png.Drawing) image.Rectangle { return image.Rect(0, 0, 20, 20) }, true},
		{"node fill", flow, diagram.Theme{NodeFill: purple}, corner("a"), true},
		{"node stroke", flow, diagram.Theme{NodeStroke: purple}, leftEdge("a"), true},
		{"container fill", flow, diagram.Theme{ContainerFill: purple}, corner("g"), true},
		{"container stroke", flow, diagram.Theme{ContainerStroke: purple}, leftEdge("g"), true},
		{"line", flow, diagram.Theme{Line: purple}, between, false},
		{"muted text", flow, diagram.Theme{MutedText: purple}, between, false},
		{"text", flow, diagram.Theme{Text: purple}, inside("a"), false},
		{"node text", flow, diagram.Theme{NodeText: purple}, inside("a"), false},
		{"header fill", table, diagram.Theme{HeaderFill: purple}, corner("ORDER"), true},
		{"row fill", table, diagram.Theme{RowFill: purple}, lowerHalf, false},
		{"note fill", sequence, diagram.Theme{NoteFill: purple}, corner("note 1"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parse(t, tt.text)
			plain, themed := draw(t, d, png.Options{}), draw(t, diagram.Themed{Diagram: d, Theme: tt.theme}, png.Options{})
			where := tt.where(themed)
			found := 0
			for y := where.Min.Y; y < where.Max.Y; y++ {
				for x := where.Min.X; x < where.Max.X; x++ {
					if themed.Image.RGBAAt(x, y) == marked {
						found++
					}
				}
			}
			if pixels := where.Dx() * where.Dy(); found == 0 || tt.all && found != pixels {
				t.Errorf("%d of the %d pixels in %v have the colour of the theme", found, pixels, where)
			}
			replaced := map[color.RGBA]bool{}
			for y := range themed.Image.Bounds().Dy() {
				for x := range themed.Image.Bounds().Dx() {
					if themed.Image.RGBAAt(x, y) == marked {
						replaced[plain.Image.RGBAAt(x, y)] = true
					}
				}
			}
			if len(replaced) != 1 {
				t.Errorf("the colour of the theme replaces %v, want one built-in colour", replaced)
			}
		})
	}
}

func TestColourOfANodeWinsOverTheTheme(t *testing.T) {
	d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Style: diagram.Style{Fill: diagram.RGB(255, 0, 0)}}}}
	drawn := draw(t, diagram.Themed{Diagram: d, Theme: diagram.Theme{NodeFill: diagram.RGB(0, 0, 0)}}, png.Options{})
	at := drawn.Nodes["n"].Min.Add(image.Pt(8, 8))
	if got, want := drawn.Image.RGBAAt(at.X, at.Y), (color.RGBA{R: 255, A: 255}); got != want {
		t.Errorf("fill of the node is %v, want its own colour %v", got, want)
	}
}
