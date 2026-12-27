package mermaid

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/entity"
)

type entityReader struct {
	doc       document
	direction diagram.Direction
	nest      nest[entity.Entity]
	relations []entity.Relation
}

var entityGrammar = grammar{read: readEntities, section: "er", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "minEntityWidth", "minEntityHeight", "entityPadding", "wrappingWidth",
	"nodeSpacing", "rankSpacing", "stroke", "fill", "markdownAlwaysOn",
}, colors: []themeVariable{
	{"primaryColor", headerFill}, {"mainBkg", headerFill}, {"rowOdd", rowFill}, {"rowEven", nodeFill},
}}

func readEntities(doc document) (diagram.Diagram, error) {
	r := entityReader{doc: doc, nest: newNest[entity.Entity](doc, quotedID(`"`), "")}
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
	d := entity.Diagram{Title: doc.title, Accessible: r.doc.accessible, Direction: r.direction, Relations: r.relations}
	for i, b := range r.nest.boxes {
		e := b.content
		e.ID, e.Style = b.id, r.nest.styleOf(boxIndex(i))
		d.Entities = append(d.Entities, e)
	}
	return d, nil
}

func (r *entityReader) statement(c *cursor) error {
	if c.done() {
		return nil
	}
	if len(r.nest.open) > 0 {
		if c.rest() == "}" {
			r.nest.leave()
			return nil
		}
		a, err := readAttribute(c)
		if err != nil {
			return err
		}
		e := r.nest.content(r.nest.current())
		e.Attributes = append(e.Attributes, a)
		return nil
	}
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	if c.takeWord("direction") {
		direction, err := readDirection(c)
		r.direction = direction
		return err
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	return r.entityOrRelation(c)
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

var (
	entityLink = regexp.MustCompile(`^(\|o|\|\||\}o|\}\|)(--|\.\.|\.-|-\.)(o\||\|\||o\{|\|\{)`)

	leftCardinality = map[string]entity.Cardinality{
		"|o": entity.ZeroOrOne, "||": entity.ExactlyOne, "}o": entity.ZeroOrMore, "}|": entity.OneOrMore,
	}
	rightCardinality = map[string]entity.Cardinality{
		"o|": entity.ZeroOrOne, "||": entity.ExactlyOne, "o{": entity.ZeroOrMore, "|{": entity.OneOrMore,
	}
)

// entityOrRelation reads "A ||--o{ B : text", 'A["Label"] {' or "A".
func (r *entityReader) entityOrRelation(c *cursor) error {
	left, err := r.takeEntity(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	switch {
	case c.done():
		return nil
	case c.take("{"):
		if c.skipSpace(); c.take("}") {
			return c.expectEnd()
		}
		if !c.done() {
			return c.refuse()
		}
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
		FromCardinality: leftCardinality[m[1]], ToCardinality: rightCardinality[m[3]],
		Label: strings.Trim(text, `"`),
	}
	if m[2] != "--" {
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
	if c.take("[") {
		if r.nest.content(i).Label, err = takeLabel(c, "]"); err != nil {
			return 0, err
		}
	}
	return i, r.nest.takeClasses(c, i)
}
