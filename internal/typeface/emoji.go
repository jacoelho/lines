package typeface

import (
	_ "embed"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

//go:embed emoji/emoji.ttf
var emojiTTF []byte

//go:embed emoji/sequences.txt
var emojiSequences string

var emojiFont = sync.OnceValues(func() (*sfnt.Font, error) { return opentype.Parse(emojiTTF) })

const (
	textVariant  rune = 0xfe0e
	emojiVariant rune = 0xfe0f
	joiner       rune = 0x200d

	// privateGlyphs is the first code point that build.py gives to the glyphs of sequences.
	privateGlyphs rune = 0xf0000
)

func isTone(r rune) bool { return r >= 0x1f3fb && r <= 0x1f3ff }

// sequence is a series of characters that the emoji font shows as one glyph.
type sequence struct {
	rest  []rune
	glyph rune
}

// sequencesByFirst holds the sequences that start with a character, the longest first.
var sequencesByFirst = sync.OnceValue(func() map[rune][]sequence {
	found := map[rune][]sequence{}
	for line := range strings.Lines(emojiSequences) {
		joined, glyph, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		runes := []rune(joined)
		found[runes[0]] = append(found[runes[0]], sequence{runes[1:], []rune(glyph)[0]})
	}
	for _, s := range found {
		slices.SortStableFunc(s, func(a, b sequence) int { return len(b.rest) - len(a.rest) })
	}
	return found
})

// joined returns the glyph of the longest sequence at the start of a text, and the number of characters it covers.
func joined(text []rune) (glyph rune, length int, ok bool) {
	for _, s := range sequencesByFirst()[text[0]] {
		if n, ok := s.match(text); ok {
			return s.glyph, n, true
		}
	}
	return 0, 0, false
}

func (s sequence) match(text []rune) (length int, ok bool) {
	at := 1
	for _, want := range s.rest {
		at += modifiers(text[at:])
		if at == len(text) || text[at] != want {
			return 0, false
		}
		at++
	}
	return at + modifiers(text[at:]), true
}

// modifiers counts the characters that change only the colour of the emoji before them.
func modifiers(text []rune) int {
	for i, r := range text {
		if r != emojiVariant && !isTone(r) {
			return i
		}
	}
	return len(text)
}
