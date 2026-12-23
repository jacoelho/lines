// Package figure turns the boxes and edges of flowcharts, class, state and entity diagrams into a scene.
// Each of these kinds says what its elements look like, and shares the rest.
package figure

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/jacoelho/lines"
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Figure is a diagram without the meaning of its kind.
type Figure struct {
	Title     string
	Direction lines.Direction
	Boxes     []Box // by graph.ItemIndex, a container before what it holds
	Edges     []Edge
}

// Box is a node or container before its placement.
type Box struct {
	ID        string
	Parent    graph.ItemIndex
	Kind      graph.ItemKind
	Shape     lines.Shape
	Style     lines.Style
	Sections  []Section // a line separates each from the one before, and an empty one keeps its place
	Look      Look
	Direction lines.Direction
	Turning   Turning
	Parts     graph.PartOrder
	Dividers  Dividers
}

// Section is a part of a box between two lines.
type Section []Row

// Row is one line of cells in a box. Rows with several cells form columns. A single one is centred, but for
// lines.MemberText.
type Row struct {
	Cells []Cell
}

// Cell is one text of a row.
type Cell struct {
	Text string
	Role lines.TextRole
}

// Look says how the sections of a box are told apart.
type Look int

// The looks.
const (
	Plain Look = iota
	Table      // the first section is a header, and the rows after it are striped
)

// Label returns the sections of a box with one centred text.
func Label(text string) []Section { return []Section{{Line(text, lines.LabelText)}} }

// Line returns a row with one text, which is centred unless it is the text of a member.
func Line(text string, role lines.TextRole) Row { return Row{Cells: []Cell{{text, role}}} }

// Turning says whether a group or container may lead down instead, so that the figure fits a width.
type Turning int

// The ways to treat a direction.
const (
	Turnable Turning = iota
	Fixed
)

// Dividers says what stands between the groups inside a container.
type Dividers int

// The dividers.
const (
	NoDividers Dividers = iota
	DashedDividers
)

// Edge joins the elements with the IDs From and To.
type Edge struct {
	ID         string
	From, To   string
	Flow       graph.Flow
	Stroke     lines.Stroke
	Tail, Head lines.Marker
	Texts      []Text
}

// Text is a label at a place along an edge.
type Text struct {
	Text string
	At   graph.Position
}

const defaultMaxEdges = 5000

// Add appends a box and returns its index.
func (f *Figure) Add(b Box) graph.ItemIndex {
	f.Boxes = append(f.Boxes, b)
	return graph.ItemIndex(len(f.Boxes) - 1)
}

// CheckLimit refuses more edges than the options allow.
func CheckLimit(edges int, o lines.Options) error {
	if limit := cmp.Or(o.MaxEdges, defaultMaxEdges); edges > limit {
		return &lines.InvalidError{Reason: fmt.Sprintf("%d edges, and the limit is %d", edges, limit)}
	}
	return nil
}

// check validates the figure. It returns the index of each box by its ID, and a copy of the edges in which
// an edge without an ID has a generated one.
func (f *Figure) check(o lines.Options) (map[string]graph.ItemIndex, []Edge, error) {
	if err := CheckLimit(len(f.Edges), o); err != nil {
		return nil, nil, err
	}
	if err := Known(f.Direction, "", directions...); err != nil {
		return nil, nil, err
	}
	index := make(map[string]graph.ItemIndex, len(f.Boxes))
	for i, b := range f.Boxes {
		if err := Known(b.Direction, b.ID, directions...); err != nil {
			return nil, nil, err
		}
		if b.Kind == graph.Group {
			continue
		}
		if b.ID == "" {
			return nil, nil, &lines.InvalidError{Reason: "an element has no ID"}
		}
		if _, twice := index[b.ID]; twice {
			return nil, nil, &lines.InvalidError{ID: b.ID, Reason: "ID is used twice"}
		}
		index[b.ID] = graph.ItemIndex(i)
	}
	ids := make([]string, len(f.Edges))
	for i, e := range f.Edges {
		ids[i] = e.ID
	}
	ids, err := NameEdges(ids, func(i int) string { return EdgeName("", f.Edges[i].From, f.Edges[i].To) })
	if err != nil {
		return nil, nil, err
	}
	edges := make([]Edge, len(f.Edges))
	for i, e := range f.Edges {
		e.ID = ids[i]
		edges[i] = e
		for _, end := range []string{e.From, e.To} {
			if _, ok := index[end]; !ok {
				return nil, nil, &lines.InvalidError{ID: e.ID, Reason: fmt.Sprintf("no element has the ID %q", end)}
			}
		}
	}
	return index, edges, nil
}

var directions = []lines.Direction{lines.Free, lines.Down, lines.Up, lines.Right, lines.Left}

// Known refuses a value that is not among those of its type. The ID names the element that has it.
func Known[T ~int](value T, id string, values ...T) error {
	if !slices.Contains(values, value) {
		return &lines.InvalidError{ID: id, Reason: fmt.Sprintf("%T has no value %d", value, int(value))}
	}
	return nil
}

// Lookup returns what stands for a value, and refuses one that is not among those of its type.
func Lookup[T ~int, V any](of map[T]V, value T, id string) (V, error) {
	found, ok := of[value]
	if !ok {
		return found, Known(value, id)
	}
	return found, nil
}

// EdgeName is what an edge is called in an error before it has a generated ID.
func EdgeName(id, from, to string) string { return cmp.Or(id, from+"->"+to) }

// CheckMedium refuses a medium that cannot measure text.
func CheckMedium(m lines.Medium) error {
	if m.Measure == nil {
		return &lines.InvalidError{Reason: "the medium has no function that measures text"}
	}
	return nil
}

// NameEdges gives each empty ID the base name of its edge, with #2 and so on for the next ones.
func NameEdges(ids []string, base func(i int) string) ([]string, error) {
	used := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, twice := used[id]; twice {
			return nil, &lines.InvalidError{ID: id, Reason: "ID is used for two edges"}
		}
		used[id] = struct{}{}
	}
	named := make([]string, len(ids))
	count := map[string]int{}
	for i, id := range ids {
		for name := base(i); id == ""; {
			count[name]++
			next := name
			if n := count[name]; n > 1 {
				next = fmt.Sprintf("%s#%d", name, n)
			}
			if _, taken := used[next]; !taken {
				id = next
				used[id] = struct{}{}
			}
		}
		named[i] = id
	}
	return named, nil
}
