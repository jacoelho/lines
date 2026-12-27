package mermaid

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/pie"
)

const highlightSlice = "config.pie.highlightSlice"

var pieGrammar = grammar{
	read: readPie, section: "pie", looks: []string{"textPosition", "donutHole", "legendPosition"},
	accepts: func(s setting) bool { return s.name() == highlightSlice },
	colors: []themeVariable{
		{"pie1", series(0)}, {"pie2", series(1)}, {"pie3", series(2)}, {"pie4", series(3)},
		{"pie5", series(4)}, {"pie6", series(5)}, {"pie7", series(6)}, {"pie8", series(7)},
		{"pie9", series(8)},
	},
}

var (
	// pieString is the name of a slice, where a backslash escapes the next character.
	pieString = regexp.MustCompile(`^(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')`)
	pieEscape = regexp.MustCompile(`\\.`)
)

// takePieString takes the name of a slice between quotes of either kind. An escaped control character other than a line
// break is a space.
func takePieString(c *cursor) (string, error) {
	open := *c
	m := c.takeMatch(pieString)
	if m == nil {
		return "", c.unexpected()
	}
	if strings.HasPrefix(m[1]+m[2], "`") {
		return "", c.src.fail(Unsupported, open.at, m[0])
	}
	return pieEscape.ReplaceAllStringFunc(m[1]+m[2], func(escaped string) string {
		switch escaped[1] {
		case 'n':
			return "\n"
		case 'b', 'f', 'r', 't', 'v', '0':
			return " "
		}
		return escaped[1:]
	}), nil
}

// dropPieComment ends a line before the %% that follows its text. Inside the name of a slice and the braces of a
// description, %% is text. It refuses a directive there, which would otherwise be lost as a comment.
func dropPieComment(line *cursor) error {
	text := *line
	if text.takeMatch(accessibleBlock) != nil {
		return nil
	}
	text.takeMatch(pieString)
	written, comment, found := strings.Cut(text.rest(), "%%")
	if !found {
		return nil
	}
	end := text.at + offset(len(written))
	if strings.HasPrefix(comment, "{") {
		return line.src.fail(Unsupported, end, "%%"+comment)
	}
	*line = newCursor(line.src, line.at, end)
	return nil
}

// number is a decimal number without a sign or an exponent. Only one with a point can start with more zeros.
var number = regexp.MustCompile(`^(?:\d+\.\d+|0|[1-9]\d*)`)

// readNumber reads a number up to most.
func readNumber(c *cursor, most float64) (float64, error) {
	start := *c
	written := c.takeMatch(number)
	if written == nil {
		return 0, start.unexpected()
	}
	value, err := strconv.ParseFloat(written[0], 64)
	if err != nil || value > most {
		return 0, start.unexpected()
	}
	return value, nil
}

func readPie(doc document) (diagram.Diagram, error) {
	var d pie.Diagram
	var title string
	header := doc.afterKind
	header.skipSpace()
	if err := dropPieComment(&header); err != nil {
		return nil, err
	}
	if header.takeWord("showData") {
		d.Values = pie.ValuesShown
	}
	index := map[string]int{}
	total := 0.0
	header.start = header.at
	for line := &header; line != nil; line = doc.next() {
		if err := dropPieComment(line); err != nil {
			return nil, err
		}
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found || line.done() {
			continue
		}
		if line.takeWord("title") {
			title = label(line.rest())
			continue
		}
		s, err := readSlice(line)
		if err != nil {
			return nil, err
		}
		if _, twice := index[s.Label]; twice || s.Label == "" {
			return nil, line.src.fail(Syntax, line.start, line.statement())
		}
		index[s.Label] = len(d.Slices)
		d.Slices = append(d.Slices, s)
		total += s.Value
	}
	if total == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	var highlight setting
	for _, s := range doc.settings {
		if s.name() == highlightSlice {
			highlight = s
		}
	}
	if v := highlight.value; v != "" && v != "null" && v != "hover" {
		i, known := index[label(v)]
		if !known {
			return nil, doc.src.fail(Syntax, highlight.at, doc.src.lineAround(highlight.at))
		}
		d.Slices[i].Emphasis = pie.Highlighted
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

func readSlice(c *cursor) (pie.Slice, error) {
	name, err := takePieString(c)
	if err != nil {
		return pie.Slice{}, err
	}
	c.skipSpace()
	if !c.take(":") {
		return pie.Slice{}, c.unexpected()
	}
	c.skipSpace()
	value, err := readNumber(c, pie.MaxValue)
	if err != nil {
		return pie.Slice{}, err
	}
	return pie.Slice{Label: label(name), Value: value}, c.expectEnd()
}
