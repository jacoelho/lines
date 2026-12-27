package mermaid

import (
	"slices"
	"strings"
)

// looks are the settings of all kinds that change how Mermaid draws, and not what a diagram says, or that limit the
// program around Mermaid. They have no effect here, so that a text with them can still be read.
var looks = []string{
	"themeCSS", "darkMode", "look", "handDrawnSeed", "layout", "elk",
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

// scope returns the path of a setting without the section of the kind, and whether it was in that section. The path is
// empty for a setting that is not in the configuration, and for the section itself.
func (g grammar) scope(s setting) (path []string, scoped bool) {
	if len(s.path) < 2 || s.path[0] != "config" {
		return nil, false
	}
	if s.path[1] == g.section {
		return s.path[2:], true
	}
	return s.path[1:], false
}

// ignores reports whether a setting has no effect on a diagram of this kind. One for another kind has none.
func (g grammar) ignores(s setting) bool {
	path, scoped := g.scope(s)
	switch {
	case len(path) == 0:
		return scoped && s.value == "" && !s.unread
	case ofTheme(path):
		return false
	case scoped:
		return slices.Contains(looks, path[0]) || slices.ContainsFunc(g.looks, func(look string) bool {
			return strings.HasPrefix(strings.Join(path, ".")+".", look+".")
		})
	}
	return slices.Contains(looks, path[0]) || slices.Contains(sections, path[0])
}
