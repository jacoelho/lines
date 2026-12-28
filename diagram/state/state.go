// Package state describes state diagrams: states with regions inside them, joined by transitions.
package state

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/validate"
)

// StartEnd names the start of a region as From of a transition, and its end as To.
const StartEnd = "[*]"

// Diagram is a state diagram. IDs are unique over the states of all regions.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Region
}

// Region holds states and the transitions written among them.
type Region struct {
	Direction   diagram.Direction // Free takes that around the region
	States      []State
	Transitions []Transition
	Notes       []Note
}

// State with one region is composite. With several, its regions run at the same time.
type State struct {
	ID      string
	Label   string // empty shows the ID
	Kind    Kind
	Regions []Region
	Style   diagram.Style
}

// Kind is the role of a state.
type Kind int

// The kinds of state.
const (
	Simple Kind = iota
	Choice
	Fork
	Join
)

// Transition joins two states. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Transition struct {
	ID       string
	From, To string
	Label    string
}

// Note stands beside a state of its region, and a dashed line joins the two.
type Note struct {
	State, Text string
	Side        Side
}

// Side says where a note stands.
type Side int

// The sides.
const (
	RightOf Side = iota
	LeftOf
)

// Arrange places the state diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f := builder{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction, names: figure.Names{}}
	f.reserve(d.Region)
	if err := f.addRegion(graph.NoItem, d.Region, d.Direction, ""); err != nil {
		return diagram.Scene{}, err
	}
	return f.Arrange(ctx, m, o)
}

// builder adds boxes without a state, such as dots and notes, under IDs that no state has.
type builder struct {
	figure.Figure
	names figure.Names
}

func (f *builder) reserve(r Region) {
	for _, s := range r.States {
		f.names.Add(s.ID)
		for _, inner := range s.Regions {
			f.reserve(inner)
		}
	}
}

// addRegion adds a region that flows in a direction, and whose dots get IDs that start with name.
func (f *builder) addRegion(parent graph.ItemIndex, r Region, flow diagram.Direction, name string) error {
	var start, end string
	if slices.ContainsFunc(r.Transitions, func(t Transition) bool { return t.From == StartEnd }) {
		start = f.names.Unused(name + StartEnd + "start")
		f.Add(figure.Box{ID: start, Parent: parent, Shape: diagram.StartDot})
	}
	notes := map[string]figure.Notes{}
	for _, n := range r.Notes {
		if err := validate.Known(n.Side, n.State, RightOf, LeftOf); err != nil {
			return err
		}
		beside := notes[n.State]
		if n.Side == LeftOf {
			beside.Left = append(beside.Left, n.Text)
		} else {
			beside.Right = append(beside.Right, n.Text)
		}
		notes[n.State] = beside
	}
	for _, s := range r.States {
		add := func(place graph.ItemIndex) error { return f.addState(place, s, flow) }
		if err := f.AddBetween(parent, s.ID, notes[s.ID], f.names, add); err != nil {
			return err
		}
		delete(notes, s.ID)
	}
	for _, n := range r.Notes {
		if _, left := notes[n.State]; left {
			return &diagram.InvalidError{ID: n.State, Reason: fmt.Sprintf("the region of the note %q has no such state", n.Text)}
		}
	}
	if slices.ContainsFunc(r.Transitions, func(t Transition) bool { return t.To == StartEnd }) {
		end = f.names.Unused(name + StartEnd + "end")
		f.Add(figure.Box{ID: end, Parent: parent, Shape: diagram.EndDot})
	}
	for _, t := range r.Transitions {
		edge := figure.Edge{ID: t.ID, From: t.From, To: t.To, Head: diagram.ArrowMarker, Texts: []figure.Text{{Text: t.Label}}}
		if t.From == StartEnd {
			edge.From = start
		}
		if t.To == StartEnd {
			edge.To = end
		}
		f.Edges = append(f.Edges, edge)
	}
	return nil
}

func (f *builder) addState(parent graph.ItemIndex, s State, flow diagram.Direction) error {
	if err := validate.Known(s.Kind, s.ID, Simple, Choice, Fork, Join); err != nil {
		return err
	}
	box := figure.Box{ID: s.ID, Parent: parent, Style: s.Style, Shape: diagram.Rounded}
	switch s.Kind {
	case Choice:
		box.Shape = diagram.Diamond
		if s.Label != "" {
			box.Sections = figure.Label(s.Label)
		}
	case Fork, Join:
		box.Shape = diagram.Bar
	default:
		box.Sections = figure.Label(cmp.Or(s.Label, s.ID))
	}
	if len(s.Regions) == 0 {
		f.Add(box)
		return nil
	}
	if s.Kind != Simple {
		return &diagram.InvalidError{ID: s.ID, Reason: "a choice, fork or join has no regions"}
	}
	box.Kind, box.Shape = graph.Container, diagram.Container
	if len(s.Regions) == 1 {
		box.Direction = cmp.Or(s.Regions[0].Direction, flow)
		return f.addRegion(f.Add(box), s.Regions[0], box.Direction, s.ID)
	}
	// Regions stand side by side, which is across a flow down.
	box.Direction, box.Parts, box.Dividers = diagram.Down, graph.Apart, figure.DashedDividers
	self := f.Add(box)
	for i, r := range s.Regions {
		if err := validate.Known(r.Direction, s.ID, diagram.Free, diagram.Down, diagram.Up, diagram.Right, diagram.Left); err != nil {
			return err
		}
		own := cmp.Or(r.Direction, flow)
		group := f.Add(figure.Box{Parent: self, Kind: graph.Group, Direction: own})
		if err := f.addRegion(group, r, own, fmt.Sprintf("%s/%d", s.ID, i+1)); err != nil {
			return err
		}
	}
	return nil
}
