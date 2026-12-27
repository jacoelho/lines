// Package columns places boxes in a row, each at the top of a column, with a box above those that belong to one section.
package columns

import (
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// Section is a group of columns beside each other. One without a name has no box above its columns, and one without
// heads takes the room of a column.
type Section struct {
	Name  string
	Heads []string
}

// Heads are the placed boxes, with the rectangle of each head by section. Text is the width of a text in a column.
type Heads struct {
	Scene diagram.Scene
	Rects [][]diagram.Rect
	Text  int
}

// SectionID returns the ID of the box of a section by its index.
func SectionID(section int) string { return "section-" + strconv.Itoa(section+1) }

// Place gives all columns the width that the widest text needs, of the heads and of the texts below them. The medium also
// has to hold what is as wide as around. The function look returns the box of a head without its place.
func Place(m diagram.Medium, sections []Section, below []string, around int, look func(section, head int) diagram.Box) Heads {
	gap, pad := m.Gap.Width/2, 2*m.Padding.Width
	count, texts := 0, slices.Clone(below)
	for _, section := range sections {
		count += max(1, len(section.Heads))
		texts = append(texts, section.Heads...)
	}
	limit := lettering.Share(m, count, around+(count-1)*gap+count*pad)
	width := 0
	for _, text := range texts {
		_, size := lettering.WrapToSize(m, text, limit, diagram.LabelText)
		width = max(width, size.Width+pad)
	}
	for _, section := range sections {
		if section.Name != "" {
			n := max(1, len(section.Heads))
			_, size := lettering.WrapToSize(m, section.Name, limit, diagram.NameText)
			width = max(width, (size.Width+pad-(n-1)*gap+n-1)/n)
		}
	}
	placed := Heads{Rects: make([][]diagram.Rect, len(sections)), Text: width - pad}
	s := &placed.Scene
	x, top, high, tall := 0, 0, 0, 0
	names := make([][]string, len(sections))
	sizes := make([]diagram.Size, len(sections))
	spans := make([]int, len(sections))
	for i, section := range sections {
		n := max(1, len(section.Heads))
		spans[i] = n*width + (n-1)*gap
		if section.Name != "" {
			names[i], sizes[i] = lettering.WrapToSize(m, section.Name, spans[i]-pad, diagram.NameText)
			high = max(high, sizes[i].Height+2*m.Padding.Height)
			top = high + m.Gap.Height/3
		}
	}
	for _, section := range sections {
		for _, head := range section.Heads {
			_, size := lettering.WrapToSize(m, head, placed.Text, diagram.LabelText)
			tall = max(tall, size.Height+2*m.Padding.Height)
		}
	}
	for i, section := range sections {
		if section.Name != "" {
			lettering.AddBox(s, diagram.Box{
				ID: SectionID(i), Layer: 1, Style: look(i, 0).Style,
				Rect: diagram.Rect{X: x, Width: spans[i], Height: high},
			}, names[i], sizes[i], diagram.NameText)
		}
		for k, head := range section.Heads {
			lines, size := lettering.WrapToSize(m, head, placed.Text, diagram.LabelText)
			b := look(i, k)
			b.Rect = diagram.Rect{X: x + k*(width+gap), Y: top, Width: width, Height: tall}
			lettering.AddBox(s, b, lines, size, diagram.LabelText)
			placed.Rects[i] = append(placed.Rects[i], b.Rect)
		}
		x += spans[i] + gap
	}
	s.Size = diagram.Size{Width: max(0, x-gap), Height: top + tall}
	return placed
}
