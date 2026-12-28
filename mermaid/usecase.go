package mermaid

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/usecase"
	"github.com/jacoelho/lines/internal/limit"
)

var useCaseGrammar = grammar{read: readUseCases, section: "usecase", looks: []string{
	"actorFontSize", "actorFontFamily", "actorFontWeight", "usecaseFontSize", "usecaseFontFamily", "usecaseFontWeight",
	"nodeSpacing", "rankSpacing", "diagramPadding", "colorScheme",
}, colors: []themeVariable{
	{"usecaseBkg", nodeFill}, {"usecaseBorder", nodeStroke},
	{"usecaseBoundaryBkg", containerFill}, {"usecaseBoundaryBorder", containerStroke},
}}

type useCaseRole int

const (
	atRelation useCaseRole = iota // at an end of a relation only, which makes it a use case
	actorRole
	caseRole
	boundaryRole
	tableRole
)

// useCaseElement is what the statements say of an ID.
type useCaseElement struct {
	role       useCaseRole
	at         cursor
	label      string
	generated  bool   // the ID is made from the label
	bracket    string // the opening one around the label, empty for none
	stereotype string
	business   bool
	look, icon string // of an actor
	isPackage  bool
	rows       []usecase.Row
}

// writtenElement is an element as one statement writes it.
type writtenElement struct {
	id      string
	element useCaseElement
	fields  []setting
	says    bool // more than the name
}

type useCaseRelation struct {
	value usecase.Relation
	at    cursor
}

type useCaseNote struct {
	value usecase.Note
	at    cursor
}

// useCaseFields are those of an element or a relation that another statement declares.
type useCaseFields struct {
	of     string
	fields []setting
	at     cursor
}

type useCaseReader struct {
	doc       document
	direction diagram.Direction
	nest      nest[useCaseElement]
	relations []useCaseRelation
	notes     []useCaseNote
	about     []useCaseFields
	styles    []cursor
}

func readUseCases(doc document) (diagram.Diagram, error) {
	r := useCaseReader{doc: doc, direction: diagram.Right, nest: newNest[useCaseElement](doc, nil, "")}
	r.nest.edges = map[string]bool{}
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
	if err := cmp.Or(r.complete(), r.check(), r.count()); err != nil {
		return nil, err
	}
	return r.diagram(), nil
}

var (
	useCaseStyle = regexp.MustCompile(`^(?:classDef|class|style)\s`)
	useCaseTable = regexp.MustCompile(`^json[ \t]+(\w+)[ \t]*@[ \t]*`)
	plantUMLWord = regexp.MustCompile(`^(?i:allowmixing|newpage|package|rectangle|skinparam)\b`)
)

func (r *useCaseReader) statement(c *cursor) error {
	if c.done() {
		return nil
	}
	if self := r.nest.current(); self != topLevel {
		if c.rest() == "end" {
			r.nest.leave()
			return nil
		}
		if c.takeWord("actor") {
			return r.actors(c, false)
		}
		written, err := r.takeElement(c, caseRole)
		if err != nil {
			return err
		}
		if err := r.declare(written); err != nil {
			return err
		}
		return c.expectEnd()
	}
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	switch {
	case useCaseStyle.MatchString(c.rest()):
		r.styles = append(r.styles, *c)
		return nil
	case c.takeWord("direction"):
		direction, err := readDirection(c)
		r.direction = direction
		return err
	case c.takeWord("actor"):
		return r.actors(c, true)
	case c.takeWord("systemBoundary"):
		return r.boundary(c)
	case c.takeWord("note"):
		return r.note(c)
	case plantUMLWord.MatchString(c.rest()):
		return c.unexpected()
	}
	if m := c.takeMatch(useCaseTable); m != nil {
		return r.table(c, m[1])
	}
	return r.caseOrRelation(c)
}

// actors reads "A, B" or "A --> B" after actor.
func (r *useCaseReader) actors(c *cursor, related bool) error {
	for ; ; related = false {
		actor, err := r.takeElement(c, actorRole)
		if err != nil {
			return err
		}
		if err := r.declare(actor); err != nil {
			return err
		}
		c.skipSpace()
		switch {
		case c.take(","):
			c.skipSpace()
		case related && !c.done():
			return r.relation(c, actor.id)
		default:
			return c.expectEnd()
		}
	}
}

