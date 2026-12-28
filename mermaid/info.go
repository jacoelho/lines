package mermaid

import (
	"cmp"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
)

// infoVersion names the version of the syntax that this package reads.
const infoVersion = "Mermaid 13"

// infoGrammar reads the diagram that shows the version of Mermaid, which is one node here.
var infoGrammar = grammar{read: readInfo}

func readInfo(doc document) (diagram.Diagram, error) {
	title := doc.title
	header, first := doc.afterKind, true
	header.skipSpace()
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			first = false
			continue
		}
		if _, err := line.dropComment(beforeComment); err != nil {
			return nil, err
		}
		switch {
		case line.done():
			continue
		case first && line.takeWord("showInfo"):
			if err := line.expectEnd(); err != nil {
				return nil, err
			}
		case line.takeWord("title"):
			title = cmp.Or(label(line.rest()), doc.title)
		default:
			return nil, line.unexpected()
		}
		first = false
	}
	return flowchart.Diagram{
		Title: title, Accessible: doc.accessible,
		Nodes: []flowchart.Node{{ID: "info", Label: infoVersion, Shape: flowchart.Rounded}},
	}, nil
}
