// Package png draws diagrams as images, in memory or as PNG files, with the geometry of the SVG output.
package png

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	imagedraw "image/draw"
	imagepng "image/png"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

const (
	defaultScale     = 2
	defaultMaxPixels = 100_000_000
)

// Options for one image. The zero value uses the built-in fonts and colours and two pixels for each drawing unit.
type Options struct {
	Layout    diagram.Options
	Fonts     [][]byte // TrueType or OpenType, the preferred one first; the Go font and an emoji font follow
	Scale     int      // pixels for each drawing unit, 0 means 2
	MaxPixels int      // 0 means 100 million
	Theme     Theme
}

// Theme sets the colours of everything that has none of its own. A zero Color keeps the built-in one, which is
// made for a light background. Text without a colour of its own has that of the theme also on a node that sets
// its own fill.
type Theme struct {
	Background      diagram.Color // also inside hollow line ends and end dots, and behind the labels of edges outside containers
	NodeFill        diagram.Color // also every other row of a table
	NodeStroke      diagram.Color // also bars, the dots of a state diagram, and the line under the header of a table
	ContainerFill   diagram.Color // also behind the labels of edges inside the container
	ContainerStroke diagram.Color // also the border of a note
	HeaderFill      diagram.Color // of a table
	RowFill         diagram.Color // of a table
	NoteFill        diagram.Color
	Line            diagram.Color // edges and their ends, lifelines, and the lines that divide a class, a container or a frame
	Text            diagram.Color
	MutedText       diagram.Color // labels of edges, and the less important text of a table or a class
}

func (t Theme) colors() map[outline.Name]diagram.Color {
	return map[outline.Name]diagram.Color{
		outline.Background:      t.Background,
		outline.NodeFill:        t.NodeFill,
		outline.NodeStroke:      t.NodeStroke,
		outline.ContainerFill:   t.ContainerFill,
		outline.ContainerStroke: t.ContainerStroke,
		outline.HeaderFill:      t.HeaderFill,
		outline.RowFill:         t.RowFill,
		outline.NoteFill:        t.NoteFill,
		outline.LineColor:       t.Line,
		outline.TextColor:       t.Text,
		outline.MutedText:       t.MutedText,
	}
}

// Drawing is a diagram as pixels. Size is in drawing units. Nodes holds the rectangle of each box in pixels
// of Image, as Scene.Nodes returns it. The outer half of the border is outside that rectangle. The caller owns
// all of it.
type Drawing struct {
	Image *image.RGBA
	Size  diagram.Size
	Nodes map[string]image.Rectangle
}

// Image is a complete PNG file. Size is in drawing units.
type Image struct {
	Data []byte
	Size diagram.Size
}

// Render arranges a diagram and returns it as a PNG file. It returns the errors of Draw, and one from encoding.
// With a *diagram.DefectsError the file is complete, and with any other error there is none.
func Render(ctx context.Context, d diagram.Diagram, o Options) (Image, error) {
	drawn, err := Draw(ctx, d, o)
	if _, complete := errors.AsType[*diagram.DefectsError](err); err != nil && !complete {
		return Image{}, err
	}
	var out bytes.Buffer
	if err := imagepng.Encode(&out, drawn.Image); err != nil {
		return Image{}, fmt.Errorf("encode image: %w", err)
	}
	return Image{Data: out.Bytes(), Size: drawn.Size}, err
}

