package mermaid

import (
	"cmp"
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
	linkLooks []linkLook
	lanes     *laneReader // nil for a flowchart
}

// linkLook is what a linkStyle statement says of the edges with some numbers, or of all.
type linkLook struct {
	every   bool
	numbers []edgeNumber
	style   diagram.Style
}

type edgeNumber struct {
	number int
	from   cursor
}

var flowchartGrammar = grammar{read: readFlowchart, section: "flowchart", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "curve", "defaultRenderer", "nodeSpacing", "rankSpacing", "wrappingWidth",
	"minNodeWidth", "subGraphTitleMargin", "stepDuration",
}}

func readFlowchart(doc document) (diagram.Diagram, error) {
	r := newFlowchartReader(doc)
	if err := r.read(nil, r.statement); err != nil {
		return nil, err
	}
	return r.diagram(), nil
}

func newFlowchartReader(doc document) flowchartReader {
	r := flowchartReader{doc: doc, nest: newNest[element](doc, takeNodeID, "style")}
	r.nest.edges = map[string]bool{}
	return r
}

// read reads the direction after the keyword, and each statement with the given function. The literal is that of a
// notation with comments after a statement, or nil.
func (r *flowchartReader) read(literal *regexp.Regexp, statement func(*cursor) error) error {
	header := &r.doc.afterKind
	r.doc.joinObject(header)
	statements, err := r.doc.statements(header, nestedText, literal)
	if err != nil {
		return err
	}
	header.skipSpace()
	if !strings.HasPrefix(header.rest(), ";") && len(statements) > 0 {
		direction, err := readDirection(&statements[0])
		if err != nil {
			return err
		}
		r.direction = direction
		statements = statements[1:]
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		r.doc.joinObject(line)
		more, err := r.doc.statements(line, nestedText, literal)
		if err != nil {
			return err
		}
		statements = append(statements, more...)
	}
	for i := range statements {
		if err := statement(&statements[i]); err != nil {
			return err
		}
	}
	if err := r.nest.expectClosed(0); err != nil {
		return err
	}
	return r.styleEdges()
}

