package mermaid

import "slices"

// looks are the settings of all kinds that change how Mermaid draws, and not what a diagram says, or that limit the
// program around Mermaid. They have no effect here, so that a text with a theme can still be read.
var looks = []string{
	"theme", "themeVariables", "themeCSS", "darkMode", "look", "handDrawnSeed", "layout", "elk",
	"fontFamily", "altFontFamily", "fontSize", "htmlLabels", "markdownAutoWrap", "wrap", "useMaxWidth",
	"securityLevel", "secure", "logLevel", "startOnLoad", "suppressErrorRendering", "maxTextSize", "maxEdges",
	"deterministicIds", "deterministicIDSeed", "arrowMarkerAbsolute", "legacyMathML", "forceLegacyMathML",
	"dompurifyConfig", "useWidth",
}

// sections are the settings that hold those of one kind.
var sections = []string{
	"agentflow", "architecture", "block", "c4", "class", "cynefin", "er", "eventmodeling", "flowchart", "gantt", "gitGraph",
	"ishikawa", "journey", "json", "kanban", "mindmap", "packet", "pie", "quadrantChart", "radar", "railroad", "requirement",
	"sankey", "sequence", "state", "swimlane", "timeline", "treemap", "treeView", "usecase", "venn", "wardley-beta", "xyChart",
	"zenuml",
}

// ignores reports whether a setting has no effect on a diagram of this kind. One for another kind has none.
func (g grammar) ignores(s setting) bool {
	if len(s.path) < 2 || s.path[0] != "config" {
		return false
	}
	if slices.Contains(looks, s.path[1]) {
		return true
	}
	if s.path[1] != g.section {
		return slices.Contains(sections, s.path[1])
	}
	if len(s.path) == 2 {
		return s.value == "" && !s.unread
	}
	return slices.Contains(looks, s.path[2]) || slices.Contains(g.looks, s.path[2])
}
