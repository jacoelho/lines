package mermaid

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/gitgraph"
)

const (
	mainBranchName  = "config.gitGraph.mainBranchName"
	mainBranchOrder = "config.gitGraph.mainBranchOrder"
)

var (
	gitBranchNames = choice[gitgraph.Visibility]{
		name:   "config.gitGraph.showBranches",
		values: map[string]gitgraph.Visibility{"true": gitgraph.Shown, "false": gitgraph.Hidden},
	}
	gitLabels = choice[gitgraph.Visibility]{
		name:   "config.gitGraph.showCommitLabel",
		values: map[string]gitgraph.Visibility{"true": gitgraph.Shown, "false": gitgraph.Hidden},
	}
	gitPlacement = choice[gitgraph.Placement]{
		name:   "config.gitGraph.parallelCommits",
		values: map[string]gitgraph.Placement{"true": gitgraph.AfterParents, "false": gitgraph.InTimeOrder},
	}
)

var gitGraphGrammar = grammar{
	read: readGitGraph, section: "gitGraph",
	looks: []string{"titleTopMargin", "diagramPadding", "nodeLabel", "rotateCommitLabel"},
	colors: []themeVariable{
		{"git0", series(0)}, {"git1", series(1)}, {"git2", series(2)}, {"git3", series(3)},
		{"git4", series(4)}, {"git5", series(5)}, {"git6", series(6)}, {"git7", series(7)},
	},
	accepts: func(s setting) bool {
		switch s.name() {
		case mainBranchName:
			return label(s.value) != ""
		case mainBranchOrder:
			return true
		}
		return gitBranchNames.accepts(s) || gitLabels.accepts(s) || gitPlacement.accepts(s)
	},
}

var (
	gitDirection = regexp.MustCompile(`^(LR|TB|BT)\s*:`)
	gitName      = regexp.MustCompile(`^\w(?:[-./\w]*[-\w])?`)
	gitAttribute = regexp.MustCompile(`^(id|msg|tag|type|parent):\s*`)
	gitOrder     = regexp.MustCompile(`^order:\s*(0|[1-9]\d*)`)
	gitText      = regexp.MustCompile(`^(?:[^"'%]|%[^%]|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')*`)
)

var gitKinds = map[string]gitgraph.Kind{"NORMAL": gitgraph.Normal, "REVERSE": gitgraph.Reverse, "HIGHLIGHT": gitgraph.Highlight}

// gitKeywords cannot be the name of a branch without quotes.
var gitKeywords = []string{
	"cherry-pick", "commit", "branch", "checkout", "switch", "merge", "HIGHLIGHT", "REVERSE", "NORMAL", "LR", "TB", "BT", "gitGraph",
}

// gitCommit is the index of a commit. A branch that starts before the first commit has none.
type gitCommit int

const noCommit gitCommit = -1

// gitHistory plays the commands of a git graph.
type gitHistory struct {
	diagram  gitgraph.Diagram
	edges    *edgeCount
	current  string
	branches []gitBranch
	heads    map[string]gitCommit
	written  map[string]gitCommit // the last commit with each ID of the text
	ids      map[string]int       // of the diagram, with the number of later commits that asked for each one
}

type gitBranch struct {
	name  string
	order int
}

