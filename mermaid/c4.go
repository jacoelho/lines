package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/c4"
	"github.com/jacoelho/lines/internal/limit"
)

// c4Row is a setting for how many elements or boundaries stand in a row, which the text itself can also say.
type c4Row struct{ name string }

var (
	c4Elements   = c4Row{"c4ShapeInRow"}
	c4Boundaries = c4Row{"c4BoundaryInRow"}
)

func (r c4Row) accepts(s setting) bool {
	_, valid := readCount(s.value)
	return valid && s.name() == "config.c4."+r.name
}

// of returns the last of the accepted settings, and 0 without one.
func (r c4Row) of(settings []setting) int {
	count := 0
	for _, s := range settings {
		if r.accepts(s) {
			count, _ = readCount(s.value)
		}
	}
	return count
}

func readCount(text string) (count int, valid bool) {
	count, err := strconv.Atoi(text)
	return count, err == nil && count > 0
}

func c4Grammar(numbered bool) grammar {
	return grammar{
		read:    func(doc document) (diagram.Diagram, error) { return readC4(doc, numbered) },
		section: "c4", looks: c4Looks(),
		accepts: func(s setting) bool { return c4Elements.accepts(s) || c4Boundaries.accepts(s) },
	}
}

// c4Looks lists the settings for the sizes, fonts and colours of each kind of element.
func c4Looks() []string {
	looks := []string{
		"diagramMarginX", "diagramMarginY", "c4ShapeMargin", "c4ShapePadding", "width", "height", "boxMargin",
		"nextLinePaddingX",
	}
	kinds := []string{"boundary", "message", "person", "external_person"}
	for _, kind := range []string{"system", "container", "component"} {
		for _, form := range []string{"", "_db", "_queue"} {
			kinds = append(kinds, kind+form, "external_"+kind+form)
		}
	}
	for _, kind := range kinds {
		for _, look := range []string{"FontSize", "FontFamily", "FontWeight", "_bg_color", "_border_color"} {
			looks = append(looks, kind+look)
		}
	}
	return looks
}

// c4Macro is a statement with arguments between round brackets, which go by their place or by their name.
type c4Macro struct {
	parameters []string
	required   int
	read       func(*c4Reader, c4Call) error
}

type c4Call struct {
	statement cursor
	arguments map[string]c4Argument
}

type c4Argument struct {
	text  string
	at    cursor // from the argument on
	value cursor // without quotes
}

func (c c4Call) text(parameter string) string { return c.arguments[parameter].text }

// c4Box is a boundary with its content while it is read.
type c4Box struct {
	c4.Boundary
	inside  []*c4Box
	opening cursor // the statement
	used    bool   // it holds a statement
}

type c4Relation struct {
	c4.Relation
	from, to cursor
}

type c4Reader struct {
	doc       *document
	open      []*c4Box        // the first one is the diagram
	waiting   *c4Box          // for its brace
	known     map[string]bool // IDs
	styles    map[string]diagram.Style
	relations []c4Relation
	looks     []c4Call // the statements that change the look of an element or relation
	rows      [2]int   // elements and boundaries, 0 for no statement
}

var (
	c4Name  = regexp.MustCompile(`^([A-Za-z]\w*)[ \t]*\(`)
	c4Title = regexp.MustCompile(`^title(?:\s+|$)`)
	c4Key   = regexp.MustCompile(`^\$(\w+)[ \t]*=[ \t]*`)
	c4Break = regexp.MustCompile(`\s*\n\s*`)

	// c4Unread is Mermaid, or PlantUML that its page names as missing.
	c4Unread = regexp.MustCompile(`^(?:(?:Lay_\w+|AddElementTag|AddRelTag|RoundedBoxShape|EightSidedShape|DashedLine|` +
		`DottedLine|BoldLine)[ \t]*\(|direction\s|accDescription\s)`)

	c4Extras = []string{"sprite", "tags", "link"}
	c4Macros = newC4Macros()
)