// caseOrRelation reads "A", "A --> B", or "A@{ ... }" about an element that another statement declares.
func (r *useCaseReader) caseOrRelation(c *cursor) error {
	start := *c
	id, _, _, err := r.takeName(c)
	if err != nil {
		return err
	}
	if c.skipSpace(); strings.HasPrefix(c.rest(), "@{") {
		fields, err := r.takeFields(c)
		r.about = append(r.about, useCaseFields{of: id, fields: fields, at: start})
		return cmp.Or(err, c.expectEnd())
	}
	c.at = start.at
	written, err := r.takeElement(c, caseRole)
	if err != nil {
		return err
	}
	c.skipSpace()
	if c.done() {
		return r.declare(written)
	}
	if err := r.mention(written); err != nil {
		return err
	}
	return r.relation(c, written.id)
}

// relation reads "--> B" after the ID of its start.
func (r *useCaseReader) relation(c *cursor, from string) error {
	start := *c
	var id string
	if m := c.takeMatch(relationName); m != nil {
		id = m[1]
		if _, taken := r.nest.byID[id]; taken || r.nest.edges[id] {
			return start.unexpected()
		}
		r.nest.edges[id] = true
	}
	value, err := r.takeArrow(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	to, err := r.takeElement(c, caseRole)
	if err != nil {
		return err
	}
	if err := cmp.Or(c.expectEnd(), r.mention(to), r.doc.edges.add()); err != nil {
		return err
	}
	value.ID, value.From, value.To = id, from, to.id
	r.relations = append(r.relations, useCaseRelation{value: value, at: start})
	return nil
}

var (
	relationName  = regexp.MustCompile(`^(\w+)[ \t]*@[ \t]*`)
	dependency    = regexp.MustCompile(`^\.\.>[ \t]*:[ \t]*(?i:(include)|extend)\b`)
	forwardArrow  = regexp.MustCompile(`^--(?:-*>|[ox]|-*)`)
	backwardArrow = regexp.MustCompile(`^(?:<--+|[ox]--)`)
	plainArrow    = regexp.MustCompile(`^--+`)
	useCaseEnds   = map[byte]usecase.End{
		'<': usecase.ArrowEnd, '>': usecase.ArrowEnd, 'o': usecase.CircleEnd, 'x': usecase.CrossEnd,
	}
)

// takeArrow reads an arrow, or one that is cut in two by a label, as in "-- label -->".
func (r *useCaseReader) takeArrow(c *cursor) (usecase.Relation, error) {
	if m := c.takeMatch(dependency); m != nil {
		if m[1] != "" {
			return usecase.Relation{Kind: usecase.Include}, nil
		}
		return usecase.Relation{Kind: usecase.Extend}, nil
	}
	if c.take("--|>") {
		return usecase.Relation{Kind: usecase.Generalization}, nil
	}
	var value usecase.Relation
	closing := plainArrow
	if m := c.takeMatch(backwardArrow); m != nil {
		value.Tail = useCaseEnds[m[0][0]]
		if len(m[0]) > len("<--") {
			return value, nil
		}
	} else if m := c.takeMatch(forwardArrow); m != nil {
		value.Head = useCaseEnds[m[0][len(m[0])-1]]
		if m[0] != "--" {
			return value, nil
		}
		closing = forwardArrow
	} else {
		return value, c.unexpected()
	}
	attempt := *c
	attempt.skipSpace()
	_, label, err := r.takeText(&attempt)
	c.end = attempt.end // a Markdown string can have taken more lines, also when it is the name of the other end
	attempt.skipSpace()
	if m := attempt.takeMatch(closing); err == nil && m != nil {
		value.Label = label
		if closing == forwardArrow {
			value.Head = useCaseEnds[m[0][len(m[0])-1]]
		}
		*c = attempt
	}
	return value, nil
}

// boundary reads 'Shop["Web shop"]@{ type: package }:::name' after systemBoundary.
func (r *useCaseReader) boundary(c *cursor) error {
	written, err := r.takeElement(c, boundaryRole)
	if err != nil {
		return err
	}
	if err := cmp.Or(c.expectEnd(), r.declare(written)); err != nil {
		return err
	}
	r.nest.enter(r.nest.find(written.id), *c)
	return nil
}

// note reads 'for Login "text"' after note.
func (r *useCaseReader) note(c *cursor) error {
	if !c.takeWord("for") {
		return c.unexpected()
	}
	start := *c
	id := takeUseCaseID(c)
	if id == "" {
		return start.unexpected()
	}
	c.skipSpace()
	_, text, err := r.takeText(c)
	if err != nil {
		return err
	}
	r.notes = append(r.notes, useCaseNote{value: usecase.Note{For: id, Text: text}, at: start})
	return cmp.Or(c.expectEnd(), r.doc.edges.add())
}

func (r *useCaseReader) table(c *cursor, id string) error {
	start := *c
	start.at = start.start
	if useCaseKeywords[id] {
		return start.unexpected()
	}
	rows, err := r.doc.takeTable(c)
	if err != nil {
		return err
	}
	if c.skipSpace(); c.take(":::") {
		if err := r.nest.addClasses(c, id); err != nil {
			return err
		}
	}
	table := writtenElement{id: id, element: useCaseElement{role: tableRole, at: start, rows: rows}}
	return cmp.Or(c.expectEnd(), r.declare(table))
}

var useCaseKeywords = map[string]bool{
	"actor": true, "systemBoundary": true, "end": true, "direction": true, "TD": true, "TB": true, "BT": true, "LR": true,
	"RL": true, "note": true, "for": true, "json": true, "classDef": true, "class": true, "style": true, "include": true,
	"extend": true, "true": true, "false": true,
}

func isUseCaseIDRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
}

