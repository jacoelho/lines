package mermaid

import (
	"slices"

	"github.com/jacoelho/lines/diagram"
)

// boxIndex is the place of a box in a nest.
type boxIndex int

const topLevel boxIndex = -1

// nest holds the boxes that a text names, each once, and which box holds which. T is what one kind of
// diagram knows about a box.
type nest[T any] struct {
	boxes   []box[T]
	looks   map[string]look
	byID    map[string]boxIndex
	open    []scope
	classes styleSheet
	takeID  func(*cursor) string
	adding  string          // the statement about styles that adds the boxes it names, empty for none
	edges   map[string]bool // IDs of edges, which that statement does not add
}

type box[T any] struct {
	id      string
	parent  boxIndex
	content T
}

// look is what the statements about styles say of an ID, which need not be that of a box.
type look struct {
	classes []string
	style   diagram.Style
}

// scope collects what the statements inside a box name.
type scope struct {
	self      boxIndex
	named     []boxIndex
	statement cursor
}

func (n *nest[T]) read(doc *document, statement func(*cursor) error) error {
	if err := doc.afterKind.expectEnd(); err != nil {
		return err
	}
	if err := doc.readBody(statement); err != nil {
		return err
	}
	return n.expectClosed(0)
}

func newNest[T any](doc document, takeID func(*cursor) string, adding string) nest[T] {
	return nest[T]{
		byID: map[string]boxIndex{}, looks: map[string]look{}, takeID: takeID, adding: adding,
		classes: styleSheet{byName: map[string]diagram.Style{}, ignored: doc.ignored},
	}
}

func (n *nest[T]) registerEdge(id string) bool {
	if n.edges[id] {
		return false
	}
	if n.edges == nil {
		n.edges = map[string]bool{}
	}
	n.edges[id] = true
	return true
}

func (n *nest[T]) requireKnownIDs() {
	take := n.takeID
	n.takeID = func(c *cursor) string {
		before := *c
		id := take(c)
		if _, known := n.byID[id]; !known && !n.edges[id] {
			*c = before
			return ""
		}
		return id
	}
}

func (n *nest[T]) place(i boxIndex) bool {
	parent := n.current()
	if parent == topLevel {
		return true
	}
	if own := n.boxes[i].parent; own != topLevel && own != parent {
		return false
	}
	n.boxes[i].parent = parent
	return true
}

// find returns the box with an ID, and adds it when the text names it for the first time.
func (n *nest[T]) find(id string) boxIndex {
	i, known := n.byID[id]
	if !known {
		i = n.addUnregistered(id)
		n.byID[id] = i
	}
	return i
}

func (n *nest[T]) addUnregistered(id string) boxIndex {
	n.boxes = append(n.boxes, box[T]{id: id, parent: topLevel})
	return boxIndex(len(n.boxes) - 1)
}

func (n *nest[T]) content(i boxIndex) *T { return &n.boxes[i].content }

func (n *nest[T]) take(c *cursor) (boxIndex, error) {
	start := *c
	id := n.takeID(c)
	if id == "" {
		return 0, start.unexpected()
	}
	return n.find(id), nil
}

// mention notes that a statement of the open scope names a box.
func (n *nest[T]) mention(i boxIndex) {
	if last := len(n.open) - 1; last >= 0 {
		n.open[last].named = append(n.open[last].named, i)
	}
}

func (n *nest[T]) current() boxIndex {
	if len(n.open) == 0 {
		return topLevel
	}
	return n.open[len(n.open)-1].self
}

func (n *nest[T]) enter(self boxIndex, statement cursor) {
	statement = statement.whole()
	n.open = append(n.open, scope{self: self, statement: statement})
}

// leave closes a scope. Its box gets the boxes named there that no other box holds, so the inner one of
// two scopes wins.
func (n *nest[T]) leave() {
	last := n.open[len(n.open)-1]
	n.open = n.open[:len(n.open)-1]
	for _, i := range last.named {
		n.adopt(last.self, i)
	}
}

// adopt puts child into parent, unless it has a parent or holds the new one.
func (n *nest[T]) adopt(parent, child boxIndex) {
	if n.boxes[child].parent != topLevel {
		return
	}
	for i := parent; i != topLevel; i = n.boxes[i].parent {
		if i == child {
			return
		}
	}
	n.boxes[child].parent = parent
}

// inside lists the boxes in each box, in the order in which the text names them first.
func (n *nest[T]) inside() map[boxIndex][]boxIndex {
	children := map[boxIndex][]boxIndex{}
	for i, b := range n.boxes {
		children[b.parent] = append(children[b.parent], boxIndex(i))
	}
	return children
}

func (n *nest[T]) styleOf(i boxIndex) diagram.Style {
	l := n.looks[n.boxes[i].id]
	return n.classes.of(l.classes, l.style)
}

// styleStatement reads the statement when it is one about styles.
func (n *nest[T]) styleStatement(c *cursor) (found bool, err error) {
	switch {
	case c.takeWord("classDef"):
		return true, n.classes.define(c)
	case c.takeWord("class"):
		return true, n.assignClasses(c)
	case c.takeWord("style"):
		return true, n.restyle(c)
	}
	return false, nil
}

// restyle reads "a,b property:value" after style.
func (n *nest[T]) restyle(c *cursor) error {
	members, err := n.takeList(c, "style")
	if err != nil {
		return err
	}
	style, err := n.classes.read(c)
	if err != nil {
		return err
	}
	for _, id := range members {
		l := n.looks[id]
		l.style = overlay(l.style, style)
		n.looks[id] = l
	}
	return nil
}

// assignClasses reads "a,b names" after class.
func (n *nest[T]) assignClasses(c *cursor) error {
	members, err := n.takeList(c, "class")
	if err != nil {
		return err
	}
	if err := n.addClasses(c, members...); err != nil {
		return err
	}
	return c.expectEnd()
}

func (n *nest[T]) takeList(c *cursor, statement string) ([]string, error) {
	var members []string
	for {
		start := *c
		id := n.takeID(c)
		if id == "" {
			return nil, start.unexpected()
		}
		if statement == n.adding && !n.edges[id] {
			n.find(id)
		}
		members = append(members, id)
		c.skipSpace()
		if !c.take(",") {
			return slices.Clip(members), nil
		}
		c.skipSpace()
	}
}

// takeClasses reads the classes after three colons, when there are any.
func (n *nest[T]) takeClasses(c *cursor, i boxIndex) error {
	if !c.take(":::") {
		return nil
	}
	return n.addClasses(c, n.boxes[i].id)
}

func (n *nest[T]) addClasses(c *cursor, members ...string) error {
	names, err := readNames(c)
	if err != nil {
		return err
	}
	for _, id := range members {
		l := n.looks[id]
		l.classes = append(l.classes, names...)
		n.looks[id] = l
	}
	return nil
}

// expectClosed refuses a text that ends with more than depth scopes open.
func (n *nest[T]) expectClosed(depth int) error {
	if last := len(n.open) - 1; last >= depth {
		return n.open[last].statement.unexpected()
	}
	return nil
}

// quotedID returns a reader of IDs of word characters and dashes, or of any text between two quotes.
func quotedID(quote string) func(*cursor) string {
	return func(c *cursor) string {
		start := *c
		if !c.take(quote) {
			return takeDashed(c, isWordRune)
		}
		if id, closed := c.takeUntil(quote); closed && id != "" {
			return id
		}
		*c = start
		return ""
	}
}
