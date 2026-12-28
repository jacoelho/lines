package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/eventmodel"
)

var eventModelGrammar = grammar{read: readEventModel, section: "eventmodeling", looks: []string{"padding", "rowHeight", "curve"}}

var (
	eventFrame  = regexp.MustCompile(`^(?:(tf|timeframe)|rf|resetframe)\b`)
	eventNumber = regexp.MustCompile(`^\d{1,3}`)
	eventName   = regexp.MustCompile(`^[A-Za-z_]\w*`)
	eventUndraw = regexp.MustCompile(`^(?:entity|note|gwt)\b`)
	eventData   = regexp.MustCompile(`^data\b`)
	eventType   = regexp.MustCompile("^`\\s*(?:json|jsobj|figma|salt|uri|md|html|text)\\s*`")
	eventInline = regexp.MustCompile(`^(?:\{(.*)\}|"(.*)"|'(.*)')`)
	eventBlock  = regexp.MustCompile(`(?s)^\{[\t ]*\r?\n(?:(.*?)\n)??\}(?:\s|$)`)
)

var eventKinds = map[string]eventmodel.Kind{
	"ui":  eventmodel.UI,
	"pcr": eventmodel.Processor, "processor": eventmodel.Processor,
	"cmd": eventmodel.Command, "command": eventmodel.Command,
	"rmo": eventmodel.ReadModel, "readmodel": eventmodel.ReadModel,
	"evt": eventmodel.Event, "event": eventmodel.Event,
}

// eventReader reads words from the whole text, because a line break separates words as a space does.
type eventReader struct {
	doc    document
	c      cursor
	title  string
	frames []eventmodel.Frame
	known  map[string]bool // the numbers of the frames
	nearby string          // the nearest frame before the last one that is in another lane than the last one
	blocks map[string][]string
	shown  []shownBlock
}

// shownBlock is a frame that shows a block of data, which can stand below it.
type shownBlock struct {
	frame int
	name  string
	at    offset
}

func readEventModel(doc document) (diagram.Diagram, error) {
	r := eventReader{doc: doc, known: map[string]bool{}, blocks: map[string][]string{}}
	r.c = newCursor(doc.src, doc.afterKind.at, offset(len(doc.src)))
	for {
		if err := r.skip(); err != nil {
			return nil, err
		}
		if r.c.done() {
			break
		}
		if err := r.readStatement(); err != nil {
			return nil, err
		}
	}
	return r.diagram()
}

func (r *eventReader) diagram() (eventmodel.Diagram, error) {
	for _, s := range r.shown {
		lines, found := r.blocks[s.name]
		if !found {
			return eventmodel.Diagram{}, r.wrong(s.at)
		}
		r.frames[s.frame].Data = lines
	}
	return eventmodel.Diagram{Title: cmp.Or(r.title, r.doc.title), Accessible: r.doc.accessible, Frames: r.frames}, nil
}

// wrong reports the rest of a line as an error in the grammar.
func (r *eventReader) wrong(at offset) *Error {
	line := lineFrom(r.doc.src, at)
	return r.doc.src.fail(Syntax, at, line.rest())
}

func (r *eventReader) unsupported(at offset) *Error {
	line := lineFrom(r.doc.src, at)
	return line.unsupported()
}

// skip moves to the next word, past space and comments.
func (r *eventReader) skip() error {
	c := &r.c
	for {
		c.skipSpace()
		start := c.at
		switch {
		case c.take("%%{"):
			before := strings.TrimSpace(string(c.src[:start][strings.LastIndexByte(string(c.src[:start]), '\n')+1:]))
			if before != "" && !strings.HasSuffix(before, "}%%") {
				return r.unsupported(start)
			}
			c.takeUntil("}%%")
		case c.take("%%"), c.take("//"):
			c.takeWhile(func(r rune) bool { return r != '\n' })
		case c.take("/*"):
			if _, closed := c.takeUntil("*/"); !closed {
				return r.wrong(start)
			}
		default:
			return nil
		}
	}
}

// word takes what matches a pattern after space and comments.
func (r *eventReader) word(p *regexp.Regexp) (word string, at offset, err error) {
	if err := r.skip(); err != nil {
		return "", 0, err
	}
	at = r.c.at
	m := r.c.takeMatch(p)
	if m == nil {
		return "", at, r.wrong(at)
	}
	return m[0], at, nil
}

// sign takes a token after space and comments when it is there.
func (r *eventReader) sign(token string) (found bool, err error) {
	err = r.skip()
	return err == nil && r.c.take(token), err
}

