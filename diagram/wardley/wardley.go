// Package wardley describes Wardley maps: the parts of a business by how visible they are to its users and how evolved
// they are.
package wardley

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Wardley map. A larger visibility is higher up and a larger evolution is further to the right. What would
// cover something else at its position stands beside that position.
type Diagram struct {
	Title       string
	Accessible  diagram.Accessible
	Stages      []Stage // of the evolution, empty for Genesis, Custom Built, Product and Commodity
	Components  []Component
	Links       []Link
	Notes       []Note
	Annotations []Annotation
	Forces      []Force
}

// Share is a part of an axis in 1/10,000, from 0 to Whole.
type Share int

// Whole is the end of an axis.
const Whole Share = 10_000

// Position is a place on the map.
type Position struct{ Visibility, Evolution Share }

// Stage is a stretch of the evolution. Stages without an End share the room up to the next stage with one, or up to the
// end of the axis.
type Stage struct {
	Name string
	End  Share // above that of the stage before, zero for none
}

// Component is a part of the map. The IDs of all components and variants are unique.
type Component struct {
	ID        string
	Label     string // empty for none
	At        Position
	Kind      Kind
	Sourcing  Sourcing
	Inertia   bool      // it resists change
	EvolvesTo *Share    // where its evolution leads, nil for nowhere
	Pipeline  []Variant // in a box below the component, which then stands above the middle of the box
}

// Kind says what a component is.
type Kind int

// The kinds of component.
const (
	Part   Kind = iota
	Anchor      // a user or a need, which has a label but no dot, sourcing, inertia or pipeline
)

// Sourcing says where a component comes from.
type Sourcing int

// The ways of sourcing.
const (
	Unstated Sourcing = iota
	Build
	Buy
	Outsource
	Market
)

// Variant is one of several forms of a component, with the visibility of that component.
type Variant struct {
	ID        string
	Label     string // empty for none
	Evolution Share
	EvolvesTo *Share
}

// Link says that From needs To. Both are IDs of components or variants.
type Link struct {
	From, To string
	Label    string
	Dashed   bool
	Flow     Flow
}

// Flow says to which ends of a link an arrow leads.
type Flow int

// The flows.
const (
	NoFlow Flow = iota
	Forward
	Backward
	BothWays
)

// Note is a remark at a place.
type Note struct {
	Text string
	At   Position
}

// Annotation is a number at a place, with its text in a list below the map.
type Annotation struct {
	Number int
	Text   string
	At     Position
}

// Force changes how fast things evolve.
type Force struct {
	Name   string
	At     Position
	Effect Effect
}

// Effect is what a force does to the evolution.
type Effect int

// The effects.
const (
	Accelerates Effect = iota
	Slows
)

// Arrange places the map for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.validate(o); err != nil {
		return diagram.Scene{}, err
	}
	s, err := d.draw(ctx, m)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) validate(o diagram.Options) error {
	elements := len(d.Stages) + len(d.Components) + len(d.Notes) + len(d.Annotations) + len(d.Forces)
	for _, c := range d.Components {
		elements += len(c.Pipeline)
	}
	if err := limit.Elements(elements); err != nil {
		return err
	}
	if err := limit.Edges(len(d.Links), o.MaxEdges); err != nil {
		return err
	}
	if _, ok := Ends(d.Stages); !ok {
		return &diagram.InvalidError{Reason: "the stages do not end one after the other on the axis"}
	}
	ids := map[string]struct{}{}
	use := func(id string) error {
		if id == "" {
			return &diagram.InvalidError{Reason: "a component has no ID"}
		}
		if _, twice := ids[id]; twice {
			return &diagram.InvalidError{ID: id, Reason: "ID is used for two components"}
		}
		ids[id] = struct{}{}
		return nil
	}
	for _, c := range d.Components {
		if err := use(c.ID); err != nil {
			return err
		}
		if err := c.validate(); err != nil {
			return err
		}
		for _, v := range c.Pipeline {
			if err := use(v.ID); err != nil {
				return err
			}
			if !v.Evolution.onAxis() || v.EvolvesTo != nil && !v.EvolvesTo.onAxis() {
				return offAxis(v.ID)
			}
		}
	}
	for _, l := range d.Links {
		name := validate.EdgeName("", l.From, l.To)
		if err := validate.Known(l.Flow, name, NoFlow, Forward, Backward, BothWays); err != nil {
			return err
		}
		for _, end := range []string{l.From, l.To} {
			if _, known := ids[end]; !known {
				return &diagram.InvalidError{ID: name, Reason: "no component has the ID " + end}
			}
		}
		if l.From == l.To {
			return &diagram.InvalidError{ID: name, Reason: "a link needs two components"}
		}
	}
	return d.validateOverlays()
}

func (d Diagram) validateOverlays() error {
	for _, n := range d.Notes {
		if n.Text == "" {
			return &diagram.InvalidError{Reason: "a note has no text"}
		}
		if !n.At.onMap() {
			return offAxis(n.Text)
		}
	}
	for _, a := range d.Annotations {
		if !a.At.onMap() {
			return offAxis(a.Text)
		}
	}
	for _, f := range d.Forces {
		if f.Name == "" {
			return &diagram.InvalidError{Reason: "a force has no name"}
		}
		if err := validate.Known(f.Effect, f.Name, Accelerates, Slows); err != nil {
			return err
		}
		if !f.At.onMap() {
			return offAxis(f.Name)
		}
	}
	return nil
}

func (c Component) validate() error {
	if err := validate.Known(c.Kind, c.ID, Part, Anchor); err != nil {
		return err
	}
	if err := validate.Known(c.Sourcing, c.ID, Unstated, Build, Buy, Outsource, Market); err != nil {
		return err
	}
	if !c.At.onMap() || c.EvolvesTo != nil && !c.EvolvesTo.onAxis() {
		return offAxis(c.ID)
	}
	if c.Kind == Anchor {
		if c.Label == "" {
			return &diagram.InvalidError{ID: c.ID, Reason: "an anchor has no label"}
		}
		if c.Sourcing != Unstated || c.Inertia || len(c.Pipeline) > 0 {
			return &diagram.InvalidError{ID: c.ID, Reason: "an anchor has a sourcing, inertia or a pipeline"}
		}
	}
	return nil
}

func offAxis(id string) error {
	return &diagram.InvalidError{ID: id, Reason: "a position is not on the map"}
}

func (s Share) onAxis() bool { return 0 <= s && s <= Whole }

func (p Position) onMap() bool { return p.Visibility.onAxis() && p.Evolution.onAxis() }

// Ends returns where each stage ends, and reports whether the ends rise from stage to stage without leaving the axis.
func Ends(stages []Stage) (ends []Share, ok bool) {
	ends = make([]Share, len(stages))
	from := Share(0)
	for i := 0; i < len(stages); {
		next, to := i, Whole
		for next < len(stages) && stages[next].End == 0 {
			next++
		}
		n := next - i
		if next < len(stages) {
			to, n = stages[next].End, n+1
		}
		if !to.onAxis() || to-from < Share(n) {
			return nil, false
		}
		for k := range n {
			ends[i+k] = from + (to-from)*Share(k+1)/Share(n)
		}
		i, from = i+n, to
	}
	return ends, true
}
