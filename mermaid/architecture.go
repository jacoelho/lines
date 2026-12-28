package mermaid

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/architecture"
)

// The settings of this kind size the pictures and tune the algorithm that places them in Mermaid.
var architectureGrammar = grammar{
	read: readArchitecture, section: "architecture",
	looks: []string{
		"randomize", "nodeSeparation", "idealEdgeLengthMultiplier", "edgeElasticity", "numIter", "seed", "padding", "iconSize",
		"markdownAlwaysOn",
	},
	colors: []themeVariable{{"archEdgeColor", line}, {"archGroupBorderColor", containerStroke}},
}

// architectureBrackets matches a label. One in quotes may hold brackets, and its quote after a backslash.
const architectureBrackets = `\[(?:\s*"((?:[^"\\]|\\.)*)"\s*|\s*'((?:[^'\\]|\\.)*)'\s*|([^\[\]]+))\]`

var (
	architectureID     = regexp.MustCompile(`^\w+(?:-+\w+)*`)
	architectureIcon   = regexp.MustCompile(`^\(([-\w:]+)\)`)
	architectureLabel  = regexp.MustCompile(`^` + architectureBrackets)
	architectureSide   = regexp.MustCompile(`^[LRTB]\b`)
	architectureTitle  = regexp.MustCompile(`^title(?:\s+|$)`)
	architectureText   = regexp.MustCompile(`^(?:` + architectureBrackets + `|[^%]|%[^%])*`)
	architectureQuotes = strings.NewReplacer(`\"`, `"`, `\'`, `'`)

	architectureSides = map[string]architecture.Side{
		"L": architecture.Left, "R": architecture.Right, "T": architecture.Top, "B": architecture.Bottom,
	}
	architectureAxes = map[string]architecture.Axis{"row": architecture.Row, "column": architecture.Column}
)

type architectureKind int

const (
	architectureGroup architectureKind = iota
	architectureService
	architectureJunction
)

// architectureElement is a declared group, service or junction.
type architectureElement struct {
	kind            architectureKind
	id, label, icon string
	parent          string // ID of the group, empty at the top level
}

// architectureEnd is an end of an edge with its place in the text, because an edge may come before its services.
type architectureEnd struct {
	architecture.End
	at, groupAt offset
}

type architectureReader struct {
	doc        *document
	elements   []architectureElement
	index      map[string]int
	ends       [][2]architectureEnd // by edge
	edges      []architecture.Edge
	alignments []architecture.Alignment
	aligned    []cursor // by alignment
}

func readArchitecture(doc document) (diagram.Diagram, error) {
	r := architectureReader{doc: &doc, index: map[string]int{}}
	header := doc.afterKind
	header.skipSpace()
	header.start = header.at
	title := doc.title
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(architectureText); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		if line.takeMatch(architectureTitle) != nil {
			title = cmp.Or(label(line.rest()), title)
			continue
		}
		if err := r.statement(line); err != nil {
			return nil, err
		}
	}
	for i, ends := range r.ends {
		if err := r.checkEnds(ends); err != nil {
			return nil, err
		}
		r.edges[i].From, r.edges[i].To = ends[0].End, ends[1].End
	}
	d := architecture.Diagram{Title: title, Accessible: doc.accessible, Edges: r.edges, Alignments: r.alignments}
	d.Services, d.Junctions, d.Groups = r.content()
	if i := d.BrokenAlignment(); i >= 0 {
		return nil, r.aligned[i].refuse()
	}
	return d, nil
}

func (r *architectureReader) statement(c *cursor) error {
	switch {
	case c.takeWord("group"):
		return r.declare(c, architectureGroup)
	case c.takeWord("service"):
		return r.declare(c, architectureService)
	case c.takeWord("junction"):
		return r.declare(c, architectureJunction)
	case c.takeWord("align"):
		return r.align(c)
	}
	return r.edge(c)
}

func (r *architectureReader) declare(c *cursor, kind architectureKind) error {
	id, err := r.newID(c)
	if err != nil {
		return err
	}
	e := architectureElement{kind: kind, id: id}
	c.skipSpace()
	if kind != architectureJunction {
		if err := readArchitectureLook(c, &e); err != nil {
			return err
		}
	}
	if c.takeWord("in") {
		parent := *c
		m := c.takeMatch(architectureID)
		if m == nil {
			return c.unexpected()
		}
		if i, known := r.index[m[0]]; !known || r.elements[i].kind != architectureGroup {
			return parent.unexpected()
		}
		e.parent = m[0]
	}
	if err := c.expectEnd(); err != nil {
		return err
	}
	r.index[id] = len(r.elements)
	r.elements = append(r.elements, e)
	return nil
}

func (r *architectureReader) newID(c *cursor) (string, error) {
	before := *c
	m := c.takeMatch(architectureID)
	if m == nil {
		return "", c.unexpected()
	}
	if _, twice := r.index[m[0]]; twice {
		return "", before.unexpected()
	}
	return m[0], nil
}

// readArchitectureLook reads the icon and the label of a group or service.
func readArchitectureLook(c *cursor, e *architectureElement) error {
	if rest := c.rest(); e.kind == architectureService && rest != "" && (rest[0] == '"' || rest[0] == '\'') {
		return c.unsupported() // a text in place of an icon
	}
	if icon := c.takeMatch(architectureIcon); icon != nil {
		e.icon = icon[1]
		c.skipSpace()
	}
	if strings.HasPrefix(c.rest(), "[") {
		text, err := takeArchitectureLabel(c)
		if err != nil {
			return err
		}
		e.label = text
	}
	c.skipSpace()
	return nil
}

