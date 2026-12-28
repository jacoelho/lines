// Package treemap describes treemaps: a tree of amounts as rectangles inside each other.
package treemap

import (
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a treemap. In an image the area of a leaf shows its value, and what has no room for its text is in a key
// below. In a terminal the tree is a table with a bar for each leaf. The largest of the nodes beside each other is the
// first one.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Values     Values
	Format     Format
	Nodes      []Node
}

// Values says whether the drawing shows values as numbers.
type Values int

// The ways to treat values.
const (
	ValuesShown Values = iota
	ValuesHidden
)

// Node is a leaf with a value, or a section with children, whose value is the sum of theirs. Its ID in a scene is its
// place in the tree: the second child of the first node has "1.2".
type Node struct {
	Label    string
	Value    float64 // of a leaf, from 0 to MaxValue; 0 for a section
	Children []Node
	Style    diagram.Style // a leaf without a Series has that of its branch
}

// MaxValue is the largest value of a leaf.
const MaxValue = 1e15

// MaxLevels is how many nodes can be inside each other.
const MaxLevels = 32

// Arrange places the treemap for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	nodes, err := d.check()
	if err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	if lettering.InCells(m) {
		s = d.table(m, nodes)
	} else if s, err = d.picture(ctx, m, nodes); err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check() ([]*node, error) {
	if err := validate.Known(d.Values, "", ValuesShown, ValuesHidden); err != nil {
		return nil, err
	}
	if err := d.Format.check(); err != nil {
		return nil, err
	}
	c := checker{}
	nodes, total, err := c.join(d.Nodes, "", 1)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, &diagram.InvalidError{Reason: "a treemap needs a leaf with a value above 0"}
	}
	paint(nodes, 0)
	order(nodes)
	return nodes, nil
}

type checker struct{ count int }

// join returns the nodes with their sums, and the sum of all of them.
func (c *checker) join(nodes []Node, parent string, level int) ([]*node, float64, error) {
	c.count += len(nodes)
	if err := limit.Elements(c.count); err != nil {
		return nil, 0, err
	}
	if len(nodes) > 0 {
		if err := limit.Check(diagram.Levels, level, MaxLevels); err != nil {
			return nil, 0, err
		}
	}
	total := 0.0
	joined := make([]*node, len(nodes))
	for i, given := range nodes {
		n := &node{id: parent + strconv.Itoa(i+1), label: given.Label, amount: given.Value, place: i + 1, style: given.Style}
		if given.Label == "" {
			return nil, 0, &diagram.InvalidError{ID: n.id, Reason: "node has no label"}
		}
		if !(given.Value >= 0 && given.Value <= MaxValue) {
			return nil, 0, &diagram.InvalidError{ID: n.id, Reason: "value is not a number from 0 to " + strconv.FormatFloat(MaxValue, 'f', -1, 64)}
		}
		if len(given.Children) > 0 && given.Value != 0 {
			return nil, 0, &diagram.InvalidError{ID: n.id, Reason: "node has both a value and children"}
		}
		children, sum, err := c.join(given.Children, n.id+".", level+1)
		if err != nil {
			return nil, 0, err
		}
		n.children = children
		n.amount += sum
		total += n.amount
		joined[i] = n
	}
	return joined, total, nil
}
