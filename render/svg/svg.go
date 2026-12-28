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
	w.printf(`<rect width="100%%" height="100%%" fill="%s"/>`, w.paint(outline.Paint{Theme: outline.Background}))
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
	if e.ID == "" {
		w.printf("\n<g>")
	} else {
		w.printf("\n<g data-id=\"%s\">", escape(e.ID))
	}
	for _, m := range e.Marks {
		if m.Rect != nil {
			w.printf(`<rect x="%d" y="%d" width="%d" height="%d"`, m.Rect.X, m.Rect.Y, m.Rect.Width, m.Rect.Height)
		} else {
			_, _ = w.WriteString(`<path d="`)
			w.path(m.Path)
			_ = w.WriteByte('"')
		}
		w.printf(` fill="%s"`, w.paint(m.Fill))
		if m.Fill.Transparency > 0 {
			w.printf(` fill-opacity="%s"`, number(float64(100-m.Fill.Transparency)/100))
		}
		if !m.Stroke.None() {
			w.printf(` stroke="%s" stroke-width="%s"`, w.paint(m.Stroke), number(m.Width))
		}
		if len(m.Dash) > 0 {
			dash := make([]string, len(m.Dash))
			for i, d := range m.Dash {
				dash[i] = number(d)
			}
			w.printf(` stroke-dasharray="%s"`, strings.Join(dash, " "))
		}
		w.printf("/>")
	}
	for _, t := range e.Texts {
		if t.Text == "" {
			continue
		}
		weight := ""
		if t.Weight == typeface.Bold {
			weight = ` font-weight="bold"`
		}
		w.printf(`<text x="%s" y="%s" font-size="%d"%s textLength="%s" fill="%s" xml:space="preserve">%s</text>`,
			number(t.X), number(t.Baseline), t.Size, weight, number(float64(t.Width)/64), w.paint(t.Paint), escape(t.Text))
	}
	w.printf("</g>")
}

func (w *writer) paint(p outline.Paint) string {
	if p.None() {
		return "none"
	}
	r, g, b, _ := p.Color(w.colors).RGB()
	const digits = "0123456789abcdef"
	color := string([]byte{'#', digits[r>>4], digits[r&15], digits[g>>4], digits[g&15], digits[b>>4], digits[b&15]})
	if p.Theme != "" {
		return "var(--lines-" + string(p.Theme) + ", " + color + ")"
	}
	return color
}

func (w *writer) path(p outline.Path) {
	var buf [32]byte
	for _, s := range p {
		_ = w.WriteByte(byte(s.Verb))
		for i, q := range s.Points {
			if i > 0 {
				_ = w.WriteByte(' ')
			}
			_, _ = w.Write(appendNumber(buf[:0], q.X))
			_ = w.WriteByte(' ')
			_, _ = w.Write(appendNumber(buf[:0], q.Y))
		}
	}
}

func appendNumber(dst []byte, v float64) []byte {
	if n := int64(v); float64(n) == v {
		return strconv.AppendInt(dst, n, 10)
	}
	return bytes.TrimSuffix(bytes.TrimRight(strconv.AppendFloat(dst, v, 'f', 2, 64), "0"), []byte("."))
}

func number(v float64) string {
	var buf [32]byte
	return string(appendNumber(buf[:0], v))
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
