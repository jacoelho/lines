package mermaid

import (
	"cmp"
	"regexp"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/cynefin"
)

var cynefinDescriptions = choice[cynefin.Descriptions]{
	name:   "config.cynefin.showDomainDescriptions",
	values: map[string]cynefin.Descriptions{"true": cynefin.DescriptionsShown, "false": cynefin.DescriptionsHidden},
}

var cynefinGrammar = grammar{
	read: readCynefin, section: "cynefin", looks: []string{"width", "height", "padding", "boundaryAmplitude", "seed"},
	accepts: cynefinDescriptions.accepts,
}

// cynefinStatement is what stands before a comment: texts in quotes, in which %% is text, and all else up to it.
var cynefinStatement = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[^"'%]|%[^%])*`)

var cynefinDomain = regexp.MustCompile(`^(complex|complicated|clear|chaotic|confusion)\b\s*`)

var cynefinDomains = map[string]cynefin.Domain{
	"complex": cynefin.Complex, "complicated": cynefin.Complicated, "clear": cynefin.Clear, "chaotic": cynefin.Chaotic,
	"confusion": cynefin.Confusion,
}

func readCynefin(doc document) (diagram.Diagram, error) {
	d := cynefin.Diagram{Descriptions: cynefinDescriptions.lastOf(doc.settings)}
	items := map[string]*[]string{
		"complex": &d.Complex, "complicated": &d.Complicated, "clear": &d.Clear, "chaotic": &d.Chaotic, "confusion": &d.Confusion,
	}
	var title string
	var open *[]string
	header := doc.afterKind
	header.skipSpace()
	header.start = header.at
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(cynefinStatement); err != nil {
			return nil, err
		}
		if line.takeWord("title") {
			title = label(line.rest())
			continue
		}
		if name := line.takeMatch(cynefinDomain); name != nil {
			if line.take("-->") {
				t, err := readTransition(line, cynefinDomains[name[1]])
				if err != nil {
					return nil, err
				}
				open = nil
				if t.From == t.To {
					continue
				}
				if err := doc.edges.add(); err != nil {
					return nil, err
				}
				d.Transitions = append(d.Transitions, t)
				continue
			}
			open = items[name[1]]
			*open = nil
		}
		for !line.done() {
			if open == nil {
				return nil, line.unexpected()
			}
			item, err := takePieString(line)
			if err != nil {
				return nil, err
			}
			*open = append(*open, label(item))
			line.skipSpace()
		}
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

// readTransition reads what follows the arrow.
func readTransition(c *cursor, from cynefin.Domain) (cynefin.Transition, error) {
	c.skipSpace()
	to := c.takeMatch(cynefinDomain)
	if to == nil {
		return cynefin.Transition{}, c.unexpected()
	}
	t := cynefin.Transition{From: from, To: cynefinDomains[to[1]]}
	if c.take(":") {
		c.skipSpace()
		text, err := takePieString(c)
		if err != nil {
			return cynefin.Transition{}, err
		}
		t.Label = label(text)
	}
	return t, c.expectEnd()
}
