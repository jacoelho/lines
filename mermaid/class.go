package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
	"github.com/jacoelho/lines/internal/limit"
)

type classContent struct {
	isNamespace bool
	value       class.Class
	notes       []class.Note // in a namespace
}

type classReader struct {
	doc        document
	mode       namespaceMode
	direction  diagram.Direction
	nest       nest[classContent]
	namespaces map[string]boxIndex // apart from the classes, which can have the same IDs
	relations  []class.Relation
	notes      []class.Note // in no namespace
}

var classGrammar = grammar{read: readClasses, section: "class", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "dividerMargin", "textHeight", "defaultRenderer", "nodeSpacing", "rankSpacing",
	"hideEmptyMembersBox",
}, accepts: namespaceModes.accepts}

// namespaceMode says whether a namespace is drawn inside the one that its name starts with. Without it, each namespace that the
// text declares is drawn beside the others and shows its full name.
type namespaceMode int

const (
	nested namespaceMode = iota
	flat
)

var namespaceModes = choice[namespaceMode]{
	name: "config.class.hierarchicalNamespaces", values: map[string]namespaceMode{"true": nested, "false": flat}, otherwise: nested,
}

func readClasses(doc document) (diagram.Diagram, error) {
	r := classReader{
		doc: doc, mode: namespaceModes.lastOf(doc.settings), nest: newNest[classContent](doc, quotedID("`"), ""), namespaces: map[string]boxIndex{},
	}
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
		Classes: classes, Namespaces: namespaces, Relations: r.relations, Notes: r.notes,
	}, nil
}

func isWordRune(r rune) bool { return unicode.In(r, unicode.L, unicode.N, unicode.M) || r == '_' }

var refusedClassStatement = regexp.MustCompile(`^(click|link|callback)\s`)

func (r *classReader) statement(c *cursor) error {
	if c.done() {
		return nil
	}
	if self := r.nest.current(); self != topLevel && !r.nest.content(self).isNamespace {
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
	case c.takeWord("note"):
		return r.note(c)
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

func (r *classReader) findNamespace(id string) boxIndex {
	i, known := r.namespaces[id]
	if !known {
		i = r.nest.addUnregistered(id)
		r.nest.content(i).isNamespace = true
		r.namespaces[id] = i
	}
	return i
}

// maxNamespaceLevels bounds how many namespaces are inside each other, because each name holds those around it.
const maxNamespaceLevels = 100

func (r *classReader) openNamespace(c *cursor) error {
	start := *c
	id := takeDashed(c, func(r rune) bool { return isWordRune(r) || r == '.' })
	parts := strings.Split(id, ".")
	if slices.Contains(parts, "") {
		return start.unexpected()
	}
	self, prefix := r.nest.current(), ""
	if self != topLevel {
		prefix = r.nest.boxes[self].id + "."
	}
	name, end, around := prefix+id, len(prefix), strings.Count(prefix, ".")
	if r.mode == flat {
		self, parts, end, around = topLevel, []string{name}, 0, len(r.nest.open)
	}
	if err := limit.Check(diagram.Levels, around+len(parts), maxNamespaceLevels); err != nil {
		return err
	}
	for _, part := range parts {
		outer := self
		end += len(part)
		self = r.findNamespace(name[:end])
		r.nest.adopt(outer, self)
		if content := r.nest.content(self); content.value.Label == "" && part != name[:end] {
			content.value.Label = part
		}
		end += len(".")
	}
	content := r.nest.content(self)
	if c.take("[") {
		label, err := takeLabel(c, "]")
		if err != nil {
			return err
		}
		if label != "" {
			content.value.Label = label
		}
	}
	c.skipSpace()
	if !c.take("{") {
		return c.unexpected()
	}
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
	if strings.HasPrefix(c.rest(), "<<") {
		name, err := readAnnotation(c)
		if err != nil {
			return err
		}
		r.nest.content(i).value.Annotation = name
	}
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
	name, err := readAnnotation(c)
	if err != nil {
		return err
	}
	i, err := r.takeClass(c)
	if err != nil {
		return err
	}
	r.nest.content(i).value.Annotation = name
	return c.expectEnd()
}

func readAnnotation(c *cursor) (string, error) {
	start := *c
	c.take("<<")
	name, closed := c.takeUntil(">>")
	if !closed {
		return "", start.unexpected()
	}
	c.skipSpace()
	return strings.TrimSpace(name), nil
}

// note reads '"Text"' or 'for A "Text"' after note.
func (r *classReader) note(c *cursor) error {
	var n class.Note
	c.skipSpace()
	if c.takeWord("for") {
		i, err := r.takeClass(c)
		if err != nil {
			return err
		}
		n.Class = r.nest.boxes[i].id
		c.skipSpace()
	}
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return err
	}
	if !quoted {
		return c.unexpected()
	}
	n.Text = strings.ReplaceAll(text, `\n`, "\n")
	notes := &r.notes
	if self := r.nest.current(); self != topLevel {
		notes = &r.nest.content(self).notes
	}
	*notes = append(*notes, n)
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

	classLines = map[string]class.Line{"--": class.Solid, "..": class.Dotted}
	classEnds  = map[string]class.End{
		"": class.PlainEnd, "<": class.UsedEnd, ">": class.UsedEnd, "<|": class.ParentEnd, "|>": class.ParentEnd,
		"*": class.CompositeEnd, "o": class.AggregateEnd,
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
	fromEnd, fromKnown := classEnds[m[1]]
	toEnd, toKnown := classEnds[m[3]]
	if !fromKnown || !toKnown {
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
	r.relations = append(r.relations, class.Relation{
		From: r.nest.boxes[left].id, To: r.nest.boxes[right].id, Line: classLines[m[2]], FromEnd: fromEnd, ToEnd: toEnd,
		Label: text, FromMultiplicity: leftCount, ToMultiplicity: rightCount,
	})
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
		if !content.isNamespace {
			value := content.value
			value.ID, value.Style = id, r.nest.styleOf(i)
			written := cmp.Or(value.Label, id)
			if shown := typeArguments(written); shown != written {
				value.Label = shown
			}
			classes = append(classes, value)
			continue
		}
		n := class.Namespace{ID: id, Label: content.value.Label, Notes: content.notes}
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
