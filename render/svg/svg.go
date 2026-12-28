// Package svg writes diagrams as SVG documents.
package svg

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
	"github.com/jacoelho/lines/internal/typeface"
)

// Options for one document. The zero value uses the built-in fonts.
type Options struct {
	Layout diagram.Options
	Fonts  [][]byte // TrueType or OpenType, the preferred one first; the Go font and an emoji font follow
}

// Image is a complete SVG document. Size is in drawing units.
type Image struct {
	Data []byte
	Size diagram.Size
}

// Render arranges a diagram and returns it as an SVG document. Colours of the theme are CSS variables whose names start
// with --lines-, and the colours of a diagram.Themed hold where the page sets none. Each node and edge is an element
// with its ID in data-id. Several elements can have the same ID, such as the two boxes of a participant.
//
// It returns the errors of Arrange. With a *diagram.DefectsError the document is complete, and with any other error
// there is none.
func Render(ctx context.Context, d diagram.Diagram, o Options) (Image, error) {
	face, err := typeface.Load(o.Fonts)
	if err != nil {
		return Image{}, err
	}
	scene, err := d.Arrange(ctx, outline.Medium(face), o.Layout)
	if err != nil {
		return Image{}, err
	}
	picture := outline.Draw(scene, face)
	w := writer{colors: picture.Colors}
	role := ""
	if scene.Accessible.Title != "" {
		role = ` role="img"`
	}
	w.printf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" font-family="%s, sans-serif"%s>`,
		picture.Size.Width, picture.Size.Height, picture.Size.Width, picture.Size.Height, escape(quoted(face.Families)), role)
	if title := scene.Accessible.Title; title != "" {
		w.printf("<title>%s</title>", escape(title))
	}
	if description := scene.Accessible.Description; description != "" {
		w.printf("<desc>%s</desc>", escape(description))
	}
	w.raw(`<rect width="100%" height="100%"`)
	w.paint("fill", outline.Paint{Theme: outline.Background})
	w.raw("/>")
	for _, e := range picture.Elements {
		if err := ctx.Err(); err != nil {
			return Image{}, err
		}
		w.element(e)
	}
	w.printf("</svg>\n")
	image := Image{Data: w.Bytes(), Size: picture.Size}
	if len(scene.Defects) > 0 {
		return image, &diagram.DefectsError{Defects: scene.Defects}
	}
	return image, nil
}

type writer struct {
	bytes.Buffer
	colors outline.Colors
}

func (w *writer) printf(format string, args ...any) { fmt.Fprintf(&w.Buffer, format, args...) }

func (w *writer) element(e outline.Element) {
	w.raw("\n<g")
	if e.ID != "" {
		w.raw(` data-id="`)
		w.escaped(e.ID)
		w.raw(`"`)
	}
	w.raw(">")
	for _, m := range e.Marks {
		if m.Rect != nil {
			w.raw("<rect")
			w.integer("x", m.Rect.X)
			w.integer("y", m.Rect.Y)
			w.integer("width", m.Rect.Width)
			w.integer("height", m.Rect.Height)
		} else {
			w.raw(`<path d="`)
			w.path(m.Path)
			w.raw(`"`)
		}
		w.paint("fill", m.Fill)
		if m.Fill.Transparency > 0 {
			w.attribute("fill-opacity", float64(100-m.Fill.Transparency)/100)
		}
		if !m.Stroke.None() {
			w.paint("stroke", m.Stroke)
			w.attribute("stroke-width", m.Width)
		}
		if len(m.Dash) > 0 {
			w.raw(` stroke-dasharray="`)
			for i, d := range m.Dash {
				if i > 0 {
					w.raw(" ")
				}
				w.number(d)
			}
			w.raw(`"`)
		}
		w.raw("/>")
	}
	for _, t := range e.Texts {
		if t.Text == "" {
			continue
		}
		w.raw("<text")
		w.attribute("x", t.X)
		w.attribute("y", t.Baseline)
		w.integer("font-size", t.Size)
		if t.Weight == typeface.Bold {
			w.raw(` font-weight="bold"`)
		}
		w.attribute("textLength", float64(t.Width)/64)
		w.paint("fill", t.Paint)
		w.raw(` xml:space="preserve">`)
		w.escaped(t.Text)
		w.raw("</text>")
	}
	w.raw("</g>")
}

func (w *writer) raw(s string)     { _, _ = w.WriteString(s) }
func (w *writer) escaped(s string) { _ = xml.EscapeText(&w.Buffer, []byte(s)) }
func (w *writer) integer(name string, n int) {
	w.raw(" " + name + `="`)
	var buf [24]byte
	_, _ = w.Write(strconv.AppendInt(buf[:0], int64(n), 10))
	w.raw(`"`)
}
func (w *writer) attribute(name string, v float64) {
	w.raw(" " + name + `="`)
	w.number(v)
	w.raw(`"`)
}
func (w *writer) number(v float64) {
	var buf [32]byte
	_, _ = w.Write(appendNumber(buf[:0], v))
}
func (w *writer) paint(name string, p outline.Paint) {
	w.raw(" " + name + `="`)
	if p.None() {
		w.raw(`none"`)
		return
	}
	if p.Theme != "" {
		w.raw("var(--lines-")
		w.raw(string(p.Theme))
		w.raw(", ")
	}
	r, g, b, _ := p.Color(w.colors).RGB()
	const digits = "0123456789abcdef"
	_, _ = w.Write([]byte{'#', digits[r>>4], digits[r&15], digits[g>>4], digits[g&15], digits[b>>4], digits[b&15]})
	if p.Theme != "" {
		w.raw(")")
	}
	w.raw(`"`)
}

func (w *writer) path(p outline.Path) {
	for _, s := range p {
		_ = w.WriteByte(byte(s.Verb))
		for i, q := range s.Points {
			if i > 0 {
				_ = w.WriteByte(' ')
			}
			w.number(q.X)
			_ = w.WriteByte(' ')
			w.number(q.Y)
		}
	}
}

func appendNumber(dst []byte, v float64) []byte {
	if n := int64(v); float64(n) == v {
		return strconv.AppendInt(dst, n, 10)
	}
	return bytes.TrimSuffix(bytes.TrimRight(strconv.AppendFloat(dst, v, 'f', 2, 64), "0"), []byte("."))
}

// quoted returns names as a list of CSS strings, separated by commas.
func quoted(names []string) string {
	inString := strings.NewReplacer("\\", "\\\\", "'", "\\'", "\n", "\\a ")
	list := make([]string, len(names))
	for i, name := range names {
		list[i] = "'" + inString.Replace(name) + "'"
	}
	return strings.Join(list, ", ")
}

func escape(s string) string {
	var b bytes.Buffer
	// Writing to a bytes.Buffer does not fail.
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
