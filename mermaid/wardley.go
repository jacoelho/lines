package mermaid

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/wardley"
)

var wardleyGrammar = grammar{
	read: readWardley, section: "wardley-beta",
	looks: []string{"width", "height", "padding", "nodeRadius", "nodeLabelOffset", "axisFontSize", "labelFontSize", "useMaxWidth", "showGrid"},
}

const wardleyWord = `(?:-*[A-Za-z0-9_()&])*`

var (
	wardleyKeyword = regexp.MustCompile(
		`^(title|size|evolution|anchor|component|evolve|pipeline|note|annotations|annotation|accelerator|deaccelerator)(?:\s+|(["'\[])|$)`)
	wardleyName      = regexp.MustCompile(`^(?:[A-Za-z]` + wardleyWord + `(?:\s+[A-Za-z(]` + wardleyWord + `)*|_(?:[-\w]*\w)?)`)
	wardleyShare     = regexp.MustCompile(`^(\d+)(?:\.(\d+))?`)
	wardleyInteger   = regexp.MustCompile(`^(?:0|[1-9]\d*)`)
	wardleySize      = regexp.MustCompile(`^\[\s*\d+\s*,\s*\d+\s*\]`)
	wardleyOffset    = regexp.MustCompile(`^label\s*\[\s*(?:-\s*)?\d+\s*,\s*(?:-\s*)?\d+\s*\]`)
	wardleySourcing  = regexp.MustCompile(`^\(\s*(build|buy|outsource|market)\s*\)`)
	wardleyInertia   = regexp.MustCompile(`^(?:\(\s*inertia\s*\)|inertia)`)
	wardleyPort      = regexp.MustCompile(`^\+(<>|>|<)`)
	wardleyArrow     = regexp.MustCompile(`^(?:-?->|(-\.->)|>|\+'([^']*)'(<>|>|<))`)
	wardleyTrend     = regexp.MustCompile(`^-\.-\s*\(`)
	wardleyFlows     = map[string]wardley.Flow{">": wardley.Forward, "<": wardley.Backward, "<>": wardley.BothWays}
	wardleySourcings = map[string]wardley.Sourcing{
		"build": wardley.Build, "buy": wardley.Buy, "outsource": wardley.Outsource, "market": wardley.Market,
	}
)

// wardleyRef is a name of a component where the text uses it, which can be before the component.
type wardleyRef struct {
	name string
	at   cursor
}

type wardleyPipeline struct {
	parent   wardleyRef
	variants []wardley.Variant
}

type wardleyEvolution struct {
	component wardleyRef
	to        wardley.Share
}

// wardleyMap collects a map, and what names components until all of them are known.
type wardleyMap struct {
	diagram    wardley.Diagram
	index      map[string]int // of the components, by name
	links      [][2]wardleyRef
	pipelines  []wardleyPipeline
	evolutions []wardleyEvolution
}

