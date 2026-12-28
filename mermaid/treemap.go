package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/treemap"
	"github.com/jacoelho/lines/internal/limit"
)

const treemapFormat = "config.treemap.valueFormat"

var treemapValues = choice[treemap.Values]{
	name:   "config.treemap.showValues",
	values: map[string]treemap.Values{"true": treemap.ValuesShown, "false": treemap.ValuesHidden},
}

var treemapGrammar = grammar{
	read: readTreemap, section: "treemap",
	looks: []string{"padding", "diagramPadding", "nodeWidth", "nodeHeight", "borderWidth", "valueFontSize", "labelFontSize"},
	accepts: func(s setting) bool {
		if s.name() == treemapFormat {
			_, ok := readValueFormat(s.value)
			return ok
		}
		return treemapValues.accepts(s)
	},
}

var (
	treemapString = regexp.MustCompile(`^(?:"([^"]*)"|'([^']*)')`)
	treemapNumber = regexp.MustCompile(`^[0-9_.,]+`)
	treemapPlain  = regexp.MustCompile(`^(?:\d+\.?\d*|\.\d+)$`)
	// valueFormat is the part of the formats of D3 that this package writes.
	valueFormat = regexp.MustCompile(`^(\$?)(,?)(?:(?:\.(\d))?([f%]))?$`)
)

// usualDecimals is what D3 writes with a format that names no number of decimals.
const usualDecimals = 6

func readValueFormat(written string) (treemap.Format, bool) {
	if written == "$0,0" {
		return treemap.Format{Prefix: "$"}, true
	}
	m := valueFormat.FindStringSubmatch(written)
	if m == nil {
		return treemap.Format{}, false
	}
	f := treemap.Format{Prefix: m[1], Plain: m[2] == "", Percent: m[4] == "%"}
	if m[4] != "" {
		count := usualDecimals
		if m[3] != "" {
			count = int(m[3][0] - '0')
		}
		f.Decimals = treemap.Fixed(count)
	}
	return f, true
}

// treemapRow is a row of the text with the classes that can be defined below it.
type treemapRow struct {
	node   treemap.Node
	leaf   bool
	class  string
	indent int
	inside []int
	line   cursor
}

func readTreemap(doc document) (diagram.Diagram, error) {
	d := treemap.Diagram{Values: treemapValues.lastOf(doc.settings)}
	for _, s := range doc.settings {
		if s.name() == treemapFormat {
			d.Format, _ = readValueFormat(cmp.Or(s.value, ","))
		}
	}
	header := doc.afterKind
	if _, err := header.dropComment(treemapString); err != nil {
		return nil, err
	}
	if err := header.expectEnd(); err != nil {
		return nil, err
	}
	r := treemapReader{classes: styleSheet{byName: map[string]diagram.Style{}, ignored: doc.ignored}}
	title := ""
	for line := doc.next(); line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(treemapString); err != nil {
			return nil, err
		}
		switch {
		case line.done():
		case line.takeWord("title"):
			title = label(line.rest())
		case line.takeWord("classDef"):
			if err := r.classes.define(line); err != nil {
				return nil, err
			}
		default:
			if err := r.read(line); err != nil {
				return nil, err
			}
		}
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	var total float64
	var err error
	if d.Nodes, total, err = r.nodes(r.roots); err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	return d, nil
}

type treemapReader struct {
	classes styleSheet
	rows    []treemapRow
	open    []int // the sections around the next row
	roots   []int
}

// read reads a row and puts it into the nearest section before it that has less indentation.
func (r *treemapReader) read(c *cursor) error {
	row, err := readTreemapRow(c)
	if err != nil {
		return err
	}
	index := len(r.rows)
	if err := limit.Elements(index + 1); err != nil {
		return err
	}
	for n := len(r.open); n > 0 && r.rows[r.open[n-1]].indent >= row.indent; n-- {
		r.open = r.open[:n-1]
	}
	if index > 0 && r.rows[index-1].leaf && row.indent > r.rows[index-1].indent {
		return c.src.fail(Syntax, c.start, c.statement())
	}
	r.rows = append(r.rows, row)
	if n := len(r.open); n > 0 {
		around := &r.rows[r.open[n-1]]
		around.inside = append(around.inside, index)
	} else {
		r.roots = append(r.roots, index)
	}
	if err := limit.Check(diagram.Levels, len(r.open)+1, treemap.MaxLevels); err != nil {
		return err
	}
	if !row.leaf {
		r.open = append(r.open, index)
	}
	return nil
}

func readTreemapRow(c *cursor) (treemapRow, error) {
	row := treemapRow{indent: indentation(c), line: *c}
	name := c.takeMatch(treemapString)
	if name == nil {
		return treemapRow{}, c.unexpected()
	}
	row.node.Label = label(name[1] + name[2])
	if strings.HasPrefix(row.node.Label, "`") {
		return treemapRow{}, row.line.unsupported()
	}
	if row.node.Label == "" {
		return treemapRow{}, row.line.unexpected()
	}
	c.skipSpace()
	if !strings.HasPrefix(c.rest(), ":::") && (c.take(":") || c.take(",")) {
		c.skipSpace()
		start := *c
		written := c.takeMatch(treemapNumber)
		if written == nil {
			return treemapRow{}, c.unexpected()
		}
		digits := strings.ReplaceAll(written[0], ",", "")
		value, err := strconv.ParseFloat(digits, 64)
		if err != nil || !treemapPlain.MatchString(digits) || value > treemap.MaxValue {
			return treemapRow{}, start.unsupported()
		}
		row.leaf, row.node.Value = true, value
		c.skipSpace()
	}
	if c.take(":::") {
		if row.class = c.takeWhile(isNameRune); row.class == "" {
			return treemapRow{}, c.unexpected()
		}
	}
	return row, c.expectEnd()
}

// indentation counts the characters before a statement on its line.
func indentation(c *cursor) int {
	before := string(c.src[:c.start])
	return utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:])
}

// nodes returns the nodes of the rows, and the sum of their values. A section needs a leaf.
func (r *treemapReader) nodes(rows []int) ([]treemap.Node, float64, error) {
	var nodes []treemap.Node
	total := 0.0
	for _, i := range rows {
		row := r.rows[i]
		n := row.node
		n.Style = r.classes.byName[row.class]
		if !row.leaf {
			if len(row.inside) == 0 {
				return nil, 0, row.line.src.fail(Syntax, row.line.start, row.line.statement())
			}
			children, sum, err := r.nodes(row.inside)
			if err != nil {
				return nil, 0, err
			}
			n.Children, n.Value = children, 0
			total += sum
		}
		total += n.Value
		nodes = append(nodes, n)
	}
	return slices.Clip(nodes), total, nil
}
