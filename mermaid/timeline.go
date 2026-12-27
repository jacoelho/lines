package mermaid

import (
	"cmp"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/timeline"
)

var timelineGrammar = grammar{
	read: readTimeline, section: "timeline",
	looks: []string{
		"disableMulticolor", "diagramMarginX", "diagramMarginY", "leftMargin", "width", "height", "padding", "boxMargin", "boxTextMargin",
		"noteMargin", "messageMargin", "messageAlign", "bottomMarginAdj", "rightAngles", "taskFontSize", "taskFontFamily", "taskMargin",
		"activationWidth", "textPlacement", "actorColours", "sectionFills", "sectionColours",
	},
	colors: []themeVariable{
		{"cScale0", series(0)}, {"cScale1", series(1)}, {"cScale2", series(2)}, {"cScale3", series(3)}, {"cScale4", series(4)},
		{"cScale5", series(5)}, {"cScale6", series(6)}, {"cScale7", series(7)}, {"cScale8", series(8)},
	},
}

var (
	timelineHeader = regexp.MustCompile(`(?i)^(LR|TD)\b`)
	timelinePeriod = regexp.MustCompile(`^(?:#\w+;|[^#:])+`)
	timelineWord   = regexp.MustCompile(`(?i)^timeline\b`)
	// groupKeyword starts the statements that a timeline and a journey share.
	groupKeyword = regexp.MustCompile(`(?i)^(title|section)(?:\s+|$)`)
)

func readTimeline(doc document) (diagram.Diagram, error) {
	var d timeline.Diagram
	header := doc.afterKind
	header.skipSpace()
	if way := header.takeMatch(timelineHeader); way != nil {
		if strings.EqualFold(way[1], "TD") {
			d.Direction = timeline.Down
		}
		header.skipSpace()
	}
	if !header.done() && !header.atRemark() {
		return nil, header.unsupported()
	}
	title := ""
	for line := doc.next(); line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found || line.done() || line.atRemark() {
			continue
		}
		if err := readTimelineStatement(line, &d, &title); err != nil {
			return nil, err
		}
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

func readTimelineStatement(c *cursor, d *timeline.Diagram, title *string) error {
	whole := *c
	if word := c.takeMatch(groupKeyword); word != nil {
		if strings.EqualFold(word[1], "title") {
			if *title = label(c.rest()); *title == "" {
				return whole.unexpected()
			}
			return nil
		}
		name := label(c.takeWhile(func(r rune) bool { return r != ':' }))
		if name == "" {
			return whole.unexpected()
		}
		d.Sections = append(d.Sections, timeline.Section{Name: name})
		return c.expectEnd()
	}
	if timelineWord.MatchString(c.rest()) {
		return c.unexpected()
	}
	if written := c.takeMatch(timelinePeriod); written != nil {
		name := label(written[0])
		if name == "" {
			return whole.unexpected()
		}
		if len(d.Sections) == 0 {
			d.Sections = append(d.Sections, timeline.Section{})
		}
		section := &d.Sections[len(d.Sections)-1]
		section.Periods = append(section.Periods, timeline.Period{Name: name})
		if c.atRemark() {
			return nil
		}
	}
	for !c.done() {
		event, err := takeEvent(c)
		if err != nil {
			return err
		}
		if len(d.Sections) == 0 || len(d.Sections[len(d.Sections)-1].Periods) == 0 {
			return whole.unexpected()
		}
		periods := d.Sections[len(d.Sections)-1].Periods
		last := &periods[len(periods)-1]
		last.Events = append(last.Events, event)
	}
	return nil
}

// takeEvent takes a colon with a space after it, and the text up to the next one. Another colon, as in 12:30, is text.
func takeEvent(c *cursor) (string, error) {
	open := *c
	if !startsEvent(c.rest()) {
		return "", c.unexpected()
	}
	c.take(":")
	rest := c.rest()
	end := 0
	for end < len(rest) && !startsEvent(rest[end:]) {
		end++
	}
	c.at += offset(end)
	event := label(rest[:end])
	if event == "" {
		return "", open.unexpected()
	}
	return event, nil
}

func startsEvent(text string) bool {
	after, found := strings.CutPrefix(text, ":")
	next, _ := utf8.DecodeRuneInString(after)
	return found && (after == "" || unicode.IsSpace(next))
}
