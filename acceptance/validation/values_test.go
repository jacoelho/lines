package validation_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/class"
	"github.com/jacoelho/lines/diagram/entity"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/diagram/sequence"
	"github.com/jacoelho/lines/diagram/state"
	"github.com/jacoelho/lines/render/terminal"
)

func TestElementWithoutAnIDIsRefused(t *testing.T) {
	for name, d := range map[string]diagram.Diagram{
		"flowchart": flowchart.Diagram{Nodes: []flowchart.Node{{Label: "x"}}},
		"container": flowchart.Diagram{Containers: []flowchart.Container{{Label: "x"}}},
		"class":     class.Diagram{Classes: []class.Class{{Label: "x"}}},
		"entity":    entity.Diagram{Entities: []entity.Entity{{Label: "x"}}},
		"state":     state.Diagram{States: []state.State{{Label: "x"}}},
		"sequence":  sequence.Diagram{Participants: []sequence.Participant{{Label: "x"}}},
	} {
		_, err := d.Arrange(t.Context(), imageMedium(), diagram.Options{})
		invalidError(t, name, err)
	}
}

func TestClassesAndNamespacesHaveIDsOfTheirOwn(t *testing.T) {
	shop, order := class.Class{ID: "Shop"}, class.Namespace{ID: "Shop", Classes: []class.Class{{ID: "Order"}}}
	for name, c := range map[string]struct {
		diagram class.Diagram
		valid   bool
	}{
		"class and namespace":            {class.Diagram{Classes: []class.Class{shop}, Namespaces: []class.Namespace{order}}, true},
		"with a namespace of that name":  {class.Diagram{Classes: []class.Class{shop}, Namespaces: []class.Namespace{order, {ID: "namespace Shop"}}}, true},
		"with a class of that name":      {class.Diagram{Classes: []class.Class{shop, {ID: "namespace Shop"}}, Namespaces: []class.Namespace{order}}, true},
		"two namespaces":                 {class.Diagram{Namespaces: []class.Namespace{order, {ID: "Shop"}}}, false},
		"two namespaces beside a class":  {class.Diagram{Classes: []class.Class{shop}, Namespaces: []class.Namespace{order, {ID: "Shop"}}}, false},
		"two classes":                    {class.Diagram{Classes: []class.Class{shop, shop}}, false},
		"relation to a namespace":        {class.Diagram{Namespaces: []class.Namespace{order}, Relations: []class.Relation{{From: "Order", To: "Shop"}}}, false},
		"relation to a class beside one": {class.Diagram{Classes: []class.Class{shop}, Namespaces: []class.Namespace{order}, Relations: []class.Relation{{From: "Order", To: "Shop"}}}, true},
	} {
		_, err := c.diagram.Arrange(t.Context(), imageMedium(), diagram.Options{})
		if !c.valid {
			invalidError(t, name, err)
		} else if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestThemeWithoutADiagramIsRefused(t *testing.T) {
	_, err := diagram.Themed{}.Arrange(t.Context(), imageMedium(), diagram.Options{})
	if _, ok := errors.AsType[*diagram.InvalidError](err); !ok {
		t.Errorf("got error %v, want a *diagram.InvalidError", err)
	}
}

func TestMediumThatCannotMeasureTextIsRefused(t *testing.T) {
	m := imageMedium()
	m.Measure = nil
	for name, d := range map[string]diagram.Diagram{
		"flowchart": flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a"}}},
		"sequence":  sequence.Diagram{Participants: []sequence.Participant{{ID: "a"}}},
	} {
		_, err := d.Arrange(t.Context(), m, diagram.Options{})
		invalidError(t, name, err)
	}
}

func TestMediumWithoutRoomForLinesIsRefused(t *testing.T) {
	d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a"}}, Edges: []flowchart.Edge{{From: "a", To: "a"}}}
	for _, gap := range []diagram.Size{{}, {Width: 24}, {Height: 24}, {Width: -4, Height: 24}, {Width: 1, Height: 1}} {
		m := imageMedium()
		m.Gap = gap
		_, err := d.Arrange(t.Context(), m, diagram.Options{})
		invalidError(t, fmt.Sprint(gap), err)
	}
}

func TestUnknownValuesAreRefusedAndNameTheirElement(t *testing.T) {
	const bad = 99
	nodes := []flowchart.Node{{ID: "a"}, {ID: "b"}}
	classes := []class.Class{{ID: "a"}, {ID: "b"}}
	entities := []entity.Entity{{ID: "a"}, {ID: "b"}}
	message := sequence.Message{From: "a", To: "b"}
	steps := func(s ...sequence.Step) sequence.Diagram {
		return sequence.Diagram{Steps: append([]sequence.Step{message}, s...)}
	}
	for name, c := range map[string]struct {
		diagram diagram.Diagram
		id      string
	}{
		"direction":                      {flowchart.Diagram{Direction: bad, Nodes: nodes}, ""},
		"container direction":            {flowchart.Diagram{Nodes: nodes, Containers: []flowchart.Container{{ID: "c", Direction: bad}}}, "c"},
		"shape":                          {flowchart.Diagram{Nodes: []flowchart.Node{{ID: "a", Shape: bad}}}, "a"},
		"edge line":                      {flowchart.Diagram{Nodes: nodes, Edges: []flowchart.Edge{{From: "a", To: "b", Line: bad}}}, "a->b"},
		"edge head":                      {flowchart.Diagram{Nodes: nodes, Edges: []flowchart.Edge{{ID: "e", From: "a", To: "b", Head: bad}}}, "e"},
		"edge tail":                      {flowchart.Diagram{Nodes: nodes, Edges: []flowchart.Edge{{From: "a", To: "b", Tail: bad}}}, "a->b"},
		"class relation line":            {class.Diagram{Classes: classes, Relations: []class.Relation{{From: "a", To: "b", Line: bad}}}, "a->b"},
		"class relation from":            {class.Diagram{Classes: classes, Relations: []class.Relation{{From: "a", To: "b", FromEnd: bad}}}, "a->b"},
		"class relation to":              {class.Diagram{Classes: classes, Relations: []class.Relation{{From: "a", To: "b", ToEnd: bad}}}, "a->b"},
		"entity relation":                {entity.Diagram{Entities: entities, Relations: []entity.Relation{{From: "a", To: "b", Kind: bad}}}, "a->b"},
		"cardinality":                    {entity.Diagram{Entities: entities, Relations: []entity.Relation{{From: "a", To: "b", ToCardinality: bad}}}, "a->b"},
		"key":                            {entity.Diagram{Entities: []entity.Entity{{ID: "a", Attributes: []entity.Attribute{{Keys: []entity.Key{bad}}}}}}, "a"},
		"entity container direction":     {entity.Diagram{Entities: entities, Containers: []entity.Container{{ID: "c", Direction: bad}}}, "c"},
		"entity in two containers":       {entity.Diagram{Entities: entities, Containers: []entity.Container{{ID: "c", Entities: entities[:1]}}}, "a"},
		"state kind":                     {state.Diagram{States: []state.State{{ID: "a", Kind: bad}}}, "a"},
		"state region direction":         {state.Diagram{States: []state.State{{ID: "a", Regions: []state.Region{{Direction: bad}, {}}}}}, "a"},
		"state only region direction":    {state.Diagram{States: []state.State{{ID: "a", Regions: []state.Region{{Direction: bad}}}}}, "a"},
		"state note side":                {state.Diagram{States: []state.State{{ID: "a"}}, Notes: []state.Note{{State: "a", Side: bad}}}, "a"},
		"participant rows":               {sequence.Diagram{Rows: bad, Steps: []sequence.Step{message}}, ""},
		"numbering":                      {sequence.Diagram{Numbering: bad, Steps: []sequence.Step{message}}, ""},
		"class note":                     {class.Diagram{Classes: classes, Notes: []class.Note{{Class: "x", Text: "y"}}}, "x"},
		"message line":                   {steps(sequence.Message{From: "a", To: "b", Line: bad}), "a->b"},
		"message head":                   {steps(sequence.Message{ID: "m", From: "a", To: "b", Head: bad}), "m"},
		"message tail":                   {steps(sequence.Message{ID: "m", From: "a", To: "b", Tail: bad}), "m"},
		"message end":                    {steps(sequence.Message{ID: "m", From: "a", To: "b", Destroys: bad}), "m"},
		"message to itself that creates": {steps(sequence.Message{From: "a", To: "a", Creates: true}), "a"},
		"creation of a used participant": {steps(message, sequence.Message{From: "a", To: "b", Creates: true}), "b"},
		"use after the end":              {steps(sequence.Message{From: "a", To: "b", Destroys: sequence.Sender}, message), "a"},
		"participant kind":               {sequence.Diagram{Participants: []sequence.Participant{{ID: "a", Kind: bad}}}, "a"},
		"group of a stranger":            {sequence.Diagram{Groups: []sequence.Group{{Participants: []string{"x"}}}, Steps: []sequence.Step{message}}, "x"},
		"participant in two groups":      {sequence.Diagram{Groups: []sequence.Group{{Participants: []string{"a"}}, {Participants: []string{"a"}}}, Steps: []sequence.Step{message}}, "a"},
		"group of nobody":                {sequence.Diagram{Groups: []sequence.Group{{}}, Steps: []sequence.Step{message}}, ""},
		"group of distant columns": {sequence.Diagram{
			Groups: []sequence.Group{{Participants: []string{"a", "c"}}}, Steps: []sequence.Step{message, sequence.Message{From: "b", To: "c"}},
		}, ""},
		"group transparency":    {sequence.Diagram{Groups: []sequence.Group{{Participants: []string{"a"}, Transparency: 101}}, Steps: []sequence.Step{message}}, ""},
		"region transparency":   {steps(sequence.Region{Transparency: math.MinInt}), ""},
		"number start":          {steps(sequence.Number{Start: math.MaxInt, Step: 1}), ""},
		"number step":           {steps(sequence.Number{Start: 1, Step: math.MinInt}), ""},
		"number without a step": {steps(sequence.Number{Start: 1}), ""},
		"note side":             {steps(sequence.Note{Over: []string{"a"}, Side: bad}), ""},
		"activation":            {steps(sequence.Activation{Participant: "a", Change: bad}), "a"},
		"frame":                 {steps(sequence.Frame{Kind: bad, Sections: []sequence.Section{{}}}), ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.diagram.Arrange(t.Context(), imageMedium(), diagram.Options{})
			if got := invalidError(t, "Arrange", err); got.ID != c.id {
				t.Errorf("the error names %q, want %q: %v", got.ID, c.id, err)
			}
		})
	}
}

func TestDrawingsTooLargeForMemoryAreRefused(t *testing.T) {
	const nodes = 3000
	chain := flowchart.Diagram{Direction: diagram.Right, Nodes: []flowchart.Node{{ID: "n0"}}}
	for i := range nodes {
		chain.Nodes = append(chain.Nodes, flowchart.Node{ID: fmt.Sprintf("n%d", i+1)}, flowchart.Node{ID: fmt.Sprintf("alone%d", i)})
		chain.Edges = append(chain.Edges, flowchart.Edge{From: chain.Nodes[max(0, 2*i-1)].ID, To: fmt.Sprintf("n%d", i+1)})
	}
	passing := flowchart.Diagram{Direction: diagram.Right, Nodes: chain.Nodes, Edges: slices.Clone(chain.Edges)}
	for range 200 {
		passing.Edges = append(passing.Edges, flowchart.Edge{From: "n0", To: fmt.Sprintf("n%d", nodes)})
	}
	talk := sequence.Diagram{}
	for i := range 2000 {
		talk.Steps = append(talk.Steps, sequence.Message{From: fmt.Sprintf("p%d", i), To: fmt.Sprintf("p%d", i+1), Text: "x"})
	}
	for name, c := range map[string]struct {
		diagram  diagram.Diagram
		quantity diagram.Quantity
	}{
		"long chain":             {chain, diagram.GridSquares},
		"edges past many layers": {passing, diagram.Layers},
		"long talk":              {talk, diagram.Cells},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := terminal.Render(t.Context(), c.diagram, terminal.Options{})
			refused, ok := errors.AsType[*diagram.LimitError](err)
			if !ok {
				t.Fatalf("got error %v (%T), want a *diagram.LimitError", err, err)
			}
			if refused.Quantity != c.quantity || refused.Got <= refused.Max {
				t.Errorf("got the refusal %v, want more %v than the limit", refused, c.quantity)
			}
		})
	}
}
