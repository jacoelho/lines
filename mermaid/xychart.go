package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/xychart"
)

var (
	chartValues = choice[xychart.Values]{
		name:   "config.xyChart.showDataLabel",
		values: map[string]xychart.Values{"true": xychart.ValuesShown, "false": xychart.ValuesHidden},
	}
	chartOrientations = choice[xychart.Orientation]{
		name:   "config.xyChart.chartOrientation",
		values: map[string]xychart.Orientation{"horizontal": xychart.Horizontal, "vertical": xychart.Vertical},
	}
)

// chartTexts are the settings that can hide a text. Their value true hides nothing and is accepted.
var chartTexts = []string{
	"config.xyChart.showTitle", "config.xyChart.showLegend", "config.xyChart.xAxis.showLabel", "config.xyChart.xAxis.showTitle",
	"config.xyChart.yAxis.showLabel", "config.xyChart.yAxis.showTitle",
}

var xyChartGrammar = grammar{
	read: readXYChart, section: "xyChart",
	looks: append([]string{
		"width", "height", "titlePadding", "titleFontSize", "legendFontSize", "legendPadding", "plotReservedSpacePercent", "showDataLabelOutsideBar",
	}, append(axisLooks("xAxis"), axisLooks("yAxis")...)...),
	accepts: func(s setting) bool {
		return chartValues.accepts(s) || chartOrientations.accepts(s) || s.value == "true" && slices.Contains(chartTexts, s.name())
	},
}

func axisLooks(axis string) []string {
	var keys []string
	for _, key := range []string{
		"labelFontSize", "labelPadding", "labelRotation", "titleFontSize", "titlePadding", "showTick", "tickLength", "tickWidth", "showAxisLine", "axisLineWidth",
	} {
		keys = append(keys, axis+"."+key)
	}
	return keys
}

const (
	chartWord   = "[A-Za-z0-9+=*#_.&-]"
	chartNumber = `[+-]?(?:\d+(?:\.\d+)?|\.\d+)`
)

var (
	chartWords = regexp.MustCompile(`^` + chartWord + `+(?:\s+` + chartWord + `+)*`)
	chartText  = regexp.MustCompile(`^(?:"[^"]*"|[^"%]|%[^%])*`) // up to a comment
	chartValue = regexp.MustCompile(`^` + chartNumber)
	chartRange = regexp.MustCompile(`^(` + chartNumber + `)\s*-->\s*(` + chartNumber + `)$`)
	// titledRange has the title that a range follows. Digits before the arrow are a number, also when they touch the title.
	titledRange     = regexp.MustCompile(`^((?:` + chartWord + `|\s)*?)\s*` + chartNumber + `\s*-->`)
	orientationWord = regexp.MustCompile(`(?i)^(horizontal|vertical)\b\s*`)
	chartKeyword    = regexp.MustCompile(`(?i)^(title|x-axis|y-axis|bar|line)\b\s*`)
)

// chartReader collects a chart with the places that an error can name after all statements are read.
type chartReader struct {
	chart  xychart.Diagram
	title  string
	plots  []offset
	values [][]offset
}

func readXYChart(doc document) (diagram.Diagram, error) {
	r := chartReader{chart: xychart.Diagram{Values: chartValues.of(doc.settings), Orientation: chartOrientations.of(doc.settings)}}
	header := doc.afterKind
	header.skipSpace()
	if word := header.takeMatch(orientationWord); word != nil {
		r.chart.Orientation = chartOrientations.values[strings.ToLower(word[1])]
	}
	for line := &header; line != nil; line = doc.next() {
		statements, err := doc.statements(line, nestedText, chartText)
		if err != nil {
			return nil, err
		}
		for i := range statements {
			if err := r.read(&statements[i]); err != nil {
				return nil, err
			}
		}
	}
	if err := r.check(doc); err != nil {
		return nil, err
	}
	r.chart.Title, r.chart.Accessible = cmp.Or(r.title, doc.title), doc.accessible
	return r.chart, nil
}

