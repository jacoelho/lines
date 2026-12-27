package mermaid

import (
	"regexp"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/sequence"
)

type sequenceReader struct {
	doc     document
	diagram sequence.Diagram
	open    []openFrame
	active  map[string]activations
	used    []string // participants, in the order of their first use
}

// activations counts those of one participant that have not ended.
type activations int

type openFrame struct {
	frame     sequence.Frame
	statement cursor
}

var sequenceGrammar = grammar{read: readSequence, section: "sequence", accepts: acceptsSequenceSetting, looks: []string{
	"diagramMarginX", "diagramMarginY", "actorMargin", "width", "height", "boxMargin", "boxTextMargin", "noteMargin",
	"messageMargin", "messageAlign", "noteAlign", "bottomMarginAdj", "rightAngles", "wrapPadding", "labelBoxWidth",
	"labelBoxHeight", "activationWidth", "actorFontSize", "actorFontFamily", "actorFontWeight", "noteFontSize",
	"noteFontFamily", "noteFontWeight", "messageFontSize", "messageFontFamily", "messageFontWeight",
	"forceMenus",
}, colors: []themeVariable{
	{"actorBkg", nodeFill}, {"actorBorder", nodeStroke}, {"actorTextColor", nodeText}, {"signalColor", line},
	{"signalTextColor", mutedText},
}}

