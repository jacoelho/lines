package mermaid

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/entity"
)

// entityElement is what an ID names: an entity, or a subgraph once a statement opens one with that ID.
type entityElement struct {
	value      entity.Entity
	isSubgraph bool
	direction  diagram.Direction
}

type entityReader struct {
	doc          document
	direction    diagram.Direction
	nest         nest[entityElement]
	inAttributes bool
	relations    []entity.Relation
}

var entityGrammar = grammar{read: readEntities, section: "er", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "minEntityWidth", "minEntityHeight", "entityPadding", "wrappingWidth",
	"nodeSpacing", "rankSpacing", "stroke", "fill", "markdownAlwaysOn",
}, colors: []themeVariable{
	{"primaryColor", headerFill}, {"mainBkg", headerFill}, {"rowOdd", rowFill}, {"rowEven", nodeFill},
}}

func readEntities(doc document) (diagram.Diagram, error) {
	r := entityReader{doc: doc, nest: newNest[entityElement](doc, quotedID(`"`), "")}
	if err := doc.afterKind.expectEnd(); err != nil {
		return nil, err
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		if err := r.statement(line); err != nil {
			return nil, err
		}
	}
	if err := r.nest.expectClosed(0); err != nil {
		return nil, err
	}
	entities, containers := r.content(r.nest.inside(), topLevel)
	return entity.Diagram{
		Title: doc.title, Accessible: r.doc.accessible, Direction: r.direction,
		Entities: entities, Containers: containers, Relations: r.relations,
	}, nil
}

func (r *entityReader) content(inside map[boxIndex][]boxIndex, parent boxIndex) ([]entity.Entity, []entity.Container) {
	var entities []entity.Entity
	var containers []entity.Container
	for _, i := range inside[parent] {
		id, e, style := r.nest.boxes[i].id, r.nest.content(i), r.nest.styleOf(i)
		if !e.isSubgraph {
			e.value.ID, e.value.Style = id, style
			entities = append(entities, e.value)
			continue
		}
		c := entity.Container{ID: id, Label: e.value.Label, Direction: e.direction, Style: style}
		c.Entities, c.Containers = r.content(inside, i)
		containers = append(containers, c)
	}
	return entities, containers
}

