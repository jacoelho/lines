package mermaid

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sankey"
)

const (
	sankeyPrefix = "config.sankey.prefix"
	sankeySuffix = "config.sankey.suffix"
	sankeyColors = "config.sankey.nodeColors"
)

var sankeyAmounts = choice[sankey.Amounts]{
	name:   "config.sankey.showValues",
	values: map[string]sankey.Amounts{"true": sankey.AmountsShown, "false": sankey.AmountsHidden},
}

var sankeyGrammar = grammar{
	read: readSankey, section: "sankey",
	looks: []string{"width", "height", "nodeWidth", "nodePadding", "nodeAlignment", "linkColor", "labelStyle"},
	accepts: func(s setting) bool {
		return sankeyAmounts.accepts(s) || s.name() == sankeyPrefix || s.name() == sankeySuffix || strings.HasPrefix(s.name(), sankeyColors+".") || s.name() == sankeyColors && s.value == ""
	},
}

var (
	sankeyQuoted = regexp.MustCompile(`^"((?:[^"]|"")*)"`)
	sankeyNumber = regexp.MustCompile(`^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)
)

func readSankey(doc document) (diagram.Diagram, error) {
	d := sankey.Diagram{Title: doc.title, Amounts: sankeyAmounts.lastOf(doc.settings)}
	for _, s := range doc.settings {
		name := s.name()
		if s.value == "null" {
			s.value = ""
		}
		switch node, colored := strings.CutPrefix(name, sankeyColors+"."); {
		case name == sankeyPrefix:
			d.Prefix = s.value
		case name == sankeySuffix:
			d.Suffix = s.value
		case colored:
			color, ok := doc.src.colorOf(s)
			if !ok {
				*doc.ignored = append(*doc.ignored, doc.src.unusable(s))
				continue
			}
			if d.Colors == nil {
				d.Colors = map[string]diagram.Color{}
			}
			d.Colors[label(node)] = color
		}
	}
	header := doc.afterKind
	if _, err := header.dropComment(beforeComment); err != nil {
		return nil, err
	}
	if err := header.expectEnd(); err != nil {
		return nil, err
	}
	var rows []cursor
	for line := doc.next(); line != nil; line = doc.next() {
		if _, err := line.dropComment(beforeComment); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		if err := doc.edges.add(); err != nil {
			return nil, err
		}
		link, err := readSankeyLink(line)
		if err != nil {
			return nil, err
		}
		d.Links, rows = append(d.Links, link), append(rows, *line)
	}
	if len(d.Links) == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	if i, found := sankey.Loop(d.Links); found {
		return nil, doc.src.fail(Unsupported, rows[i].start, rows[i].statement())
	}
	return d, nil
}

func readSankeyLink(c *cursor) (link sankey.Link, err error) {
	for _, name := range []*string{&link.From, &link.To} {
		start := *c
		if *name = label(takeSankeyField(c)); *name == "" {
			return sankey.Link{}, start.unexpected()
		}
		if !c.take(",") {
			return sankey.Link{}, c.unexpected()
		}
		c.skipSpace()
	}
	start := *c
	value := takeSankeyField(c)
	if err := c.expectEnd(); err != nil {
		return sankey.Link{}, err
	}
	if !sankeyNumber.MatchString(value) {
		return sankey.Link{}, start.unexpected()
	}
	link.Value, err = strconv.ParseFloat(value, 64)
	if err != nil || link.Value > sankey.MaxValue {
		return sankey.Link{}, start.unsupported()
	}
	return link, nil
}

func takeSankeyField(c *cursor) string {
	if quoted := c.takeMatch(sankeyQuoted); quoted != nil {
		c.skipSpace()
		return strings.TrimSpace(strings.ReplaceAll(quoted[1], `""`, `"`))
	}
	return strings.TrimSpace(c.takeWhile(func(r rune) bool { return r != ',' && r != '"' }))
}
