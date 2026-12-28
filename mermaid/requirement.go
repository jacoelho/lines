package mermaid

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/requirement"
)

// requirementBox is what a name stands for: an element, or otherwise a requirement.
type requirementBox struct {
	isElement   bool
	requirement requirement.Requirement
	element     requirement.Element
}

type requirementReader struct {
	doc       document
	direction diagram.Direction
	nest      nest[requirementBox]
	relations []requirement.Relation
	ends      []relationEnd
}

// relationEnd is a name in a relation, which can stand before the box with that name.
type relationEnd struct {
	id   string
	from cursor
}

var requirementGrammar = grammar{read: readRequirements, section: "requirement", looks: []string{
	"rect_fill", "text_color", "rect_border_size", "rect_border_color", "rect_min_width", "rect_min_height",
	"rect_padding", "line_height", "markdownAlwaysOn",
}, colors: []themeVariable{
	{"requirementBackground", nodeFill}, {"requirementBorderColor", nodeStroke}, {"requirementTextColor", nodeText},
	{"relationColor", line},
}}

var (
	requirementOpening = regexp.MustCompile(
		`(?i)^(requirement|functionalRequirement|interfaceRequirement|performanceRequirement|physicalRequirement|` +
			`designConstraint|element)\b\s*`)
	requirementField     = regexp.MustCompile(`(?i)^(id|text|risk|verifyMethod|type|docRef)\s*:\s*`)
	requirementDirection = regexp.MustCompile(`(?i)^direction\s+(TB|BT|LR|RL)\b`)
	requirementText      = regexp.MustCompile(`^[\pL\pN_][^:,{<>=\n-]*`)
)

var requirementKinds = map[string]requirement.Kind{
	"requirement": requirement.General, "functionalrequirement": requirement.Functional,
	"interfacerequirement": requirement.Interface, "performancerequirement": requirement.Performance,
	"physicalrequirement": requirement.Physical, "designconstraint": requirement.DesignConstraint,
}

var requirementRisks = map[string]requirement.Risk{
	"low": requirement.Low, "medium": requirement.Medium, "high": requirement.High,
}

var requirementMethods = map[string]requirement.Method{
	"analysis": requirement.Analysis, "demonstration": requirement.Demonstration, "inspection": requirement.Inspection,
	"test": requirement.Test,
}

var requirementRelations = map[string]requirement.RelationKind{
	"contains": requirement.Contains, "copies": requirement.Copies, "derives": requirement.Derives,
	"satisfies": requirement.Satisfies, "verifies": requirement.Verifies, "refines": requirement.Refines,
	"traces": requirement.Traces,
}

