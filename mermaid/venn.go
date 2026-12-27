package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/venn"
	"github.com/jacoelho/lines/internal/limit"
)

var vennGrammar = grammar{
	read: readVenn, section: "venn", looks: []string{"width", "height", "padding", "useDebugLayout"},
	colors: []themeVariable{
		{"venn1", series(0)}, {"venn2", series(1)}, {"venn3", series(2)}, {"venn4", series(3)},
		{"venn5", series(4)}, {"venn6", series(5)}, {"venn7", series(6)}, {"venn8", series(7)},
	},
}

var (
	vennName   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*`)
	vennText   = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_-]*|\d+(?:\.\d+)?)`)
	vennNumber = regexp.MustCompile(`^\+?(\d+(?:\.\d+)?|\.\d+)`)
)

// vennRegion is a set or a union. The styles and texts of the lines below it change it.
type vennRegion struct {
	ids   []string
	label string
	size  float64
	items []venn.Item
	style diagram.Style
}

type vennReader struct {
	regions []*vennRegion
	known   map[string]*vennRegion // by the sorted IDs
	texts   map[string][]vennItem  // by ID
	sets    int
	count   int
	styles  styleSheet
}

type vennItem struct {
	region *vennRegion
	index  int
}

// vennKey names a set or a union, whose sets have no order.
func vennKey(ids []string) string { return strings.Join(slices.Sorted(slices.Values(ids)), "\x00") }

func readVenn(doc document) (diagram.Diagram, error) {
	header := doc.afterKind
	if _, err := header.dropComment(beforeComment); err != nil {
		return nil, err
	}
	if err := header.expectEnd(); err != nil {
		return nil, err
	}
	r := vennReader{known: map[string]*vennRegion{}, texts: map[string][]vennItem{}, styles: styleSheet{ignored: doc.ignored}}
	title := ""
	for line := doc.next(); line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(beforeComment); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		if line.takeWord("title") {
			title = label(line.rest())
			if n := len(title); n > 1 && title[0] == '"' && title[n-1] == '"' {
				title = title[1 : n-1]
			}
			continue
		}
		if err := r.read(line); err != nil {
			return nil, err
		}
	}
	d := venn.Diagram{Title: cmp.Or(title, doc.title), Accessible: doc.accessible}
	for _, g := range r.regions {
		if len(g.ids) == 1 {
			d.Sets = append(d.Sets, venn.Set{ID: g.ids[0], Label: g.label, Size: g.size, Items: g.items, Style: g.style})
		} else {
			d.Overlaps = append(d.Overlaps, venn.Overlap{Sets: g.ids, Label: g.label, Size: g.size, Items: g.items, Style: g.style})
		}
	}
	if len(d.Sets) == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	return d, nil
}

func (r *vennReader) read(c *cursor) error {
	switch {
	case c.takeWord("set"), c.takeWord("union"):
		return r.readRegion(c)
	case c.takeWord("text"):
		return r.readText(c)
	case c.takeWord("style"):
		return r.readStyle(c)
	}
	return c.unexpected()
}

func (r *vennReader) add() error {
	r.count++
	return limit.Elements(r.count)
}