func (r *chartReader) read(c *cursor) error {
	keyword := c.takeMatch(chartKeyword)
	if keyword == nil {
		return c.unexpected()
	}
	switch word := strings.ToLower(keyword[1]); word {
	case "title":
		title, err := readChartText(c)
		if err != nil {
			return err
		}
		r.title = title
		return c.expectEnd()
	case "x-axis":
		return readAxis(c, &r.chart.X.Title, &r.chart.X.Range, &r.chart.X.Categories)
	case "y-axis":
		return readAxis(c, &r.chart.Y.Title, &r.chart.Y.Range, nil)
	default:
		return r.readPlot(c, word)
	}
}

// readChartText reads words, or any text between quotes.
func readChartText(c *cursor) (string, error) {
	text, quoted, err := c.takeQuoted()
	if quoted || err != nil {
		return text, err
	}
	words := c.takeMatch(chartWords)
	if words == nil {
		return "", c.unexpected()
	}
	return label(strings.Join(strings.Fields(words[0]), " ")), nil
}

// readAxis reads a title, and a range or categories. A statement with neither of the two keeps those of the axis. An axis
// that takes no categories has nil for them.
func readAxis(c *cursor, title *string, r *xychart.Range, categories *[]string) error {
	*title = ""
	if m := titledRange.FindStringSubmatch(c.rest()); m != nil {
		*title = label(strings.Join(strings.Fields(m[1]), " "))
		c.at += offset(len(m[1]))
		c.skipSpace()
	} else if !strings.HasPrefix(c.rest(), "[") {
		var err error
		if *title, err = readChartText(c); err != nil {
			return err
		}
		c.skipSpace()
	}
	open := *c
	if c.done() {
		return nil
	}
	if c.take("[") {
		if categories == nil {
			return open.unexpected()
		}
		*r, *categories = xychart.Range{}, nil
		return readList(c, func() error {
			category, err := readChartText(c)
			*categories = append(*categories, category)
			return err
		})
	}
	ends := c.takeMatch(chartRange)
	if ends == nil {
		return c.unexpected()
	}
	from, errFrom := strconv.ParseFloat(ends[1], 64)
	to, errTo := strconv.ParseFloat(ends[2], 64)
	*r = xychart.Range{From: from, To: to}
	if categories != nil {
		*categories = nil
	}
	if errFrom != nil || errTo != nil || !r.Usable() {
		return open.unsupported()
	}
	return nil
}

// readList reads what stands between commas up to a closing bracket at the end of the statement.
func readList(c *cursor, read func() error) error {
	for {
		c.skipSpace()
		if err := read(); err != nil {
			return err
		}
		c.skipSpace()
		if c.take("]") {
			return c.expectEnd()
		}
		if !c.take(",") {
			return c.unexpected()
		}
	}
}

func (r *chartReader) readPlot(c *cursor, kind string) error {
	start := c.start
	var p xychart.Plot
	if kind == "line" {
		p.Kind = xychart.Line
	}
	if !c.take("[") {
		name, err := readChartText(c)
		if err != nil {
			return err
		}
		p.Name = name
		c.skipSpace()
		if !c.take("[") {
			return c.unexpected()
		}
	}
	var places []offset
	err := readList(c, func() error {
		at := *c
		written := c.takeMatch(chartValue)
		if written == nil {
			return c.unexpected()
		}
		value, err := strconv.ParseFloat(written[0], 64)
		if err != nil || value < -xychart.MaxValue || value > xychart.MaxValue {
			return at.unsupported()
		}
		c.skipSpace()
		remark, _, err := c.takeQuoted()
		if err != nil {
			return err
		}
		p.Points = append(p.Points, xychart.Point{Value: value, Label: remark})
		places = append(places, at.at)
		return nil
	})
	r.chart.Plots, r.plots, r.values = append(r.chart.Plots, p), append(r.plots, start), append(r.values, places)
	return err
}

// check refuses plots that do not fit the X axis, which can follow them in the text.
func (r *chartReader) check(doc document) error {
	if len(r.chart.Plots) == 0 {
		return doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	places := len(r.chart.X.Categories)
	for i, values := range r.values {
		if places > 0 && len(values) > places {
			return doc.src.fail(Unsupported, values[places], doc.src.lineAround(values[places]))
		}
		if r.chart.X.Range != (xychart.Range{}) && (len(values) < 2 || len(values) != len(r.values[0])) {
			return doc.src.fail(Unsupported, r.plots[i], doc.src.lineAround(r.plots[i]))
		}
	}
	return nil
}