func takeUseCaseID(c *cursor) string {
	start := c.at
	id := c.takeWhile(isUseCaseIDRune)
	if useCaseKeywords[id] {
		c.at = start
		return ""
	}
	return id
}

// takeName takes an ID, or a label in quotes that an ID is made from.
func (r *useCaseReader) takeName(c *cursor) (id, label string, generated bool, err error) {
	start := *c
	if strings.HasPrefix(c.rest(), `"`) || strings.HasPrefix(c.rest(), "'") {
		written, label, err := r.takeText(c)
		return strings.Map(func(r rune) rune {
			if isUseCaseIDRune(r) {
				return r
			}
			return '_'
		}, written), label, true, err
	}
	id = takeUseCaseID(c)
	if id == "" {
		return "", "", false, start.unexpected()
	}
	return id, id, false, nil
}

var (
	stereotype = regexp.MustCompile(`^<<[ \t]*([^ \t\n][^\n]*?)[ \t]*>>`)

	// reservedText is what a label without quotes cannot hold.
	reservedText = regexp.MustCompile("[][(){}\"'\n]|--|\\.\\.>|:::|@\\{|<<")
)

// takeElement reads 'A("label")@{ ... } <<stereotype>>:::names', where all but the name can be missing.
func (r *useCaseReader) takeElement(c *cursor, role useCaseRole) (writtenElement, error) {
	w := writtenElement{element: useCaseElement{role: role, at: *c}}
	var err error
	w.id, w.element.label, w.element.generated, err = r.takeName(c)
	if err != nil {
		return w, err
	}
	c.skipSpace()
	if !w.element.generated {
		for _, b := range [][2]string{{"(", ")"}, {"[", "]"}} {
			if role == actorRole && b[0] == "[" || !c.take(b[0]) {
				continue
			}
			c.skipSpace()
			if _, w.element.label, err = r.takeText(c); err != nil {
				return w, err
			}
			if c.skipSpace(); !c.take(b[1]) {
				return w, c.unexpected()
			}
			w.element.bracket, w.says = b[0], true
			break
		}
	}
	c.skipSpace()
	if strings.HasPrefix(c.rest(), "@{") {
		if w.fields, err = r.takeFields(c); err != nil {
			return w, err
		}
		w.says = true
		c.skipSpace()
	}
	if role != boundaryRole {
		if m := c.takeMatch(stereotype); m != nil {
			w.element.stereotype, w.says = characters(m[1]), true
			c.skipSpace()
		}
	}
	if c.take(":::") {
		return w, r.nest.addClasses(c, w.id)
	}
	return w, nil
}

// takeText reads a label between quotes, a Markdown string, or a text without quotes, which ends before a reserved
// sign.
func (r *useCaseReader) takeText(c *cursor) (written, text string, err error) {
	start := *c
	switch {
	case c.take("\"`"):
		for last := *c; !strings.Contains(last.rest(), "`\""); last.end = c.end {
			last.at = c.end
			if !r.doc.joinNext(c) {
				return "", "", start.unexpected()
			}
		}
		written, _ = c.takeUntil("`\"")
		lines := strings.Split(written, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
		}
		text = label(withoutEmphasis(strings.Join(lines, "\n")))
	case c.take(`"`), c.take("'"):
		quote := string(c.src[start.at : start.at+1])
		var closed bool
		written, closed = c.takeUntil(quote)
		if !closed || strings.Contains(written, "\n") {
			return "", "", start.unexpected()
		}
		text = label(written)
	default:
		written = c.rest()
		if at := reservedText.FindStringIndex(written); at != nil {
			written = written[:at[0]]
		}
		c.at += offset(len(written))
		text = label(written)
	}
	if text == "" {
		return "", "", start.unexpected()
	}
	return written, text, nil
}

