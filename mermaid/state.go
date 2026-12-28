package mermaid

import (
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/state"
)

// stateContent is what the reader knows about a state, or about a region, which is a box without an ID.
type stateContent struct {
	descriptions []string
	kind         state.Kind
	regions      []boxIndex
	direction    diagram.Direction
	notes        []state.Note
	transitions  []state.Transition
}

type stateReader struct {
	doc  document
	nest nest[stateContent]
	note *openNote
}

// openNote is a note whose text goes on until "end note".
type openNote struct {
	state     boxIndex
	side      state.Side
	lines     []string
	statement cursor
}

var stateGrammar = grammar{read: readStates, section: "state", looks: []string{
	"titleTopMargin", "diagramPadding", "padding", "dividerMargin", "sizeUnit", "textHeight", "titleShift", "noteMargin",
	"forkWidth", "forkHeight", "miniPadding", "fontSizeFactor", "labelHeight", "edgeLengthFactor", "compositTitleSize",
	"radius", "wrappingWidth", "minNodeWidth", "nodeSpacing", "rankSpacing", "defaultRenderer", "markdownAlwaysOn",
}}

func readStates(doc document) (diagram.Diagram, error) {
	r := stateReader{doc: doc, nest: newNest[stateContent](doc, takeStateID, "class")}
	if err := doc.afterKind.expectEnd(); err != nil {
		return nil, err
	}
	root := r.nest.addUnregistered("")
	r.nest.enter(root, doc.afterKind)
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		if err := r.statement(line); err != nil {
			return nil, err
		}
	}
	if r.note != nil {
		return nil, r.note.statement.unexpected()
	}
	if err := r.nest.expectClosed(1); err != nil {
		return nil, err
	}
	r.nest.leave()
	return state.Diagram{Title: doc.title, Accessible: r.doc.accessible, Region: r.region(r.nest.inside(), root)}, nil
}

func takeStateID(c *cursor) string {
	return takeDashed(c, func(r rune) bool { return isWordRune(r) || r == '.' })
}

var (
	// stateText is the literal of dropComment: a description or label reaches from its colon to the end of the line.
	stateText             = regexp.MustCompile(`^(?:(?:classDef|style)\s(?:[^%]|%[^%])*|(?:"[^"]*"|:::|:.*|[^":%]|%[^%])*)`)
	refusedStateStatement = regexp.MustCompile(`^(click|scale|hide)\s|^[^:"]*\[H\*?\]`)
	noteStart             = regexp.MustCompile(`^note\s+(right|left)\s+of\s+`)
	stateKind             = regexp.MustCompile(`^(?:<<(choice|fork|join)>>|\[\[(choice|fork|join)\]\])`)
	stateKinds            = map[string]state.Kind{"choice": state.Choice, "fork": state.Fork, "join": state.Join}
	noteSides             = map[string]state.Side{"right": state.RightOf, "left": state.LeftOf}
)

func (r *stateReader) statement(c *cursor) error {
	if r.note != nil {
		if strings.Join(strings.Fields(c.rest()), " ") != "end note" {
			r.note.lines = append(r.note.lines, label(c.rest()))
			return nil
		}
		r.addNote(r.note.state, r.note.side, strings.Trim(strings.Join(r.note.lines, "\n"), "\n"))
		r.note = nil
		return nil
	}
	if found, err := r.doc.readAccessible(c); found {
		return err
	}
	if _, err := c.dropComment(stateText); err != nil || c.done() {
		return err
	}
	switch {
	case refusedStateStatement.MatchString(c.rest()):
		return c.refuse()
	case c.rest() == "}" && len(r.nest.open) > 1:
		r.nest.leave()
		return nil
	case c.rest() == "--" && len(r.nest.open) > 1:
		self := r.nest.boxes[r.nest.current()].parent
		opened := r.nest.open[len(r.nest.open)-1].statement
		r.nest.leave()
		r.nest.enter(r.addRegion(self), opened)
		return nil
	case c.takeWord("direction"):
		direction, err := readDirection(c)
		r.nest.content(r.nest.current()).direction = direction
		return err
	case c.takeWord("state"):
		return r.declare(c)
	case noteStart.MatchString(c.rest()):
		return r.openNote(c)
	}
	if found, err := r.nest.styleStatement(c); found {
		return err
	}
	return r.transitionOrDescription(c)
}

