package mermaid

import (
	"cmp"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
)

type classRole int

const (
	unknownRole classRole = iota // the box is new
	plainClass
	namespace
)

type classContent struct {
	role  classRole
	value class.Class
}

type classReader struct {
	doc       document
	direction diagram.Direction
	nest      nest[classContent]
	relations []class.Relation
}

var classGrammar = grammar{read: readClasses, section: "class", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "dividerMargin", "textHeight", "defaultRenderer", "nodeSpacing", "rankSpacing",
	"hideEmptyMembersBox",
}}

func readClasses(doc document) (diagram.Diagram, error) {
	r := classReader{doc: doc, nest: newNest[classContent](quotedID("`"), "")}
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
	classes, namespaces := r.content(r.nest.inside(), topLevel)
	return class.Diagram{
		Title: doc.title, Accessible: r.doc.accessible, Direction: r.direction,
		Classes: classes, Namespaces: namespaces, Relations: r.relations,
	}, nil
}

func isWordRune(r rune) bool { return unicode.In(r, unicode.L, unicode.N, unicode.M) || r == '_' }

var refusedClassStatement = regexp.MustCompile(`^(note|click|link|callback)\s`)

func (r *classReader) statement(c *cursor) error {
	if c.done() {
		return nil
	}
	if self := r.nest.current(); self != topLevel && r.nest.content(self).role == plainClass {
		if c.rest() == "}" {
			r.nest.leave()
			return nil
		}
		r.addMember(self, c.rest())
		return nil
	}
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	switch {
	case refusedClassStatement.MatchString(c.rest()):
		return c.refuse()
	case c.rest() == "}" && len(r.nest.open) > 0:
		r.nest.leave()
		return nil
	case c.takeWord("direction"):
		if len(r.nest.open) > 0 {
			return c.refuse()
		}
		direction, err := readDirection(c)
		r.direction = direction
		return err
	case c.takeWord("namespace"):
		return r.openNamespace(c)
	case c.takeWord("class"):
		return r.declare(c)
	case c.takeWord("classDef"):
		return r.nest.classes.define(c)
	case c.takeWord("style"):
		return r.nest.restyle(c)
	case c.takeWord("cssClass"):
		return r.assignClasses(c)
	case strings.HasPrefix(c.rest(), "<<"):
		return r.annotate(c)
	}
	return r.relationOrMember(c)
}

// assign gives a box its role, which it keeps: an ID is that of a class or of a namespace.
func (r *classReader) assign(c *cursor, i boxIndex, role classRole) error {
	content := r.nest.content(i)
	if content.role != unknownRole && content.role != role {
		return c.refuse()
	}
	content.role = role
	return nil
}

func (r *classReader) openNamespace(c *cursor) error {
	id := takeDashed(c, func(r rune) bool { return isWordRune(r) || r == '.' })
	c.skipSpace()
	if id == "" || !c.take("{") {
		return c.unexpected()
	}
	self := r.nest.find(id)
	if err := r.assign(c, self, namespace); err != nil {
		return err
	}
	r.nest.adopt(r.nest.current(), self)
	if c.skipSpace(); c.take("}") {
		return c.expectEnd()
	}
	r.nest.enter(self, *c)
	return c.expectEnd()
}

func (r *classReader) declare(c *cursor) error {
	i, err := r.takeClass(c)
	if err != nil {
		return err
	}
	r.nest.adopt(r.nest.current(), i)
	if c.take("[") {
		if r.nest.content(i).value.Label, err = takeLabel(c, "]"); err != nil {
			return err
		}
	}
	if err := r.nest.takeClasses(c, i); err != nil {
		return err
	}
	c.skipSpace()
	if !c.take("{") {
		return c.expectEnd()
	}
	c.skipSpace()
	if member, closed := strings.CutSuffix(c.rest(), "}"); closed {
		if member = strings.TrimSpace(member); member != "" {
			r.addMember(i, member)
		}
		return nil
	}
	r.nest.enter(i, *c)
	return c.expectEnd()
}

var typeParameters = regexp.MustCompile(`^~[^~<>|*".{}\-]*(~[^~<>|*".{}\-]+~)*[^~<>|*".{}\-]*~`)

// takeClass reads an ID with type parameters, which are part of the label and not of the ID.
func (r *classReader) takeClass(c *cursor) (boxIndex, error) {
	i, err := r.nest.take(c)
	if err != nil {
		return 0, err
	}
	if err := r.assign(c, i, plainClass); err != nil {
		return 0, err
	}
	if m := c.takeMatch(typeParameters); m != nil {
		if value := &r.nest.content(i).value; value.Label == "" {
			value.Label = r.nest.boxes[i].id + m[0]
		}
	}
	return i, nil
}

func (r *classReader) assignClasses(c *cursor) error {
	open := c.at
	if _, quoted, err := c.takeQuoted(); err != nil || !quoted {
		if err == nil {
			err = c.unexpected()
		}
		return err
	}
	list := newCursor(c.src, open+1, c.at-1)
	members, err := r.nest.takeList(&list, "cssClass")
	if err != nil {
		return err
	}
	if err := list.expectEnd(); err != nil {
		return err
	}
	c.skipSpace()
	if err := r.nest.addClasses(c, members...); err != nil {
		return err
	}
	return c.expectEnd()
}

