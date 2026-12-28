package mermaid

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

var agentflowGrammar = grammar{read: readAgentflow, section: "agentflow", looks: []string{
	"titleTopMargin", "diagramPadding", "nodeSpacing", "rankSpacing", "wrappingWidth", "minNodeWidth",
}, colors: []themeVariable{{"flowContainerStroke", containerStroke}}}

// agentflowRoles are the names of shapes that say what a node does. Other names are those of a flowchart.
var agentflowRoles = map[string]flowchart.Shape{
	"task": flowchart.Rounded, "tool": flowchart.Subroutine, "input": flowchart.Parallelogram, "decision": flowchart.Diamond,
	"refdoc": flowchart.LinedDocument, "action": flowchart.Hexagon,
}

var agentflowSeries = map[flowchart.Shape]int{
	flowchart.Rounded: 1, flowchart.Subroutine: 7, flowchart.Parallelogram: 2,
	flowchart.Diamond: 3, flowchart.LinedDocument: 4, flowchart.Hexagon: 5,
}

// agentflowLinks are the edges for a sequence, a reference and a failure.
var agentflowLinks = []flowchart.Edge{
	{Line: flowchart.Solid, Head: flowchart.HeadArrow},
	{Line: flowchart.Dotted, Head: flowchart.HeadNone},
	{Line: flowchart.Solid, Head: flowchart.HeadCross},
}

// agentflowReader reads agents, their tools and the flows around them into a flowchart.
type agentflowReader struct {
	flowchartReader
	facts map[boxIndex]agentflowFacts
}

// agentflowFacts is what a text says of an ID beyond the element of a flowchart.
type agentflowFacts struct {
	title     string // of a flow, which a node with the same ID does not change
	shaped    bool   // the shape is given, so the node is not a task
	connector bool
	global    bool // stays out of the flows that name it
	collapsed bool
}

// agentflowText is where %% is text: between quotes, and in metadata up to its first brace outside of quotes.
var agentflowText = regexp.MustCompile(`^(?:@\{(?:"[^"]*"|[^"}])*\}|"[^"]*"|[^"%]|%[^%])*`)

func readAgentflow(doc document) (diagram.Diagram, error) {
	r := agentflowReader{flowchartReader: newFlowchartReader(doc), facts: map[boxIndex]agentflowFacts{}}
	if err := r.read(agentflowText, r.statement); err != nil {
		return nil, err
	}
	r.settle()
	r.collapse()
	d := r.diagram()
	colourAgents(d.Nodes, d.Containers)
	return d, nil
}

func colourAgents(nodes []flowchart.Node, containers []flowchart.Container) {
	for i := range nodes {
		n := &nodes[i]
		if n.Style.Fill == (diagram.Color{}) && n.Style.Stroke == (diagram.Color{}) {
			n.Style.Series = agentflowSeries[n.Shape]
			n.Style.Tint = n.Style.Series != 0
		}
	}
	for _, c := range containers {
		colourAgents(c.Nodes, c.Containers)
	}
}

func (r *agentflowReader) statement(c *cursor) error {
	inGlobal := len(r.nest.open) > 0 && r.nest.current() == topLevel
	start := *c
	switch {
	case c.takeWord("flow"):
		if inGlobal {
			return start.unexpected()
		}
		return r.openFlow(c)
	case c.takeWord("global"):
		if inGlobal || !c.done() {
			return cmp.Or(c.expectEnd(), error(start.unexpected()))
		}
		r.nest.enter(topLevel, start)
		return nil
	case c.takeWord("connector"):
		return r.connector(c)
	case c.takeWord("subgraph"), inGlobal && c.takeWord("direction"):
		return start.unexpected()
	}
	if found, err := r.commonStatement(c); found {
		return err
	}
	if id := r.takeKnownEdge(c); id != "" {
		if !c.take("@") {
			return r.aboutEdge(c, id)
		}
		if _, err := readFields(c, allValues); err != nil {
			return err
		}
		return c.expectEnd()
	}
	return r.chain(c, r.node, takeAgentflowLink)
}

// openFlow reads "id", "id [title]" or "id [title]@{ key: value }" after flow.
func (r *agentflowReader) openFlow(c *cursor) error {
	start := *c
	self, err := r.nest.take(c)
	if err != nil {
		return err
	}
	title := ""
	if c.skipSpace(); c.take("[") {
		if title, err = takeLabel(c, "]"); err != nil {
			return err
		}
	}
	r.nest.content(self).role = subgraphElement
	if facts := r.facts[self]; title != "" {
		facts.title = title
		r.facts[self] = facts
	}
	r.nest.adopt(r.nest.current(), self)
	if err := r.about(c, self); err != nil {
		return err
	}
	r.nest.enter(self, start)
	return c.expectEnd()
}

// connector reads a node after connector.
func (r *agentflowReader) connector(c *cursor) error {
	self, err := r.node(c)
	if err != nil {
		return err
	}
	facts := r.facts[self]
	facts.connector = true
	r.facts[self] = facts
	return c.expectEnd()
}

