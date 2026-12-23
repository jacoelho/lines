// Package textwrap breaks labels into lines at spaces.
package textwrap

import "strings"

// Wrap splits text at its line breaks and then, when limit is above 0, so that lines are at most limit
// wide. A word wider than that stays whole.
func Wrap(text string, limit int, width func(string) int) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		if limit <= 0 || width(paragraph) <= limit {
			lines = append(lines, paragraph)
			continue
		}
		line := ""
		for word := range strings.FieldsSeq(paragraph) {
			longer := word
			if line != "" {
				longer = line + " " + word
			}
			if line != "" && width(longer) > limit {
				lines = append(lines, line)
				longer = word
			}
			line = longer
		}
		lines = append(lines, line)
	}
	return lines
}

// Limits lists the widths to try for a set of texts, from the widest line down to the longest word.
func Limits(texts []string, width func(string) int) []int {
	line, word := 0, 0
	for _, text := range texts {
		for paragraph := range strings.SplitSeq(text, "\n") {
			line = max(line, width(paragraph))
			for w := range strings.FieldsSeq(paragraph) {
				word = max(word, width(w))
			}
		}
	}
	var limits []int
	for _, limit := range []int{line * 3 / 4, line / 2, line / 3, line / 4, word} {
		if limit >= word && limit < line && (len(limits) == 0 || limit < limits[len(limits)-1]) {
			limits = append(limits, limit)
		}
	}
	return limits
}
