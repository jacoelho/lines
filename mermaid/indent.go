package mermaid

// indents finds the parent of each line of a text whose indents are its structure: the nearest line above it that is
// indented less.
type indents struct {
	lines int
	open  []indentedLine
}

type indentedLine struct{ column, index int }

// add takes the next line, and returns the index of its parent, or false for a line without one.
func (n *indents) add(column int) (parent int, found bool) {
	for len(n.open) > 0 && n.open[len(n.open)-1].column >= column {
		n.open = n.open[:len(n.open)-1]
	}
	if found = len(n.open) > 0; found {
		parent = n.open[len(n.open)-1].index
	}
	n.open = append(n.open, indentedLine{column, n.lines})
	n.lines++
	return parent, found
}