func (r *agentflowReader) node(c *cursor) (boxIndex, error) {
	start := *c
	self, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	r.nest.mention(self)
	text, shape, found, err := takeShape(c)
	if err != nil {
		return 0, err
	}
	facts, e := r.facts[self], r.nest.content(self)
	if found {
		e.label = text
		if shape != flowchart.Rectangle {
			e.shape, facts.shaped = shape, true
		}
	}
	facts.global = facts.global || len(r.nest.open) > 0 && r.nest.current() == topLevel
	r.facts[self] = facts
	if err := r.about(c, self); err != nil {
		return 0, err
	}
	r.dropSymbolLabel(e, start.at)
	return self, nil
}

// about reads the metadata and the classes after an ID.
func (r *agentflowReader) about(c *cursor, self boxIndex) error {
	if strings.HasPrefix(c.rest(), "@{") {
		c.take("@")
		fields, err := readFields(c, allValues)
		if err != nil {
			return err
		}
		for _, f := range fields {
			if err := r.metadata(self, f); err != nil {
				return err
			}
		}
	}
	return r.nest.takeClasses(c, self)
}

// metadata uses the keys that change the drawing. All others describe how the agent runs, and have no effect.
func (r *agentflowReader) metadata(self boxIndex, f setting) error {
	facts, e := r.facts[self], r.nest.content(self)
	refused := r.doc.src.fail(Unsupported, f.at, f.name()+": "+f.value)
	switch f.name() {
	case "shape":
		if e.role == subgraphElement {
			r.doc.ignored.add(refused)
			return nil
		}
		shape, known := agentflowRoles[f.value]
		if !known {
			shape, known = shapeNames[f.value]
		}
		if !known {
			return refused
		}
		e.shape, facts.shaped = shape, true
	case "label":
		if f.unread || strings.HasPrefix(f.value, "`") {
			return refused
		}
		if e.role == subgraphElement {
			facts.title = label(f.value)
		} else {
			e.label = label(f.value)
		}
	case "labelType":
		if f.value == "markdown" {
			return refused
		}
	case "view":
		if f.value != "collapsed" {
			return refused
		}
		facts.collapsed = true
	}
	r.facts[self] = facts
	return nil
}

func takeAgentflowLink(c *cursor) (flowchart.Edge, error) {
	start := *c
	link, err := readLink(c)
	if err != nil {
		return link, err
	}
	kind := link
	kind.Label = ""
	if !slices.Contains(agentflowLinks, kind) {
		return link, start.unexpected()
	}
	return link, nil
}

// settle gives the boxes the label, the shape and the place that depend on the whole text.
func (r *agentflowReader) settle() {
	for i := range r.nest.boxes {
		b, facts := &r.nest.boxes[i], r.facts[boxIndex(i)]
		if facts.global {
			b.parent = topLevel
		}
		switch {
		case b.content.role == subgraphElement:
			b.content.label = facts.title
		case facts.connector:
			b.content.label, b.content.shape = "«connector»\n"+cmp.Or(b.content.label, b.id), flowchart.Rectangle
		case !facts.shaped:
			b.content.shape = flowchart.Rounded
		}
	}
}

// collapse makes a node of each collapsed flow that is in no other one. The edges that cross its border end at it, and
// those inside it are not drawn.
func (r *agentflowReader) collapse() {
	shown := make([]boxIndex, len(r.nest.boxes))
	steps := map[boxIndex]int{}
	for i := range r.nest.boxes {
		shown[i] = boxIndex(i)
		for at := boxIndex(i); at != topLevel; at = r.nest.boxes[at].parent {
			if r.nest.content(at).role == subgraphElement && r.facts[at].collapsed {
				shown[i] = at
			}
		}
		if r.nest.boxes[i].content.role == nodeElement {
			steps[shown[i]]++
		}
	}
	r.collapseEdges(shown)
	for i := range r.nest.boxes {
		b := &r.nest.boxes[i]
		if b.content.role != subgraphElement || !r.facts[boxIndex(i)].collapsed || shown[i] != boxIndex(i) {
			continue
		}
		noun := "steps"
		if steps[boxIndex(i)] == 1 {
			noun = "step"
		}
		b.content.role, b.content.shape = nodeElement, flowchart.StackedRectangle
		b.content.label = fmt.Sprintf("%s\n%d %s", cmp.Or(b.content.label, b.id), steps[boxIndex(i)], noun)
	}
}

func (r *agentflowReader) collapseEdges(shown []boxIndex) {
	r.edges = slices.DeleteFunc(r.edges, func(e flowchart.Edge) bool {
		from, to := r.nest.byID[e.From], r.nest.byID[e.To]
		return shown[from] == shown[to] && (shown[from] != from || shown[to] != to)
	})
	for i := range r.edges {
		e := &r.edges[i]
		e.From, e.To = r.nest.boxes[shown[r.nest.byID[e.From]]].id, r.nest.boxes[shown[r.nest.byID[e.To]]].id
	}
}