func newC4Macros() map[string]c4Macro {
	with := func(parameters ...string) []string { return append(parameters, c4Extras...) }
	all := map[string]c4Macro{}
	element := func(name string, kind c4.Kind, form c4.Form, parameters []string) {
		for _, external := range []bool{false, true} {
			all[name] = c4Macro{parameters, 2, func(r *c4Reader, call c4Call) error {
				return r.element(call, c4.Element{Kind: kind, Form: form, External: external})
			}}
			name += "_Ext"
		}
	}
	simple, technical := with("alias", "label", "descr"), with("alias", "label", "techn", "descr")
	element("Person", c4.Person, c4.Box, simple)
	for suffix, form := range map[string]c4.Form{"": c4.Box, "Db": c4.Database, "Queue": c4.Queue} {
		element("System"+suffix, c4.System, form, simple)
		element("Container"+suffix, c4.Container, form, technical)
		element("Component"+suffix, c4.Component, form, technical)
	}
	boundary := func(name, kind string, parameters []string) {
		all[name] = c4Macro{parameters, 2, func(r *c4Reader, call c4Call) error { return r.boundary(call, kind) }}
	}
	fixed, node := with("alias", "label"), with("alias", "label", "type", "descr")
	boundary("Boundary", "system", with("alias", "label", "type"))
	boundary("Enterprise_Boundary", "enterprise", fixed)
	boundary("System_Boundary", "system", fixed)
	boundary("Container_Boundary", "container", fixed)
	for _, name := range []string{"Deployment_Node", "Node", "Node_L", "Node_R"} {
		boundary(name, "node", node)
	}
	ends := with("from", "to", "label", "techn", "descr")
	relation := func(arrows c4.Arrows, names ...string) {
		for _, name := range names {
			all[name] = c4Macro{ends, 3, func(r *c4Reader, call c4Call) error { return r.relation(call, arrows) }}
		}
	}
	relation(c4.Forward, "Rel", "Rel_U", "Rel_Up", "Rel_D", "Rel_Down", "Rel_L", "Rel_Left", "Rel_R", "Rel_Right")
	relation(c4.Backward, "Rel_Back")
	relation(c4.Both, "BiRel")
	all["RelIndex"] = c4Macro{append([]string{"index"}, ends...), 4, func(r *c4Reader, call c4Call) error {
		return r.relation(call, c4.Forward)
	}}
	all["UpdateElementStyle"] = c4Macro{[]string{
		"elementName", "bgColor", "fontColor", "borderColor", "shadowing", "shape", "sprite", "techn", "legendText",
		"legendSprite",
	}, 1, (*c4Reader).look}
	all["UpdateRelStyle"] = c4Macro{
		[]string{"from", "to", "textColor", "lineColor", "offsetX", "offsetY"}, 2, (*c4Reader).look,
	}
	all["UpdateLayoutConfig"] = c4Macro{[]string{c4Elements.name, c4Boundaries.name}, 0, (*c4Reader).layout}
	return all
}

func readC4(doc document, numbered bool) (diagram.Diagram, error) {
	r := c4Reader{doc: &doc, open: []*c4Box{{}}, known: map[string]bool{}, styles: map[string]diagram.Style{}}
	header := doc.afterKind
	header.skipSpace()
	if _, err := header.dropComment(beforeComment); err != nil {
		return nil, err
	}
	if err := header.expectEnd(); err != nil {
		return nil, err
	}
	title := doc.title
	for line := doc.next(); line != nil; line = doc.next() {
		if line.takeMatch(c4Title) != nil {
			title = cmp.Or(label(line.rest()), title)
			continue
		}
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if err := r.line(line); err != nil {
			return nil, err
		}
	}
	if r.waiting != nil {
		return nil, r.waiting.opening.unexpected()
	}
	if last := len(r.open) - 1; last > 0 {
		return nil, r.open[last].opening.unexpected()
	}
	relations, err := r.finish()
	if err != nil {
		return nil, err
	}
	all := r.content(r.open[0])
	return c4.Diagram{
		Title: title, Accessible: doc.accessible, Numbered: numbered,
		Elements: all.Elements, Boundaries: all.Boundaries, Relations: relations,
		ElementsInRow:   cmp.Or(r.rows[0], c4Elements.of(doc.settings)),
		BoundariesInRow: cmp.Or(r.rows[1], c4Boundaries.of(doc.settings)),
	}, nil
}

