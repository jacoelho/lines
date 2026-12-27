package mermaid

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

type elementRole int

const (
	nodeElement elementRole = iota
	subgraphElement
)

// element is what a flowchart ID names: a node, or a subgraph once a statement opens one with that ID.
type element struct {
	label     string
	role      elementRole
	shape     flowchart.Shape
	direction diagram.Direction
}

type flowchartReader struct {
	doc       document
	direction diagram.Direction
	nest      nest[element]
	edges     []flowchart.Edge
}

var flowchartGrammar = grammar{read: readFlowchart, section: "flowchart", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "curve", "defaultRenderer", "nodeSpacing", "rankSpacing", "wrappingWidth",
	"minNodeWidth", "subGraphTitleMargin", "stepDuration",
}}

func readFlowchart(doc document) (diagram.Diagram, error) {
	r := flowchartReader{doc: doc, nest: newNest[element](takeNodeID, "style")}
	statements, err := r.doc.statements(&doc.afterKind, nestedText, nil)
	if err != nil {
		return nil, err
	}
	doc.afterKind.skipSpace()
	if !strings.HasPrefix(doc.afterKind.rest(), ";") && len(statements) > 0 {
		direction, err := readDirection(&statements[0])
		if err != nil {
			return nil, err
		}
		r.direction = direction
		statements = statements[1:]
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		more, err := r.doc.statements(line, nestedText, nil)
		if err != nil {
			return nil, err
		}
		statements = append(statements, more...)
	}
	for i := range statements {
		if err := r.statement(&statements[i]); err != nil {
			return nil, err
		}
	}
	if err := r.nest.expectClosed(0); err != nil {
		return nil, err
	}
	return r.diagram(), nil
}

var directions = map[string]diagram.Direction{
	"TB": diagram.Down, "TD": diagram.Down, "BT": diagram.Up, "LR": diagram.Right, "RL": diagram.Left,
}

// readDirection reads a direction that ends the statement.
func readDirection(c *cursor) (diagram.Direction, error) {
	start := *c
	direction, ok := directions[c.takeWhile(unicode.IsLetter)]
	if !ok {
		return diagram.Free, start.unexpected()
	}
	return direction, c.expectEnd()
}

var refusedFlowchartStatement = regexp.MustCompile(`^(click|linkStyle)\s`)

