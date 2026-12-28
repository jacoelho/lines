package mermaid

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sequence"
)

type sequenceReader struct {
	doc     document
	diagram sequence.Diagram
	open    []openFrame
	box     *openBox
	active  map[string]activations
	used    []string // participants, in the order of their first use
	ended   map[string]bool
	created pending // by the next message
	ends    pending // with the next message
	numbers numbers
}

// activations counts those of one participant that have not ended.
type activations int

// openFrame is a frame, or a region with its steps in the only section of the frame.
type openFrame struct {
	frame     sequence.Frame
	region    *sequence.Region
	statement cursor
}

type openBox struct {
	group     sequence.Group
	statement cursor
}

// pending is what a statement says of a participant and the next message, empty for no participant.
type pending struct {
	participant string
	statement   cursor
}

// numbers holds the number of the next message, which goes on when no numbers are shown.
type numbers struct {
	next, step int
	shown      bool
	written    bool // the text has a statement about them
}

var sequenceGrammar = grammar{read: readSequence, section: "sequence", accepts: func(s setting) bool {
	return participantRows.accepts(s) || shownNumbers.accepts(s)
}, looks: []string{
	"diagramMarginX", "diagramMarginY", "actorMargin", "width", "height", "boxMargin", "boxTextMargin", "noteMargin",
	"messageMargin", "messageAlign", "noteAlign", "bottomMarginAdj", "rightAngles", "wrapPadding", "labelBoxWidth",
	"labelBoxHeight", "activationWidth", "actorFontSize", "actorFontFamily", "actorFontWeight", "noteFontSize",
	"noteFontFamily", "noteFontWeight", "messageFontSize", "messageFontFamily", "messageFontWeight",
	"forceMenus",
}, colors: []themeVariable{
	{"actorBkg", nodeFill}, {"actorBorder", nodeStroke}, {"actorTextColor", nodeText}, {"signalColor", line},
	{"signalTextColor", messageText},
}}

func readSequence(doc document) (diagram.Diagram, error) {
	r := sequenceReader{doc: doc, active: map[string]activations{}, ended: map[string]bool{}, diagram: sequence.Diagram{
		Title: doc.title, Rows: participantRows.lastOf(doc.settings), Numbering: shownNumbers.lastOf(doc.settings),
	}}
	r.numbers = numbers{next: 1, step: 1, shown: r.diagram.Numbering == sequence.Numbered}
	if err := doc.afterKind.expectEnd(); err != nil {
		return nil, err
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		statements, err := r.doc.statements(line, flatText, nil)
		if err != nil {
			return nil, err
		}
		for _, statement := range statements {
			if err := r.read(&statement); err != nil {
				return nil, err
			}
		}
	}
	if n := len(r.open); n > 0 {
		return nil, r.open[n-1].statement.unexpected()
	}
	if r.box != nil {
		return nil, r.box.statement.unexpected()
	}
	for _, p := range []pending{r.created, r.ends} {
		if p.participant != "" {
			return nil, p.statement.unexpected()
		}
	}
	r.diagram.Accessible = r.doc.accessible
	return r.diagram, nil
}

var participantRows = choice[sequence.Rows]{
	name: "config.sequence.mirrorActors", values: map[string]sequence.Rows{"true": sequence.TopAndBottom, "false": sequence.TopOnly},
	otherwise: sequence.TopAndBottom,
}

var shownNumbers = choice[sequence.Numbering]{
	name: "config.sequence.showSequenceNumbers", values: map[string]sequence.Numbering{"true": sequence.Numbered, "false": sequence.Unnumbered},
}

func (r *sequenceReader) add(s sequence.Step) {
	if n := len(r.open); n > 0 {
		sections := r.open[n-1].frame.Sections
		last := &sections[len(sections)-1]
		last.Steps = append(last.Steps, s)
		return
	}
	r.diagram.Steps = append(r.diagram.Steps, s)
}