// styleEdges gives each edge the look for all of them, then that of its classes and then that of its number.
func (r *flowchartReader) styleEdges() error {
	var every diagram.Style
	numbered := map[int]diagram.Style{}
	for _, l := range r.linkLooks {
		if l.every {
			every = overlay(every, l.style)
		}
		for _, n := range l.numbers {
			if n.number >= len(r.edges) {
				return n.from.unexpected()
			}
			numbered[n.number] = overlay(numbered[n.number], l.style)
		}
	}
	for i := range r.edges {
		e := &r.edges[i]
		l := r.nest.looks[e.ID]
		e.Style = overlay(overlay(r.nest.classes.join(every, l.classes), l.style), numbered[i])
	}
	return nil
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

var refusedFlowchartStatement = regexp.MustCompile(`^click\s`)

func (r *flowchartReader) statement(c *cursor) error {
	if c.takeWord("subgraph") {
		return r.openSubgraph(c)
	}
	if found, err := r.commonStatement(c); found {
		return err
	}
	if id := r.takeKnownEdge(c); id != "" {
		return r.aboutEdge(c, id)
	}
	return r.chain(c, r.node, readLink)
}

// commonStatement reads the statements that each notation of a flowchart has, but for those about nodes and edges.
func (r *flowchartReader) commonStatement(c *cursor) (found bool, err error) {
	switch {
	case refusedFlowchartStatement.MatchString(c.rest()):
		return true, c.refuse()
	case c.takeWord("end"):
		return true, r.closeSubgraph(c)
	case c.takeWord("linkStyle"):
		return true, r.readLinkStyle(c)
	case c.takeWord("direction"):
		direction, err := readDirection(c)
		if err != nil {
			return true, err
		}
		if r.lanes != nil && r.nest.current() != topLevel {
			return true, c.refuse()
		}
		if self := r.nest.current(); self != topLevel {
			r.nest.content(self).direction = direction
		} else {
			r.direction = direction
		}
		return true, nil
	}
	return r.nest.styleStatement(c)
}

// takeKnownEdge takes the ID of an edge at the start of a statement about it.
func (r *flowchartReader) takeKnownEdge(c *cursor) string {
	if len(r.nest.edges) == 0 {
		return ""
	}
	m := aboutID.FindStringSubmatch(c.rest())
	if m == nil || !r.nest.edges[m[1]] {
		return ""
	}
	c.at += offset(len(m[1]))
	return m[1]
}

var (
	aboutID    = regexp.MustCompile(`^([^\s@{}:]+)(?:@\{|:::)`)
	linkNumber = regexp.MustCompile(`^\d+`)
	linkCurve  = regexp.MustCompile(`^interpolate\s+\w+\s*`)
)

// readLinkStyle reads "0,2 property:value" or "default property:value" after linkStyle.
func (r *flowchartReader) readLinkStyle(c *cursor) error {
	look := linkLook{every: c.takeWord("default")}
	for !look.every {
		start := *c
		m := c.takeMatch(linkNumber)
		if m == nil {
			return start.unexpected()
		}
		number, err := strconv.Atoi(m[0])
		if err != nil {
			return start.unexpected()
		}
		look.numbers = append(look.numbers, edgeNumber{number, start})
		c.skipSpace()
		if !c.take(",") {
			break
		}
		c.skipSpace()
	}
	var err error
	if c.takeMatch(linkCurve) == nil || !c.done() {
		look.style, err = r.nest.classes.read(c)
	}
	r.linkLooks = append(r.linkLooks, look)
	return err
}

// aboutEdge reads the classes or the object after the ID of an edge. A picture does not move, and its lines have one
// kind of bend.
func (r *flowchartReader) aboutEdge(c *cursor, id string) error {
	if c.take(":::") {
		if err := r.nest.addClasses(c, id); err != nil {
			return err
		}
		return c.expectEnd()
	}
	c.take("@")
	fields, err := readFields(c, onlyScalars)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if !slices.Contains([]string{"animate", "animation", "curve", "step"}, f.name()) {
			return c.src.fail(Unsupported, f.at, f.name())
		}
	}
	return c.expectEnd()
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
	if r.lanes != nil {
		r.lanes.close(&r.nest)
	}
	r.nest.leave()
	return nil
}

type (
	nodeTaker func(*cursor) (boxIndex, error)
	linkTaker func(*cursor) (flowchart.Edge, error)
)

// chain reads "a & b --> c -- text --- d".
func (r *flowchartReader) chain(c *cursor, node nodeTaker, takeLink linkTaker) error {
	from, err := nodeList(c, node)
	if err != nil {
		return err
	}
	for {
		c.skipSpace()
		if c.done() {
			return nil
		}
		id, err := r.takeEdgeID(c)
		if err != nil {
			return err
		}
		link, err := takeLink(c)
		if err != nil {
			return err
		}
		link.ID = id
		c.skipSpace()
		to, err := nodeList(c, node)
		if err != nil {
			return err
		}
		for i, a := range from {
			for k, b := range to {
				if err := r.doc.edges.add(); err != nil {
					return err
				}
				e := link
				e.From, e.To = r.nest.boxes[a].id, r.nest.boxes[b].id
				if i != len(from)-1 || k != 0 {
					e.ID = ""
				}
				r.edges = append(r.edges, e)
				if r.lanes != nil {
					r.lanes.join(a, b)
				}
			}
		}
		from = to
	}
}

// takeEdgeID takes the name before an @ and a link, when there is one.
func (r *flowchartReader) takeEdgeID(c *cursor) (string, error) {
	id, link, found := strings.Cut(c.rest(), "@")
	if !found || id == "" || strings.ContainsFunc(id, unicode.IsSpace) || linkStart.MatchString(id) || !linkStart.MatchString(link) && !hiddenLink.MatchString(link) {
		return "", nil
	}
	if r.nest.edges[id] {
		return "", c.unexpected()
	}
	r.nest.edges[id] = true
	c.at += offset(len(id) + 1)
	return id, nil
}

