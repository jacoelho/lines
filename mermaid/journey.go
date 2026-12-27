package mermaid

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/journey"
)

var journeyGrammar = grammar{
	read: readJourney, section: "journey",
	looks: []string{
		"diagramMarginX", "diagramMarginY", "leftMargin", "maxLabelWidth", "width", "height", "boxMargin", "boxTextMargin", "noteMargin",
		"messageMargin", "messageAlign", "bottomMarginAdj", "rightAngles", "taskFontSize", "taskFontFamily", "taskMargin",
		"activationWidth", "textPlacement", "actorColours", "sectionFills", "sectionColours", "titleColor", "titleFontFamily", "titleFontSize",
	},
	colors: []themeVariable{
		{"fillType0", series(0)}, {"fillType1", series(1)}, {"fillType2", series(2)}, {"fillType3", series(3)},
		{"fillType4", series(4)}, {"fillType5", series(5)}, {"fillType6", series(6)}, {"fillType7", series(7)},
	},
}

var (
	journeyTitle = regexp.MustCompile(`^(?:#\w+;|[^#;])+`)
	journeyText  = regexp.MustCompile(`^(?:#\w+;|[^#;:])+`)
	journeyWord  = regexp.MustCompile(`(?i)^journey\b`)
	plainNumber  = regexp.MustCompile(`^[+-]?\d+(?:\.\d+)?$`)
)

func readJourney(doc document) (diagram.Diagram, error) {
	var d journey.Diagram
	header := doc.afterKind
	header.skipSpace()
	if !header.done() && !header.atRemark() {
		return nil, header.unexpected()
	}
	title := ""
	for line := doc.next(); line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found || line.done() || line.atRemark() {
			continue
		}
		if err := readJourneyStatement(line, &d, &title); err != nil {
			return nil, err
		}
		if !line.atRemark() {
			if err := line.expectEnd(); err != nil {
				return nil, err
			}
		}
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

func readJourneyStatement(c *cursor, d *journey.Diagram, title *string) error {
	whole := *c
	if word := c.takeMatch(groupKeyword); word != nil {
		text, isTitle := journeyText, strings.EqualFold(word[1], "title")
		if isTitle {
			text = journeyTitle
		}
		name := takeJourneyText(c, text)
		if name == "" {
			return whole.unexpected()
		}
		if isTitle {
			*title = name
		} else {
			d.Sections = append(d.Sections, journey.Section{Name: name})
		}
		return nil
	}
	if journeyWord.MatchString(c.rest()) {
		return c.unexpected()
	}
	task := journey.Task{Name: takeJourneyText(c, journeyText)}
	if task.Name == "" || !c.take(":") {
		return c.unexpected()
	}
	c.skipSpace()
	score := *c
	written := takeJourneyText(c, journeyText)
	var err error
	if task.Score, err = strconv.Atoi(written); err != nil || task.Score < 0 || task.Score > journey.MaxScore {
		if plainNumber.MatchString(written) {
			return score.unsupported()
		}
		return score.unexpected()
	}
	if c.take(":") {
		if names := c.takeMatch(journeyText); names != nil {
			known := map[string]bool{"": true}
			for name := range strings.SplitSeq(names[0], ",") {
				if name = label(name); !known[name] {
					known[name] = true
					task.Actors = append(task.Actors, name)
				}
			}
		}
	}
	if len(d.Sections) == 0 {
		d.Sections = append(d.Sections, journey.Section{})
	}
	section := &d.Sections[len(d.Sections)-1]
	section.Tasks = append(section.Tasks, task)
	return nil
}

func takeJourneyText(c *cursor, text *regexp.Regexp) string {
	if written := c.takeMatch(text); written != nil {
		return label(written[0])
	}
	return ""
}
