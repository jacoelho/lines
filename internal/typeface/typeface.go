// Package typeface chooses a font for each character and measures text.
package typeface

import (
	"fmt"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/jacoelho/lines/diagram"
)

// Style is the look of a text. Size and Line, the height of its line, are in drawing units.
type Style struct {
	Size, Line int
	Weight     Weight
}

// Weight is the thickness of letters.
type Weight int

// The weights.
const (
	Regular Weight = iota
	Bold
)

var styles = map[diagram.TextRole]Style{
	diagram.LabelText:   {Size: 14, Line: 20},
	diagram.TitleText:   {Size: 20, Line: 28},
	diagram.EdgeText:    {Size: 12, Line: 16},
	diagram.MemberText:  {Size: 13, Line: 18},
	diagram.MessageText: {Size: 13, Line: 18},
	diagram.NumberText:  {Size: 13, Line: 18, Weight: Bold},
	diagram.NameText:    {Size: 14, Line: 20, Weight: Bold},
	diagram.MutedText:   {Size: 13, Line: 18},
}

// StyleOf returns the look of texts with a role.
func StyleOf(role diagram.TextRole) Style { return styles[role] }

// Typeface measures text in a list of fonts. It is not safe for concurrent use.
type Typeface struct {
	// Families names the fonts for text, the preferred one first.
	Families []string

	fonts  []*sfnt.Font
	bold   *sfnt.Font // of the Go font, the only one with a bold form
	buffer sfnt.Buffer
	faces  map[faceKey]font.Face
}

type fontIndex int

// noFont marks a character that every font lacks.
const noFont fontIndex = -1

type faceKey struct {
	font   fontIndex
	size   int
	weight Weight
}

var (
	goFont     = sync.OnceValues(func() (*sfnt.Font, error) { return opentype.Parse(goregular.TTF) })
	goBoldFont = sync.OnceValues(func() (*sfnt.Font, error) { return opentype.Parse(gobold.TTF) })
)

// Load reads TrueType or OpenType fonts. The Go font and an emoji font follow them.
func Load(fonts [][]byte) (*Typeface, error) {
	t := &Typeface{faces: map[faceKey]font.Face{}}
	for i, data := range fonts {
		parsed, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("read font %d: %w", i+1, err)
		}
		t.fonts = append(t.fonts, parsed)
		if family, err := parsed.Name(&t.buffer, sfnt.NameIDFamily); err == nil {
			t.Families = append(t.Families, family)
		}
	}
	text, err := goFont()
	if err != nil {
		return nil, fmt.Errorf("read the Go font: %w", err)
	}
	if t.bold, err = goBoldFont(); err != nil {
		return nil, fmt.Errorf("read the bold Go font: %w", err)
	}
	emoji, err := emojiFont()
	if err != nil {
		return nil, fmt.Errorf("read the emoji font: %w", err)
	}
	t.fonts = append(t.fonts, text, emoji)
	t.Families = append(t.Families, "Go")
	return t, nil
}

func (t *Typeface) emoji() fontIndex { return fontIndex(len(t.fonts) - 1) }

func (t *Typeface) has(f fontIndex, r rune) bool {
	i, err := t.fonts[f].GlyphIndex(&t.buffer, r)
	return err == nil && i != 0
}

type presentation int

const (
	asText presentation = iota
	asEmoji
)

func (t *Typeface) fontOf(r rune, p presentation) fontIndex {
	emoji := t.emoji()
	text := emoji - 1
	for f := range text {
		if t.has(f, r) {
			return f
		}
	}
	order := [...]fontIndex{text, emoji}
	if p == asEmoji {
		order = [...]fontIndex{emoji, text}
	}
	for _, f := range order {
		if (f != emoji || r < privateGlyphs) && t.has(f, r) {
			return f
		}
	}
	return noFont
}

// Run is a piece of a text in one font. Its characters select glyphs, and can differ from those of the text.
type Run struct {
	Text string
	font fontIndex
}

// Runs splits one line of text by font.
func (t *Typeface) Runs(text string) []Run {
	var runs []Run
	rest := []rune(text)
	glyphs := make([]rune, 0, len(rest))
	current := noFont
	flush := func() {
		if len(glyphs) > 0 {
			runs = append(runs, Run{string(glyphs), current})
			glyphs = glyphs[:0]
		}
	}
	add := func(f fontIndex, r rune) {
		if f != current {
			flush()
			current = f
		}
		glyphs = append(glyphs, r)
	}
	for len(rest) > 0 {
		if glyph, length, ok := joined(rest); ok {
			add(t.emoji(), glyph)
			rest = rest[length:]
			continue
		}
		r := rest[0]
		rest = rest[1:]
		if r == textVariant || r == emojiVariant {
			continue
		}
		p := asText
		if len(rest) > 0 && rest[0] == emojiVariant {
			p = asEmoji
		}
		f := t.fontOf(r, p)
		add(f, r)
		if f == t.emoji() {
			rest = rest[modifiers(rest):]
			if len(rest) > 0 && rest[0] == joiner {
				rest = rest[1:]
			}
		}
	}
	flush()
	return runs
}

// Missing returns the first character of a text that no font has.
func (t *Typeface) Missing(text string) (r rune, missing bool) {
	for _, run := range t.Runs(text) {
		if run.font == noFont {
			return []rune(run.Text)[0], true
		}
	}
	return 0, false
}

// HasBold reports whether the font of a run has a bold form.
func (t *Typeface) HasBold(run Run) bool { return run.font == t.emoji()-1 }

// Face returns the font of a run at a size in pixels, in the regular form when the font has no bold one. It panics
// for a run of characters that Missing reports.
func (t *Typeface) Face(run Run, size int, weight Weight) font.Face {
	if !t.HasBold(run) {
		weight = Regular
	}
	key := faceKey{run.font, size, weight}
	if f, ok := t.faces[key]; ok {
		return f
	}
	if run.font == noFont {
		panic(fmt.Sprintf("typeface: no font has the characters %q", run.Text))
	}
	from := t.fonts[run.font]
	if weight == Bold {
		from = t.bold
	}
	f, err := opentype.NewFace(from, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		// NewFace fails for no parsed font, whatever the size.
		panic(fmt.Sprintf("typeface: font at size %d: %v", size, err))
	}
	t.faces[key] = f
	return f
}

// Width returns the length of one line of text. A character that every font lacks counts as a square.
func (t *Typeface) Width(text string, style Style) fixed.Int26_6 {
	var width fixed.Int26_6
	for _, run := range t.Runs(text) {
		if run.font == noFont {
			width += fixed.I(style.Size * utf8.RuneCountInString(run.Text))
			continue
		}
		width += font.MeasureString(t.Face(run, style.Size, style.Weight), run.Text)
	}
	return width
}