func readRequirements(doc document) (diagram.Diagram, error) {
	r := requirementReader{doc: doc, nest: newNest[requirementBox](doc, quotedID(`"`), "")}
	if err := expectRemark(&doc.afterKind); err != nil {
		return nil, err
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		if line.done() || line.atRemark() {
			continue
		}
		var err error
		if len(r.nest.open) > 0 {
			err = r.field(line)
		} else {
			err = r.statement(line)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := r.nest.expectClosed(0); err != nil {
		return nil, err
	}
	for _, end := range r.ends {
		if _, known := r.nest.byID[end.id]; !known {
			return nil, end.from.unexpected()
		}
	}
	return r.diagram(), nil
}

func (r *requirementReader) diagram() requirement.Diagram {
	d := requirement.Diagram{
		Title: r.doc.title, Accessible: r.doc.accessible, Direction: r.direction, Relations: r.relations,
	}
	for i, b := range r.nest.boxes {
		style := r.nest.styleOf(boxIndex(i))
		if b.content.isElement {
			e := b.content.element
			e.ID, e.Style = b.id, style
			d.Elements = append(d.Elements, e)
			continue
		}
		q := b.content.requirement
		q.ID, q.Style = b.id, style
		d.Requirements = append(d.Requirements, q)
	}
	return d
}

func (r *requirementReader) statement(c *cursor) error {
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	if m := c.takeMatch(requirementDirection); m != nil {
		r.direction = directions[strings.ToUpper(m[1])]
		return expectRemark(c)
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	if m := c.takeMatch(requirementOpening); m != nil {
		return r.openBox(c, strings.ToLower(m[1]))
	}
	return r.relationOrClasses(c)
}

// openBox reads "name {" or "name:::class {" after the kind of the box.
func (r *requirementReader) openBox(c *cursor, kind string) error {
	start := *c
	id, shown, err := r.takeName(c)
	if err != nil {
		return err
	}
	if _, taken := r.nest.byID[id]; taken {
		return start.unexpected()
	}
	self := r.nest.find(id)
	b := r.nest.content(self)
	b.isElement = kind == "element"
	b.requirement.Kind = requirementKinds[kind]
	if shown != id {
		b.requirement.Label, b.element.Label = shown, shown
	}
	c.skipSpace()
	if err := r.nest.takeClasses(c, self); err != nil {
		return err
	}
	c.skipSpace()
	if !c.take("{") {
		return c.unexpected()
	}
	r.nest.enter(self, *c)
	return expectRemark(c)
}

// field reads a line inside a box. Of two fields with one name the first counts.
func (r *requirementReader) field(c *cursor) error {
	if c.take("}") {
		r.nest.leave()
		return expectRemark(c)
	}
	start := *c
	m := c.takeMatch(requirementField)
	if m == nil {
		return c.unexpected()
	}
	value := *c
	_, shown, err := r.takeText(c)
	if err != nil {
		return err
	}
	b := r.nest.content(r.nest.current())
	var target *string
	switch name := strings.ToLower(m[1]); {
	case b.isElement && name == "type":
		target = &b.element.Type
	case b.isElement && name == "docref":
		target = &b.element.Reference
	case b.isElement:
		return start.unexpected()
	case name == "id":
		target = &b.requirement.Number
	case name == "text":
		target = &b.requirement.Text
	case name == "risk":
		return firstNamed(&b.requirement.Risk, requirementRisks, value)
	case name == "verifymethod":
		return firstNamed(&b.requirement.Method, requirementMethods, value)
	default:
		return start.unexpected()
	}
	if *target == "" {
		*target = shown
	}
	return expectRemark(c)
}

// firstNamed sets a target without a value to what a word stands for.
func firstNamed[T ~int](target *T, names map[string]T, c cursor) error {
	start := c
	value, known := names[strings.ToLower(c.takeWhile(unicode.IsLetter))]
	if !known {
		return start.unexpected()
	}
	if *target == 0 {
		*target = value
	}
	return expectRemark(&c)
}

// relationOrClasses reads "a - satisfies -> b", "b <- satisfies - a" or "a:::class".
func (r *requirementReader) relationOrClasses(c *cursor) error {
	left, err := r.takeEnd(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	if c.take(":::") {
		if err := r.nest.addClasses(c, left.id); err != nil {
			return err
		}
		return expectRemark(c)
	}
	backwards := c.take("<-")
	if !backwards && !c.take("-") {
		if c.done() {
			return left.from.unexpected()
		}
		return c.unexpected()
	}
	c.skipSpace()
	word := *c
	kind, known := requirementRelations[strings.ToLower(c.takeWhile(unicode.IsLetter))]
	if !known {
		return word.unexpected()
	}
	c.skipSpace()
	closing := "->"
	if backwards {
		closing = "-"
	}
	if !c.take(closing) {
		return c.unexpected()
	}
	c.skipSpace()
	right, err := r.takeEnd(c)
	if err != nil {
		return err
	}
	r.ends = append(r.ends, left, right)
	relation := requirement.Relation{From: left.id, To: right.id, Kind: kind}
	if backwards {
		relation.From, relation.To = right.id, left.id
	}
	r.relations = append(r.relations, relation)
	if err := r.doc.edges.add(); err != nil {
		return err
	}
	return expectRemark(c)
}

func (r *requirementReader) takeEnd(c *cursor) (relationEnd, error) {
	from := *c
	id, _, err := r.takeName(c)
	return relationEnd{id, from}, err
}

func (r *requirementReader) takeName(c *cursor) (id, shown string, err error) {
	start := *c
	id, shown, err = r.takeText(c)
	if err == nil && id == "" {
		err = start.unexpected()
	}
	return id, shown, err
}

// takeText takes a text without quotes, or one between quotes that can go on over several lines. The text to show
// has no Markdown signs around bold and italic words, which only a text between quotes can have.
func (r *requirementReader) takeText(c *cursor) (written, shown string, err error) {
	if !strings.HasPrefix(c.rest(), `"`) {
		m := c.takeMatch(requirementText)
		if m == nil {
			return "", "", c.unexpected()
		}
		written = label(m[0])
		return written, written, nil
	}
	start := *c
	for last := c.rest()[1:]; !strings.Contains(last, `"`); {
		before := c.end
		if !r.doc.joinNext(c) {
			return "", "", start.unexpected()
		}
		last = string(c.src[before:c.end])
	}
	text, _, err := c.takeQuoted()
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	written = strings.Join(lines, "\n")
	return written, withoutEmphasis(written), nil
}

func expectRemark(c *cursor) error {
	c.skipSpace()
	if c.atRemark() {
		return nil
	}
	return c.expectEnd()
}
