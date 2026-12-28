package mermaid

import (
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/mindmap"
)

var mindmapColoring = choice[mindmap.Coloring]{
	name:   "config.mindmap.colorBy",
	values: map[string]mindmap.Coloring{"branch": mindmap.ByBranch, "depth": mindmap.ByDepth},
}

var mindmapGrammar = grammar{
	read: readMindmap, section: "mindmap", looks: []string{"padding", "maxNodeWidth", "layoutAlgorithm"},
	accepts: mindmapColoring.accepts,
	colors: []themeVariable{
		{"git0", nodeFill},
		{"cScale1", series(0)}, {"cScale2", series(1)}, {"cScale3", series(2)}, {"cScale4", series(3)},
		{"cScale5", series(4)}, {"cScale6", series(5)}, {"cScale7", series(6)}, {"cScale8", series(7)},
		{"cScale9", series(8)},
	},
}

// mindmapFrames has a longer sign before the shorter one that it starts with.
var mindmapFrames = []struct {
	opening, closing string
	shape            mindmap.Shape
}{
	{"((", "))", mindmap.Circle},
	{"))", "((", mindmap.Bang},
	{"{{", "}}", mindmap.Hexagon},
	{"(", ")", mindmap.Rounded},
	{")", "(", mindmap.Cloud},
	{"[", "]", mindmap.Square},
}

var (
	mindmapIcon    = regexp.MustCompile(`(?i)^::icon\([^)]+\)`)
	mindmapClasses = regexp.MustCompile(`^:::.+$`)
	mindmapName    = regexp.MustCompile(`^[^()\[\]{}]+`)
	mindmapText    = regexp.MustCompile(`^[^()\]}]*`)
	// emphasis has the signs around bold words before those around italic ones.
	emphasis = []*regexp.Regexp{
		regexp.MustCompile(`(?s)\*\*(\S|\S.*?\S)\*\*`), regexp.MustCompile(`(?s)\b__(\S|\S.*?\S)__\b`),
		regexp.MustCompile(`\*([^*\s](?:[^*]*[^*\s])?)\*`), regexp.MustCompile(`\b_([^_\s](?:[^_]*[^_\s])?)_\b`),
	}
)

func readMindmap(doc document) (diagram.Diagram, error) {
	var topics []mindmap.Topic
	var below [][]int
	var nesting indents
	header := doc.afterKind
	header.skipSpace()
	for line := &header; line != nil; line = doc.next() {
		if line.done() || line == &header && strings.HasPrefix(line.rest(), "%%") && !strings.HasPrefix(line.rest(), "%%{") {
			continue
		}
		start := *line
		if len(topics) > 0 && (line.takeMatch(mindmapIcon) != nil || line.takeMatch(mindmapClasses) != nil) {
			if err := expectOnlyComment(line); err != nil {
				return nil, err
			}
			continue
		}
		column := doc.src.column(line.at)
		if line == &header {
			column -= doc.src.column(doc.afterKind.at) - 1
		}
		topic, err := doc.readTopic(line)
		if err != nil {
			return nil, err
		}
		parent, found := nesting.add(column)
		if !found && len(topics) > 0 {
			return nil, doc.src.fail(Syntax, start.at, start.rest())
		}
		if found {
			below[parent] = append(below[parent], len(topics))
		}
		topics, below = append(topics, topic), append(below, nil)
	}
	if len(topics) == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	for i := len(topics) - 1; i >= 0; i-- {
		for _, k := range below[i] {
			topics[i].Topics = append(topics[i].Topics, topics[k])
		}
	}
	return mindmap.Diagram{Title: doc.title, Coloring: mindmapColoring.lastOf(doc.settings), Root: topics[0]}, nil
}

// readTopic reads a text alone, or a text in the signs of a shape with an optional name before them.
func (d *document) readTopic(c *cursor) (mindmap.Topic, error) {
	if strings.HasPrefix(c.rest(), ":::") || mindmapIcon.MatchString(c.rest()) {
		return mindmap.Topic{}, c.unexpected()
	}
	name := c.takeMatch(mindmapName)
	if c.done() {
		return mindmap.Topic{Text: label(name[0])}, nil
	}
	open := *c
	for _, frame := range mindmapFrames {
		if !c.take(frame.opening) {
			continue
		}
		text, err := d.readTopicText(c, open)
		if err != nil {
			return mindmap.Topic{}, err
		}
		if !c.take(frame.closing) {
			return mindmap.Topic{}, c.unexpected()
		}
		if text == "" {
			return mindmap.Topic{}, open.unexpected()
		}
		return mindmap.Topic{Text: text, Shape: frame.shape}, expectOnlyComment(c)
	}
	return mindmap.Topic{}, c.unexpected()
}

// readTopicText reads what stands in a shape, which can go on over several lines. A scene has no text that is bold in
// part, so a Markdown string loses the signs around its bold and italic words.
func (d *document) readTopicText(c *cursor, open cursor) (string, error) {
	closing := ""
	switch {
	case c.take("\"`"):
		closing = "`\""
	case c.take(`"`):
		closing = `"`
	}
	ends := func(text string) bool {
		if closing == "" {
			return strings.ContainsAny(text, "()]}")
		}
		return strings.Contains(text, closing)
	}
	for last := *c; !ends(last.rest()); last.end = c.end {
		last.at = c.end
		if !d.joinNext(c) {
			return "", open.unexpected()
		}
	}
	var text string
	if closing == "" {
		text = c.takeMatch(mindmapText)[0]
	} else {
		text, _ = c.takeUntil(closing)
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	text = strings.Join(lines, "\n")
	if closing == "`\"" {
		text = withoutEmphasis(text)
	}
	return label(text), nil
}

func withoutEmphasis(text string) string {
	for _, signs := range emphasis {
		text = signs.ReplaceAllString(text, "$1")
	}
	return text
}

func expectOnlyComment(c *cursor) error {
	c.skipSpace()
	if _, err := c.dropComment(beforeComment); err != nil {
		return err
	}
	return c.expectEnd()
}