func readGitGraph(doc document) (diagram.Diagram, error) {
	h := gitHistory{
		edges: &doc.edges, heads: map[string]gitCommit{}, written: map[string]gitCommit{}, ids: map[string]int{},
		diagram: gitgraph.Diagram{Placement: gitPlacement.lastOf(doc.settings), BranchNames: gitBranchNames.lastOf(doc.settings)},
	}
	first := gitBranch{name: "main"}
	for _, s := range doc.settings {
		switch s.name() {
		case mainBranchName:
			first.name = label(s.value)
		case mainBranchOrder:
			order, err := strconv.Atoi(s.value)
			if err != nil {
				return nil, doc.src.refuseSetting(s)
			}
			first.order = order
		}
	}
	h.start(first, noCommit)
	header := doc.afterKind
	header.skipSpace()
	if !strings.HasSuffix(doc.kind, ":") && !header.take(":") {
		if m := header.takeMatch(gitDirection); m != nil {
			h.diagram.Direction = map[string]diagram.Direction{"LR": diagram.Right, "TB": diagram.Down, "BT": diagram.Up}[m[1]]
		}
	}
	header.skipSpace()
	header.start = header.at
	title := doc.title
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(gitText); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		if line.takeWord("title") {
			title = cmp.Or(label(line.rest()), title)
			continue
		}
		if err := h.play(line); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(h.branches, func(a, b gitBranch) int { return cmp.Compare(a.order, b.order) })
	for _, b := range h.branches {
		h.diagram.Branches = append(h.diagram.Branches, b.name)
	}
	if gitLabels.lastOf(doc.settings) == gitgraph.Hidden {
		for i := range h.diagram.Commits {
			h.diagram.Commits[i].Label = ""
		}
	}
	h.diagram.Title, h.diagram.Accessible = title, doc.accessible
	return h.diagram, nil
}

// start adds a branch and checks it out.
func (h *gitHistory) start(b gitBranch, head gitCommit) {
	h.branches = append(h.branches, b)
	h.heads[b.name] = head
	h.current = b.name
}

func (h *gitHistory) play(c *cursor) error {
	start := *c
	word := c.takeMatch(gitName)
	if word == nil {
		return c.unexpected()
	}
	c.skipSpace()
	switch word[0] {
	case "commit":
		a, err := readGitAttributes(c, "id", "msg", "tag", "type")
		if err != nil {
			return err
		}
		return h.commit(a, gitgraph.Commit{Kind: a.kind, Tags: a.tags}, h.heads[h.current])
	case "branch":
		return h.branch(c)
	case "checkout", "switch":
		at := *c
		name, err := readGitName(c)
		if err != nil {
			return err
		}
		if _, known := h.heads[name]; !known {
			return at.unexpected()
		}
		h.current = name
		return c.expectEnd()
	case "merge":
		return h.merge(c)
	case "cherry-pick":
		return h.pick(c)
	}
	return start.unexpected()
}

func (h *gitHistory) branch(c *cursor) error {
	at := *c
	name, err := readGitName(c)
	if err != nil {
		return err
	}
	if _, twice := h.heads[name]; twice {
		return at.unexpected()
	}
	c.skipSpace()
	b, order := gitBranch{name: name}, *c
	if m := c.takeMatch(gitOrder); m != nil {
		if b.order, err = strconv.Atoi(m[1]); err != nil {
			return order.unsupported()
		}
	}
	h.start(b, h.heads[h.current])
	return c.expectEnd()
}

func (h *gitHistory) merge(c *cursor) error {
	at := *c
	name, err := readGitName(c)
	if err != nil {
		return err
	}
	c.skipSpace()
	a, err := readGitAttributes(c, "id", "tag", "type")
	if err != nil {
		return err
	}
	head, other := h.heads[h.current], noCommit
	if found, known := h.heads[name]; known {
		other = found
	}
	if name == h.current || head == noCommit || other == noCommit || head == other || h.diagram.Commits[head].Branch == name {
		return at.unexpected()
	}
	if _, twice := h.written[a.id]; twice {
		return a.idAt.unexpected()
	}
	return h.commit(a, gitgraph.Commit{Kind: a.kind, Tags: a.tags}, head, other)
}

