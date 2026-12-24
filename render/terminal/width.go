package terminal

import (
	"unicode"

	"golang.org/x/text/width"
)

const (
	joiner       rune = 0x200d
	emojiVariant rune = 0xfe0f
)

// isFlagLetter reports whether two of r stand for the flag of a region.
func isFlagLetter(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

// clusters splits text into the pieces that share a cell: a character with its accents, a flag, or a joined emoji.
func clusters(text string) []string {
	var found []string
	start, halfFlag := 0, false
	last := rune(-1)
	for i, r := range text {
		completes := halfFlag && isFlagLetter(r)
		halfFlag = isFlagLetter(r) && !completes
		extends := unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) || last == joiner || r >= 0x1f3fb && r <= 0x1f3ff ||
			completes
		if last >= 0 && !extends {
			found = append(found, text[start:i])
			start = i
		}
		last = r
	}
	if start < len(text) {
		found = append(found, text[start:])
	}
	return found
}

func clusterWidth(cluster string) int {
	cells := 0
	for _, r := range cluster {
		kind := width.LookupRune(r).Kind()
		switch {
		case isFlagLetter(r):
			cells++
		case kind == width.EastAsianWide || kind == width.EastAsianFullwidth || r == emojiVariant:
			cells = 2
		case !unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
			cells = max(cells, 1)
		}
	}
	return cells
}
