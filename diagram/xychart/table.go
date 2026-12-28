package xychart

import (
	"math"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// Columns of a table that hold words.
const (
	places = iota
	plots
	labels
	wordColumns
)

type row struct {
	plot, point int // plot is -1 in the row of a place without values
	words       [wordColumns]string
	number      string
}

func (d Diagram) rows() []row {
	var rows []row
	for i := range d.slots() {
		place := d.place(i)
		for k, p := range d.Plots {
			if i >= len(p.Points) {
				continue
			}
			r := row{plot: k, point: i, number: number(p.Points[i].Value)}
			r.words[places], r.words[labels] = place, p.Points[i].Label
			place = ""
			if len(d.Plots) > 1 {
				r.words[plots] = p.Name
				if p.Name == "" {
					r.words[plots] = "plot " + strconv.Itoa(k+1)
				}
			}
			rows = append(rows, r)
		}
		if place != "" {
			rows = append(rows, row{plot: -1, words: [wordColumns]string{places: place}})
		}
	}
	return rows
}

// table has a row for each value: its place on the X axis, its plot when there are several, a bar, the number and the
// label. The columns with words share the width that the bars and the numbers leave.
func (d Diagram) table(m diagram.Medium) diagram.Scene {
	rows := d.rows()
	gap := m.Padding.Width
	numbers, used, wrap := tableColumns(m, rows)
	var widths [wordColumns]int
	for _, r := range rows {
		for c, text := range r.words {
			_, size := lettering.WrapToSize(m, text, wrap, diagram.MemberText)
			widths[c] = max(widths[c], size.Width)
		}
	}
	xTitle, xSize := lettering.WrapToSize(m, d.X.Title, wrap, diagram.MutedText)
	widths[places] = max(widths[places], xSize.Width)
	words := 0
	for c, u := range used {
		if u {
			words += widths[c] + gap
		}
	}
	bars := lettering.Bars(m, words+gap+numbers)
	plotsX := widths[places] + gap
	barsX := plotsX
	if used[plots] {
		barsX += widths[plots] + gap
	}
	numbersX := barsX + bars + gap
	labelsX := numbersX + numbers + gap

	var s diagram.Scene
	y := 0
	write := func(x int, owner string, lines []string, size diagram.Size, role diagram.TextRole) {
		for i, line := range lines {
			if width := m.Measure(line, role).Width; width > 0 {
				s.Texts = append(s.Texts, diagram.Text{Owner: owner, Lines: []string{line}, Role: role, Rect: diagram.Rect{X: x, Y: y + i, Width: width, Height: 1}})
				s.Size.Width = max(s.Size.Width, x+width)
			}
		}
		s.Size.Height = max(s.Size.Height, y+size.Height)
	}
	if d.X.Title != "" || d.Y.Title != "" {
		write(0, "", xTitle, xSize, diagram.MutedText)
		yTitle, ySize := lettering.WrapToSize(m, d.Y.Title, bars+gap+numbers, diagram.MutedText)
		write(barsX, "", yTitle, ySize, diagram.MutedText)
		y = s.Size.Height
	}
	scale := d.measured(true)
	for _, r := range rows {
		id := ""
		if r.plot >= 0 {
			value := d.Plots[r.plot].Points[r.point].Value
			if from, length := scale.bar(value, bars); length > 0 {
				id = pointID(r.plot, r.point)
				s.Boxes = append(s.Boxes, diagram.Box{
					ID: id, Shape: diagram.Bar, Style: diagram.Style{Series: r.plot + 1},
					Rect: diagram.Rect{X: barsX + from, Y: y, Width: length, Height: 1},
				})
			}
			width := m.Measure(r.number, diagram.MutedText).Width
			write(numbersX+numbers-width, id, []string{r.number}, diagram.Size{Height: 1}, diagram.MutedText)
		}
		for c, x := range [wordColumns]int{0, plotsX, labelsX} {
			lines, size := lettering.WrapToSize(m, r.words[c], wrap, diagram.MemberText)
			write(x, id, lines, size, diagram.MemberText)
		}
		y = s.Size.Height
	}
	return s
}

// place returns the text of a place on the X axis.
func (d Diagram) place(i int) string {
	switch {
	case len(d.X.Categories) > 0:
		return d.X.Categories[i]
	case d.X.Range == Range{}:
		return strconv.Itoa(i + 1)
	}
	r, last := d.X.Range, d.slots()-1
	switch i {
	case 0:
		return number(r.From)
	case last:
		return number(r.To)
	}
	fine := step{1, min(0, stepOf(r, last).exponent-2)}
	value := r.From + float64((r.To-r.From)*float64(i)/float64(last))
	return number(fine.times(math.Round(fine.count(value))))
}

// bar returns where the bar of a value starts and its length, where the range has the given number of units. A bar
// starts at 0, or at the end of the range that is nearer to 0. Only a value at its start or beyond has no bar.
func (r Range) bar(value float64, units int) (from, length int) {
	base := max(r.From, min(r.To, 0))
	end := max(r.From, min(r.To, value))
	if end == base {
		return 0, 0
	}
	a, b := r.at(base, units), r.at(end, units)
	if a == b {
		if end < base {
			a--
		}
		return max(0, min(a, units-1)), 1
	}
	return min(a, b), max(a, b) - min(a, b)
}

func tableColumns(m diagram.Medium, rows []row) (int, [wordColumns]bool, int) {
	gap := m.Padding.Width
	numbers := 0
	used := [wordColumns]bool{places: true}
	for _, r := range rows {
		numbers = max(numbers, m.Measure(r.number, diagram.MutedText).Width)
		for c, text := range r.words {
			used[c] = used[c] || text != ""
		}
	}
	columns := 0
	for _, u := range used {
		if u {
			columns++
		}
	}
	wrap := 0
	if m.MaxWidth > 0 {
		wrap = max(1, (m.MaxWidth-lettering.FewestBars-gap-numbers-columns*gap)/columns)
	}
	return numbers, used, wrap
}