func (r *stateReader) addRegion(self boxIndex) boxIndex {
	region := r.nest.addUnregistered("")
	r.nest.boxes[region].parent = self
	content := r.nest.content(self)
	content.regions = append(content.regions, region)
	return region
}

// declare reads '"Text" as id', "id <<choice>>" or "id {" after state.
func (r *stateReader) declare(c *cursor) error {
	text, quoted, err := c.takeQuoted()
	if err != nil {
		return err
	}
	if c.skipSpace(); quoted && !c.takeWord("as") {
		return c.unexpected()
	}
	i, err := r.nest.take(c)
	if err != nil {
		return err
	}
	r.nest.mention(i)
	if quoted {
		r.nest.content(i).descriptions = []string{text}
	}
	if err := r.nest.takeClasses(c, i); err != nil {
		return err
	}
	c.skipSpace()
	if m := c.takeMatch(stateKind); m != nil {
		if len(r.nest.content(i).regions) > 0 {
			return c.refuse()
		}
		r.nest.content(i).kind = stateKinds[m[1]+m[2]]
		return c.expectEnd()
	}
	if !c.take("{") {
		text, err := takeText(c)
		if text != "" {
			r.describe(i, text)
		}
		return err
	}
	if r.nest.content(i).kind != state.Simple {
		return c.refuse()
	}
	r.nest.adopt(r.nest.current(), i)
	var region boxIndex
	if regions := r.nest.content(i).regions; len(regions) > 0 {
		region = regions[len(regions)-1]
	} else {
		region = r.addRegion(i)
	}
	if c.skipSpace(); c.take("}") {
		return c.expectEnd()
	}
	r.nest.enter(region, *c)
	return c.expectEnd()
}

func (r *stateReader) describe(i boxIndex, text string) {
	content := r.nest.content(i)
	content.descriptions = append(content.descriptions, text)
}

func (r *stateReader) openNote(c *cursor) error {
	statement := *c
	m := c.takeMatch(noteStart)
	i, err := r.nest.take(c)
	if err != nil {
		return err
	}
	r.nest.mention(i)
	c.skipSpace()
	if c.done() {
		r.note = &openNote{state: i, side: noteSides[m[1]], statement: statement}
		return nil
	}
	text, err := takeText(c)
	if err != nil {
		return err
	}
	r.addNote(i, noteSides[m[1]], text)
	return nil
}

func (r *stateReader) addNote(i boxIndex, side state.Side, text string) {
	content := r.nest.content(i)
	content.notes = append(content.notes, state.Note{State: r.nest.boxes[i].id, Text: text, Side: side})
}

// transitionOrDescription reads "A --> B : text", "A : text" or "A".
func (r *stateReader) transitionOrDescription(c *cursor) error {
	from, err := r.end(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	if !c.take("-->") {
		if from == state.StartEnd {
			return c.unexpected()
		}
		text, err := takeText(c)
		if text != "" {
			r.describe(r.nest.find(from), text)
		}
		return err
	}
	c.skipSpace()
	to, err := r.end(c)
	if err != nil {
		return err
	}
	text, err := takeText(c)
	if err != nil {
		return err
	}
	region := r.nest.content(r.nest.current())
	region.transitions = append(region.transitions, state.Transition{From: from, To: to, Label: text})
	return r.doc.edges.add()
}

// end reads the ID of a state or the sign for start and end.
func (r *stateReader) end(c *cursor) (string, error) {
	if c.take(state.StartEnd) {
		return state.StartEnd, nil
	}
	i, err := r.nest.take(c)
	if err != nil {
		return "", err
	}
	r.nest.mention(i)
	return r.nest.boxes[i].id, r.nest.takeClasses(c, i)
}

func (r *stateReader) region(inside map[boxIndex][]boxIndex, self boxIndex) state.Region {
	region := state.Region{Direction: r.nest.content(self).direction, Transitions: r.nest.content(self).transitions}
	for _, i := range inside[self] {
		content := r.nest.content(i)
		s := state.State{
			ID: r.nest.boxes[i].id, Label: strings.Join(content.descriptions, "\n"),
			Kind: content.kind, Style: r.nest.styleOf(i),
		}
		for _, inner := range content.regions {
			s.Regions = append(s.Regions, r.region(inside, inner))
		}
		region.States = append(region.States, s)
		region.Notes = append(region.Notes, content.notes...)
	}
	return region
}
