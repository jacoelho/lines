package lettering

import (
	"strings"

	"github.com/jacoelho/lines/diagram"
)

// Measure returns the size of lines of text below each other.
func Measure(m diagram.Medium, text []string, role diagram.TextRole) diagram.Size {
	var s diagram.Size
	for _, line := range text {
		one := m.Measure(line, role)
		s.Width, s.Height = max(s.Width, one.Width), s.Height+one.Height
	}
	return s
}

// WrapToSize wraps a text as Wrap does, and returns the size of its lines.
func WrapToSize(m diagram.Medium, text string, limit int, role diagram.TextRole) ([]string, diagram.Size) {
	lines := Wrap(text, limit, func(text string) int { return m.Measure(text, role).Width })
	return lines, Measure(m, lines, role)
}

const usualLetters = 24

// Share returns the greatest width of a text in one of several columns beside each other, where the medium also has to
// hold what stands around the texts. Without a width it is that of a text that is easy to read in a box.
func Share(m diagram.Medium, columns, around int) int {
	usual := m.Measure(strings.Repeat("x", usualLetters), diagram.LabelText).Width
	if m.MaxWidth <= 0 || columns < 1 {
		return max(1, usual)
	}
	return max(1, min(usual, (m.MaxWidth-around)/columns))
}

// AddBox adds a box with a text of the given size in its middle.
func AddBox(s *diagram.Scene, b diagram.Box, text []string, size diagram.Size, role diagram.TextRole) {
	s.Boxes = append(s.Boxes, b)
	s.Texts = append(s.Texts, diagram.Text{
		Owner: b.ID, Lines: text, Role: role,
		Rect: diagram.Rect{
			X: b.Rect.X + (b.Rect.Width-size.Width)/2, Y: b.Rect.Y + (b.Rect.Height-size.Height)/2,
			Width: size.Width, Height: size.Height,
		},
	})
}

// InCells reports whether the medium is a terminal, where a line of text is one unit high.
func InCells(m diagram.Medium) bool { return m.Measure("x", diagram.LabelText).Height <= 1 }

// AddTitle puts a title above everything in the scene. In a medium with a width, a title that is wider than
// both that and the scene is wrapped.
func AddTitle(s *diagram.Scene, title string, m diagram.Medium) {
	if title == "" {
		return
	}
	limit := 0
	if m.MaxWidth > 0 {
		limit = max(m.MaxWidth, s.Size.Width)
	}
	written, size := WrapToSize(m, title, limit, diagram.TitleText)
	down := size.Height + m.Gap.Height/2
	right := max(0, (size.Width-s.Size.Width)/2)
	Move(s, right, down)
	s.Size = diagram.Size{Width: max(s.Size.Width, size.Width), Height: s.Size.Height + down}
	s.Texts = append(s.Texts, diagram.Text{
		Lines: written, Role: diagram.TitleText,
		Rect: diagram.Rect{X: (s.Size.Width - size.Width) / 2, Width: size.Width, Height: size.Height},
	})
}

// Move moves everything in the scene.
func Move(s *diagram.Scene, right, down int) {
	for i := range s.Areas {
		a := &s.Areas[i]
		a.Start.X, a.Start.Y = a.Start.X+right, a.Start.Y+down
		for k := range a.Edges {
			e := &a.Edges[k]
			e.To.X, e.To.Y = e.To.X+right, e.To.Y+down
			e.Centre.X, e.Centre.Y = e.Centre.X+right, e.Centre.Y+down
		}
	}
	for i := range s.Boxes {
		s.Boxes[i].Rect.X += right
		s.Boxes[i].Rect.Y += down
	}
	for i := range s.Lines {
		for k := range s.Lines[i].Points {
			s.Lines[i].Points[k].X += right
			s.Lines[i].Points[k].Y += down
		}
	}
	for i := range s.Texts {
		s.Texts[i].Rect.X += right
		s.Texts[i].Rect.Y += down
	}
}
