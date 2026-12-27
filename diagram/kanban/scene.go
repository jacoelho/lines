package kanban

import (
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	fewestLetters = 12 // room in a column, so that short titles do not make narrow ones
	accent        = 4  // height of the strip in the colour of a column
)

// remarks returns what a card shows below its text.
func (c Card) remarks() string {
	return strings.Join(slices.DeleteFunc([]string{c.Ticket, c.Assignee, priorityTexts[c.Priority]}, func(text string) bool {
		return text == ""
	}), ", ")
}

// written is a card or a title with its lines. A card has its remarks in a second part.
type written struct {
	id    string
	lines [2][]string
	sizes [2]diagram.Size
}

var cardRoles = [2]diagram.TextRole{diagram.LabelText, diagram.MutedText}

func (w written) height() int { return w.sizes[0].Height + w.sizes[1].Height }

func (d Diagram) board(m diagram.Medium) diagram.Scene {
	count := len(d.Columns)
	if count == 0 {
		return diagram.Scene{}
	}
	gap, inset, between := m.Gap.Width/2, m.Padding.Width/2, m.Gap.Height/3
	around := 2*inset + 2*m.Padding.Width
	perRow := count
	limit := lettering.Share(m, count, count*around+(count-1)*gap)
	text := d.textWidth(m, limit)
	if m.MaxWidth > 0 && count*(text+around+gap)-gap > m.MaxWidth {
		limit = lettering.Share(m, 1, around)
		text = d.textWidth(m, limit)
		perRow = max(1, min(count, (m.MaxWidth+gap)/(text+around+gap)))
	}
	width := text + around
	var s diagram.Scene
	for start := 0; start < count; start += perRow {
		row := d.Columns[start:min(count, start+perRow)]
		top := s.Size.Height
		if start > 0 {
			top += between
		}
		titles := make([]written, len(row))
		cards := make([][]written, len(row))
		title, tallest := 0, 0
		for i, column := range row {
			titles[i] = write(m, column.Title, "", text, diagram.NameText)
			title = max(title, titles[i].height())
			height := 0
			for k, card := range column.Cards {
				c := write(m, card.Text, card.remarks(), text, diagram.LabelText)
				c.id = cardID(start+i, k)
				cards[i] = append(cards[i], c)
				height += c.height() + 2*m.Padding.Height + between
			}
			tallest = max(tallest, height)
		}
		first := m.Padding.Height + title + between
		height := first + tallest - min(tallest, between) + max(1, inset)
		for i := range row {
			x, id := i*(width+gap), columnID(start+i)
			s.Boxes = append(s.Boxes, diagram.Box{ID: id, Shape: diagram.Container, Rect: diagram.Rect{X: x, Y: top, Width: width, Height: height}})
			if !lettering.InCells(m) {
				s.Boxes = append(s.Boxes, diagram.Box{
					Shape: diagram.Bar, Style: diagram.Style{Series: start + i + 1}, Rect: diagram.Rect{X: x, Y: top, Width: width, Height: accent},
				})
			}
			size := titles[i].sizes[0]
			s.Texts = append(s.Texts, diagram.Text{
				Owner: id, Lines: titles[i].lines[0], Role: diagram.NameText,
				Rect: diagram.Rect{X: x + (width-size.Width)/2, Y: top + m.Padding.Height, Width: size.Width, Height: size.Height},
			})
			y := top + first
			for _, card := range cards[i] {
				r := diagram.Rect{X: x + inset, Y: y, Width: width - 2*inset, Height: card.height() + 2*m.Padding.Height}
				s.Boxes = append(s.Boxes, diagram.Box{ID: card.id, Parent: id, Shape: diagram.Rounded, Rect: r})
				s.Texts = append(s.Texts, card.texts(m, r.X+m.Padding.Width, y+m.Padding.Height)...)
				y += r.Height + between
			}
		}
		s.Size = diagram.Size{Width: max(s.Size.Width, len(row)*(width+gap)-gap), Height: top + height}
	}
	return s
}

// textWidth returns the width that every column has for its texts, when each is wrapped at a limit.
func (d Diagram) textWidth(m diagram.Medium, limit int) int {
	widest := min(limit, m.Measure(strings.Repeat("x", fewestLetters), diagram.LabelText).Width)
	for _, column := range d.Columns {
		widest = max(widest, write(m, column.Title, "", limit, diagram.NameText).sizes[0].Width)
		for _, card := range column.Cards {
			w := write(m, card.Text, card.remarks(), limit, diagram.LabelText)
			widest = max(widest, w.sizes[0].Width, w.sizes[1].Width)
		}
	}
	return widest
}

func write(m diagram.Medium, text, remarks string, limit int, role diagram.TextRole) written {
	var w written
	w.lines[0], w.sizes[0] = lettering.WrapToSize(m, text, limit, role)
	if remarks != "" {
		w.lines[1], w.sizes[1] = lettering.WrapToSize(m, remarks, limit, diagram.MutedText)
	}
	return w
}

// texts returns the lines of a card, each as a text of its own, because all of them start at the left.
func (w written) texts(m diagram.Medium, x, y int) []diagram.Text {
	var texts []diagram.Text
	for part, lines := range w.lines {
		for _, line := range lines {
			size := m.Measure(line, cardRoles[part])
			texts = append(texts, diagram.Text{
				Owner: w.id, Lines: []string{line}, Role: cardRoles[part],
				Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height},
			})
			y += size.Height
		}
	}
	return texts
}
