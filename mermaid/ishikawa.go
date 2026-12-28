package mermaid

import (
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/ishikawa"
)

var ishikawaGrammar = grammar{read: readIshikawa, section: "ishikawa", looks: []string{"diagramPadding"}}

// readIshikawa reads a text for each line. The indent of the effect has no meaning.
func readIshikawa(doc document) (diagram.Diagram, error) {
	d := ishikawa.Diagram{Title: doc.title}
	var causes []ishikawa.Cause
	var below [][]int
	var first []int
	var nesting indents
	header := doc.afterKind
	header.skipSpace()
	for line := &header; line != nil; line = doc.next() {
		if line.done() || line == &header && strings.HasPrefix(line.rest(), "%%") && !strings.HasPrefix(line.rest(), "%%{") {
			continue
		}
		text := label(line.rest())
		if d.Effect == "" {
			d.Effect = text
			continue
		}
		if parent, found := nesting.add(doc.src.column(line.at)); found {
			below[parent] = append(below[parent], len(causes))
		} else {
			first = append(first, len(causes))
		}
		causes, below = append(causes, ishikawa.Cause{Text: text}), append(below, nil)
	}
	if d.Effect == "" {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	for i := len(causes) - 1; i >= 0; i-- {
		for _, k := range below[i] {
			causes[i].Causes = append(causes[i].Causes, causes[k])
		}
	}
	for _, i := range first {
		d.Causes = append(d.Causes, causes[i])
	}
	return d, nil
}
