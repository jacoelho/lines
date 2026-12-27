// Package cynefin describes Cynefin frameworks: what belongs to each of five domains of decisions, and how things move
// between them.
package cynefin

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Cynefin framework. Each domain has a list of items, and an empty one is drawn too.
//
// The ID of a domain is its name in small letters, such as "complex".
type Diagram struct {
	Title        string
	Accessible   diagram.Accessible
	Descriptions Descriptions
	Complex      []string
	Complicated  []string
	Clear        []string
	Chaotic      []string
	Confusion    []string
	Transitions  []Transition
}

// Descriptions says whether each domain shows how to decide in it.
type Descriptions int

// The ways to show descriptions.
const (
	DescriptionsShown Descriptions = iota
	DescriptionsHidden
)

// Transition is a move from one domain to another one.
type Transition struct {
	From, To Domain
	Label    string // can be empty
}

// Domain is a part of the framework.
type Domain int

// The domains.
const (
	Complex Domain = iota
	Complicated
	Clear
	Chaotic
	Confusion
)

// domain is what the framework says about a Domain, and its place. Confusion is in the middle and has none.
type domain struct {
	id, name     string
	descriptions []string
	right, lower bool
}

var domains = [...]domain{
	Complex:     {id: "complex", name: "Complex", descriptions: []string{"Probe → Sense → Respond", "Emergent Practices"}},
	Complicated: {id: "complicated", name: "Complicated", descriptions: []string{"Sense → Analyse → Respond", "Good Practices"}, right: true},
	Clear:       {id: "clear", name: "Clear", descriptions: []string{"Sense → Categorise → Respond", "Best Practices"}, right: true, lower: true},
	Chaotic:     {id: "chaotic", name: "Chaotic", descriptions: []string{"Act → Sense → Respond", "Novel Practices"}, lower: true},
	Confusion:   {id: "confusion", name: "Confusion", descriptions: []string{"Disorder"}},
}

func (d Diagram) items(of Domain) []string {
	return [...][]string{Complex: d.Complex, Complicated: d.Complicated, Clear: d.Clear, Chaotic: d.Chaotic, Confusion: d.Confusion}[of]
}

// Arrange places the framework for a medium. It allows 5,000 items.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.check(o); err != nil {
		return diagram.Scene{}, err
	}
	ids, err := validate.NameEdges(make([]string, len(d.Transitions)), func(i int) string {
		return validate.EdgeName("", domains[d.Transitions[i].From].id, domains[d.Transitions[i].To].id)
	})
	if err != nil {
		return diagram.Scene{}, err
	}
	s, err := d.arrange(ctx, m, ids)
	if err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check(o diagram.Options) error {
	if err := validate.Known(d.Descriptions, "", DescriptionsShown, DescriptionsHidden); err != nil {
		return err
	}
	if err := limit.Elements(len(d.Complex) + len(d.Complicated) + len(d.Clear) + len(d.Chaotic) + len(d.Confusion)); err != nil {
		return err
	}
	if err := limit.Edges(len(d.Transitions), o.MaxEdges); err != nil {
		return err
	}
	for _, t := range d.Transitions {
		for _, end := range []Domain{t.From, t.To} {
			if err := validate.Known(end, "", Complex, Complicated, Clear, Chaotic, Confusion); err != nil {
				return err
			}
		}
		if t.From == t.To {
			id := domains[t.From].id
			return &diagram.InvalidError{ID: validate.EdgeName("", id, id), Reason: "a transition leads back to its own domain"}
		}
	}
	return nil
}
