// Package ishikawa describes fishbone diagrams: the causes of a problem on both sides of a spine that leads to it.
package ishikawa

import (
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a fishbone diagram. The first cause stands above the spine, the second one below it, and so on.
//
// The ID of the effect is "effect". That of a cause is its path: the second cause is "1", and the first cause of that
// one is "1.0".
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Effect     string  // the problem
	Causes     []Cause // the kinds of cause, each with a bone of its own
}

// Cause is something that leads to the effect, with what causes it.
type Cause struct {
	Text   string // with a line break between two lines
	Causes []Cause
}

const (
	effectID   = "effect"
	mostLevels = 200
)

// Arrange places the diagram for a medium. It allows 5,000 causes, and 200 levels of them.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if d.Effect == "" {
		return diagram.Scene{}, &diagram.InvalidError{ID: effectID, Reason: "the effect has no text"}
	}
	f := fish{effect: d.Effect}
	for i, from := range d.Causes {
		start := len(f.causes)
		if err := f.add(from, cause{id: strconv.Itoa(i), depth: 1, series: i + 1}); err != nil {
			return diagram.Scene{}, err
		}
		f.bones = append(f.bones, bone{start, len(f.causes)})
	}
	s, err := f.arrange(ctx, m)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

// cause is a Cause with its place among the others.
type cause struct {
	id, text string
	depth    int // 1 for a cause with its own bone
	series   int
	parent   int // index
	holds    bool
}

// bone is the range of a cause at the spine and of all below it, in the order of reading.
type bone struct{ first, end int }

type fish struct {
	effect string
	causes []cause
	bones  []bone
}

func (f *fish) add(from Cause, at cause) error {
	if err := limit.Check(diagram.Levels, at.depth, mostLevels); err != nil {
		return err
	}
	if err := limit.Elements(len(f.causes) + 1); err != nil {
		return err
	}
	if from.Text == "" {
		return &diagram.InvalidError{ID: at.id, Reason: "a cause has no text"}
	}
	at.text, at.holds = from.Text, len(from.Causes) > 0
	self := len(f.causes)
	f.causes = append(f.causes, at)
	for i, next := range from.Causes {
		if err := f.add(next, cause{id: at.id + "." + strconv.Itoa(i), depth: at.depth + 1, series: at.series, parent: self}); err != nil {
			return err
		}
	}
	return nil
}
