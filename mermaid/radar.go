package mermaid

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/radar"
)

var radarGrammar = grammar{
	read: readRadar, section: "radar",
	looks: []string{
		"width", "height", "marginTop", "marginRight", "marginBottom", "marginLeft", "axisScaleFactor", "axisLabelFactor", "curveTension",
	},
	colors: []themeVariable{
		{"cScale0", series(0)}, {"cScale1", series(1)}, {"cScale2", series(2)}, {"cScale3", series(3)},
		{"cScale4", series(4)}, {"cScale5", series(5)}, {"cScale6", series(6)}, {"cScale7", series(7)},
		{"cScale8", series(8)},
	},
}

var (
	radarName = regexp.MustCompile(`^\w(?:[-\w]*\w)?`)
	lineStart = regexp.MustCompile(`^`)
)

// radarEntry is a value of a curve, with the name of its axis when the curve is written that way.
type radarEntry struct {
	at    offset
	axis  string
	value float64
}

// radarReader collects a chart with the places that an error can name after all statements are read.
type radarReader struct {
	doc     document
	line    *cursor
	chart   radar.Diagram
	axes    map[string]int
	names   map[string]struct{} // of the curves
	starts  []offset            // of the curves
	entries [][]radarEntry      // of the curves
	limit   offset              // of the last min or max
	most    bool                // whether the text has a max
}

func readRadar(doc document) (diagram.Diagram, error) {
	header := doc.afterKind
	r := radarReader{doc: doc, line: &header, axes: map[string]int{}, names: map[string]struct{}{}}
	r.line.skipSpace()
	if !strings.HasSuffix(doc.kind, ":") {
		r.line.take(":")
	}
	for ; r.line != nil; r.line = r.doc.next() {
		if err := r.readLine(); err != nil {
			return nil, err
		}
	}
	if err := r.finish(); err != nil {
		return nil, err
	}
	r.chart.Title, r.chart.Accessible = cmp.Or(r.chart.Title, doc.title), r.doc.accessible
	return r.chart, nil
}

// skip passes the space and the comment at the cursor.
func (r *radarReader) skip() error {
	r.line.skipSpace()
	if !strings.HasPrefix(r.line.rest(), "%%") {
		return nil
	}
	_, err := r.line.dropComment(lineStart)
	return err
}

// readLine reads the statements of a line, which need no sign between them. A title reaches to the end of its line.
func (r *radarReader) readLine() error {
	for {
		if err := r.skip(); err != nil || r.line.done() {
			return err
		}
		if found, err := r.doc.readAccessible(r.line); found || err != nil {
			return err
		}
		if r.line.takeWord("title") {
			_, err := r.line.dropComment(lineStart)
			r.chart.Title = label(r.line.rest())
			return err
		}
		start := *r.line
		word := r.line.takeMatch(radarName)
		if word == nil {
			return start.unexpected()
		}
		var err error
		switch word[0] {
		case "axis":
			err = r.readList(r.readRadarAxis)
		case "curve":
			err = r.readList(r.readCurve)
		default:
			*r.line = start
			err = r.readList(r.readOption)
		}
		if err != nil {
			return err
		}
	}
}

// readList reads what stands between commas.
func (r *radarReader) readList(read func() error) error {
	for {
		if err := r.skip(); err != nil {
			return err
		}
		if err := read(); err != nil {
			return err
		}
		if err := r.skip(); err != nil {
			return err
		}
		if !r.line.take(",") {
			return nil
		}
	}
}

// readRadarName reads a name and its label between brackets, which is the name when there is none.
func (r *radarReader) readRadarName() (name, text string, err error) {
	written := r.line.takeMatch(radarName)
	if written == nil {
		return "", "", r.line.unexpected()
	}
	name = written[0]
	r.line.skipSpace()
	if !r.line.take("[") {
		return name, name, nil
	}
	r.line.skipSpace()
	quoted, err := takePieString(r.line)
	if err != nil {
		return "", "", err
	}
	r.line.skipSpace()
	if !r.line.take("]") {
		return "", "", r.line.unexpected()
	}
	return name, cmp.Or(label(quoted), name), nil
}

func (r *radarReader) readRadarAxis() error {
	start := *r.line
	name, text, err := r.readRadarName()
	if err != nil {
		return err
	}
	if _, twice := r.axes[name]; twice {
		return start.unsupported()
	}
	r.axes[name] = len(r.chart.Axes)
	r.chart.Axes = append(r.chart.Axes, text)
	return nil
}

