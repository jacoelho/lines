package lettering

import "github.com/jacoelho/lines/diagram"

// Measure returns the size of lines of text below each other.
func Measure(m diagram.Medium, text []string, role diagram.TextRole) diagram.Size {
	var s diagram.Size
	for _, line := range text {
		one := m.Measure(line, role)
		s.Width, s.Height = max(s.Width, one.Width), s.Height+one.Height
	}
	return s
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
	written := Wrap(title, limit, func(text string) int { return m.Measure(text, diagram.TitleText).Width })
	size := Measure(m, written, diagram.TitleText)
	down := size.Height + m.Gap.Height/2
	right := max(0, (size.Width-s.Size.Width)/2)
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
	s.Size = diagram.Size{Width: max(s.Size.Width, size.Width), Height: s.Size.Height + down}
	s.Texts = append(s.Texts, diagram.Text{
		Lines: written, Role: diagram.TitleText,
		Rect: diagram.Rect{X: (s.Size.Width - size.Width) / 2, Width: size.Width, Height: size.Height},
	})
}