const useCaseFieldPart = `(?:(\w+)|"([^"\n]*)"|'([^'\n]*)')[ \t]*`

var useCaseField = regexp.MustCompile("^" + useCaseFieldPart + ":[ \t]*" + useCaseFieldPart)

// takeFields reads "@{ name: value, ... }", which can go on over several lines.
func (r *useCaseReader) takeFields(c *cursor) ([]setting, error) {
	r.doc.joinOpened(c)
	c.take("@{")
	var fields []setting
	for {
		c.takeWhile(func(r rune) bool { return strings.ContainsRune(", \t\r\n", r) })
		switch {
		case strings.HasPrefix(c.rest(), "%%"):
			c.takeWhile(func(r rune) bool { return r != '\n' })
			continue
		case c.take("}"):
			return fields, nil
		}
		at := c.at
		m := c.takeMatch(useCaseField)
		if m == nil || c.done() || !strings.ContainsRune(",\r\n}", rune(c.src[c.at])) {
			return nil, c.unexpected()
		}
		fields = append(fields, setting{path: []string{m[1] + m[2] + m[3]}, value: m[4] + m[5] + m[6], at: at})
	}
}

// declare adds an element or completes one, and refuses a statement that says something else than an earlier one.
func (r *useCaseReader) declare(w writtenElement) error {
	if r.nest.edges[w.id] {
		return w.element.at.unexpected()
	}
	i := r.nest.find(w.id)
	e := r.nest.content(i)
	switch {
	case e.sharesID(w.element):
		return w.element.at.unexpected()
	case e.role == atRelation:
		*e = w.element
	case e.differs(w.element):
		return w.element.at.unexpected()
	default:
		e.bracket, e.stereotype = cmp.Or(e.bracket, w.element.bracket), cmp.Or(e.stereotype, w.element.stereotype)
	}
	if parent := r.nest.current(); parent != topLevel {
		if own := r.nest.boxes[i].parent; own != topLevel && own != parent {
			return w.element.at.unexpected()
		}
		r.nest.boxes[i].parent = parent
	}
	return r.setFields(e, w.fields)
}

func (e *useCaseElement) differs(o useCaseElement) bool {
	other := func(a, b string) bool { return a != "" && b != "" && a != b }
	return e.role != o.role || e.role == tableRole || e.generated || o.generated || e.label != o.label ||
		e.role == caseRole && other(e.bracket, o.bracket) || other(e.stereotype, o.stereotype)
}

// sharesID reports whether the IDs of both are made from labels, which are not the same.
func (e *useCaseElement) sharesID(o useCaseElement) bool {
	return e.generated && o.generated && e.label != o.label
}

// mention adds the element at an end of a relation, and declares it when the end says more than its name.
func (r *useCaseReader) mention(w writtenElement) error {
	if w.says {
		return r.declare(w)
	}
	if r.nest.edges[w.id] {
		return w.element.at.unexpected()
	}
	e := r.nest.content(r.nest.find(w.id))
	if e.sharesID(w.element) {
		return w.element.at.unexpected()
	}
	if e.role == atRelation && e.label == "" {
		e.at, e.label, e.generated = w.element.at, w.element.label, w.element.generated
	}
	return nil
}

func (r *useCaseReader) setFields(e *useCaseElement, fields []setting) error {
	for _, f := range fields {
		if !e.set(f.name(), f.value) {
			return r.doc.src.fail(Syntax, f.at, f.name()+": "+f.value)
		}
		if e.role == actorRole && (f.name() == "icon" || f.name() == "type" && f.value != "normal") {
			*r.doc.ignored = append(*r.doc.ignored, r.doc.src.fail(Unsupported, f.at, f.name()+": "+f.value))
		}
	}
	return nil
}

func (e *useCaseElement) set(name, value string) (known bool) {
	switch {
	case name == "business" && (e.role == actorRole || e.role == caseRole):
		e.business = value == "true"
		return value == "true" || value == "false"
	case name == "type" && e.role == boundaryRole:
		e.isPackage = value == "package"
		return value == "package" || value == "rect"
	case name == "type" && e.role == actorRole:
		e.look = value
		return value == "normal" || value == "hollow" || value == "awesome"
	case name == "icon" && e.role == actorRole:
		e.icon = value
		return true
	}
	return false
}

// movesRelation reports whether a field is one about the movement of a line, which a picture does not have.
func movesRelation(f setting) bool {
	return f.name() == "animate" && (f.value == "true" || f.value == "false") ||
		f.name() == "animation" && (f.value == "fast" || f.value == "slow")
}