func readSequence(doc document) (diagram.Diagram, error) {
	r := sequenceReader{doc: doc, diagram: sequence.Diagram{Title: doc.title, Rows: rowsOf(doc.settings)}, active: map[string]activations{}}
	if err := doc.afterKind.expectEnd(); err != nil {
		return nil, err
	}
	for line := r.doc.next(); line != nil; line = r.doc.next() {
		statements, err := r.doc.statements(line, flatText)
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
	r.diagram.Accessible = r.doc.accessible
	return r.diagram, nil
}

const mirrorActors = "config.sequence.mirrorActors"

var rowsByMirroring = map[string]sequence.Rows{"true": sequence.TopAndBottom, "false": sequence.TopOnly}

func acceptsSequenceSetting(s setting) bool {
	_, known := rowsByMirroring[s.value]
	return known && s.name() == mirrorActors
}

// rowsOf returns the rows that the last setting asks for, and both without one.
func rowsOf(settings []setting) sequence.Rows {
	rows := sequence.TopAndBottom
	for _, s := range settings {
		if s.name() == mirrorActors {
			rows = rowsByMirroring[s.value]
		}
	}
	return rows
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
	refusedSequenceStatement = regexp.MustCompile(`^(actor|create|destroy|box|rect|links?|properties|details)\s`)
	frameStart               = regexp.MustCompile(`^(loop|alt|opt|par|critical|break)(?:\s+|$)`)
	sectionStart             = regexp.MustCompile(`^(else|and|option)(?:\s+|$)`)
	declaration              = regexp.MustCompile(`^participant\s+(.+?)(?:\s+as\s+(.+))?$`)
	activation               = regexp.MustCompile(`^(activate|deactivate)\s+(.+)$`)
	sequenceNote             = regexp.MustCompile(`^(?i:note)\s+(over|left\s+of|right\s+of)\s+([^:]+):\s*(.*)$`)
	sequenceTitle            = regexp.MustCompile(`^title(?:\s*:\s*|\s+)(.+)$`)
	sequenceMessage          = regexp.MustCompile(`^([^:<>,+]+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:<>,+]+?)\s*:\s*(.*)$`)

	frameKinds = map[string]sequence.FrameKind{
		"loop": sequence.Loop, "alt": sequence.Alt, "opt": sequence.Opt,
		"par": sequence.Par, "critical": sequence.Critical, "break": sequence.Break,
	}
	sectionOf = map[string]sequence.FrameKind{"else": sequence.Alt, "and": sequence.Par, "option": sequence.Critical}

	messageLooks = map[string]struct {
		line sequence.Line
		head sequence.Head
	}{
		"->": {sequence.Solid, sequence.HeadNone}, "-->": {sequence.Dotted, sequence.HeadNone},
		"->>": {sequence.Solid, sequence.HeadArrow}, "-->>": {sequence.Dotted, sequence.HeadArrow},
		"-x": {sequence.Solid, sequence.HeadCross}, "--x": {sequence.Dotted, sequence.HeadCross},
	}
)

func (r *sequenceReader) read(c *cursor) error {
	start := *c
	rest := c.rest()
	switch {
	case refusedSequenceStatement.MatchString(rest):
		return c.refuse()
	case rest == "autonumber":
		r.diagram.Numbering = sequence.Numbered
		return nil
	case strings.HasPrefix(rest, "autonumber "):
		return c.refuse()
	case rest == "end":
		if len(r.open) == 0 {
			return c.unexpected()
		}
		done := r.open[len(r.open)-1].frame
		r.open = r.open[:len(r.open)-1]
		r.add(done)
		return nil
	}
	if m := c.takeMatch(frameStart); m != nil {
		section := sequence.Section{Label: label(c.rest())}
		r.open = append(r.open, openFrame{sequence.Frame{Kind: frameKinds[m[1]], Sections: []sequence.Section{section}}, start})
		return nil
	}
	if m := c.takeMatch(sectionStart); m != nil {
		n := len(r.open)
		if n == 0 || r.open[n-1].frame.Kind != sectionOf[m[1]] {
			return start.unexpected()
		}
		f := &r.open[n-1].frame
		f.Sections = append(f.Sections, sequence.Section{Label: label(c.rest())})
		return nil
	}
	if names, _, _ := strings.Cut(rest, ":"); strings.Contains(names, "@{") || strings.Contains(names, "()") {
		return c.refuse()
	}
	if m := c.takeMatch(declaration); m != nil {
		r.declare(sequence.Participant{ID: m[1], Label: label(m[2])})
		return nil
	}
	if m := c.takeMatch(activation); m != nil {
		change := sequence.Start
		if m[1] == "deactivate" {
			change = sequence.End
		}
		return r.activate(m[2], change, start)
	}
	if m := c.takeMatch(sequenceNote); m != nil {
		n := sequence.Note{Text: label(m[3])}
		for id := range strings.SplitSeq(m[2], ",") {
			if id = strings.TrimSpace(id); id == "" {
				return start.unexpected()
			}
			n.Over = append(n.Over, id)
		}
		switch m[1][0] {
		case 'l':
			n.Side = sequence.LeftOf
		case 'r':
			n.Side = sequence.RightOf
		}
		if len(n.Over) > 2 || n.Side != sequence.Over && len(n.Over) > 1 {
			return start.unexpected()
		}
		r.mention(n.Over...)
		r.add(n)
		return nil
	}
	if m := c.takeMatch(sequenceTitle); m != nil {
		r.diagram.Title = label(m[1])
		return nil
	}
	m := c.takeMatch(sequenceMessage)
	if m == nil {
		return c.unexpected()
	}
	look, known := messageLooks[m[2]]
	if !known {
		return start.refuse()
	}
	from, to := m[1], m[4]
	r.mention(from, to)
	r.add(sequence.Message{From: from, To: to, Text: label(m[5]), Line: look.line, Head: look.head})
	if err := r.doc.edges.add(); err != nil {
		return err
	}
	switch m[3] {
	case "+":
		return r.activate(to, sequence.Start, start)
	case "-":
		return r.activate(from, sequence.End, start)
	}
	return nil
}

func (r *sequenceReader) activate(participant string, change sequence.Change, statement cursor) error {
	if change == sequence.Start {
		r.active[participant]++
	} else if r.active[participant]--; r.active[participant] < 0 {
		return statement.unexpected()
	}
	r.mention(participant)
	r.add(sequence.Activation{Participant: participant, Change: change})
	return nil
}

// mention notes the participants that a statement uses, in the order of their first use.
func (r *sequenceReader) mention(ids ...string) {
	for _, id := range ids {
		if !slices.Contains(r.used, id) {
			r.used = append(r.used, id)
		}
	}
}

// declare adds a participant after those already used, or gives the known one with that ID its label.
func (r *sequenceReader) declare(p sequence.Participant) {
	for _, id := range r.used {
		if r.declared(id) < 0 {
			r.diagram.Participants = append(r.diagram.Participants, sequence.Participant{ID: id})
		}
	}
	r.used = nil
	if i := r.declared(p.ID); i >= 0 {
		r.diagram.Participants[i] = p
		return
	}
	r.diagram.Participants = append(r.diagram.Participants, p)
}

func (r *sequenceReader) declared(id string) int {
	return slices.IndexFunc(r.diagram.Participants, func(p sequence.Participant) bool { return p.ID == id })
}
