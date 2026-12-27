// Package lettering breaks text into lines, measures it for a medium, tells terminals from images by the height
// of a line, puts the title above a scene and a text into a box, and gives columns of text and the bars in a terminal
// their width.
package lettering

import (
	"regexp"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
)

// Wrap splits text at its line breaks and then, when limit is above 0, so that lines are at most limit
// wide. It breaks at a space where it can, and inside a word only after a slash. A piece wider than the limit
// stays whole.
func Wrap(text string, limit int, width func(string) int) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		if limit <= 0 || width(paragraph) <= limit {
			lines = append(lines, paragraph)
			continue
		}
		line := ""
		for word := range strings.FieldsSeq(paragraph) {
			if line != "" {
				if width(word) <= limit && width(line+" "+word) > limit {
					lines = append(lines, line)
					line = ""
				} else {
					line += " "
				}
			}
			for _, piece := range pieces(word) {
				if line != "" && width(line+piece) > limit {
					lines = append(lines, strings.TrimSuffix(line, " "))
					line = ""
				}
				line += piece
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// piece is a part of a word that a line break may separate, with the slashes that end it. Slashes at the start of
// the word belong to the first piece.
var piece = regexp.MustCompile(`/*[^/]+/*|/+`)

func pieces(word string) []string { return piece.FindAllString(word, -1) }

// Limits lists the widths to try for a set of texts, from the widest line down to the widest piece.
func Limits(texts []string, width func(string) int) []int {
	line, whole, least := 0, 0, 0
	for _, text := range texts {
		for paragraph := range strings.SplitSeq(text, "\n") {
			line = max(line, width(paragraph))
			for word := range strings.FieldsSeq(paragraph) {
				whole = max(whole, width(word))
				for _, piece := range pieces(word) {
					least = max(least, width(piece))
				}
			}
		}
	}
	tries := []int{line * 3 / 4, line / 2, line / 3, line / 4, whole, least}
	slices.SortFunc(tries, func(a, b int) int { return b - a })
	var limits []int
	for _, limit := range tries {
		if limit >= least && limit < line && (len(limits) == 0 || limit < limits[len(limits)-1]) {
			limits = append(limits, limit)
		}
	}
	return limits
}

// WrapWidths lists the widths at which to try to wrap texts: that of some letters, and in a medium with a width also the
// narrower ones that Limits returns.
func WrapWidths(m diagram.Medium, texts []string, letters int, role diagram.TextRole) []int {
	width := func(text string) int { return m.Measure(text, role).Width }
	usual := width(strings.Repeat("n", letters))
	widths := []int{usual}
	if m.MaxWidth == 0 {
		return widths
	}
	for _, limit := range Limits(texts, width) {
		if limit < usual {
			widths = append(widths, limit)
		}
	}
	return widths
}