func (h *gitHistory) pick(c *cursor) error {
	start := *c
	start.at = start.start
	a, err := readGitAttributes(c, "id", "tag", "parent")
	if err != nil {
		return err
	}
	if a.id == "" {
		return start.unexpected()
	}
	source, known := h.written[a.id]
	head := h.heads[h.current]
	if !known || head == noCommit || h.diagram.Commits[source].Branch == h.current {
		return a.idAt.unexpected()
	}
	from := h.diagram.Commits[source]
	merged := from.Kind != gitgraph.Picked && len(from.Parents) > 1
	if a.parent == "" && merged {
		return start.unexpected()
	}
	if a.parent != "" {
		parent, known := h.written[a.parent]
		if !known || !slices.Contains(from.Parents, h.diagram.Commits[parent].ID) {
			return a.parentAt.unexpected()
		}
	}
	if !a.tagged {
		tag := "cherry-pick:" + a.id
		if merged {
			tag += "|parent:" + a.parent
		}
		a.tags = []string{tag}
	}
	a.id = ""
	return h.commit(a, gitgraph.Commit{Kind: gitgraph.Picked, Tags: a.tags}, head, source)
}

// commit adds a commit to the current branch. Two commits of the text can have the same ID, and the later one counts for
// what follows.
func (h *gitHistory) commit(a gitAttributes, c gitgraph.Commit, parents ...gitCommit) error {
	c.Branch = h.current
	c.Label = a.id
	if a.message != "" && a.message != a.id {
		c.Label = strings.TrimPrefix(a.id+"\n"+a.message, "\n")
	}
	base := cmp.Or(a.id, "commit "+strconv.Itoa(len(h.diagram.Commits)+1))
	c.ID = base
	for _, taken := h.ids[c.ID]; taken; _, taken = h.ids[c.ID] {
		h.ids[base]++
		c.ID = fmt.Sprintf("%s#%d", base, h.ids[base]+1)
	}
	h.ids[c.ID] = 0
	for _, p := range parents {
		if p == noCommit {
			continue
		}
		if err := h.edges.add(); err != nil {
			return err
		}
		c.Parents = append(c.Parents, h.diagram.Commits[p].ID)
	}
	this := gitCommit(len(h.diagram.Commits))
	h.diagram.Commits = append(h.diagram.Commits, c)
	h.heads[h.current] = this
	if a.id != "" {
		h.written[a.id] = this
	}
	return nil
}

// gitAttributes are those of a statement, each with the place of its value where a mistake can be found later.
type gitAttributes struct {
	id, message, parent string
	idAt, parentAt      cursor
	kind                gitgraph.Kind
	tags                []string
	tagged              bool // also by an empty tag
}

func readGitAttributes(c *cursor, allowed ...string) (gitAttributes, error) {
	var a gitAttributes
	for ; !c.done(); c.skipSpace() {
		start, name := *c, "msg"
		if m := c.takeMatch(gitAttribute); m != nil {
			name = m[1]
		}
		if !slices.Contains(allowed, name) {
			return a, start.unexpected()
		}
		at := *c
		if name == "type" {
			word := c.takeWhile(func(r rune) bool { return r >= 'A' && r <= 'Z' })
			kind, known := gitKinds[word]
			if !known {
				return a, at.unexpected()
			}
			a.kind = kind
			continue
		}
		written, err := takePieString(c)
		if err != nil {
			return a, err
		}
		switch text := label(written); name {
		case "id":
			a.id, a.idAt = text, at
		case "msg":
			a.message = text
		case "parent":
			a.parent, a.parentAt = text, at
		case "tag":
			a.tagged = true
			if text != "" {
				a.tags = append(a.tags, text)
			}
		}
	}
	return a, nil
}

func readGitName(c *cursor) (string, error) {
	start := *c
	if strings.HasPrefix(c.rest(), `"`) || strings.HasPrefix(c.rest(), "'") {
		written, err := takePieString(c)
		if err != nil {
			return "", err
		}
		name := label(written)
		if name == "" {
			return "", start.unexpected()
		}
		return name, nil
	}
	name := c.takeMatch(gitName)
	if name == nil || strings.HasPrefix(name[0], "title") || slices.Contains(gitKeywords, name[0]) {
		return "", start.unexpected()
	}
	return name[0], nil
}