var (
	refusedSequenceStatement = regexp.MustCompile(`^(par_over|links?|properties|details)\s`)
	frameStart               = regexp.MustCompile(`^(loop|alt|opt|par|critical|break)(?:\s+|$)`)
	sectionStart             = regexp.MustCompile(`^(else|and|option)(?:\s+|$)`)
	declaration              = regexp.MustCompile(`^(create\s+)?(participant|actor)\s+(.+?)\s*(?:@\{([^}]*)\})?(?:\s+as\s+(.+))?$`)
	participantSetting       = regexp.MustCompile(`^\s*["']?(\w+)["']?\s*:\s*(?:"([^"]*)"|'([^']*)'|([\w-]+))\s*(?:,|$)`)
	destruction              = regexp.MustCompile(`^destroy\s+(.+)$`)
	boxStart                 = regexp.MustCompile(`^box(?:\s+|$)`)
	regionStart              = regexp.MustCompile(`^rect(?:\s+|$)`)
	numberStatement          = regexp.MustCompile(`^autonumber(?:\s+(off|(\d{1,9})(?:\s+(\d{1,9}))?))?$`)
	wrapPrefix               = regexp.MustCompile(`^(?i:(?:no)?wrap:)`)
	halfArrow                = regexp.MustCompile(`^[^:]*(\|\\|\|/|\\\||/\||-\\\\|-//|\\\\-|//-)[^:]*:`)
	activation               = regexp.MustCompile(`^(activate|deactivate)\s+(.+)$`)
	sequenceNote             = regexp.MustCompile(`^(?i:note)\s+(over|left\s+of|right\s+of)\s+([^:]+):\s*(.*)$`)
	sequenceTitle            = regexp.MustCompile(`^title(?:\s*:\s*|\s+)(.+)$`)
	sequenceMessage          = regexp.MustCompile(`^([^:<>,+]+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:<>,+]+?)\s*:\s*(.*)$`)

	frameKinds = map[string]sequence.FrameKind{
		"loop": sequence.Loop, "alt": sequence.Alt, "opt": sequence.Opt,
		"par": sequence.Par, "critical": sequence.Critical, "break": sequence.Break,
	}
	participantKinds = map[string]sequence.ParticipantKind{
		"participant": sequence.Plain, "actor": sequence.Actor, "boundary": sequence.Boundary, "control": sequence.Control,
		"entity": sequence.Entity, "database": sequence.Database, "collections": sequence.Collections, "queue": sequence.Queue,
	}
	sectionOf = map[string]sequence.FrameKind{"else": sequence.Alt, "and": sequence.Par, "option": sequence.Critical}

	messageLooks = map[string]struct {
		line sequence.Line
		head sequence.Head
		tail sequence.Tail
	}{
		"->": {head: sequence.HeadNone}, "-->": {line: sequence.Dotted, head: sequence.HeadNone},
		"->>": {}, "-->>": {line: sequence.Dotted},
		"-x": {head: sequence.HeadCross}, "--x": {line: sequence.Dotted, head: sequence.HeadCross},
		"-)": {head: sequence.HeadOpen}, "--)": {line: sequence.Dotted, head: sequence.HeadOpen},
		"<<->>": {tail: sequence.TailArrow}, "<<-->>": {line: sequence.Dotted, tail: sequence.TailArrow},
	}
)

