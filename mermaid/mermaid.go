// Package mermaid reads Mermaid text into the diagrams of this module.
package mermaid

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/limit"
)

// DefaultMaxBytes is the most text that Parse reads when Options has no other limit.
const DefaultMaxBytes = 50_000

// Options limit the input. A zero field means the default: DefaultMaxBytes and 5,000 edges.
type Options struct{ MaxBytes, MaxEdges int }

// Reason says why text was refused.
type Reason int

// The reasons.
const (
	Syntax      Reason = iota + 1 // the text breaks the grammar
	Unsupported                   // the text is Mermaid that this package does not read
)

func (r Reason) String() string {
	switch r {
	case Syntax:
		return "syntax error"
	case Unsupported:
		return "not supported"
	}
	return fmt.Sprintf("Reason(%d)", int(r))
}

// Error reports text that is not a valid or supported diagram. Line and Column count from 1, Column in characters.
type Error struct {
	Reason       Reason
	Line, Column int
	Text         string // the statement or the unexpected text
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d, column %d: %v: %q", e.Line, e.Column, e.Reason, e.Text)
}

// IgnoredError lists the settings of colours, the properties of styles, the labels of symbols, the shapes of subgraphs and
// the looks of actors that have no effect because they cannot be drawn, in the order of the text. Parse returns it
// together with the complete diagram, so a caller can ignore it and use the diagram.
type IgnoredError struct{ Settings []*Error }

func (e *IgnoredError) Error() string {
	texts := make([]string, len(e.Settings))
	for i, s := range e.Settings {
		texts[i] = s.Error()
	}
	noun := "settings"
	if len(texts) == 1 {
		noun = "setting"
	}
	return fmt.Sprintf("%d %s ignored: %s", len(texts), noun, strings.Join(texts, "; "))
}

// grammar is what one kind of diagram makes of a document.
type grammar struct {
	read    func(document) (diagram.Diagram, error)
	section string             // of the settings, which holds those of the kind
	looks   []string           // settings of the section that have no effect, each with all settings below it
	colors  []themeVariable    // of this kind only
	accepts func(setting) bool // settings that change what the diagram says, nil for none
}

var grammars = map[string]grammar{
	"flowchart":       flowchartGrammar,
	"graph":           flowchartGrammar,
	"sequenceDiagram": sequenceGrammar,
	"classDiagram":    classGrammar,
	"classDiagram-v2": classGrammar,
	"stateDiagram":    stateGrammar,
	"stateDiagram-v2": stateGrammar,
	"erDiagram":       entityGrammar,
	"pie":             pieGrammar,
	"xychart":         xyChartGrammar,
	"xychart-beta":    xyChartGrammar,
	"quadrantChart":   quadrantGrammar,
	"radar":           radarGrammar,
	"radar:":          radarGrammar,
	"radar-beta":      radarGrammar,
	"radar-beta:":     radarGrammar,
	"sankey":          sankeyGrammar,
	"sankey-beta":     sankeyGrammar,
	"timeline":        timelineGrammar,
	"journey":         journeyGrammar,
	"kanban":          kanbanGrammar,
	"packet":          packetGrammar,
	"packet-beta":     packetGrammar,
	"treeView":        treeViewGrammar,
	"treeView-beta":   treeViewGrammar,
	"eventmodeling":   eventModelGrammar,
	"gantt":           ganttGrammar,
	"treemap":         treemapGrammar,
	"treemap-beta":    treemapGrammar,
	"venn":            vennGrammar,
	"venn-beta":       vennGrammar,
	"mindmap":         mindmapGrammar,
	"ishikawa":        ishikawaGrammar,
	"ishikawa-beta":   ishikawaGrammar,
	"cynefin":         cynefinGrammar,
	"cynefin:":        cynefinGrammar,
	"cynefin-beta":    cynefinGrammar,
	"cynefin-beta:":   cynefinGrammar,
	"gitGraph":        gitGraphGrammar,
	"gitGraph:":       gitGraphGrammar,
	"wardley":         wardleyGrammar,
	"wardley-beta":    wardleyGrammar,
	"info":            infoGrammar,
	"usecase":         useCaseGrammar,
	"usecase-beta":    useCaseGrammar,

	"requirementDiagram": requirementGrammar,
	"agentflow":          agentflowGrammar,
	"agentflow-beta":     agentflowGrammar,

	"block":      blockGrammar,
	"block-beta": blockGrammar,

	"C4Context":    c4Grammar(false),
	"C4Container":  c4Grammar(false),
	"C4Component":  c4Grammar(false),
	"C4Dynamic":    c4Grammar(true),
	"C4Deployment": c4Grammar(false),

	"swimlane":      swimlaneGrammar,
	"swimlane-beta": swimlaneGrammar,

	"architecture":      architectureGrammar,
	"architecture-beta": architectureGrammar,

	"railroad":           railroadGrammar(railroadCalls),
	"railroad-beta":      railroadGrammar(railroadCalls),
	"railroad-ebnf":      railroadGrammar(railroadEBNF),
	"railroad-ebnf-beta": railroadGrammar(railroadEBNF),
	"railroad-abnf":      railroadGrammar(railroadABNF),
	"railroad-abnf-beta": railroadGrammar(railroadABNF),
	"railroad-peg":       railroadGrammar(railroadPEG),
	"railroad-peg-beta":  railroadGrammar(railroadPEG),
}

// Parse reads one diagram and its theme. The dynamic type of the diagram is the Diagram of a package below diagram, such
// as flowchart.Diagram. Parse returns an *Error for text that is not a valid or supported diagram, and a
// *diagram.LimitError for text above a limit of Options or with too many levels of nesting. With an
// *IgnoredError the diagram is complete, and with any other error there is none.
func Parse(text string, o Options) (diagram.Themed, error) {
	src := source(text)
	if err := limit.Check(diagram.InputBytes, len(text), cmp.Or(o.MaxBytes, DefaultMaxBytes)); err != nil {
		return diagram.Themed{}, err
	}
	doc, err := readDocument(src)
	if err != nil {
		return diagram.Themed{}, err
	}
	kind, known := grammars[doc.kind]
	if err := doc.configure(kind); err != nil {
		return diagram.Themed{}, err
	}
	doc.edges.most = o.MaxEdges
	if !known {
		return diagram.Themed{}, src.fail(Unsupported, doc.afterKind.start, doc.kind)
	}
	read, err := kind.read(doc)
	if err != nil {
		return diagram.Themed{}, err
	}
	theme, ignored := doc.theme(kind)
	ignored = append(ignored, *doc.ignored...)
	d := diagram.Themed{Diagram: read, Theme: theme}
	if len(ignored) > 0 {
		slices.SortStableFunc(ignored, func(a, b *Error) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
		})
		return d, &IgnoredError{Settings: ignored}
	}
	return d, nil
}