func (r *radarReader) readCurve() error {
	start := *r.line
	name, text, err := r.readRadarName()
	if err != nil {
		return err
	}
	if _, twice := r.names[name]; twice {
		return start.unsupported()
	}
	r.names[name] = struct{}{}
	r.line.skipSpace()
	open := *r.line
	if !r.line.take("{") {
		return r.line.unexpected()
	}
	var entries []radarEntry
	for {
		if err := r.skipLines(open); err != nil {
			return err
		}
		entry, err := r.readEntry()
		if err != nil {
			return err
		}
		if len(entries) > 0 && (entry.axis == "") != (entries[0].axis == "") {
			return r.doc.src.fail(Syntax, entry.at, r.doc.src.lineAround(entry.at))
		}
		entries = append(entries, entry)
		if err := r.skip(); err != nil {
			return err
		}
		if r.line.take(",") {
			continue
		}
		if err := r.skipLines(open); err != nil {
			return err
		}
		if !r.line.take("}") {
			return r.line.unexpected()
		}
		r.chart.Curves = append(r.chart.Curves, radar.Curve{Label: text})
		r.starts, r.entries = append(r.starts, start.at), append(r.entries, entries)
		return nil
	}
}

// skipLines goes to the next text between braces, which can be on a later line.
func (r *radarReader) skipLines(open cursor) error {
	for {
		if err := r.skip(); err != nil || !r.line.done() {
			return err
		}
		next := r.doc.next()
		if next == nil {
			return open.unexpected()
		}
		r.line = next
	}
}

func (r *radarReader) readEntry() (radarEntry, error) {
	entry := radarEntry{at: r.line.at}
	if number.FindString(r.line.rest()) == "" {
		name := r.line.takeMatch(radarName)
		if name == nil {
			return radarEntry{}, r.line.unexpected()
		}
		entry.axis = name[0]
		r.line.skipSpace()
		r.line.take(":")
		r.line.skipSpace()
	}
	value, err := readNumber(r.line, radar.MaxValue)
	entry.value = value
	return entry, err
}

func (r *radarReader) readOption() error {
	start := *r.line
	option := r.line.takeMatch(radarName)
	if option == nil {
		return start.unexpected()
	}
	r.line.skipSpace()
	value := *r.line
	var err error
	switch option[0] {
	case "showLegend":
		return readWord(r.line, &r.chart.Legend, map[string]radar.Legend{"true": radar.LegendShown, "false": radar.LegendHidden})
	case "graticule":
		return readWord(r.line, &r.chart.Grid, map[string]radar.Grid{"circle": radar.Circles, "polygon": radar.Polygons})
	case "ticks":
		var rings float64
		if rings, err = readNumber(r.line, radar.MaxRings); err != nil {
			return err
		}
		r.chart.Rings = int(rings)
		if rings < 1 || float64(r.chart.Rings) != rings {
			return value.unsupported()
		}
	case "min":
		r.chart.Min, err = readNumber(r.line, radar.MaxValue)
		r.limit = value.at
	case "max":
		r.chart.Max, err = readNumber(r.line, radar.MaxValue)
		r.limit, r.most = value.at, true
	default:
		return start.unexpected()
	}
	return err
}

func readWord[T any](c *cursor, to *T, words map[string]T) error {
	start := *c
	value, known := words[c.takeWhile(isNameRune)]
	if !known {
		return start.unexpected()
	}
	*to = value
	return nil
}

// finish puts the values in the order of the axes, which can follow the curves in the text.
func (r *radarReader) finish() error {
	refuse := func(reason Reason, at offset) error { return r.doc.src.fail(reason, at, r.doc.src.lineAround(at)) }
	if len(r.chart.Axes) == 0 {
		return r.doc.src.fail(Syntax, r.doc.afterKind.start, r.doc.kind)
	}
	if r.most && r.chart.Min >= r.chart.Max {
		return refuse(Unsupported, r.limit)
	}
	for k, entries := range r.entries {
		if entries[0].axis == "" && len(entries) != len(r.chart.Axes) {
			return refuse(Unsupported, r.starts[k])
		}
		if len(entries) < len(r.chart.Axes) {
			return refuse(Syntax, r.starts[k])
		}
		values, given := make([]float64, len(r.chart.Axes)), make([]bool, len(r.chart.Axes))
		for i, entry := range entries {
			if entry.axis != "" {
				axis, known := r.axes[entry.axis]
				if !known || given[axis] {
					return refuse(Unsupported, entry.at)
				}
				i, given[axis] = axis, true
			}
			values[i] = entry.value
		}
		r.chart.Curves[k].Values = values
	}
	return nil
}
