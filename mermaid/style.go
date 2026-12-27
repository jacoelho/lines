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
type styleSheet struct {
	byName  map[string]diagram.Style
	ignored *[]*Error // of the document
}

// everyBox is the class that each box has without naming it.
const everyBox = "default"

// define reads "names property:value,..." after classDef.
func (s styleSheet) define(c *cursor) error {
	names, err := readNames(c)
	if err != nil {
		return err
	}
	style, err := s.read(c)
	if err != nil {
		return err
	}
	for _, name := range names {
		s.byName[name] = overlay(s.byName[name], style)
	}
	return nil
}

func (s styleSheet) of(classes []string, own diagram.Style) diagram.Style {
	return overlay(s.join(s.byName[everyBox], classes), own)
}

func (s styleSheet) join(style diagram.Style, classes []string) diagram.Style {
	for _, class := range classes {
		style = overlay(style, s.byName[class])
	}
	return style
}

func overlay(base, over diagram.Style) diagram.Style {
	return diagram.Style{
		Fill:   cmp.Or(over.Fill, base.Fill),
		Stroke: cmp.Or(over.Stroke, base.Stroke),
		Text:   cmp.Or(over.Text, base.Text),
		Weight: cmp.Or(over.Weight, base.Weight),
		Dash:   cmp.Or(over.Dash, base.Dash),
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

var (
	// styleValue ends before the next property, because a value can hold commas.
	styleValue  = regexp.MustCompile(`^(.*?)(?:\s*;?\s*$|\s*,\s*[\w-]+\s*:)`)
	strokeWidth = regexp.MustCompile(`^(\d+(?:\.\d+)?|\.\d+)(?:px)?$`)
	dashLengths = regexp.MustCompile(`^(\d+(?:\.\d+)?)(?:px)?(?:(?:\s*\\?,\s*|\s+)\d+(?:\.\d+)?(?:px)?)*$`)
)

func (s styleSheet) read(c *cursor) (diagram.Style, error) {
	var style diagram.Style
	err := readProperties(c, s.ignored, func(property string, value *cursor) bool { return setProperty(&style, property, value) })
	return style, err
}

// readProperties reads properties with their values, and notes those that set reports as unknown.
func readProperties(c *cursor, ignored *[]*Error, set func(property string, value *cursor) (known bool)) error {
	for {
		c.skipSpace()
		start := *c
		property := c.takeWhile(isNameRune)
		c.skipSpace()
		if property == "" || !c.take(":") {
			return c.unexpected()
		}
		c.skipSpace()
		found := styleValue.FindStringSubmatch(c.rest())
		if found == nil || found[1] == "" {
			return c.unexpected()
		}
		value := newCursor(c.src, c.at, c.at+offset(len(found[1])))
		c.at = value.end
		if !set(property, &value) {
			*ignored = append(*ignored, c.src.fail(Unsupported, start.at, string(c.src[start.at:value.end])))
		}
		c.skipSpace()
		if !c.take(",") {
			c.take(";")
			return c.expectEnd()
		}
	}
}

// setProperty reports false for a property or a value that cannot be drawn.
func setProperty(style *diagram.Style, property string, value *cursor) (known bool) {
	switch property {
	case "fill":
		return setColor(&style.Fill, value)
	case "stroke":
		return setColor(&style.Stroke, value)
	case "color":
		return setColor(&style.Text, value)
	case "stroke-width":
		width, ok := firstNumber(strokeWidth, value)
		switch {
		case !ok || width == 0:
			return false
		case width <= 1:
			style.Weight = diagram.ThinWeight
		case width <= 2:
			style.Weight = diagram.NormalWeight
		default:
			style.Weight = diagram.ThickWeight
		}
		return true
	case "stroke-dasharray":
		length, ok := firstNumber(dashLengths, value)
		switch {
		case value.rest() == "none" || ok && !strings.ContainsAny(value.rest(), "123456789"):
			style.Dash = diagram.NoDash
		case !ok:
			return false
		case length <= 3:
			style.Dash = diagram.ShortDash
		default:
			style.Dash = diagram.LongDash
		}
		return true
	}
	return false
}

func setColor(target *diagram.Color, value *cursor) (known bool) {
	color, known := readColor(value)
	if !known || !value.done() {
		return false
	}
	*target = color
	return true
}

func firstNumber(form *regexp.Regexp, value *cursor) (float64, bool) {
	m := form.FindStringSubmatch(value.rest())
	if m == nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(m[1], 64)
	return number, err == nil
}

var (
	hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)
	rgbColor = regexp.MustCompile(`^rgb\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*\)`)
	hslColor = regexp.MustCompile(`^hsl\(\s*([-+]?\d{1,3}(?:\.\d+)?)\s*,\s*(\d{1,3}(?:\.\d+)?)%\s*,\s*(\d{1,3}(?:\.\d+)?)%\s*\)`)
)

func readColor(c *cursor) (diagram.Color, bool) {
	if m := c.takeMatch(hexColor); m != nil {
		digits := m[1]
		if len(digits) == 3 {
			digits = strings.Repeat(digits[0:1], 2) + strings.Repeat(digits[1:2], 2) + strings.Repeat(digits[2:3], 2)
		}
		value, err := strconv.ParseUint(digits, 16, 32)
		if err != nil {
			return diagram.Color{}, false
		}
		return diagram.RGB(uint8(value>>16), uint8(value>>8), uint8(value)), true
	}
	if m := c.takeMatch(rgbColor); m != nil {
		var parts [3]uint8
		for i, digits := range m[1:] {
			value, err := strconv.ParseUint(digits, 10, 8)
			if err != nil {
				return diagram.Color{}, false
			}
			parts[i] = uint8(value)
		}
		return diagram.RGB(parts[0], parts[1], parts[2]), true
	}
	if m := c.takeMatch(hslColor); m != nil {
		var parts [3]float64
		for i := range parts {
			value, err := strconv.ParseFloat(m[i+1], 64)
			if err != nil || i > 0 && value > 100 {
				return diagram.Color{}, false
			}
			parts[i] = value
		}
		hue := math.Mod(math.Mod(parts[0], 360)+360, 360)
		return hsl(hue, parts[1]/100, parts[2]/100), true
	}
	name := c.takeWhile(unicode.IsLetter)
	if named, ok := colornames.Map[strings.ToLower(name)]; ok {
		return diagram.RGB(named.R, named.G, named.B), true
	}
	return diagram.Color{}, false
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
