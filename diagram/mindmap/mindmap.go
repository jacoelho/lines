// Package mindmap describes mind maps: topics that branch out from one in the middle.
package mindmap

import (
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a mind map. The branches of its root stand on both sides of it, or on the right alone where that fits a
// width better.
//
// The ID of a topic is its path from the root, which is "0". The second topic below the root is "0.1", and the first one
// below that is "0.1.0".
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Coloring   Coloring
	Root       Topic
}

// Coloring says which topics share a colour.
type Coloring int

// The ways to colour topics.
const (
	ByBranch Coloring = iota // a topic below the root with all below it
	ByDepth                  // topics with the same number of topics above them
)

// Topic is one idea with those that branch out from it.
type Topic struct {
	Text   string // with a line break between two lines
	Shape  Shape
	Topics []Topic
}

// Shape is the outline of a topic.
type Shape int

// The shapes.
const (
	Auto Shape = iota // rounded for a parent in an image, text alone otherwise
	Square
	Rounded
	Circle
	Hexagon
	Cloud
	Bang
	Plain // text alone
)

var shapes = map[Shape]diagram.Shape{
	Plain: diagram.PlainText, Square: diagram.Rectangle, Rounded: diagram.Rounded, Circle: diagram.Circle,
	Hexagon: diagram.Hexagon, Cloud: diagram.Cloud, Bang: diagram.Bang,
}

const mostLevels = 200

// Arrange places the mind map for a medium. It allows 5,000 topics, and 200 levels below the root.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Known(d.Coloring, "", ByBranch, ByDepth); err != nil {
		return diagram.Scene{}, err
	}
	var t tree
	if err := t.add(d.Root, topic{id: "0"}, lettering.InCells(m)); err != nil {
		return diagram.Scene{}, err
	}
	for i := range t {
		if d.Coloring == ByDepth {
			t[i].series = t[i].depth
		}
	}
	s, err := t.arrange(ctx, m)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// topic is a Topic with its place in the tree.
type topic struct {
	id, text string
	shape    diagram.Shape
	depth    int
	series   int   // 0 for the root
	below    []int // indexes of the topics that branch out from this one
}

// tree holds every topic before those below it.
type tree []topic

// add checks a topic with all below it and adds them.
func (t *tree) add(from Topic, at topic, cells bool) error {
	if err := limit.Check(diagram.Levels, at.depth, mostLevels); err != nil {
		return err
	}
	if err := limit.Elements(len(*t) + 1); err != nil {
		return err
	}
	if from.Text == "" {
		return &diagram.InvalidError{ID: at.id, Reason: "a topic has no text"}
	}
	if from.Shape == Auto {
		from.Shape = Plain
		if !cells && len(from.Topics) > 0 {
			from.Shape = Rounded
		}
	}
	shape, err := validate.Lookup(shapes, from.Shape, at.id)
	if err != nil {
		return err
	}
	at.text, at.shape = from.Text, shape
	self := len(*t)
	*t = append(*t, at)
	for i, next := range from.Topics {
		below := topic{id: at.id + "." + strconv.Itoa(i), depth: at.depth + 1, series: at.series}
		if at.depth == 0 {
			below.series = i + 1
		}
		(*t)[self].below = append((*t)[self].below, len(*t))
		if err := t.add(next, below, cells); err != nil {
			return err
		}
	}
	return nil
}