func (r *sequenceReader) read(c *cursor) error {
	start := *c
	rest := c.rest()
	switch {
	case refusedSequenceStatement.MatchString(rest):
		return c.refuse()
	case r.box != nil:
		return r.readInBox(c)
	case strings.HasPrefix(rest, "autonumber"):
		if m := c.takeMatch(numberStatement); m != nil && m[3] != "0" {
			return r.number(m[1], m[2], m[3])
		}
		if strings.HasPrefix(rest, "autonumber ") {
			return start.refuse()
		}
	case rest == "end":
		return r.closeFrame(c)
	}
	if c.takeMatch(boxStart) != nil {
		if len(r.open) > 0 {
			return start.unexpected()
		}
		r.box = &openBox{statement: start}
		if fill, transparency, ok := readShade(c); ok {
			r.box.group.Fill, r.box.group.Transparency = fill, transparency
		}
		r.box.group.Label = messageLabel(c.rest())
		return nil
	}
	if c.takeMatch(regionStart) != nil {
		return r.startRegion(c, start)
	}
	if m := c.takeMatch(frameStart); m != nil {
		section := sequence.Section{Label: messageLabel(c.rest())}
		r.open = append(r.open, openFrame{frame: sequence.Frame{Kind: frameKinds[m[1]], Sections: []sequence.Section{section}}, statement: start})
		return nil
	}
	if m := c.takeMatch(sectionStart); m != nil {
		n := len(r.open)
		if n == 0 || r.open[n-1].frame.Kind != sectionOf[m[1]] {
			return start.unexpected()
		}
		f := &r.open[n-1].frame
		f.Sections = append(f.Sections, sequence.Section{Label: messageLabel(c.rest())})
		return nil
	}
	if declaration.MatchString(rest) || destruction.MatchString(rest) {
		return r.readParticipant(c)
	}
	if names, _, _ := strings.Cut(rest, ":"); strings.Contains(names, "@{") || strings.Contains(names, "()") {
		return c.refuse()
	}
	if m := c.takeMatch(activation); m != nil {
		change := sequence.Start
		if m[1] == "deactivate" {
			change = sequence.End
		}
		return r.activate(m[2], change, start)
	}
	if m := c.takeMatch(sequenceNote); m != nil {
		return r.note(m[1], m[2], m[3], start)
	}
	if m := c.takeMatch(sequenceTitle); m != nil {
		r.diagram.Title = label(m[1])
		return nil
	}
	m := c.takeMatch(sequenceMessage)
	if m == nil {
		if halfArrow.MatchString(rest) {
			return c.refuse()
		}
		return c.unexpected()
	}
	return r.message(m, start)
}

func (r *sequenceReader) closeFrame(c *cursor) error {
	if len(r.open) == 0 {
		return c.unexpected()
	}
	done := r.open[len(r.open)-1]
	r.open = r.open[:len(r.open)-1]
	if done.region != nil {
		done.region.Steps = done.frame.Sections[0].Steps
		r.add(*done.region)
		return nil
	}
	r.add(done.frame)
	return nil
}

func (r *sequenceReader) startRegion(c *cursor, start cursor) error {
	region := &sequence.Region{}
	if !c.done() {
		var ok bool
		if region.Fill, region.Transparency, ok = readShade(c); !ok {
			return c.unsupported()
		}
		if err := c.expectEnd(); err != nil {
			return err
		}
	}
	r.open = append(r.open, openFrame{frame: sequence.Frame{Sections: []sequence.Section{{}}}, region: region, statement: start})
	return nil
}

// message reads the parts of sequenceMessage.
func (r *sequenceReader) message(m []string, statement cursor) error {
	look := messageLooks[m[2]]
	message := sequence.Message{From: m[1], To: m[4], Text: messageLabel(m[5]), Line: look.line, Head: look.head, Tail: look.tail}
	if err := r.join(&message, statement); err != nil {
		return err
	}
	r.add(message)
	if err := r.doc.edges.add(); err != nil {
		return err
	}
	switch m[3] {
	case "+":
		return r.activate(message.To, sequence.Start, statement)
	case "-":
		return r.activate(message.From, sequence.End, statement)
	}
	return nil
}

func (r *sequenceReader) note(side, participants, text string, statement cursor) error {
	n := sequence.Note{Text: messageLabel(text)}
	for id := range strings.SplitSeq(participants, ",") {
		if id = strings.TrimSpace(id); id == "" {
			return statement.unexpected()
		}
		n.Over = append(n.Over, id)
	}
	switch side[0] {
	case 'l':
		n.Side = sequence.LeftOf
	case 'r':
		n.Side = sequence.RightOf
	}
	if len(n.Over) > 2 || n.Side != sequence.Over && len(n.Over) > 1 {
		return statement.unexpected()
	}
	if err := r.mention(statement, n.Over...); err != nil {
		return err
	}
	r.add(n)
	return nil
}

