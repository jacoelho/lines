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
	Direction  diagram.Direction
	Region
}

// Region holds states and the transitions written among them.
type Region struct {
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
	f := builder{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction, used: map[string]struct{}{}}
	f.reserve(d.Region)
	if err := f.addRegion(graph.NoItem, d.Region, ""); err != nil {
		return diagram.Scene{}, err
	}
	return f.Arrange(ctx, m, o)
}

// builder adds boxes without a state, such as dots and notes, under IDs that no state has.
type builder struct {
	figure.Figure
	used map[string]struct{}
}

func (f *builder) reserve(r Region) {
	for _, s := range r.States {
		f.used[s.ID] = struct{}{}
		for _, inner := range s.Regions {
			f.reserve(inner)
		}
	}
}

// unused returns name, or the first of "name (2)", "name (3)" and so on that is free.
func (f *builder) unused(name string) string {
	id := name
	for n := 2; ; n++ {
		if _, taken := f.used[id]; !taken {
			f.used[id] = struct{}{}
			return id
		}
		id = fmt.Sprintf("%s (%d)", name, n)
	}
}

// addRegion adds a region whose dots get IDs that start with name.
func (f *builder) addRegion(parent graph.ItemIndex, r Region, name string) error {
	var start, end string
	if slices.ContainsFunc(r.Transitions, func(t Transition) bool { return t.From == StartEnd }) {
		start = f.unused(name + StartEnd + "start")
		f.Add(figure.Box{ID: start, Parent: parent, Shape: diagram.StartDot})
	}
	left, right := map[string][]Note{}, map[string][]Note{}
	for _, n := range r.Notes {
		if err := validate.Known(n.Side, n.State, RightOf, LeftOf); err != nil {
			return err
		}
		if n.Side == LeftOf {
			left[n.State] = append(left[n.State], n)
		} else {
			right[n.State] = append(right[n.State], n)
		}
	}
	for _, s := range r.States {
		place := parent
		if len(left[s.ID])+len(right[s.ID]) > 0 {
			place = f.Add(figure.Box{
				Parent: parent, Kind: graph.Group, Direction: diagram.Right, Turning: figure.Fixed, Parts: graph.AsGiven,
			})
		}
		f.addNotes(place, left[s.ID], 0)
		if err := f.addState(place, s); err != nil {
			return err
		}
		f.addNotes(place, right[s.ID], len(left[s.ID]))
		delete(left, s.ID)
		delete(right, s.ID)
	}
	for _, n := range r.Notes {
		if len(left[n.State])+len(right[n.State]) > 0 {
			return &diagram.InvalidError{ID: n.State, Reason: fmt.Sprintf("the region of the note %q has no such state", n.Text)}
		}
	}
	if slices.ContainsFunc(r.Transitions, func(t Transition) bool { return t.To == StartEnd }) {
		end = f.unused(name + StartEnd + "end")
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

// addNotes joins each note to its state with a dashed line, which runs from left to right.
func (f *builder) addNotes(parent graph.ItemIndex, notes []Note, before int) {
	for i, n := range notes {
		id := f.unused(fmt.Sprintf("%s note %d", n.State, before+i+1))
		f.Add(figure.Box{
			ID: id, Parent: parent, Shape: diagram.Note, Sections: []figure.Section{{figure.Line(n.Text, diagram.MemberText)}},
		})
		line := figure.Edge{From: n.State, To: id, Stroke: diagram.Dashed}
		if n.Side == LeftOf {
			line.From, line.To = id, n.State
		}
		f.Edges = append(f.Edges, line)
	}
}

func (f *builder) addState(parent graph.ItemIndex, s State) error {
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
		return f.addRegion(f.Add(box), s.Regions[0], s.ID)
	}
	// Regions stand side by side, which is across a flow down.
	box.Direction, box.Parts, box.Dividers = diagram.Down, graph.Apart, figure.DashedDividers
	self := f.Add(box)
	for i, r := range s.Regions {
		group := f.Add(figure.Box{Parent: self, Kind: graph.Group, Direction: f.Direction})
		if err := f.addRegion(group, r, fmt.Sprintf("%s/%d", s.ID, i+1)); err != nil {
			return err
		}
	}
	return nil
}
