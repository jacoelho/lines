package journey

import (
	"fmt"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/columns"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	faceSize  = 24
	dot       = 12 // of an actor in a task
	markLayer = 1  // above the lines, which run through the marks
)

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
	actors := d.actors()
	marks := make(map[string]actorMark, len(actors))
	var numbers []string
	for i, name := range actors {
		mark := actorMark{series: i + 1, size: diagram.Size{Width: dot, Height: dot}}
		if len(actors) > diagram.SeriesColors && mark.series >= diagram.SeriesColors {
			mark.number = strconv.Itoa(mark.series)
			mark.size = m.Measure(mark.number, diagram.MemberText)
			numbers = append(numbers, mark.number)
		}
		marks[name] = mark
	}
	left := m.Measure(strconv.Itoa(MaxScore), diagram.MutedText).Width + m.Gap.Width/2
	headers := m
	headers.Padding.Width = max(faceSize/2, m.Padding.Width/2)
	heads := columns.Place(headers, sections, numbers, left, func(section, task int) diagram.Box {
		return diagram.Box{ID: taskID(section, task), Layer: markLayer, Shape: diagram.Rounded, Style: diagram.Style{Series: section + 1, Tint: true}}
	})
	s := heads.Scene
	if tasks == 0 {
		return s
	}
	lettering.Move(&s, left, 0)
	extra := 0
	for i, section := range d.Sections {
		for k, task := range section.Tasks {
			head := heads.Rects[i][k]
			var entries []actorEntry
			for _, name := range task.Actors {
				entries = append(entries, actorEntry{mark: marks[name]})
			}
			height := placeActors(&s, taskID(i, k), entries, left+head.X+4, s.Size.Height-m.Padding.Height+6, head.Width-8, 4)
			if height > 0 {
				extra = max(extra, height+6)
			}
		}
	}
	for i := range s.Boxes {
		if s.Boxes[i].Shape == diagram.Rounded {
			s.Boxes[i].Rect.Height += extra
		}
	}
	bottom := s.Size.Height + extra
	s.Size.Width += left
	guide := func(y int) {
		s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{{X: left, Y: y}, {X: s.Size.Width, Y: y}}, Role: diagram.GuideLine})
	}
	level := max(faceSize, m.Measure("0", diagram.NameText).Height+m.Padding.Height)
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
	var previous diagram.Point
	first := true
	for i, section := range d.Sections {
		for k, task := range section.Tasks {
			head := heads.Rects[i][k]
			x, y := left+head.X+head.Width/2, at(task.Score)
			style := diagram.Style{Series: i + 1, Tint: true}
			point := diagram.Point{X: x, Y: y}
			if !first {
				s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{previous, point}})
			}
			previous, first = point, false
			s.Lines = append(s.Lines, diagram.Line{Points: []diagram.Point{{X: x, Y: bottom}, {X: x, Y: y}}, Stroke: diagram.Dotted, Style: style})
			addFace(&s, fmt.Sprintf("score-%d-%d", i+1, k+1), point, style, task.Score)
		}
	}
	if len(actors) > 0 {
		addLegend(&s, m, actors, marks, left)
	}
	return s
}

func addLegend(s *diagram.Scene, m diagram.Medium, actors []string, marks map[string]actorMark, left int) {
	var legend []actorEntry
	width := s.Size.Width - left
	for _, name := range actors {
		mark := marks[name]
		lines, size := lettering.WrapToSize(m, name, max(1, width-mark.size.Width-6), diagram.MemberText)
		legend = append(legend, actorEntry{mark: mark, lines: lines, size: size})
		width = max(width, mark.size.Width+6+size.Width)
	}
	lettering.Move(s, (width+left-s.Size.Width)/2, 0)
	s.Size.Width = width + left
	s.Size.Height += m.Gap.Height / 2
	s.Size.Height += placeActors(s, "", legend, left, s.Size.Height, width, m.Gap.Width)
}

type actorMark struct {
	series int
	number string
	size   diagram.Size
}

type actorEntry struct {
	mark  actorMark
	lines []string
	size  diagram.Size
}

func (e actorEntry) width() int {
	if len(e.lines) == 0 {
		return e.mark.size.Width
	}
	return e.mark.size.Width + 6 + e.size.Width
}

func placeActors(s *diagram.Scene, owner string, entries []actorEntry, left, top, width, gap int) int {
	y := top
	for len(entries) > 0 {
		n, wide, high := 0, 0, 0
		for _, e := range entries {
			if n > 0 {
				if wide+gap+e.width() > width {
					break
				}
				wide += gap
			}
			wide += e.width()
			high = max(high, e.mark.size.Height, e.size.Height)
			n++
		}
		x := left + (width-wide)/2
		for _, e := range entries[:n] {
			size := e.mark.size
			r := diagram.Rect{X: x, Y: y + (high-size.Height)/2, Width: size.Width, Height: size.Height}
			if e.mark.number == "" {
				s.Boxes = append(s.Boxes, diagram.Box{Layer: markLayer + 1, Shape: diagram.StartDot, Style: diagram.Style{Series: e.mark.series}, Rect: r})
			} else {
				s.Texts = append(s.Texts, diagram.Text{Owner: owner, Role: diagram.MemberText, Lines: []string{e.mark.number}, Rect: r})
			}
			if len(e.lines) > 0 {
				s.Texts = append(s.Texts, diagram.Text{Role: diagram.MemberText, Lines: e.lines,
					Rect: diagram.Rect{X: x + size.Width + 6, Y: y + (high-e.size.Height)/2, Width: e.size.Width, Height: e.size.Height}})
			}
			x += e.width() + gap
		}
		y += high
		entries = entries[n:]
		if len(entries) > 0 {
			y += 4
		}
	}
	return y - top
}

func addFace(s *diagram.Scene, id string, centre diagram.Point, style diagram.Style, score int) {
	x, y := centre.X, centre.Y
	s.Boxes = append(s.Boxes, diagram.Box{
		ID: id, Layer: markLayer, Shape: diagram.Circle, Style: style,
		Rect: diagram.Rect{X: x - faceSize/2, Y: y - faceSize/2, Width: faceSize, Height: faceSize},
	})
	for _, eye := range []int{x - 4, x + 4} {
		s.Lines = append(s.Lines, diagram.Line{
			Layer: markLayer + 1, Stroke: diagram.Thick,
			Points: []diagram.Point{{X: eye, Y: y - 5}, {X: eye, Y: y - 2}},
		})
	}
	bend := 0
	switch {
	case score < 3:
		bend = -3
	case score > 3:
		bend = 3
	}
	s.Lines = append(s.Lines, diagram.Line{
		Layer: markLayer + 1, Cubic: true,
		Points: []diagram.Point{
			{X: x - 5, Y: y + 5 - bend}, {X: x - 3, Y: y + 5 + bend},
			{X: x + 3, Y: y + 5 + bend}, {X: x + 5, Y: y + 5 - bend},
		},
	})
}