// join takes what earlier statements say of the participants of a message.
func (r *sequenceReader) join(m *sequence.Message, statement cursor) error {
	if p := r.created.participant; p != "" {
		if m.To != p || m.From == p {
			return statement.unexpected()
		}
		m.Creates = true
		r.created = pending{}
	}
	if err := r.mention(statement, m.From, m.To); err != nil {
		return err
	}
	if p := r.ends.participant; p != "" {
		switch p {
		case m.To:
			m.Destroys = sequence.Receiver
		case m.From:
			m.Destroys = sequence.Sender
		default:
			return statement.unexpected()
		}
		r.ended[p] = true
	}
	r.ends = pending{}
	r.numbers.next += r.numbers.step
	return nil
}

// number reads the words after autonumber.
func (r *sequenceReader) number(first, start, step string) error {
	n := &r.numbers
	fromStart := !n.written && !n.shown && first == ""
	resumed := first != "" || !n.shown
	n.written, n.shown = true, first != "off"
	for _, count := range []struct {
		written string
		value   *int
	}{{start, &n.next}, {step, &n.step}} {
		if count.written == "" {
			continue
		}
		value, err := strconv.Atoi(count.written)
		if err != nil {
			return err
		}
		*count.value = value
	}
	switch {
	case !n.shown:
		r.add(sequence.Number{})
	case fromStart:
		r.diagram.Numbering = sequence.Numbered
	case resumed:
		r.add(sequence.Number{Start: n.next, Step: n.step})
	}
	return nil
}

// readInBox reads the statements that a box can hold.
func (r *sequenceReader) readInBox(c *cursor) error {
	rest := c.rest()
	if rest != "end" {
		if !declaration.MatchString(rest) {
			return c.unexpected()
		}
		return r.readParticipant(c)
	}
	done := r.box
	r.box = nil
	members := done.group.Participants
	if len(members) == 0 {
		return done.statement.refuse()
	}
	first := len(r.diagram.Participants)
	last := 0
	for _, id := range members {
		first, last = min(first, r.declared(id)), max(last, r.declared(id))
	}
	if last-first >= len(members) {
		return done.statement.refuse()
	}
	r.diagram.Groups = append(r.diagram.Groups, done.group)
	return nil
}

func (r *sequenceReader) grouped(id string) bool {
	return slices.ContainsFunc(r.diagram.Groups, func(g sequence.Group) bool { return slices.Contains(g.Participants, id) })
}

// readParticipant reads a declaration, with or without create, or the end of a participant.
func (r *sequenceReader) readParticipant(c *cursor) error {
	start := *c
	if m := c.takeMatch(destruction); m != nil {
		if r.ends.participant != "" || !r.known(m[1]) || r.ended[m[1]] {
			return start.unexpected()
		}
		r.ends = pending{m[1], start}
		return nil
	}
	m := c.takeMatch(declaration)
	p := sequence.Participant{ID: m[3], Kind: participantKinds[m[2]]}
	if strings.Contains(p.ID, "@{") || strings.Contains(p.ID, "()") {
		return start.refuse()
	}
	for written := strings.TrimSpace(m[4]); written != ""; {
		s := participantSetting.FindStringSubmatch(written)
		if s == nil {
			return start.refuse()
		}
		written = strings.TrimSpace(written[len(s[0]):])
		value := s[2] + s[3] + s[4]
		switch s[1] {
		case "alias":
			p.Label = label(value)
		case "type":
			kind, known := participantKinds[value]
			if !known {
				return start.refuse()
			}
			p.Kind = kind
		default:
			return start.refuse()
		}
	}
	if m[5] != "" {
		p.Label = messageLabel(m[5])
	}
	if m[1] != "" {
		if r.created.participant != "" || r.known(p.ID) {
			return start.unexpected()
		}
		r.created = pending{p.ID, start}
	}
	if r.box != nil {
		if r.grouped(p.ID) {
			return start.unexpected()
		}
		if !slices.Contains(r.box.group.Participants, p.ID) {
			r.box.group.Participants = append(r.box.group.Participants, p.ID)
		}
	}
	r.declare(p)
	return nil
}