// line reads one statement with the braces around it.
func (r *c4Reader) line(c *cursor) error {
	for found := false; ; {
		c.skipSpace()
		if strings.HasPrefix(c.rest(), "%%") {
			if _, err := c.dropComment(beforeComment); err != nil {
				return err
			}
		}
		switch open := r.open[len(r.open)-1]; {
		case c.done():
			return nil
		case r.waiting != nil:
			if !c.take("{") {
				return c.unexpected()
			}
			r.open, r.waiting, found = append(r.open, r.waiting), nil, true
		case strings.HasPrefix(c.rest(), "}"):
			if len(r.open) == 1 || !open.used {
				return c.unexpected()
			}
			c.take("}")
			r.open, found = r.open[:len(r.open)-1], true
		case found:
			return c.unexpected()
		default:
			open.used, found = true, true
			if err := r.statement(c); err != nil {
				return err
			}
		}
	}
}

func (r *c4Reader) statement(c *cursor) error {
	if c4Unread.MatchString(c.rest()) {
		return c.unsupported()
	}
	statement := *c
	name := c.takeMatch(c4Name)
	if name == nil {
		return c.unexpected()
	}
	macro, known := c4Macros[name[1]]
	if !known {
		return statement.unexpected()
	}
	call := c4Call{arguments: map[string]c4Argument{}}
	for i := 0; ; i++ {
		c.skipSpace()
		at := *c
		if c.take(")") {
			break
		}
		parameter, argument, err := r.argument(c)
		if err != nil {
			return err
		}
		switch {
		case parameter != "" && !slices.Contains(macro.parameters, parameter):
			return at.unsupported()
		case parameter == "" && i >= len(macro.parameters):
			return at.unexpected()
		case parameter == "":
			parameter = macro.parameters[i]
		}
		argument.at = at
		call.arguments[parameter] = argument
		if c.skipSpace(); !c.take(",") && !strings.HasPrefix(c.rest(), ")") {
			return c.unexpected()
		}
	}
	end := *c
	end.at--
	for i, parameter := range macro.parameters[:macro.required] {
		argument, given := call.arguments[parameter]
		if !given {
			return end.unexpected()
		}
		if argument.text == "" && (parameter == "alias" || parameter == "from" || parameter == "to" || i == 0) {
			return argument.at.unexpected()
		}
	}
	statement.end = c.at
	call.statement = statement
	return macro.read(r, call)
}

// argument reads a text up to the next comma or bracket, with its name when it has one. A text in quotes can go on in
// the next line.
func (r *c4Reader) argument(c *cursor) (parameter string, a c4Argument, err error) {
	if key := c.takeMatch(c4Key); key != nil {
		parameter = key[1]
		if !strings.HasPrefix(c.rest(), `"`) {
			return "", c4Argument{}, c.unexpected()
		}
	}
	if !strings.HasPrefix(c.rest(), `"`) {
		start := c.at
		c.takeWhile(func(r rune) bool { return r != ',' && r != ')' })
		if c.done() {
			return "", c4Argument{}, c.unexpected()
		}
		a.value = newCursor(c.src, start, c.at)
		a.text = label(a.value.rest())
		return parameter, a, nil
	}
	open := *c
	for !strings.Contains(c.rest()[1:], `"`) {
		if !r.doc.joinNext(c) {
			return "", c4Argument{}, open.unexpected()
		}
	}
	if _, _, err := c.takeQuoted(); err != nil {
		return "", c4Argument{}, err
	}
	a.value = newCursor(c.src, open.at+1, c.at-1)
	a.text = label(c4Break.ReplaceAllString(a.value.rest(), " "))
	return parameter, a, nil
}

// declare takes the ID of an element or boundary.
func (r *c4Reader) declare(call c4Call) (string, error) {
	id := call.text("alias")
	if r.known[id] {
		at := call.arguments["alias"].at
		return "", at.unsupported()
	}
	r.known[id] = true
	return id, nil
}