func readWardley(doc document) (diagram.Diagram, error) {
	m := wardleyMap{index: map[string]int{}}
	header := doc.afterKind
	header.skipSpace()
	header.start = header.at
	title := doc.title
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(gitText); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		start := *line
		word := line.takeMatch(wardleyKeyword)
		if word == nil {
			if err := doc.edges.add(); err != nil {
				return nil, err
			}
			if err := m.link(line); err != nil {
				return nil, err
			}
			continue
		}
		line.at -= offset(len(word[2]))
		var err error
		switch word[1] {
		case "title":
			title = cmp.Or(label(line.rest()), title)
		case "pipeline":
			err = m.pipeline(&doc, line, start)
		default:
			if err = m.read(line, word[1]); err == nil {
				err = line.expectEnd()
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if err := m.resolve(); err != nil {
		return nil, err
	}
	m.diagram.Title, m.diagram.Accessible = title, doc.accessible
	return m.diagram, nil
}

func (m *wardleyMap) read(c *cursor, word string) (err error) {
	switch word {
	case "size":
		if c.takeMatch(wardleySize) == nil {
			return c.unexpected()
		}
		return nil
	case "annotations":
		_, err := readWardleyPosition(c)
		return err
	case "evolution":
		return m.stages(c)
	case "note":
		var n wardley.Note
		if n.Text, err = readWardleyText(c); err != nil {
			return err
		}
		c.skipSpace()
		n.At, err = readWardleyPosition(c)
		m.diagram.Notes = append(m.diagram.Notes, n)
		return err
	case "annotation":
		return m.annotation(c)
	}
	name, err := readWardleyName(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	if word == "evolve" {
		to, err := readWardleyShare(c)
		m.evolutions = append(m.evolutions, wardleyEvolution{name, to})
		return err
	}
	at, err := readWardleyPosition(c)
	if err != nil {
		return err
	}
	switch word {
	case "accelerator":
		m.diagram.Forces = append(m.diagram.Forces, wardley.Force{Name: name.name, At: at})
	case "deaccelerator":
		m.diagram.Forces = append(m.diagram.Forces, wardley.Force{Name: name.name, At: at, Effect: wardley.Slows})
	case "anchor":
		m.component(wardley.Component{ID: name.name, Label: name.name, At: at, Kind: wardley.Anchor})
	case "component":
		part := wardley.Component{ID: name.name, Label: name.name, At: at}
		if err := skipWardleyOffset(c); err != nil {
			return err
		}
		if sourcing := c.takeMatch(wardleySourcing); sourcing != nil {
			part.Sourcing = wardleySourcings[sourcing[1]]
		}
		c.skipSpace()
		part.Inertia = c.takeMatch(wardleyInertia) != nil
		m.component(part)
	}
	return nil
}

// component adds a component. A later one with the same name takes the place of the first one in the list.
func (m *wardleyMap) component(c wardley.Component) {
	if i, twice := m.index[c.ID]; twice {
		m.diagram.Components[i] = c
		return
	}
	m.index[c.ID] = len(m.diagram.Components)
	m.diagram.Components = append(m.diagram.Components, c)
}

func (m *wardleyMap) stages(c *cursor) error {
	start := *c
	var stages []wardley.Stage
	for {
		name, err := readWardleyName(c)
		if err != nil {
			return err
		}
		stage := wardley.Stage{Name: name.name}
		c.skipSpace()
		if c.take("@") {
			c.skipSpace()
			at := *c
			if stage.End, err = readWardleyShare(c); err != nil {
				return err
			}
			if stage.End == 0 {
				return at.unexpected()
			}
			c.skipSpace()
		}
		if c.take("/") {
			c.skipSpace()
			second, err := readWardleyName(c)
			if err != nil {
				return err
			}
			stage.Name += "\n" + second.name
			c.skipSpace()
		}
		stages = append(stages, stage)
		if !c.take("->") {
			break
		}
		c.skipSpace()
	}
	if len(stages) < 2 {
		return c.unexpected()
	}
	if _, ok := wardley.Ends(stages); !ok {
		return start.unexpected()
	}
	m.diagram.Stages = stages
	return nil
}

func (m *wardleyMap) annotation(c *cursor) (err error) {
	at := *c
	number := c.takeMatch(wardleyInteger)
	if number == nil {
		return c.unexpected()
	}
	var a wardley.Annotation
	if a.Number, err = strconv.Atoi(number[0]); err != nil {
		return at.unsupported()
	}
	c.skipSpace()
	if !c.take(",") {
		return c.unexpected()
	}
	c.skipSpace()
	if a.At, err = readWardleyPosition(c); err != nil {
		return err
	}
	c.skipSpace()
	text, err := takePieString(c)
	a.Text = label(text)
	m.diagram.Annotations = append(m.diagram.Annotations, a)
	return err
}

// pipeline reads the variants of a component. A later pipeline of a component takes the place of the one before.
func (m *wardleyMap) pipeline(doc *document, c *cursor, start cursor) error {
	parent, err := readWardleyName(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	if !c.take("{") {
		return c.unexpected()
	}
	if err := c.expectEnd(); err != nil {
		return err
	}
	p, index := wardleyPipeline{parent: parent}, map[string]int{}
	for line := doc.next(); line != nil; line = doc.next() {
		if _, err := line.dropComment(gitText); err != nil {
			return err
		}
		if line.done() {
			continue
		}
		if len(p.variants) > 0 && line.take("}") {
			m.pipelines = append(m.pipelines, p)
			return line.expectEnd()
		}
		word := line.takeMatch(wardleyKeyword)
		if word == nil || word[1] != "component" {
			line.at = line.start
			return line.unexpected()
		}
		line.at -= offset(len(word[2]))
		name, err := readWardleyName(line)
		if err != nil {
			return err
		}
		line.skipSpace()
		v := wardley.Variant{ID: name.name, Label: name.name}
		if v.Evolution, err = readWardleyEvolution(line); err != nil {
			return err
		}
		if err := skipWardleyOffset(line); err != nil {
			return err
		}
		if err := line.expectEnd(); err != nil {
			return err
		}
		if i, twice := index[name.name]; twice {
			p.variants[i] = v
			continue
		}
		index[name.name] = len(p.variants)
		p.variants = append(p.variants, v)
	}
	return start.unexpected()
}

func (m *wardleyMap) link(c *cursor) (err error) {
	var ends [2]wardleyRef
	var l wardley.Link
	flow := func(at cursor, written string) error {
		if l.Flow != wardley.NoFlow && l.Flow != wardleyFlows[written] {
			return at.unsupported()
		}
		l.Flow = wardleyFlows[written]
		return nil
	}
	port := func() error {
		c.skipSpace()
		at := *c
		if m := c.takeMatch(wardleyPort); m != nil {
			c.skipSpace()
			return flow(at, m[1])
		}
		return nil
	}
	if ends[0], err = readWardleyName(c); err != nil {
		return err
	}
	if err := port(); err != nil {
		return err
	}
	if wardleyTrend.MatchString(c.rest()) {
		return c.unsupported()
	}
	at := *c
	if arrow := c.takeMatch(wardleyArrow); arrow != nil {
		l.Dashed, l.Label = arrow[1] != "", label(arrow[2])
		if arrow[3] != "" {
			if err := flow(at, arrow[3]); err != nil {
				return err
			}
		}
		c.skipSpace()
	}
	if ends[1], err = readWardleyName(c); err != nil {
		return err
	}
	if err := port(); err != nil {
		return err
	}
	at = *c
	if c.take(";") {
		text := label(c.rest())
		if text == "" {
			return at.unexpected()
		}
		if l.Label != "" {
			return at.unsupported()
		}
		l.Label, c.at = text, c.end
	}
	m.diagram.Links, m.links = append(m.diagram.Links, l), append(m.links, ends)
	return c.expectEnd()
}

// resolve finds the components that the text names. A variant goes by its name unless a component or an earlier variant
// has it.
func (m *wardleyMap) resolve() error {
	ids := map[string]struct{}{}
	for _, c := range m.diagram.Components {
		ids[c.ID] = struct{}{}
	}
	parts := m.diagram.Components
	for _, p := range m.pipelines {
		i, known := m.index[p.parent.name]
		if !known {
			return p.parent.at.unexpected()
		}
		if parts[i].Kind == wardley.Anchor {
			return p.parent.at.unsupported()
		}
		parts[i].Pipeline = p.variants
	}
	type place struct{ component, variant int }
	variants := map[string]place{}
	for i, c := range parts {
		for k := range c.Pipeline {
			v := &c.Pipeline[k]
			if _, twice := variants[v.Label]; !twice {
				variants[v.Label] = place{i, k}
			}
			base := v.ID
			for n := 1; ; n++ {
				if _, taken := ids[v.ID]; !taken {
					break
				}
				v.ID = c.ID + "." + base
				if n > 1 {
					v.ID = fmt.Sprintf("%s.%s#%d", c.ID, base, n)
				}
			}
			ids[v.ID] = struct{}{}
		}
	}
	for _, e := range m.evolutions {
		if i, known := m.index[e.component.name]; known {
			parts[i].EvolvesTo = &e.to
		} else if at, known := variants[e.component.name]; known {
			parts[at.component].Pipeline[at.variant].EvolvesTo = &e.to
		} else {
			return e.component.at.unexpected()
		}
	}
	for i, ends := range m.links {
		l := &m.diagram.Links[i]
		for k, id := range []*string{&l.From, &l.To} {
			ref := ends[k]
			if at, known := variants[ref.name]; known {
				*id = parts[at.component].Pipeline[at.variant].ID
			}
			if _, known := m.index[ref.name]; known {
				*id = ref.name
			}
			if *id == "" {
				return ref.at.unexpected()
			}
		}
		if l.From == l.To {
			return ends[1].at.unexpected()
		}
	}
	return nil
}

func readWardleyName(c *cursor) (wardleyRef, error) {
	at := *c
	if strings.HasPrefix(c.rest(), `"`) || strings.HasPrefix(c.rest(), "'") {
		name, err := readWardleyText(c)
		return wardleyRef{name, at}, err
	}
	name := c.takeMatch(wardleyName)
	if name == nil {
		return wardleyRef{}, c.unexpected()
	}
	return wardleyRef{strings.Join(strings.Fields(name[0]), " "), at}, nil
}

func readWardleyText(c *cursor) (string, error) {
	at := *c
	text, err := takePieString(c)
	if err != nil {
		return "", err
	}
	if text = label(text); text == "" {
		return "", at.unexpected()
	}
	return text, nil
}

func readWardleyPosition(c *cursor) (p wardley.Position, err error) {
	if !c.take("[") {
		return p, c.unexpected()
	}
	c.skipSpace()
	if p.Visibility, err = readWardleyShare(c); err != nil {
		return p, err
	}
	c.skipSpace()
	if !c.take(",") {
		return p, c.unexpected()
	}
	c.skipSpace()
	if p.Evolution, err = readWardleyShare(c); err != nil {
		return p, err
	}
	c.skipSpace()
	if !c.take("]") {
		return p, c.unexpected()
	}
	return p, nil
}

func readWardleyEvolution(c *cursor) (wardley.Share, error) {
	if !c.take("[") {
		return 0, c.unexpected()
	}
	c.skipSpace()
	s, err := readWardleyShare(c)
	if err != nil {
		return 0, err
	}
	c.skipSpace()
	if !c.take("]") {
		return 0, c.unexpected()
	}
	return s, nil
}

// readWardleyShare reads a number from 0 to 1. Mermaid takes a larger one as a percentage, which its documentation does
// not allow.
func readWardleyShare(c *cursor) (wardley.Share, error) {
	at := *c
	written := c.takeMatch(wardleyShare)
	if written == nil {
		return 0, c.unexpected()
	}
	whole, fraction := strings.TrimLeft(written[1], "0"), strings.TrimRight(written[2], "0")
	if whole == "1" && fraction == "" {
		return wardley.Whole, nil
	}
	if whole != "" {
		return 0, at.unsupported()
	}
	digits := fraction + "00000"
	s := wardley.Share(0)
	for _, digit := range digits[:4] {
		s = s*10 + wardley.Share(digit-'0')
	}
	if digits[4] >= '5' {
		s++
	}
	return s, nil
}

func skipWardleyOffset(c *cursor) error {
	c.skipSpace()
	if strings.HasPrefix(c.rest(), "label") && c.takeMatch(wardleyOffset) == nil {
		return c.unexpected()
	}
	c.skipSpace()
	return nil
}