// readRegion reads what follows set or union.
func (r *vennReader) readRegion(c *cursor) error {
	start := *c
	ids, err := readVennNames(c, vennName)
	if err != nil {
		return err
	}
	if single := strings.HasPrefix(c.statement(), "set"); single != (len(ids) == 1) {
		return start.unexpected()
	}
	key := vennKey(ids)
	if r.known[key] != nil {
		return c.src.fail(Syntax, c.start, c.statement())
	}
	g := &vennRegion{ids: ids}
	most := venn.MaxSize
	if len(ids) > 1 {
		for _, id := range ids {
			set := r.known[id]
			if set == nil {
				return start.unexpected()
			}
			most = min(most, cmp.Or(set.size, venn.UsualSize))
		}
	}
	if g.label, err = readVennLabel(c); err != nil {
		return err
	}
	c.skipSpace()
	if c.take(":") {
		c.skipSpace()
		size := *c
		written := c.takeMatch(vennNumber)
		if written == nil {
			return c.unexpected()
		}
		if g.size, err = strconv.ParseFloat(written[1], 64); err != nil || g.size > venn.MaxSize {
			return size.unsupported()
		}
		if g.size == 0 && len(ids) > 1 {
			return size.unsupported()
		}
		if g.size == 0 || g.size > most {
			return size.unexpected()
		}
	}
	if err := c.expectEnd(); err != nil {
		return err
	}
	if len(ids) == 1 {
		r.sets++
		if err := limit.Check(diagram.Elements, r.sets, venn.MaxSets); err != nil {
			return err
		}
	}
	r.known[key] = g
	r.regions = append(r.regions, g)
	return r.add()
}

// readVennNames reads names with commas between them. No name can stand there twice.
func readVennNames(c *cursor, plain *regexp.Regexp) ([]string, error) {
	var names []string
	for {
		c.skipSpace()
		start := *c
		name, quoted, err := c.takeQuoted()
		if err != nil {
			return nil, err
		}
		if !quoted {
			if m := c.takeMatch(plain); m != nil {
				name = m[0]
			}
		}
		if name == "" || slices.Contains(names, name) {
			return nil, start.unexpected()
		}
		names = append(names, name)
		c.skipSpace()
		if !c.take(",") {
			return names, nil
		}
	}
}

// readVennLabel reads a text between brackets when there is one, with or without quotes.
func readVennLabel(c *cursor) (string, error) {
	c.skipSpace()
	open := *c
	if !c.take("[") {
		return "", nil
	}
	c.skipSpace()
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return "", err
	}
	if quoted {
		c.skipSpace()
		if !c.take("]") {
			return "", c.unexpected()
		}
		return text, nil
	}
	text, closed := c.takeUntil("]")
	if !closed {
		return "", open.unexpected()
	}
	return label(text), nil
}

// readText reads an item. It is in the region that it names, or else in the last one before it.
func (r *vennReader) readText(c *cursor) error {
	start := *c
	names, err := readVennNames(c, vennText)
	if err != nil {
		return err
	}
	var in *vennRegion
	id := names[0]
	if c.done() || strings.HasPrefix(c.rest(), "[") {
		if len(names) > 1 {
			return c.unexpected()
		}
		if len(r.regions) > 0 {
			in = r.regions[len(r.regions)-1]
		}
	} else {
		in = r.known[vennKey(names)]
		own, err := readVennNames(c, vennText)
		if err != nil {
			return err
		}
		if len(own) > 1 {
			return c.unexpected()
		}
		id = own[0]
	}
	if in == nil {
		return start.unexpected()
	}
	text, err := readVennLabel(c)
	if err != nil {
		return err
	}
	if err := c.expectEnd(); err != nil {
		return err
	}
	r.texts[id] = append(r.texts[id], vennItem{in, len(in.items)})
	in.items = append(in.items, venn.Item{Label: cmp.Or(text, id)})
	return r.add()
}

func (r *vennReader) readStyle(c *cursor) error {
	start := *c
	names, err := readVennNames(c, vennText)
	if err != nil {
		return err
	}
	region, texts := r.known[vennKey(names)], r.texts[names[0]]
	if region == nil && (len(names) > 1 || texts == nil) {
		return start.unexpected()
	}
	style, err := r.styles.read(c)
	if err != nil {
		return err
	}
	if region != nil {
		region.style = overlay(region.style, style)
		return nil
	}
	if (style != diagram.Style{Text: style.Text}) {
		*r.styles.ignored = append(*r.styles.ignored, c.refuse())
	}
	for _, t := range texts {
		item := &t.region.items[t.index]
		item.Color = cmp.Or(style.Text, item.Color)
	}
	return nil
}