func (r *eventReader) readStatement() error {
	c := &r.c
	line := lineFrom(c.src, c.at)
	for len(r.doc.body) > 0 && r.doc.body[0].start <= line.end {
		r.doc.next()
	}
	if found, err := r.doc.readAccessible(&line); err != nil {
		return err
	} else if found {
		r.doc.resume(c)
		return nil
	}
	if end := line.end; line.takeWord("title") {
		if _, err := line.dropComment(beforeComment); err != nil {
			return err
		}
		r.title = label(line.rest())
		c.at = end
		return nil
	}
	if m := c.takeMatch(eventFrame); m != nil {
		return r.readFrame(m[1] != "")
	}
	switch {
	case c.takeMatch(eventData) != nil:
		return r.readBlock()
	case eventUndraw.MatchString(c.rest()):
		return line.unsupported()
	}
	return line.unexpected()
}

func (r *eventReader) readFrame(inferred bool) error {
	number, at, err := r.word(eventNumber)
	if err != nil {
		return err
	}
	if r.known[number] {
		return r.wrong(at)
	}
	f := eventmodel.Frame{ID: number}
	kind, at, err := r.word(eventName)
	if err != nil {
		return err
	}
	if f.Kind = eventKinds[kind]; f.Kind == 0 {
		return r.wrong(at)
	}
	if err := r.readName(&f); err != nil {
		return err
	}
	if err := r.readSources(&f, inferred); err != nil {
		return err
	}
	if err := r.readData(&f); err != nil {
		return err
	}
	r.known[number] = true
	r.frames = append(r.frames, f)
	return nil
}

func (r *eventReader) readName(f *eventmodel.Frame) error {
	name, start, err := r.word(eventName)
	if err != nil {
		return err
	}
	f.Name = name
	if found, err := r.sign("."); err != nil || !found {
		return err
	}
	if f.Name, _, err = r.word(eventName); err != nil {
		return err
	}
	f.Namespace = name
	if found, err := r.sign("."); err != nil || !found {
		return err
	}
	return r.unsupported(start)
}

// readSources reads the frames that lead to this one. Without any, the nearest frame in another lane does.
func (r *eventReader) readSources(f *eventmodel.Frame, inferred bool) error {
	for {
		found, err := r.sign("->>")
		if err != nil {
			return err
		}
		if !found {
			break
		}
		number, at, err := r.word(eventNumber)
		if err != nil {
			return err
		}
		if !r.known[number] {
			return r.wrong(at)
		}
		if !slices.Contains(f.Sources, number) {
			f.Sources = append(f.Sources, number)
		}
	}
	if n := len(r.frames); n > 0 && r.frames[n-1].Lane() != f.Lane() {
		r.nearby = r.frames[n-1].ID
	}
	if len(f.Sources) == 0 && inferred && r.nearby != "" {
		f.Sources = []string{r.nearby}
	}
	for range f.Sources {
		if err := r.doc.edges.add(); err != nil {
			return err
		}
	}
	return nil
}

func (r *eventReader) readData(f *eventmodel.Frame) error {
	shows, err := r.sign("[[")
	if err != nil {
		return err
	}
	if shows {
		name, at, err := r.word(eventName)
		if err != nil {
			return err
		}
		closed, err := r.sign("]]")
		if err != nil {
			return err
		}
		if !closed {
			return r.wrong(r.c.at)
		}
		r.shown = append(r.shown, shownBlock{frame: len(r.frames), name: name, at: at})
	}
	typed, err := r.readType()
	if err != nil {
		return err
	}
	m := r.c.takeMatch(eventInline)
	switch {
	case m != nil:
		f.Data = dataLines(m[1] + m[2] + m[3])
	case typed || strings.HasPrefix(r.c.rest(), "{"):
		return r.wrong(r.c.at)
	}
	return nil
}

// readType reads the type of data, which does not change the drawing.
func (r *eventReader) readType() (found bool, err error) {
	if err := r.skip(); err != nil {
		return false, err
	}
	if !strings.HasPrefix(r.c.rest(), "`") {
		return false, nil
	}
	if _, _, err := r.word(eventType); err != nil {
		return false, err
	}
	return true, r.skip()
}

func (r *eventReader) readBlock() error {
	name, at, err := r.word(eventName)
	if err != nil {
		return err
	}
	if _, found := r.blocks[name]; found {
		return r.wrong(at)
	}
	if _, err := r.readType(); err != nil {
		return err
	}
	start := r.c.at
	m := r.c.takeMatch(eventBlock)
	if m == nil {
		return r.wrong(start)
	}
	r.blocks[name] = dataLines(m[1])
	return nil
}

// dataLines returns the lines of data without the empty ones at both ends and the indent that all of them have.
func dataLines(text string) []string {
	const tab = "    "
	var lines []string
	indent, last := -1, 0
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\t", tab), "\n") {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if line == "" && len(lines) == 0 {
			continue
		}
		lines = append(lines, characters(line))
		if line == "" {
			continue
		}
		last = len(lines)
		if own := len(line) - len(strings.TrimLeft(line, " ")); indent < 0 || own < indent {
			indent = own
		}
	}
	lines = lines[:last]
	for i, line := range lines {
		lines[i] = line[min(indent, len(line)):]
	}
	return lines
}