func (r *c4Reader) element(call c4Call, e c4.Element) error {
	var err error
	if e.ID, err = r.declare(call); err != nil {
		return err
	}
	e.Label, e.Technology, e.Description = call.text("label"), call.text("techn"), call.text("descr")
	open := r.open[len(r.open)-1]
	open.Elements = append(open.Elements, e)
	return nil
}

func (r *c4Reader) boundary(call c4Call, kind string) error {
	id, err := r.declare(call)
	if err != nil {
		return err
	}
	if err := limit.Check(diagram.Levels, len(r.open), c4.MaxLevels); err != nil {
		return err
	}
	b := &c4Box{opening: call.statement,
		ID: id, Label: call.text("label"), Type: cmp.Or(call.text("type"), kind), Description: call.text("descr")}
	open := r.open[len(r.open)-1]
	open.inside = append(open.inside, b)
	r.waiting = b
	return nil
}

func (r *c4Reader) relation(call c4Call, arrows c4.Arrows) error {
	r.relations = append(r.relations, c4Relation{
		From: call.text("from"), To: call.text("to"), Label: call.text("label"),
		Technology: call.text("techn"), Description: call.text("descr"), Arrows: arrows,
		from: call.arguments["from"].at, to: call.arguments["to"].at,
	})
	return r.doc.edges.add()
}

func (r *c4Reader) look(call c4Call) error {
	if technology, given := call.arguments["techn"]; given {
		return technology.at.unsupported()
	}
	r.looks = append(r.looks, call)
	return nil
}

func (r *c4Reader) layout(call c4Call) error {
	for i, row := range []c4Row{c4Elements, c4Boundaries} {
		argument, given := call.arguments[row.name]
		if !given {
			continue
		}
		count, valid := readCount(argument.text)
		if !valid {
			return argument.at.unexpected()
		}
		r.rows[i] = count
	}
	return nil
}

// finish checks the ends of the relations, and gives the elements and relations their styles.
func (r *c4Reader) finish() ([]c4.Relation, error) {
	between := map[[2]string][]int{}
	for i, relation := range r.relations {
		if !r.known[relation.From] {
			return nil, relation.from.unexpected()
		}
		if !r.known[relation.To] {
			return nil, relation.to.unexpected()
		}
		ends := [2]string{relation.From, relation.To}
		between[ends] = append(between[ends], i)
	}
	for _, call := range r.looks {
		if id := call.text("elementName"); id != "" {
			style := r.style(call, "bgColor", "borderColor", "fontColor")
			if !r.known[id] {
				r.ignore(call.statement)
				continue
			}
			r.styles[id] = overlay(r.styles[id], style)
			continue
		}
		style := r.style(call, "", "lineColor", "textColor")
		styled := between[[2]string{call.text("from"), call.text("to")}]
		if len(styled) == 0 {
			r.ignore(call.statement)
		}
		for _, i := range styled {
			r.relations[i].Style = overlay(r.relations[i].Style, style)
		}
	}
	var all []c4.Relation
	for _, relation := range r.relations {
		all = append(all, relation.Relation)
	}
	return all, nil
}

func (r *c4Reader) ignore(statement cursor) {
	*r.doc.ignored = append(*r.doc.ignored, statement.refuse())
}

// style reads the colours that a statement sets, and notes those that are none.
func (r *c4Reader) style(call c4Call, fill, stroke, text string) diagram.Style {
	var style diagram.Style
	for _, of := range []struct {
		parameter string
		target    *diagram.Color
	}{{fill, &style.Fill}, {stroke, &style.Stroke}, {text, &style.Text}} {
		argument, given := call.arguments[of.parameter]
		if !given || argument.text == "" {
			continue
		}
		value := argument.value
		if !setColor(of.target, &value) || !value.done() {
			*of.target = diagram.Color{}
			*r.doc.ignored = append(*r.doc.ignored, argument.value.unsupported())
		}
	}
	return style
}

// content returns a boundary with all that it holds.
func (r *c4Reader) content(b *c4Box) c4.Boundary {
	all := b.Boundary
	all.Style = r.styles[b.ID]
	for i, e := range all.Elements {
		all.Elements[i].Style = r.styles[e.ID]
	}
	for _, inner := range b.inside {
		all.Boundaries = append(all.Boundaries, r.content(inner))
	}
	return all
}
