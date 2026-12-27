package mermaid

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/quadrant"
)

var quadrantGrammar = grammar{
	read: readQuadrantChart, section: "quadrantChart",
	looks: []string{
		"chartWidth", "chartHeight", "titleFontSize", "titlePadding", "quadrantPadding", "quadrantTextTopPadding", "quadrantLabelFontSize",
		"quadrantInternalBorderStrokeWidth", "quadrantExternalBorderStrokeWidth", "xAxisLabelPadding", "xAxisLabelFontSize", "xAxisPosition",
		"yAxisLabelPadding", "yAxisLabelFontSize", "yAxisPosition", "pointTextPadding", "pointLabelFontSize", "pointRadius",
	},
}

// quotedOnly are the signs that a text can hold only between quotes.
const quotedOnly = `:()<>[]{}@^~|"`

var (
	quadrantTitle   = regexp.MustCompile(`(?i)^title\b\s*`)
	quadrantKeyword = regexp.MustCompile(`(?i)^(x-axis|y-axis|quadrant-[1-4]|classDef)\b\s*`)
	quadrantArrow   = regexp.MustCompile(`^--+>\s*`)
	pointClass      = regexp.MustCompile(`^:::(\w+)`)
	pointPlace      = regexp.MustCompile(`^:\s*\[\s*`)
	coordinate      = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d+)?|\.\d+)`)
	pointClassName  = regexp.MustCompile(`^(\S+)\s+`)
)

// pointLook is what a class or a point asks for. A zero field asks for nothing.
type pointLook struct {
	style  diagram.Style
	radius int
}

func (l pointLook) over(base pointLook) pointLook {
	return pointLook{style: overlay(base.style, l.style), radius: cmp.Or(l.radius, base.radius)}
}

// set reports false for a property that points do not have, or a value that cannot be drawn.
func (l *pointLook) set(property string, value *cursor) (known bool) {
	switch property {
	case "color":
		return setProperty(&l.style, "fill", value)
	case "stroke-color":
		return setProperty(&l.style, "stroke", value)
	case "stroke-width":
		return setProperty(&l.style, property, value)
	case "radius":
		radius, err := strconv.Atoi(value.rest())
		if err != nil || radius < 1 || radius > quadrant.MaxRadius {
			return false
		}
		l.radius = radius
		return true
	}
	return false
}

// quadrantReader collects a chart with the looks of its points, whose classes can follow them in the text.
type quadrantReader struct {
	chart   quadrant.Diagram
	classes map[string]pointLook
	used    []string    // class of each point
	own     []pointLook // of each point
	ignored *[]*Error   // of the document
}

func readQuadrantChart(doc document) (diagram.Diagram, error) {
	r := quadrantReader{classes: map[string]pointLook{}, ignored: doc.ignored}
	header := doc.afterKind
	for line := &header; line != nil; line = doc.next() {
		end := line.end
		statements, err := doc.statements(line, nestedText, beforeComment)
		if err != nil {
			return nil, err
		}
		for _, c := range statements {
			if c.takeMatch(quadrantTitle) != nil {
				c.end = end
				r.chart.Title = label(c.rest())
				break
			}
			if err := r.read(&c); err != nil {
				return nil, err
			}
		}
	}
	for i := range r.chart.Points {
		p, look := &r.chart.Points[i], r.own[i].over(r.classes[r.used[i]])
		if look.style.Weight == 0 {
			look.style.Stroke = diagram.Color{} // Mermaid draws no border without a width
		}
		p.Radius, p.Style = look.radius, look.style
	}
	r.chart.Title, r.chart.Accessible = cmp.Or(r.chart.Title, doc.title), doc.accessible
	return r.chart, nil
}

func (r *quadrantReader) read(c *cursor) error {
	keyword := c.takeMatch(quadrantKeyword)
	if keyword == nil {
		return r.readPoint(c)
	}
	switch strings.ToLower(keyword[1]) {
	case "x-axis":
		return readHalves(c, &r.chart.X)
	case "y-axis":
		return readHalves(c, &r.chart.Y)
	case "quadrant-1":
		return readQuadrantName(c, &r.chart.Quadrants.TopRight)
	case "quadrant-2":
		return readQuadrantName(c, &r.chart.Quadrants.TopLeft)
	case "quadrant-3":
		return readQuadrantName(c, &r.chart.Quadrants.BottomLeft)
	case "quadrant-4":
		return readQuadrantName(c, &r.chart.Quadrants.BottomRight)
	}
	name := c.takeMatch(pointClassName)
	if name == nil {
		return c.unexpected()
	}
	var look pointLook
	if err := readProperties(c, r.ignored, look.set); err != nil {
		return err
	}
	r.classes[name[1]] = look.over(r.classes[name[1]])
	return nil
}

// readQuadrantText reads the text before an arrow or a sign that only a text between quotes can hold, or a text between
// quotes.
func readQuadrantText(c *cursor) (string, error) {
	start := *c
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return "", err
	}
	if !quoted {
		words := c.takeWhile(func(r rune) bool { return !strings.ContainsRune(quotedOnly, r) })
		if before := strings.TrimRight(words, "-"); strings.HasPrefix(c.rest(), ">") && len(words)-len(before) >= 2 {
			c.at -= offset(len(words) - len(before))
			words = before
		}
		text = label(words)
	}
	if text == "" {
		return "", start.unexpected()
	}
	return text, nil
}

func readQuadrantName(c *cursor, name *string) error {
	text, err := readQuadrantText(c)
	if err != nil {
		return err
	}
	*name = text
	return c.expectEnd()
}

// readHalves reads the texts of an axis. A statement with one text keeps the other one of the axis.
func readHalves(c *cursor, axis *quadrant.Axis) error {
	low, err := readQuadrantText(c)
	if err != nil {
		return err
	}
	axis.Low = low
	c.skipSpace()
	if c.takeMatch(quadrantArrow) == nil || c.done() {
		return c.expectEnd()
	}
	return readQuadrantName(c, &axis.High)
}

func (r *quadrantReader) readPoint(c *cursor) error {
	name, err := readQuadrantText(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	class := ""
	if m := c.takeMatch(pointClass); m != nil {
		class = m[1]
	}
	p := quadrant.Point{Label: name}
	c.skipSpace()
	if c.takeMatch(pointPlace) == nil {
		return c.src.fail(Syntax, c.start, c.statement())
	}
	if p.X, err = readCoordinate(c); err != nil {
		return err
	}
	c.skipSpace()
	if !c.take(",") {
		return c.unexpected()
	}
	c.skipSpace()
	if p.Y, err = readCoordinate(c); err != nil {
		return err
	}
	c.skipSpace()
	if !c.take("]") {
		return c.unexpected()
	}
	var own pointLook
	if c.skipSpace(); !c.done() {
		if err := readProperties(c, r.ignored, own.set); err != nil {
			return err
		}
	}
	r.chart.Points, r.used, r.own = append(r.chart.Points, p), append(r.used, class), append(r.own, own)
	return nil
}

func readCoordinate(c *cursor) (float64, error) {
	start := *c
	written := c.takeMatch(coordinate)
	if written == nil {
		return 0, c.unexpected()
	}
	value, err := strconv.ParseFloat(written[0], 64)
	if err != nil || value < 0 || value > 1 {
		return 0, start.unexpected()
	}
	return value, nil
}
