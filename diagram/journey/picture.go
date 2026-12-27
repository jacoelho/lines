package journey

import (
	"fmt"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	dot       = 12 // of an actor in a task
	markLayer = 1  // above the lines, which run through the marks
)

// picture has a column for each task, with a mark at the height of its score, and below them a row for each actor with a
// dot in the columns of the tasks where the actor takes part.
func (d Diagram) picture(m diagram.Medium) diagram.Scene {
	sections := make([]columns.Section, len(d.Sections))
	tasks, lowest := 0, 1
	for i, section := range d.Sections {
		sections[i].Name = section.Name
		tasks += len(section.Tasks)
		for _, task := range section.Tasks {
			sections[i].Heads = append(sections[i].Heads, task.Name)
			lowest = min(lowest, task.Score)
		}
	}
	type row struct {
		name   []string
		size   diagram.Size
		middle int
	}
	actors := d.actors()
	rows := make(map[string]*row, len(actors))
	left := m.Measure(strconv.Itoa(MaxScore), diagram.MutedText).Width
	for _, name := range actors {
		r := &row{}
		r.name, r.size = lettering.WrapToSize(m, name, lettering.Share(m, tasks+1, 0), diagram.MemberText)
		rows[name] = r
		left = max(left, r.size.Width)
	}
	left += m.Gap.Width / 2
	heads := columns.Place(m, sections, nil, left, func(section, task int) diagram.Box {
		return diagram.Box{ID: taskID(section, task), Layer: markLayer, Shape: diagram.Rounded, Style: diagram.Style{Series: section + 1}}
	})
	s := heads.Scene
	if tasks == 0 {
		return s
	}
	lettering.Move(&s, left, 0)
	bottom := s.Size.Height
	s.Size.Width += left
	guide := func(y int) {
		s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{{X: left, Y: y}, {X: s.Size.Width, Y: y}}, Role: diagram.GuideLine})
	}
	level := m.Measure("0", diagram.NameText).Height + m.Padding.Height
	top := bottom + m.Gap.Height/2
	at := func(score int) int { return top + (MaxScore-score)*level + level/2 }
	for score := MaxScore; score >= lowest; score-- {
		guide(at(score))
		text := strconv.Itoa(score)
		size := m.Measure(text, diagram.MutedText)
		s.Texts = append(s.Texts, diagram.Text{
			Lines: []string{text}, Role: diagram.MutedText,
			Rect: diagram.Rect{X: left - m.Gap.Width/2 - size.Width, Y: at(score) - size.Height/2, Width: size.Width, Height: size.Height},
		})
	}
	s.Size.Height = at(lowest) + level - level/2
	if len(actors) > 0 {
		s.Size.Height += m.Gap.Height / 2
	}
	for _, name := range actors {
		r := rows[name]
		height := max(dot, r.size.Height) + m.Padding.Height
		r.middle = s.Size.Height + height/2
		guide(r.middle)
		s.Texts = append(s.Texts, diagram.Text{
			Lines: r.name, Role: diagram.MemberText,
			Rect: diagram.Rect{Y: r.middle - r.size.Height/2, Width: r.size.Width, Height: r.size.Height},
		})
		s.Size.Height += height
	}
	for i, section := range d.Sections {
		for k, task := range section.Tasks {
			head := heads.Rects[i][k]
			x, y := left+head.X+head.Width/2, at(task.Score)
			style := diagram.Style{Series: i + 1}
			s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{{X: x, Y: bottom}, {X: x, Y: y}}, Stroke: diagram.Dotted, Style: style})
			score := strconv.Itoa(task.Score)
			lettering.AddBox(&s, diagram.Box{
				ID: fmt.Sprintf("score-%d-%d", i+1, k+1), Layer: markLayer, Shape: diagram.Circle, Style: style,
				Rect: diagram.Rect{X: x - level/2, Y: y - level/2, Width: level, Height: level},
			}, []string{score}, m.Measure(score, diagram.NameText), diagram.NameText)
			for _, name := range task.Actors {
				s.Boxes = append(s.Boxes, diagram.Box{
					Layer: markLayer, Shape: diagram.StartDot,
					Rect: diagram.Rect{X: x - dot/2, Y: rows[name].middle - dot/2, Width: dot, Height: dot},
				})
			}
		}
	}
	return s
}
