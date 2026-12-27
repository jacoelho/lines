package journey

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	indent   = 2 // of the tasks below the name of their section
	perPoint = 2 // cells of a bar
)

// table has a row for each task below the name of its section: the task, a bar and a number for the score, and the actors.
func (d Diagram) table(m diagram.Medium) diagram.Scene {
	gap := m.Padding.Width
	written := func(score int) string { return fmt.Sprintf("%d/%d", score, MaxScore) }
	middle := gap + MaxScore*perPoint + gap + m.Measure(written(MaxScore), diagram.MutedText).Width + gap
	indented := 0
	if slices.ContainsFunc(d.Sections, func(s Section) bool { return s.Name != "" }) {
		indented = indent
	}
	wrap := 0
	if m.MaxWidth > 0 {
		wrap = max(1, (m.MaxWidth-indented-middle)/2)
	}
	names := 0
	for _, section := range d.Sections {
		for _, task := range section.Tasks {
			_, size := lettering.WrapToSize(m, task.Name, wrap, diagram.MemberText)
			names = max(names, size.Width)
		}
	}
	var s diagram.Scene
	write := func(id, text string, x, y, limit int, role diagram.TextRole) int {
		lines, size := lettering.WrapToSize(m, text, limit, role)
		s.Texts = append(s.Texts, diagram.Text{
			Owner: id, Lines: lines, Role: role, Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height},
		})
		s.Size.Width = max(s.Size.Width, x+size.Width)
		return size.Height
	}
	bar := indented + names + gap
	y := 0
	for i, section := range d.Sections {
		if i > 0 {
			y++
		}
		left := 0
		if section.Name != "" {
			y += write(columns.SectionID(i), section.Name, 0, y, m.MaxWidth, diagram.MemberText)
			left = indented
		}
		for k, task := range section.Tasks {
			id := taskID(i, k)
			if task.Score > 0 {
				s.Boxes = append(s.Boxes, diagram.Box{
					ID: id, Shape: diagram.Bar, Style: diagram.Style{Series: i + 1},
					Rect: diagram.Rect{X: bar, Y: y, Width: task.Score * perPoint, Height: 1},
				})
			}
			height := write(id, task.Name, left, y, wrap, diagram.MemberText)
			write(id, written(task.Score), bar+MaxScore*perPoint+gap, y, 0, diagram.MutedText)
			if len(task.Actors) > 0 {
				height = max(height, write(id, strings.Join(task.Actors, ", "), indented+names+middle, y, wrap, diagram.MemberText))
			}
			y += height
		}
	}
	s.Size.Height = y
	return s
}