func (r *sequenceReader) known(id string) bool {
	return r.declared(id) >= 0 || slices.Contains(r.used, id)
}

// messageLabel is label without the prefix that turns wrapping on or off, because every text is wrapped to the width of
// its output.
func messageLabel(written string) string {
	written = strings.TrimSpace(written)
	return label(written[len(wrapPrefix.FindString(written)):])
}

var shade = regexp.MustCompile(`^(?:(rgb|hsl)a?\(([^(),]*,[^(),]*,[^(),]*)(?:,\s*([\d.]+)(%?)\s*)?\)|#[0-9a-fA-F]{3,6}\b|[a-zA-Z]+)(?:\s+|$)`)

// readShade takes a colour, which can be transparent. It takes nothing when none stands at the cursor.
func readShade(c *cursor) (fill diagram.Color, transparency int, ok bool) {
	at := *c
	m := at.takeMatch(shade)
	if m == nil {
		return fill, 0, false
	}
	if strings.EqualFold(strings.TrimSpace(m[0]), "transparent") {
		*c = at
		return fill, 100, true
	}
	written := source(strings.TrimSpace(m[0]))
	if m[1] != "" {
		written = source(m[1] + "(" + m[2] + ")")
	}
	color := newCursor(written, 0, offset(len(written)))
	fill, known := readColor(&color)
	if !known || !color.done() {
		return fill, 0, false
	}
	if m[3] != "" {
		opacity, err := strconv.ParseFloat(m[3], 64)
		if m[4] != "" {
			opacity /= 100
		}
		if err != nil || opacity > 1 {
			return fill, 0, false
		}
		transparency = 100 - int(math.Round(100*opacity))
	}
	*c = at
	return fill, transparency, true
}

func (r *sequenceReader) activate(participant string, change sequence.Change, statement cursor) error {
	if change == sequence.Start {
		r.active[participant]++
	} else if r.active[participant]--; r.active[participant] < 0 {
		return statement.unexpected()
	}
	if change == sequence.Start || !r.ended[participant] {
		if err := r.mention(statement, participant); err != nil {
			return err
		}
	}
	r.add(sequence.Activation{Participant: participant, Change: change})
	return nil
}

// mention notes the participants that a statement uses, in the order of their first use. It refuses one that has
// ended, or that the next message creates.
func (r *sequenceReader) mention(statement cursor, ids ...string) error {
	for _, id := range ids {
		if r.ended[id] || id == r.created.participant {
			return statement.unexpected()
		}
		if !slices.Contains(r.used, id) {
			r.used = append(r.used, id)
		}
	}
	return nil
}

// declare adds a participant after those already used, or replaces the known one with that ID, which keeps what the new
// statement leaves out.
func (r *sequenceReader) declare(p sequence.Participant) {
	for _, id := range r.used {
		if r.declared(id) < 0 {
			r.diagram.Participants = append(r.diagram.Participants, sequence.Participant{ID: id})
		}
	}
	r.used = nil
	if i := r.declared(p.ID); i >= 0 {
		if known := r.diagram.Participants[i]; p.Label == "" {
			p.Label, p.Kind = known.Label, cmp.Or(p.Kind, known.Kind)
		}
		r.diagram.Participants[i] = p
		return
	}
	r.diagram.Participants = append(r.diagram.Participants, p)
}

func (r *sequenceReader) declared(id string) int {
	return slices.IndexFunc(r.diagram.Participants, func(p sequence.Participant) bool { return p.ID == id })
}