func nodeList(c *cursor, node nodeTaker) ([]boxIndex, error) {
	var nodes []boxIndex
	for {
		i, err := node(c)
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

// brackets has the longer openings first. The next bracket with the same opening is tried when the closing one does not
// fit, and (-5) is a rounded box when it is no ellipse.
var brackets = []bracket{
	{"(((", ")))", flowchart.DoubleCircle},
	{"([", "])", flowchart.Stadium},
	{"[[", "]]", flowchart.Subroutine},
	{"[(", ")]", flowchart.Cylinder},
	{"((", "))", flowchart.Circle},
	{"{{", "}}", flowchart.Hexagon},
	{"[/", "/]", flowchart.Parallelogram},
	{"[/", "\\]", flowchart.Trapezoid},
	{"[\\", "\\]", flowchart.LeanLeft},
	{"[\\", "/]", flowchart.InvertedTrapezoid},
	{"(-", "-)", flowchart.Ellipse},
	{">", "]", flowchart.Asymmetric},
	{"[", "]", flowchart.Rectangle},
	{"(", ")", flowchart.Rounded},
	{"{", "}", flowchart.Diamond},
}

func (r *flowchartReader) node(c *cursor) (boxIndex, error) {
	start := *c
	i, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	if r.lanes != nil {
		r.lanes.named[i] = start
	}
	r.nest.mention(i)
	text, shape, found, err := takeShape(c)
	if err != nil {
		return 0, err
	}
	if found {
		e := r.nest.content(i)
		e.label, e.shape = text, shape
	}
	if strings.HasPrefix(c.rest(), "@{") {
		c.at++
		if err := r.nodeObject(c, i); err != nil {
			return 0, err
		}
	}
	return i, r.nest.takeClasses(c, i)
}

// takeShape takes a label between brackets, when there is one.
func takeShape(c *cursor) (text string, shape flowchart.Shape, found bool, err error) {
	opened := ""
	for _, b := range brackets {
		attempt := *c
		if opened != "" && opened != "(-" && b.open != opened || !attempt.take(b.open) {
			continue
		}
		text, wrong := takeLabel(&attempt, b.close)
		if wrong == nil {
			*c = attempt
			return text, b.shape, true, nil
		}
		err, opened = cmp.Or(err, wrong), b.open
	}
	return "", 0, false, err
}

// nodeObject reads the shape and the label of a node between braces.
func (r *flowchartReader) nodeObject(c *cursor, i boxIndex) error {
	start := c.at
	fields, err := readFields(c, onlyScalars)
	if err != nil {
		return err
	}
	e := r.nest.content(i)
	for _, f := range fields {
		switch f.name() {
		case "shape":
			if e.role == subgraphElement {
				*r.doc.ignored = append(*r.doc.ignored, c.src.fail(Unsupported, f.at, "shape: "+f.value))
				continue
			}
			shape, known := shapeNames[f.value]
			if !known {
				return c.src.fail(Unsupported, f.at, "shape: "+f.value)
			}
			e.shape = shape
		case "label":
			start = f.at
			e.label = label(f.value)
		default:
			return c.src.fail(Unsupported, f.at, f.name())
		}
	}
	r.dropSymbolLabel(e, start)
	return nil
}

// dropSymbolLabel notes the label of a shape that shows none.
func (r *flowchartReader) dropSymbolLabel(e *element, at offset) {
	if e.shape.Symbol() && e.label != "" {
		*r.doc.ignored = append(*r.doc.ignored, r.doc.src.fail(Unsupported, at, "label: "+e.label))
		e.label = ""
	}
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
	hiddenLink = regexp.MustCompile(`^~~~+`)
	wholeLink  = regexp.MustCompile(`^([xo<]?)(?:(--+)([-xo>])|(==+)([=xo>])|(-\.+-)([xo>]?))`)
	linkStart  = regexp.MustCompile(`^([xo<]?)(--|==|-\.)`)
	linkEnds   = map[string]*regexp.Regexp{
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
	if c.takeMatch(hiddenLink) != nil {
		if strings.HasPrefix(c.rest(), "|") {
			return flowchart.Edge{}, c.unsupported()
		}
		return flowchart.Edge{Line: flowchart.Hidden, Head: flowchart.HeadNone}, nil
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