func takeArchitectureLabel(c *cursor) (string, error) {
	open := *c
	m := c.takeMatch(architectureLabel)
	if m == nil {
		return "", open.unexpected()
	}
	if strings.HasPrefix(m[1], "`") {
		return "", open.src.fail(Unsupported, open.at, m[0])
	}
	text := label(cmp.Or(architectureQuotes.Replace(m[1]+m[2]), m[3]))
	if text == "" {
		return "", open.unexpected()
	}
	return text, nil
}

func (r *architectureReader) align(c *cursor) error {
	statement := *c
	axis := c.takeWhile(func(r rune) bool { return r >= 'a' && r <= 'z' })
	along, known := architectureAxes[axis]
	if !known {
		return statement.unexpected()
	}
	a := architecture.Alignment{Axis: along}
	seen := map[string]bool{}
	for c.skipSpace(); !c.done(); c.skipSpace() {
		member := *c
		m := c.takeMatch(architectureID)
		if m == nil {
			return c.unexpected()
		}
		if i, known := r.index[m[0]]; !known || r.elements[i].kind == architectureGroup || seen[m[0]] {
			return member.unexpected()
		}
		seen[m[0]] = true
		a.Members = append(a.Members, m[0])
	}
	if len(a.Members) < 2 {
		return c.src.fail(Syntax, c.start, c.statement())
	}
	r.alignments = append(r.alignments, a)
	r.aligned = append(r.aligned, *c)
	return nil
}

func (r *architectureReader) edge(c *cursor) error {
	var from, to architectureEnd
	var e architecture.Edge
	var err error
	if err = from.readID(c); err != nil {
		return err
	}
	if c.skipSpace(); !c.take(":") {
		return c.unexpected()
	}
	if err = from.readSide(c); err != nil {
		return err
	}
	e.Tail = c.take("<")
	if c.skipSpace(); !c.take("--") {
		if !c.take("-") {
			return c.unexpected()
		}
		c.skipSpace()
		if e.Label, err = takeArchitectureLabel(c); err != nil {
			return err
		}
		if c.skipSpace(); !c.take("-") {
			return c.unexpected()
		}
	}
	c.skipSpace()
	e.Head = c.take(">")
	if err = to.readSide(c); err != nil {
		return err
	}
	if !c.take(":") {
		return c.unexpected()
	}
	if err = to.readID(c); err != nil {
		return err
	}
	if err := c.expectEnd(); err != nil {
		return err
	}
	r.edges, r.ends = append(r.edges, e), append(r.ends, [2]architectureEnd{from, to})
	return r.doc.edges.add()
}

func (e *architectureEnd) readID(c *cursor) error {
	c.skipSpace()
	e.at = c.at
	m := c.takeMatch(architectureID)
	if m == nil {
		return c.unexpected()
	}
	e.ID = m[0]
	c.skipSpace()
	e.groupAt = c.at
	e.AtGroup = c.take("{group}")
	return nil
}

func (e *architectureEnd) readSide(c *cursor) error {
	c.skipSpace()
	m := c.takeMatch(architectureSide)
	if m == nil {
		return c.unexpected()
	}
	e.Side = architectureSides[m[0]]
	c.skipSpace()
	return nil
}

func (r *architectureReader) checkEnds(ends [2]architectureEnd) error {
	src := r.doc.src
	var around [2]string
	for i, e := range ends {
		found, known := r.index[e.ID]
		if !known || r.elements[found].kind == architectureGroup || i == 1 && e.ID == ends[0].ID {
			return src.fail(Syntax, e.at, e.ID)
		}
		around[i] = r.elements[found].parent
		if e.AtGroup && (around[i] == "" || r.elements[found].kind != architectureService) {
			return src.fail(Syntax, e.groupAt, "{group}")
		}
	}
	for _, e := range ends {
		if e.AtGroup && around[0] == around[1] {
			return src.fail(Syntax, e.groupAt, "{group}")
		}
	}
	return nil
}

// content returns the elements at the top level, with those of the groups inside them.
func (r *architectureReader) content() ([]architecture.Service, []architecture.Junction, []architecture.Group) {
	inside := map[string][]architectureElement{}
	for _, e := range r.elements {
		inside[e.parent] = append(inside[e.parent], e)
	}
	var fill func(parent string) ([]architecture.Service, []architecture.Junction, []architecture.Group)
	fill = func(parent string) (services []architecture.Service, junctions []architecture.Junction, groups []architecture.Group) {
		for _, e := range inside[parent] {
			switch e.kind {
			case architectureService:
				services = append(services, architecture.Service{ID: e.id, Label: e.label, Icon: e.icon})
			case architectureJunction:
				junctions = append(junctions, architecture.Junction{ID: e.id})
			case architectureGroup:
				g := architecture.Group{ID: e.id, Label: e.label, Icon: e.icon}
				g.Services, g.Junctions, g.Groups = fill(e.id)
				groups = append(groups, g)
			}
		}
		return services, junctions, groups
	}
	return fill("")
}
