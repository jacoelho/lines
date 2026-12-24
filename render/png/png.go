// Package png writes diagrams as PNG images with the geometry and colours of the SVG output.
package png

import (
	"bytes"
	"cmp"
	"context"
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
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

const (
	defaultScale     = 2
	defaultMaxPixels = 100_000_000
)

// Options for one image. The zero value uses the built-in fonts and two pixels for each drawing unit.
type Options struct {
	Layout    diagram.Options
	Fonts     [][]byte // TrueType or OpenType, the preferred one first; the Go font and an emoji font follow
	Scale     int      // pixels for each drawing unit, 0 means 2
	MaxPixels int      // 0 means 100 million
}

// Image is a complete PNG file. Size is in drawing units.
type Image struct {
	Data     []byte
	Size     diagram.Size
	Warnings []diagram.Warning
}

// Render arranges a diagram and draws it. It returns a *SizeError before it draws an image above the limit, and
// a *GlyphError for a character that no font has.
func Render(ctx context.Context, d diagram.Diagram, o Options) (Image, error) {
	if o.Scale < 0 || o.MaxPixels < 0 {
		return Image{}, fmt.Errorf("png: scale %d and pixel limit %d must not be negative", o.Scale, o.MaxPixels)
	}
	o.Scale, o.MaxPixels = cmp.Or(o.Scale, defaultScale), cmp.Or(o.MaxPixels, defaultMaxPixels)
	face, err := typeface.Load(o.Fonts)
	if err != nil {
		return Image{}, err
	}
	scene, err := d.Arrange(ctx, outline.Medium(face), o.Layout)
	if err != nil {
		return Image{}, err
	}
	picture, err := outline.Draw(scene, face)
	if err != nil {
		return Image{}, err
	}
	width, height := scaled(picture.Size.Width, o.Scale), scaled(picture.Size.Height, o.Scale)
	if width > o.MaxPixels/height {
		return Image{}, &SizeError{width, height}
	}
	for _, e := range picture.Elements {
		for _, line := range e.Texts {
			if r, missing := face.Missing(line.Text); missing {
				return Image{}, &GlyphError{e.ID, r}
			}
		}
	}

	c := canvas{image: image.NewRGBA(image.Rect(0, 0, width, height)), scale: o.Scale, face: face}
	c.fill(c.image.Bounds(), outline.Paint{Theme: "background"})
	for _, e := range picture.Elements {
		if err := ctx.Err(); err != nil {
			return Image{}, err
		}
		for _, m := range e.Marks {
			c.mark(m)
		}
		for _, line := range e.Texts {
			if err := c.text(line); err != nil {
				return Image{}, err
			}
		}
	}
	var out bytes.Buffer
	if err := imagepng.Encode(&out, c.image); err != nil {
		return Image{}, fmt.Errorf("encode image: %w", err)
	}
	return Image{Data: out.Bytes(), Size: picture.Size, Warnings: scene.Warnings}, nil
}

// scaled returns length*scale, or the largest int when that is less.
func scaled(length, scale int) int {
	if length > math.MaxInt/scale {
		return math.MaxInt
	}
	return length * scale
}

type canvas struct {
	image *image.RGBA
	scale int
	face  *typeface.Typeface
	pen   vector.Rasterizer // keeps its buffer from one area to the next
}

func source(p outline.Paint) image.Image {
	r, g, b, _ := p.Color().RGB()
	return image.NewUniform(color.RGBA{r, g, b, 0xff})
}

func (c *canvas) fill(r image.Rectangle, p outline.Paint) {
	imagedraw.Draw(c.image, r, source(p), image.Point{}, imagedraw.Src)
}

func (c *canvas) mark(m outline.Mark) {
	if m.Rect != nil {
		r := image.Rect(m.Rect.X, m.Rect.Y, m.Rect.X+m.Rect.Width, m.Rect.Y+m.Rect.Height)
		r.Min, r.Max = r.Min.Mul(c.scale), r.Max.Mul(c.scale)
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
	drawer := font.Drawer{Dst: c.image, Src: source(line.Paint), Dot: fixed.Point26_6{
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

// SizeError reports an image above the pixel limit.
type SizeError struct{ Width, Height int }

func (e *SizeError) Error() string {
	return fmt.Sprintf("image of %d by %d pixels is too large", e.Width, e.Height)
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
	return fmt.Sprintf("%s: no font has %q", e.ID, e.Rune)
}
