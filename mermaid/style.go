package mermaid

import (
	"cmp"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/colornames"

	"github.com/jacoelho/lines/diagram"
)

// styleSheet holds the classes of a text. A class may be used before it is defined.
type styleSheet map[string]diagram.Style

// everyBox is the class that each box has without naming it.
const everyBox = "default"

// define reads "names property:value,..." after classDef.
func (s styleSheet) define(c *cursor) error {
	names, err := readNames(c)
	if err != nil {
		return err
	}
	style, err := readStyle(c)
	if err != nil {
		return err
	}
	for _, name := range names {
		s[name] = overlay(s[name], style)
	}
	return nil
}

func (s styleSheet) of(classes []string, own diagram.Style) diagram.Style {
	style := s[everyBox]
	for _, class := range classes {
		style = overlay(style, s[class])
	}
	return overlay(style, own)
}

func overlay(base, over diagram.Style) diagram.Style {
	return diagram.Style{
		Fill:   cmp.Or(over.Fill, base.Fill),
		Stroke: cmp.Or(over.Stroke, base.Stroke),
		Text:   cmp.Or(over.Text, base.Text),
	}
}

func isNameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

// readNames reads a list of class names with commas between them.
func readNames(c *cursor) ([]string, error) {
	var names []string
	for {
		name := c.takeWhile(isNameRune)
		if name == "" {
			return nil, c.unexpected()
		}
		names = append(names, name)
		before := *c
		c.skipSpace()
		if !c.take(",") {
			*c = before
			return names, nil
		}
		c.skipSpace()
	}
}

func readStyle(c *cursor) (diagram.Style, error) {
	var style diagram.Style
	for {
		c.skipSpace()
		property := c.takeWhile(isNameRune)
		c.skipSpace()
		if property == "" || !c.take(":") {
			return diagram.Style{}, c.unexpected()
		}
		c.skipSpace()
		var target *diagram.Color
		switch property {
		case "fill":
			target = &style.Fill
		case "stroke":
			target = &style.Stroke
		case "color":
			target = &style.Text
		default:
			return diagram.Style{}, c.refuse()
		}
		color, err := readColor(c)
		if err != nil {
			return diagram.Style{}, err
		}
		*target = color
		c.skipSpace()
		if !c.take(",") {
			c.take(";")
			return style, c.expectEnd()
		}
	}
}

var (
	hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)
	rgbColor = regexp.MustCompile(`^rgb\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*\)`)
	hslColor = regexp.MustCompile(`^hsl\(\s*([-+]?\d{1,3}(?:\.\d+)?)\s*,\s*(\d{1,3}(?:\.\d+)?)%\s*,\s*(\d{1,3}(?:\.\d+)?)%\s*\)`)
)

func readColor(c *cursor) (diagram.Color, error) {
	if m := c.takeMatch(hexColor); m != nil {
		digits := m[1]
		if len(digits) == 3 {
			digits = strings.Repeat(digits[0:1], 2) + strings.Repeat(digits[1:2], 2) + strings.Repeat(digits[2:3], 2)
		}
		value, err := strconv.ParseUint(digits, 16, 32)
		if err != nil {
			return diagram.Color{}, c.refuse()
		}
		return diagram.RGB(uint8(value>>16), uint8(value>>8), uint8(value)), nil
	}
	if m := c.takeMatch(rgbColor); m != nil {
		var parts [3]uint8
		for i, digits := range m[1:] {
			value, err := strconv.ParseUint(digits, 10, 8)
			if err != nil {
				return diagram.Color{}, c.refuse()
			}
			parts[i] = uint8(value)
		}
		return diagram.RGB(parts[0], parts[1], parts[2]), nil
	}
	start := *c
	if m := c.takeMatch(hslColor); m != nil {
		var parts [3]float64
		for i := range parts {
			value, err := strconv.ParseFloat(m[i+1], 64)
			if err != nil || i > 0 && value > 100 {
				return diagram.Color{}, start.refuse()
			}
			parts[i] = value
		}
		hue := math.Mod(math.Mod(parts[0], 360)+360, 360)
		return hsl(hue, parts[1]/100, parts[2]/100), nil
	}
	name := c.takeWhile(unicode.IsLetter)
	if named, ok := colornames.Map[strings.ToLower(name)]; ok {
		return diagram.RGB(named.R, named.G, named.B), nil
	}
	if start.done() {
		return diagram.Color{}, start.unexpected()
	}
	return diagram.Color{}, start.refuse()
}

// hsl follows the conversion of the CSS Color Module: each part of the colour is a point on a wave over the hue.
func hsl(hue, saturation, lightness float64) diagram.Color {
	reach := saturation * min(lightness, 1-lightness)
	part := func(offset float64) uint8 {
		k := math.Mod(offset+hue/30, 12)
		return uint8(math.Round(255 * (lightness - reach*max(-1, min(k-3, 9-k, 1)))))
	}
	return diagram.RGB(part(0), part(8), part(4))
}
