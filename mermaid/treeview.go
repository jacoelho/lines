package mermaid

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/treeview"
)

var treeViewGrammar = grammar{
	read: readTreeView, section: "treeView",
	looks: []string{"rowIndent", "paddingX", "paddingY", "lineThickness", "showIcons", "defaultIconPack", "filenameIcons", "extensionIcons"},
}

const (
	treeTab    = 4 // columns
	treeBranch = 4 // columns between two branches, unless the text shows another width
)

var (
	treeUprights = regexp.MustCompile(`^[\s\x{a0}│┃]*`)
	treeSign     = regexp.MustCompile(`^[├└┣┗][─━]*[\s\x{a0}]*`)
	treeQuoted   = regexp.MustCompile(`^(?:"([^"]*)"|'([^']*)')`)
	treeRemark   = regexp.MustCompile(`[\t ]+(?::::[\t ]*[A-Za-z_]|icon\(|##)`)
	treeClass    = regexp.MustCompile(`^:::[\t ]*([A-Za-z_][\w-]*)`)
	treeIcon     = regexp.MustCompile(`^icon\([\w-]*(?::[\w-]+)?\)`)
)

// treeRow is a line with a node.
type treeRow struct {
	node      treeview.Node
	statement cursor
	column    int // of the name, or of the sign of a branch before it
	branched  bool
}

func readTreeView(doc document) (diagram.Diagram, error) {
	header := doc.afterKind
	if _, err := header.dropComment(beforeComment); err != nil {
		return nil, err
	}
	if err := header.expectEnd(); err != nil {
		return nil, err
	}
	var title string
	var rows []treeRow
	for line := doc.next(); line != nil; line = doc.next() {
		if line.done() {
			continue
		}
		if len(rows) == 0 {
			if found, err := doc.readAccessible(line); err != nil {
				return nil, err
			} else if found {
				continue
			}
			if line.takeWord("title") {
				if _, err := line.dropComment(beforeComment); err != nil {
					return nil, err
				}
				title = label(line.rest())
				continue
			}
		}
		row, found, err := readTreeRow(line)
		if err != nil {
			return nil, err
		}
		if found {
			rows = append(rows, row)
		}
	}
	if err := levelBranches(rows); err != nil {
		return nil, err
	}
	return treeview.Diagram{Title: cmp.Or(title, doc.title), Accessible: doc.accessible, Roots: plant(rows)}, nil
}

// readTreeRow reads a line, which has no node when it only leads the lines of a drawn tree on.
func readTreeRow(c *cursor) (row treeRow, found bool, err error) {
	row.statement = *c
	start := strings.LastIndexByte(string(c.src[:c.start]), '\n') + 1
	uprights := c.takeMatch(treeUprights)[0]
	if c.done() {
		return row, false, nil
	}
	for _, r := range string(c.src[start:c.at]) {
		if r == '\t' {
			row.column += treeTab
		} else {
			row.column++
		}
	}
	sign := *c
	row.branched = c.takeMatch(treeSign) != nil
	if c.done() {
		return row, false, sign.unexpected()
	}
	if uprights != "" && !row.branched {
		return row, false, row.statement.unexpected()
	}
	row.node, err = readTreeNode(c)
	return row, true, err
}

func readTreeNode(c *cursor) (treeview.Node, error) {
	var n treeview.Node
	start := *c
	if quoted := c.takeMatch(treeQuoted); quoted != nil {
		n.Name = quoted[1] + quoted[2]
	} else {
		if strings.ContainsAny(c.rest()[:1], "\"'") {
			return n, start.unexpected()
		}
		n.Name = c.rest()
		if remark := treeRemark.FindStringIndex(n.Name); remark != nil {
			n.Name = n.Name[:remark[0]]
		}
		c.at += offset(len(n.Name))
		if strings.HasPrefix(n.Name, ":::") || strings.HasPrefix(n.Name, "##") || strings.HasPrefix(n.Name, "icon(") {
			return n, start.unsupported()
		}
	}
	n.Name, n.Directory = strings.CutSuffix(label(n.Name), "/")
	if n.Name == "" && !n.Directory {
		return n, start.unexpected()
	}
	return n, readTreeRemarks(c, &n)
}

// readTreeRemarks reads what stands after a name, where the last one of each kind counts. An icon is only a look.
func readTreeRemarks(c *cursor, n *treeview.Node) error {
	for !c.done() {
		before := c.at
		if c.skipSpace(); c.at == before {
			return c.unexpected()
		}
		start := *c
		if class := c.takeMatch(treeClass); class != nil {
			if class[1] != "highlight" {
				return start.unsupported()
			}
			n.Emphasis = treeview.Highlighted
			continue
		}
		switch {
		case c.takeMatch(treeIcon) != nil:
		case c.take("##"):
			n.Description = label(c.rest())
			c.at = c.end
		case strings.HasPrefix(c.rest(), "%%") && !strings.HasPrefix(c.rest(), "%%{"):
			c.at = c.end
		case strings.HasPrefix(c.rest(), "icon("):
			return c.unexpected()
		default:
			return c.unsupported()
		}
	}
	return nil
}

// levelBranches turns the columns of a drawn tree into levels, whatever margin the whole tree has. A line without the
// sign of a branch is a root there.
func levelBranches(rows []treeRow) error {
	margin := -1
	for _, r := range rows {
		if r.branched && (margin < 0 || r.column < margin) {
			margin = r.column
		}
	}
	if margin < 0 {
		return nil
	}
	width := treeBranch
	if i := slices.IndexFunc(rows, func(r treeRow) bool { return r.branched && r.column > margin }); i >= 0 {
		width = rows[i].column - margin
	}
	for i := range rows {
		r := &rows[i]
		switch {
		case r.branched:
			r.column = (2*(r.column-margin)+width)/(2*width) + 1
		case r.column > 0:
			return r.statement.unexpected()
		}
	}
	return nil
}

// plant puts each node under the nearest one before it that stands further to the left.
func plant(rows []treeRow) []treeview.Node {
	parents := make([]int, len(rows))
	var open []int
	for i, r := range rows {
		for len(open) > 0 && rows[open[len(open)-1]].column >= r.column {
			open = open[:len(open)-1]
		}
		parents[i] = -1
		if len(open) > 0 {
			parents[i] = open[len(open)-1]
		}
		open = append(open, i)
	}
	var roots []treeview.Node
	for i, r := range slices.Backward(rows) {
		n := r.node
		slices.Reverse(n.Children)
		siblings := &roots
		if parents[i] >= 0 {
			siblings = &rows[parents[i]].node.Children
		}
		*siblings = append(*siblings, n)
	}
	slices.Reverse(roots)
	return roots
}