// complete applies the statements about elements that can come before the element.
func (r *useCaseReader) complete() error {
	for i := range r.nest.boxes {
		if e := r.nest.content(boxIndex(i)); e.role == atRelation {
			e.role = caseRole
		}
	}
	for _, a := range r.about {
		if r.nest.edges[a.of] {
			for _, f := range a.fields {
				if !movesRelation(f) {
					return r.doc.src.fail(Syntax, f.at, f.name()+": "+f.value)
				}
			}
			continue
		}
		i, known := r.nest.byID[a.of]
		if !known {
			return a.at.unexpected()
		}
		if err := r.setFields(r.nest.content(i), a.fields); err != nil {
			return err
		}
	}
	r.nest.takeID = func(c *cursor) string {
		start := c.at
		id := takeUseCaseID(c)
		if _, known := r.nest.byID[id]; !known && !r.nest.edges[id] {
			c.at = start
			return ""
		}
		return id
	}
	for i := range r.styles {
		if _, err := r.nest.styleStatement(&r.styles[i]); err != nil {
			return err
		}
	}
	return nil
}

// check refuses what Mermaid refuses once it knows all elements.
func (r *useCaseReader) check() error {
	for _, b := range r.nest.boxes {
		e := b.content
		var refused bool
		switch {
		case e.icon != "":
			refused = e.business || e.look == "awesome" || e.look == "hollow"
		case e.business:
			refused = e.look == "awesome" || e.role == caseRole && e.bracket == "["
		}
		if refused {
			return e.at.unexpected()
		}
	}
	for _, rel := range r.relations {
		if !r.joins(rel.value) {
			return rel.at.unexpected()
		}
	}
	for _, n := range r.notes {
		if role := r.role(n.value.For); role != actorRole && role != caseRole {
			return n.at.unexpected()
		}
	}
	return nil
}

func (r *useCaseReader) role(id string) useCaseRole {
	i, known := r.nest.byID[id]
	if !known {
		return atRelation
	}
	return r.nest.content(i).role
}

func (r *useCaseReader) joins(v usecase.Relation) bool {
	from, to := r.role(v.From), r.role(v.To)
	switch {
	case from == boundaryRole || to == boundaryRole:
		return false
	case v.Kind == usecase.Generalization:
		return from == to && from != tableRole
	case v.Kind != usecase.Association:
		return from == caseRole && to == caseRole
	}
	return from != tableRole && to != tableRole || max(v.Tail, v.Head) <= usecase.ArrowEnd
}

func (r *useCaseReader) count() error {
	elements := len(r.nest.boxes) + len(r.notes)
	for _, b := range r.nest.boxes {
		elements += len(b.content.rows)
	}
	return limit.Elements(elements)
}

func (r *useCaseReader) diagram() usecase.Diagram {
	inside := r.nest.inside()
	d := usecase.Diagram{Title: r.doc.title, Accessible: r.doc.accessible, Direction: r.direction}
	d.Actors, d.UseCases = r.members(inside[topLevel])
	for _, i := range inside[topLevel] {
		switch id, e := r.nest.boxes[i].id, r.nest.content(i); e.role {
		case boundaryRole:
			b := usecase.Boundary{ID: id, Label: e.label, Package: e.isPackage, Style: r.nest.styleOf(i)}
			b.Actors, b.UseCases = r.members(inside[i])
			d.Boundaries = append(d.Boundaries, b)
		case tableRole:
			d.Tables = append(d.Tables, usecase.Table{ID: id, Rows: e.rows, Style: r.nest.styleOf(i)})
		}
	}
	for _, rel := range r.relations {
		look := r.nest.looks[rel.value.ID]
		rel.value.Style = overlay(r.nest.classes.join(diagram.Style{}, look.classes), look.style)
		d.Relations = append(d.Relations, rel.value)
	}
	for _, n := range r.notes {
		d.Notes = append(d.Notes, n.value)
	}
	return d
}

func (r *useCaseReader) members(of []boxIndex) (actors []usecase.Actor, cases []usecase.UseCase) {
	for _, i := range of {
		id, e, style := r.nest.boxes[i].id, r.nest.content(i), r.nest.styleOf(i)
		switch e.role {
		case actorRole:
			actors = append(actors, usecase.Actor{
				ID: id, Label: e.label, Stereotype: e.stereotype, Business: e.business, Style: style,
			})
		case caseRole:
			form := usecase.Ellipse
			if e.bracket == "[" {
				form = usecase.Rectangle
			}
			cases = append(cases, usecase.UseCase{
				ID: id, Label: e.label, Stereotype: e.stereotype, Form: form, Business: e.business, Style: style,
			})
		}
	}
	return actors, cases
}