func (r *entityReader) statement(c *cursor) error {
	if c.done() {
		return nil
	}
	if r.inAttributes {
		return r.attribute(c)
	}
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	if len(r.nest.open) > 0 && c.rest() == "end" {
		r.nest.leave()
		return nil
	}
	if c.takeWord("subgraph") {
		return r.openSubgraph(c)
	}
	if c.takeWord("direction") {
		direction, err := readDirection(c)
		if self := r.nest.current(); self != topLevel {
			r.nest.content(self).direction = direction
		} else {
			r.direction = direction
		}
		return err
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	return r.entityOrRelation(c)
}

// openSubgraph reads "id" or "id [title]" after subgraph.
func (r *entityReader) openSubgraph(c *cursor) error {
	start := *c
	self, err := r.nest.take(c)
	if err != nil {
		return err
	}
	e := r.nest.content(self)
	if e.isSubgraph || len(e.value.Attributes) > 0 {
		return start.unexpected()
	}
	e.isSubgraph = true
	if c.skipSpace(); c.take("[") {
		if e.value.Label, err = takeLabel(c, "]"); err != nil {
			return err
		}
	}
	r.nest.adopt(r.nest.current(), self)
	r.nest.enter(self, start)
	return c.expectEnd()
}

func (r *entityReader) attribute(c *cursor) error {
	if c.rest() == "}" {
		r.inAttributes = false
		r.nest.leave()
		return nil
	}
	a, err := readAttribute(c)
	if err != nil {
		return err
	}
	e := &r.nest.content(r.nest.current()).value
	e.Attributes = append(e.Attributes, a)
	return nil
}

var keys = map[string]entity.Key{"PK": entity.PrimaryKey, "FK": entity.ForeignKey, "UK": entity.UniqueKey}

// readAttribute reads 'type name PK, FK "comment"'.
func readAttribute(c *cursor) (entity.Attribute, error) {
	word := func(r rune) bool { return !unicode.IsSpace(r) && r != '"' && r != '{' && r != '}' }
	var a entity.Attribute
	a.Type = c.takeWhile(word)
	c.skipSpace()
	a.Name = c.takeWhile(word)
	if a.Type == "" || a.Name == "" {
		return a, c.unexpected()
	}
	c.skipSpace()
	for !c.done() && !strings.HasPrefix(c.rest(), `"`) {
		start := *c
		key, known := keys[c.takeWhile(unicode.IsLetter)]
		if !known {
			return a, start.unexpected()
		}
		a.Keys = append(a.Keys, key)
		c.skipSpace()
		if !c.take(",") {
			break
		}
		c.skipSpace()
	}
	comment, _, err := c.takeQuoted()
	if err != nil {
		return a, err
	}
	a.Comment = comment
	return a, c.expectEnd()
}

const cardinalityPattern = `(\|o|o\||\|\||\}o|o\{|\}\||\|\{|` +
	`one or (?:zero|more|many)\b|zero or (?:one|more|many)\b|only one\b|one\b|many\([01]\)|many\b|[01]\+|1\b)`

var entityLink = regexp.MustCompile(
	`(?i)^` + cardinalityPattern + `\s*(--|\.\.|\.-|-\.|to\b|optionally to\b)\s*` + cardinalityPattern)

var cardinalities = map[string]entity.Cardinality{
	"|o": entity.ZeroOrOne, "o|": entity.ZeroOrOne, "one or zero": entity.ZeroOrOne, "zero or one": entity.ZeroOrOne,
	"||": entity.ExactlyOne, "only one": entity.ExactlyOne, "one": entity.ExactlyOne, "1": entity.ExactlyOne,
	"}o": entity.ZeroOrMore, "o{": entity.ZeroOrMore, "zero or more": entity.ZeroOrMore, "zero or many": entity.ZeroOrMore,
	"many": entity.ZeroOrMore, "many(0)": entity.ZeroOrMore, "0+": entity.ZeroOrMore,
	"}|": entity.OneOrMore, "|{": entity.OneOrMore, "one or more": entity.OneOrMore, "one or many": entity.OneOrMore,
	"many(1)": entity.OneOrMore, "1+": entity.OneOrMore,
}

// entityOrRelation reads "A ||--o{ B : text", "A one to zero or more B : text", 'A["Label"] {' or "A".
func (r *entityReader) entityOrRelation(c *cursor) error {
	left, err := r.takeEntity(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	switch {
	case c.done():
		return nil
	case strings.HasPrefix(c.rest(), "{") && r.nest.content(left).isSubgraph:
		return c.unexpected()
	case c.take("{"):
		if c.skipSpace(); c.take("}") {
			return c.expectEnd()
		}
		if !c.done() {
			return c.refuse()
		}
		r.inAttributes = true
		r.nest.enter(left, *c)
		return nil
	}
	m := c.takeMatch(entityLink)
	if m == nil {
		return c.unexpected()
	}
	c.skipSpace()
	right, err := r.takeEntity(c)
	if err != nil {
		return err
	}
	text, err := takeText(c)
	if err != nil {
		return err
	}
	relation := entity.Relation{
		From: r.nest.boxes[left].id, To: r.nest.boxes[right].id,
		FromCardinality: cardinalities[strings.ToLower(m[1])], ToCardinality: cardinalities[strings.ToLower(m[3])],
		Label: strings.Trim(text, `"`),
	}
	if line := strings.ToLower(m[2]); line != "--" && line != "to" {
		relation.Kind = entity.NonIdentifying
	}
	r.relations = append(r.relations, relation)
	return r.doc.edges.add()
}

func (r *entityReader) takeEntity(c *cursor) (boxIndex, error) {
	i, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	r.nest.mention(i)
	if c.take("[") {
		if r.nest.content(i).value.Label, err = takeLabel(c, "]"); err != nil {
			return 0, err
		}
	}
	return i, r.nest.takeClasses(c, i)
}