func (r *classReader) annotate(c *cursor) error {
	start := *c
	c.take("<<")
	name, closed := c.takeUntil(">>")
	if !closed {
		return start.unexpected()
	}
	c.skipSpace()
	i, err := r.takeClass(c)
	if err != nil {
		return err
	}
	r.nest.content(i).value.Annotation = strings.TrimSpace(name)
	return c.expectEnd()
}

func (r *classReader) addMember(i boxIndex, written string) {
	value := &r.nest.content(i).value
	if name, found := strings.CutPrefix(written, "<<"); found && strings.HasSuffix(name, ">>") {
		value.Annotation = strings.TrimSpace(strings.TrimSuffix(name, ">>"))
		return
	}
	if text := typeArguments(label(written)); strings.Contains(text, ")") {
		value.Methods = append(value.Methods, text)
	} else {
		value.Attributes = append(value.Attributes, text)
	}
}

var (
	classLink = regexp.MustCompile(`^(<\||\*|o|<|\(\))?(--|\.\.)(\|>|\*|o|>|\(\))?`)

	kindByLineAndSign = map[string]class.Kind{
		"--|": class.Inheritance, "..|": class.Realisation,
		"--*": class.Composition, "--o": class.Aggregation,
		"-->": class.Association, "..>": class.Dependency,
		"--": class.Link, "..": class.DottedLink,
	}
)

func (r *classReader) relationOrMember(c *cursor) error {
	left, err := r.takeClass(c)
	if err != nil {
		return err
	}
	if err := r.nest.takeClasses(c, left); err != nil {
		return err
	}
	c.skipSpace()
	if c.done() {
		return nil
	}
	if c.take(":") {
		c.skipSpace()
		r.addMember(left, c.rest())
		return nil
	}
	leftCount, _, err := c.takeQuoted()
	if err != nil {
		return err
	}
	c.skipSpace()
	m := c.takeMatch(classLink)
	if m == nil {
		return c.unexpected()
	}
	signs := [2]string{strings.TrimPrefix(m[1], "<"), strings.TrimSuffix(m[3], ">")}
	if m[1] == "<" {
		signs[0] = ">"
	}
	if m[3] == ">" {
		signs[1] = ">"
	}
	kind, known := kindByLineAndSign[m[2]+signs[0]+signs[1]]
	if !known {
		return c.refuse()
	}
	c.skipSpace()
	rightCount, _, err := c.takeQuoted()
	if err != nil {
		return err
	}
	c.skipSpace()
	right, err := r.takeClass(c)
	if err != nil {
		return err
	}
	if err := r.nest.takeClasses(c, right); err != nil {
		return err
	}
	text, err := takeText(c)
	if err != nil {
		return err
	}
	relation := class.Relation{
		From: r.nest.boxes[left].id, To: r.nest.boxes[right].id, Kind: kind, Label: text,
		FromMultiplicity: leftCount, ToMultiplicity: rightCount,
	}
	if signs[0] != "" {
		relation.From, relation.To = relation.To, relation.From
		relation.FromMultiplicity, relation.ToMultiplicity = rightCount, leftCount
	}
	r.relations = append(r.relations, relation)
	return r.doc.edges.add()
}

// takeText reads the text after a colon that ends a statement, when there is one.
func takeText(c *cursor) (string, error) {
	c.skipSpace()
	if !c.take(":") {
		return "", c.expectEnd()
	}
	c.skipSpace()
	text := label(c.rest())
	c.at = c.end
	return text, nil
}

func (r *classReader) content(inside map[boxIndex][]boxIndex, parent boxIndex) ([]class.Class, []class.Namespace) {
	var classes []class.Class
	var namespaces []class.Namespace
	for _, i := range inside[parent] {
		id, content := r.nest.boxes[i].id, r.nest.content(i)
		if content.role != namespace {
			value := content.value
			value.ID, value.Style = id, r.nest.styleOf(i)
			written := cmp.Or(value.Label, id)
			if shown := typeArguments(written); shown != written {
				value.Label = shown
			}
			classes = append(classes, value)
			continue
		}
		n := class.Namespace{ID: id}
		n.Classes, n.Namespaces = r.content(inside, i)
		namespaces = append(namespaces, n)
	}
	return classes, namespaces
}

// typeArguments turns the tildes around type arguments into angle brackets, so "List~int~" becomes "List<int>".
// A tilde between two parts of names opens, and any other one closes. Text whose tildes make no pairs stays as
// it is, such as "~Order()".
func typeArguments(text string) string {
	inName := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	var out strings.Builder
	depth := 0
	before := ' '
	for i, r := range text {
		if r != '~' {
			out.WriteRune(r)
			before = r
			continue
		}
		after, _ := utf8.DecodeRuneInString(text[i+1:])
		switch {
		case inName(before) && inName(after):
			out.WriteByte('<')
			depth++
		case depth > 0:
			out.WriteByte('>')
			depth--
		default:
			return text
		}
		before = r
	}
	if depth != 0 {
		return text
	}
	return out.String()
}