func (r *flowchartReader) statement(c *cursor) error {
	switch {
	case refusedFlowchartStatement.MatchString(c.rest()):
		return c.refuse()
	case c.takeWord("subgraph"):
		return r.openSubgraph(c)
	case c.takeWord("end"):
		return r.closeSubgraph(c)
	case c.takeWord("direction"):
		direction, err := readDirection(c)
		if err != nil {
			return err
		}
		if self := r.nest.current(); self != topLevel {
			r.nest.content(self).direction = direction
		} else {
			r.direction = direction
		}
		return nil
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	return r.chain(c)
}

func isIDRune(r rune) bool {
	return unicode.In(r, unicode.L, unicode.N, unicode.M) || strings.ContainsRune("_./*+$!'?#\\", r)
}

// takeNodeID takes a node ID. The word end closes a subgraph and is no ID.
func takeNodeID(c *cursor) string {
	start := c.at
	id := takeDashed(c, isIDRune)
	if id == "end" {
		c.at = start
		return ""
	}
	return id
}

// takeDashed takes a name. A dash belongs to it only between two of its characters, as in a-b.
func takeDashed(c *cursor, accept func(rune) bool) string {
	start := c.at
	for {
		part := c.takeWhile(accept)
		rest := c.rest()
		if part == "" || !strings.HasPrefix(rest, "-") {
			break
		}
		if next, _ := utf8.DecodeRuneInString(rest[1:]); next == '.' || !accept(next) {
			break
		}
		c.at++
	}
	return string(c.src[start:c.at])
}

func (r *flowchartReader) openSubgraph(c *cursor) error {
	statement := *c
	id, title, err := r.subgraphName(c)
	if err != nil {
		return err
	}
	self := r.nest.find(id)
	e := r.nest.content(self)
	e.role = subgraphElement
	if title != "" {
		e.label = title
	}
	r.nest.adopt(r.nest.current(), self)
	r.nest.enter(self, statement)
	return nil
}

// subgraphName reads an ID with or without a title in brackets, or a title alone. A title of several words
// is no ID, so the subgraph gets the one that Mermaid gives it.
func (r *flowchartReader) subgraphName(c *cursor) (id, title string, err error) {
	title, quoted, err := c.takeQuoted()
	if err != nil {
		return "", "", err
	}
	if quoted {
		if err := c.expectEnd(); err != nil {
			return "", "", err
		}
	} else {
		whole := *c
		id = takeNodeID(c)
		c.skipSpace()
		if id != "" && c.take("[") {
			title, err = takeLabel(c, "]")
			if err != nil {
				return "", "", err
			}
			return id, title, c.expectEnd()
		}
		title = label(whole.rest())
		if !c.done() && !strings.ContainsFunc(title, unicode.IsSpace) {
			return "", "", c.unexpected()
		}
	}
	if title != "" && !strings.ContainsFunc(title, unicode.IsSpace) {
		return title, title, nil
	}
	for n := 0; ; n++ {
		id = "subGraph" + strconv.Itoa(n)
		if _, taken := r.nest.byID[id]; !taken {
			return id, title, nil
		}
	}
}

func (r *flowchartReader) closeSubgraph(c *cursor) error {
	if !c.done() || len(r.nest.open) == 0 {
		c.at = c.start
		return c.unexpected()
	}
	r.nest.leave()
	return nil
}

// chain reads "a & b --> c -- text --- d".
func (r *flowchartReader) chain(c *cursor) error {
	from, err := r.nodeList(c)
	if err != nil {
		return err
	}
	for {
		c.skipSpace()
		if c.done() {
			return nil
		}
		link, err := readLink(c)
		if err != nil {
			return err
		}
		c.skipSpace()
		to, err := r.nodeList(c)
		if err != nil {
			return err
		}
		for _, a := range from {
			for _, b := range to {
				if err := r.doc.edges.add(); err != nil {
					return err
				}
				link.From, link.To = r.nest.boxes[a].id, r.nest.boxes[b].id
				r.edges = append(r.edges, link)
			}
		}
		from = to
	}
}

func (r *flowchartReader) nodeList(c *cursor) ([]boxIndex, error) {
	var nodes []boxIndex
	for {
		i, err := r.node(c)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, i)
		before := *c
		c.skipSpace()
		if !c.take("&") {
			*c = before
			return nodes, nil
		}
		c.skipSpace()
	}
}

type bracket struct {
	open, close string
	shape       flowchart.Shape
}

// brackets has the longer openings first.
var brackets = []bracket{
	{"([", "])", flowchart.Stadium},
	{"[[", "]]", flowchart.Subroutine},
	{"[(", ")]", flowchart.Cylinder},
	{"((", "))", flowchart.Circle},
	{"{{", "}}", flowchart.Hexagon},
	{"[/", "/]", flowchart.Parallelogram},
	{"[", "]", flowchart.Rectangle},
	{"(", ")", flowchart.Rounded},
	{"{", "}", flowchart.Diamond},
}

var refusedShape = regexp.MustCompile(`^(\({3}|\[\\|\[/[^\]]*\\\]|>|@\{)`)

func (r *flowchartReader) node(c *cursor) (boxIndex, error) {
	i, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	r.nest.mention(i)
	if refusedShape.MatchString(c.rest()) {
		return 0, c.refuse()
	}
	for _, b := range brackets {
		if !c.take(b.open) {
			continue
		}
		text, err := takeLabel(c, b.close)
		if err != nil {
			return 0, err
		}
		e := r.nest.content(i)
		e.label, e.shape = text, b.shape
		break
	}
	return i, r.nest.takeClasses(c, i)
}

// takeLabel takes a text up to its closing bracket. Text without quotes holds no bracket and no quote.
func takeLabel(c *cursor, closing string) (string, error) {
	before := *c
	c.skipSpace()
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return "", err
	}
	if quoted {
		c.skipSpace()
		if !c.take(closing) {
			return "", c.unexpected()
		}
		return text, nil
	}
	*c = before
	raw, closed := c.takeUntil(closing)
	if !closed {
		return "", before.unexpected()
	}
	if at := strings.IndexAny(raw, `[](){}"`); at >= 0 {
		before.at += offset(at)
		return "", before.unexpected()
	}
	return label(raw), nil
}

