package figure

import (
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Names holds the IDs of the elements of a diagram, so that a box for no element gets another one.
type Names map[string]struct{}

// Add reserves the ID of an element.
func (n Names) Add(id string) { n[id] = struct{}{} }

// Unused reserves and returns name, or the first of "name (2)", "name (3)" and so on that is free.
func (n Names) Unused(name string) string {
	id := name
	for i := 2; ; i++ {
		if _, taken := n[id]; !taken {
			n.Add(id)
			return id
		}
		id = fmt.Sprintf("%s (%d)", name, i)
	}
}

// Notes are the texts beside a box.
type Notes struct{ Left, Right []string }

// AddNote appends a box with a remark.
func (f *Figure) AddNote(parent graph.ItemIndex, id, text string) {
	f.Add(Box{ID: id, Parent: parent, Shape: diagram.Note, Sections: []Section{{Line(text, diagram.MemberText)}}})
}

// AddBetween calls add to append the box with an ID, and joins its notes to it with dashed lines, which run from left
// to right.
func (f *Figure) AddBetween(parent graph.ItemIndex, id string, notes Notes, names Names, add func(parent graph.ItemIndex) error) error {
	if len(notes.Left)+len(notes.Right) == 0 {
		return add(parent)
	}
	group := f.Add(Box{Parent: parent, Kind: graph.Group, Direction: diagram.Right, Turning: Fixed, Parts: graph.AsGiven})
	count := 0
	note := func(text string) string {
		count++
		name := names.Unused(fmt.Sprintf("%s note %d", id, count))
		f.AddNote(group, name, text)
		return name
	}
	for _, text := range notes.Left {
		f.Edges = append(f.Edges, Edge{From: note(text), To: id, Stroke: diagram.Dashed})
	}
	if err := add(group); err != nil {
		return err
	}
	for _, text := range notes.Right {
		f.Edges = append(f.Edges, Edge{From: id, To: note(text), Stroke: diagram.Dashed})
	}
	return nil
}
