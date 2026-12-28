package mermaid

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/kanban"
)

// The address of tickets makes links, which no output has.
var kanbanGrammar = grammar{read: readKanban, section: "kanban", looks: []string{"padding", "sectionWidth", "ticketBaseUrl", "markdownAlwaysOn"}}

// kanbanShapes are the signs around the text of an item. Mermaid draws one shape for all of them. A sign comes before
// those that it starts with.
var kanbanShapes = [][2]string{{"((", "))"}, {"(-", "-)"}, {"-)", "(-"}, {"))", "(("}, {"{{", "}}"}, {"[", "]"}, {"(", ")"}, {")", "("}}

var (
	kanbanID   = regexp.MustCompile(`^[^(\[){}@]+`)
	kanbanWord = regexp.MustCompile(`(?i)^kanban\b`)

	kanbanPriorities = map[string]kanban.Priority{
		"Very Low": kanban.VeryLow, "Low": kanban.Low, "Medium": kanban.Medium, "High": kanban.High, "Very High": kanban.VeryHigh,
	}
)

func readKanban(doc document) (diagram.Diagram, error) {
	d := kanban.Diagram{Title: doc.title}
	header := doc.afterKind
	if err := header.expectEndOrComment(); err != nil {
		return nil, err
	}
	columns := -1
	for line := doc.next(); line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found || line.done() {
			continue
		}
		in := int(line.start) - 1 - strings.LastIndexByte(string(doc.src[:line.start]), '\n')
		if columns < 0 {
			columns = in
		}
		if in < columns {
			return nil, line.unexpected()
		}
		text, err := readKanbanItem(line)
		if err != nil {
			return nil, err
		}
		if in == columns {
			if strings.HasPrefix(line.rest(), "@{") {
				return nil, line.unsupported()
			}
			d.Columns = append(d.Columns, kanban.Column{Title: text})
		} else {
			if strings.HasPrefix(line.rest(), "@{") {
				doc.joinOpened(line)
			}
			card := kanban.Card{Text: text}
			if err := readKanbanData(line, &card); err != nil {
				return nil, err
			}
			column := &d.Columns[len(d.Columns)-1]
			column.Cards = append(column.Cards, card)
		}
		if err := line.expectEndOrComment(); err != nil {
			return nil, err
		}
	}
	d.Accessible = doc.accessible
	return d, nil
}

func (c *cursor) expectEndOrComment() error {
	c.skipSpace()
	if strings.HasPrefix(c.rest(), "%%") && !strings.HasPrefix(c.rest(), "%%{") {
		return nil
	}
	return c.expectEnd()
}

// readKanbanItem reads an ID, a text between signs, or both, and returns the text to draw.
func readKanbanItem(c *cursor) (string, error) {
	if strings.HasPrefix(c.rest(), ":::") || strings.HasPrefix(c.rest(), "::icon(") {
		return "", c.unsupported()
	}
	if kanbanWord.MatchString(c.rest()) {
		return "", c.unexpected()
	}
	whole := *c
	id := ""
	if written := c.takeMatch(kanbanID); written != nil {
		id = label(written[0])
		if strings.HasSuffix(written[0], "-") && strings.HasPrefix(c.rest(), ")") {
			c.at-- // the sign -) belongs to the shape
		}
	}
	for _, signs := range kanbanShapes {
		open := *c
		if !c.take(signs[0]) {
			continue
		}
		text, quoted, err := c.takeQuoted()
		if err != nil {
			return "", err
		}
		if !quoted {
			text = label(c.takeWhile(func(r rune) bool { return !strings.ContainsRune("()]}", r) }))
			if before, found := strings.CutSuffix(text, "-"); found && signs[1] == "-)" {
				text = strings.TrimSpace(before)
				c.at--
			}
		}
		if c.done() || text == "" {
			return "", open.unexpected()
		}
		if !c.take(signs[1]) {
			return "", c.unexpected()
		}
		c.skipSpace()
		return text, nil
	}
	if id == "" {
		return "", whole.unexpected()
	}
	return id, nil
}

// readKanbanData reads the blocks of data after a card.
func readKanbanData(c *cursor, card *kanban.Card) error {
	seen := map[string]bool{}
	for strings.HasPrefix(c.rest(), "@{") {
		c.take("@")
		fields, err := readFields(c, onlyScalars)
		if err != nil {
			return err
		}
		for _, f := range fields {
			key, value := f.name(), label(f.value)
			if seen[key] {
				return c.src.fail(Syntax, f.at, key)
			}
			seen[key] = true
			switch key {
			case "ticket":
				card.Ticket = value
			case "assigned":
				card.Assignee = value
			case "label":
				card.Text = cmp.Or(value, card.Text)
			case "priority":
				priority, known := kanbanPriorities[value]
				if !known && value != "" {
					return c.src.fail(Unsupported, f.valueAt, value)
				}
				card.Priority = priority
			default:
				return c.src.fail(Unsupported, f.at, key)
			}
		}
	}
	return nil
}