var (
	wholeLink = regexp.MustCompile(`^([xo<]?)(?:(--+)([-xo>])|(==+)([=xo>])|(-\.+-)([xo>]?))`)
	linkStart = regexp.MustCompile(`^([xo<]?)(--|==|-\.)`)
	linkEnds  = map[string]*regexp.Regexp{
		"--": regexp.MustCompile(`--+([-xo>])`),
		"==": regexp.MustCompile(`==+([=xo>])`),
		"-.": regexp.MustCompile(`\.+-([xo>]?)`),
	}
	linkLines = map[string]flowchart.Line{"--": flowchart.Solid, "==": flowchart.Thick, "-.": flowchart.Dotted}
	linkTails = map[string]flowchart.Tail{"<": flowchart.TailArrow, "o": flowchart.TailCircle, "x": flowchart.TailCross}
	linkHeads = map[string]flowchart.Head{">": flowchart.HeadArrow, "o": flowchart.HeadCircle, "x": flowchart.HeadCross}
)

func headOf(sign string) flowchart.Head {
	if head, ok := linkHeads[sign]; ok {
		return head
	}
	return flowchart.HeadNone
}

func readLink(c *cursor) (flowchart.Edge, error) {
	if strings.HasPrefix(c.rest(), "~~~") {
		return flowchart.Edge{}, c.refuse()
	}
	start := *c
	if m := c.takeMatch(wholeLink); m != nil {
		body, sign := m[2]+m[4]+m[6], m[3]+m[5]+m[7]
		edge := flowchart.Edge{Line: linkLines[body[:2]], Tail: linkTails[m[1]], Head: headOf(sign)}
		c.skipSpace()
		if !c.take("|") {
			return edge, nil
		}
		text, err := takeEdgeLabel(c)
		edge.Label = text
		return edge, err
	}
	m := c.takeMatch(linkStart)
	if m == nil {
		return flowchart.Edge{}, start.unexpected()
	}
	c.skipSpace()
	edge := flowchart.Edge{Line: linkLines[m[2]], Tail: linkTails[m[1]]}
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return flowchart.Edge{}, err
	}
	rest := c.rest()
	found := linkEnds[m[2]].FindStringSubmatchIndex(rest)
	if found == nil {
		return flowchart.Edge{}, start.unexpected()
	}
	between := rest[:found[0]]
	switch {
	case !quoted:
		text = label(between)
	case strings.TrimSpace(between) != "":
		return flowchart.Edge{}, c.unexpected()
	}
	if text == "" {
		return flowchart.Edge{}, start.unexpected()
	}
	c.at += offset(found[1])
	edge.Label, edge.Head = text, headOf(rest[found[2]:found[3]])
	return edge, nil
}

// takeEdgeLabel takes the text between two bars, after the first.
func takeEdgeLabel(c *cursor) (string, error) {
	start := *c
	c.skipSpace()
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return "", err
	}
	raw, closed := c.takeUntil("|")
	if !closed || quoted && strings.TrimSpace(raw) != "" {
		return "", start.unexpected()
	}
	if quoted {
		return text, nil
	}
	return label(raw), nil
}

func (r *flowchartReader) diagram() flowchart.Diagram {
	nodes, containers := r.content(r.nest.inside(), topLevel)
	return flowchart.Diagram{
		Title: r.doc.title, Accessible: r.doc.accessible, Direction: r.direction,
		Nodes: nodes, Containers: containers, Edges: slices.Clip(r.edges),
	}
}

func (r *flowchartReader) content(inside map[boxIndex][]boxIndex, parent boxIndex) ([]flowchart.Node, []flowchart.Container) {
	var nodes []flowchart.Node
	var containers []flowchart.Container
	for _, i := range inside[parent] {
		id, e, style := r.nest.boxes[i].id, r.nest.content(i), r.nest.styleOf(i)
		if e.role == nodeElement {
			nodes = append(nodes, flowchart.Node{ID: id, Label: e.label, Shape: e.shape, Style: style})
			continue
		}
		c := flowchart.Container{ID: id, Label: e.label, Direction: e.direction, Style: style}
		c.Nodes, c.Containers = r.content(inside, i)
		containers = append(containers, c)
	}
	return nodes, containers
}