// Draw arranges a diagram and draws it in memory. It returns the errors of Arrange, a *diagram.LimitError before it
// draws an image above the limit, and a *GlyphError for a character that no font has. With a *diagram.DefectsError the
// drawing is complete, and with any other error there is none.
func Draw(ctx context.Context, d diagram.Diagram, o Options) (Drawing, error) {
	if o.Scale < 0 || o.MaxPixels < 0 {
		return Drawing{}, fmt.Errorf("png: scale %d and pixel limit %d must not be negative", o.Scale, o.MaxPixels)
	}
	o.Scale, o.MaxPixels = cmp.Or(o.Scale, defaultScale), cmp.Or(o.MaxPixels, defaultMaxPixels)
	face, err := typeface.Load(o.Fonts)
	if err != nil {
		return Drawing{}, err
	}
	scene, err := d.Arrange(ctx, outline.Medium(face), o.Layout)
	if err != nil {
		return Drawing{}, err
	}
	picture, err := outline.Draw(scene, face)
	if err != nil {
		return Drawing{}, err
	}
	width, height := scaled(picture.Size.Width, o.Scale), scaled(picture.Size.Height, o.Scale)
	if err := limit.CheckArea(diagram.Pixels, width, height, o.MaxPixels); err != nil {
		return Drawing{}, err
	}
	for _, e := range picture.Elements {
		for _, line := range e.Texts {
			if r, missing := face.Missing(line.Text); missing {
				return Drawing{}, &GlyphError{e.ID, r}
			}
		}
	}

	c := canvas{image: image.NewRGBA(image.Rect(0, 0, width, height)), scale: o.Scale, face: face, colors: o.Theme.colors()}
	c.fill(c.image.Bounds(), outline.Paint{Theme: outline.Background})
	for _, e := range picture.Elements {
		if err := ctx.Err(); err != nil {
			return Drawing{}, err
		}
		for _, m := range e.Marks {
			c.mark(m)
		}
		for _, line := range e.Texts {
			if err := c.text(line); err != nil {
				return Drawing{}, err
			}
		}
	}
	drawing := Drawing{Image: c.image, Size: picture.Size, Nodes: nodes(scene, o.Scale)}
	if len(scene.Defects) > 0 {
		return drawing, &diagram.DefectsError{Defects: scene.Defects}
	}
	return drawing, nil
}

func nodes(s diagram.Scene, scale int) map[string]image.Rectangle {
	rects := s.Nodes()
	found := make(map[string]image.Rectangle, len(rects))
	for id, r := range rects {
		found[id] = pixels(outline.Place(r), scale)
	}
	return found
}

func pixels(r diagram.Rect, scale int) image.Rectangle {
	return image.Rect(r.X*scale, r.Y*scale, (r.X+r.Width)*scale, (r.Y+r.Height)*scale)
}

// scaled returns length*scale, or the largest int when that is less.
func scaled(length, scale int) int {
	if length > math.MaxInt/scale {
		return math.MaxInt
	}
	return length * scale
}

type canvas struct {
	image  *image.RGBA
	scale  int
	face   *typeface.Typeface
	colors map[outline.Name]diagram.Color // of the theme
	pen    vector.Rasterizer              // keeps its buffer from one area to the next
}

func (c *canvas) source(p outline.Paint) image.Image {
	r, g, b, _ := p.Color(c.colors).RGB()
	return image.NewUniform(color.RGBA{r, g, b, 0xff})
}

func (c *canvas) fill(r image.Rectangle, p outline.Paint) {
	imagedraw.Draw(c.image, r, c.source(p), image.Point{}, imagedraw.Src)
}

func (c *canvas) mark(m outline.Mark) {
	if m.Rect != nil {
		r := pixels(*m.Rect, c.scale)
		if !m.Fill.None() {
			c.fill(r, m.Fill)
		}
		if !m.Stroke.None() {
			c.area(frame(r, m.Width*float64(c.scale)), m.Stroke)
		}
		return
	}
	loops := flatten(m.Path, float64(c.scale))
	if !m.Fill.None() {
		c.area(loops, m.Fill)
	}
	if !m.Stroke.None() {
		for _, l := range loops {
			for _, part := range dashes(l, m.Dash, float64(c.scale)) {
				c.area(stroke(part, m.Width*float64(c.scale)), m.Stroke)
			}
		}
	}
}

// text draws bold text in a font without a bold form twice, a little apart.
func (c *canvas) text(line outline.Line) error {
	drawer := font.Drawer{Dst: c.image, Src: c.source(line.Paint), Dot: fixed.Point26_6{
		X: fixed.Int26_6(line.X * float64(c.scale) * 64),
		Y: fixed.Int26_6(line.Baseline * float64(c.scale) * 64),
	}}
	for _, run := range c.face.Runs(line.Text) {
		face, err := c.face.Face(run, line.Size*c.scale, line.Weight)
		if err != nil {
			return err
		}
		drawer.Face = face
		if line.Weight == typeface.Bold && !c.face.HasBold(run) {
			start, stem := drawer.Dot, fixed.Int26_6(line.Size*c.scale*64/24)
			drawer.Dot.X += stem
			drawer.DrawString(run.Text)
			drawer.Dot = start
		}
		drawer.DrawString(run.Text)
	}
	return nil
}

// GlyphError reports a character that no font has. ID is empty for the title.
type GlyphError struct {
	ID   string
	Rune rune
}

func (e *GlyphError) Error() string {
	if e.ID == "" {
		return fmt.Sprintf("title: no font has %q", e.Rune)
	}
	return fmt.Sprintf("%q: no font has %q", e.ID, e.Rune)
}
