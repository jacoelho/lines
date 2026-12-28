// Package figure turns boxes and the edges between them into a scene, for every kind of diagram that is made of them.
// Each of these kinds says what its elements look like, and shares the rest.
package figure

import (
	"cmp"
	"fmt"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Figure is a diagram without the meaning of its kind.
type Figure struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction
	Boxes      []Box // by graph.ItemIndex, a container before what it holds
	Edges      []Edge
}

// Box is a node or container before its placement.
type Box struct {
	ID        string
	Parent    graph.ItemIndex
	Kind      graph.ItemKind
	Shape     diagram.Shape
	Icon      diagram.IconKind
	Style     diagram.Style
	Sections  []Section // a line separates each from the one before, and an empty one keeps its place
	Look      Look
	Direction diagram.Direction
	Turning   Turning
	Parts     graph.PartOrder
	Dividers  Dividers
	Open      bool // edges of other boxes may cross this container
}

// Section is a part of a box between two lines.
type Section []Row

// Row is one line of cells in a box. Rows with several cells form columns. A single one is centred, but for
// diagram.MemberText.
type Row struct {
	Cells   []Cell
	Letters int // about how many letters a line of a single cell has at most, 0 for no limit
}

// Cell is one text of a row.
type Cell struct {
	Text string
	Role diagram.TextRole
}

// Look says how the sections of a box are told apart, and how large a symbol is.
type Look int

// The looks.
const (
	Plain  Look = iota
	Table       // the first section is a header, and the rows after it are striped
	Header      // the first section has a different fill, with compact rows below
	Small       // a symbol of two grid steps, where lines join
)

// Label returns the sections of a box with one centred text.
func Label(text string) []Section { return []Section{{Line(text, diagram.LabelText)}} }

// Line returns a row with one text, which is centred unless it is the text of a member.
func Line(text string, role diagram.TextRole) Row { return Row{Cells: []Cell{{text, role}}} }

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
	Stroke     diagram.Stroke
	Tail, Head diagram.Marker
	Texts      []Text
	Style      diagram.Style
	Hidden     bool // it takes part in the arrangement and is not in the scene
	FromDock   Dock
	ToDock     Dock
}

// Dock asks for the place where an edge meets its element. The zero value leaves the place to the arrangement.
type Dock struct {
	Side   diagram.Direction // Free for any side
	Beside string            // ID of an element inside this container whose middle the edge should meet, empty for none
}

// Text is a label at a place along an edge.
type Text struct {
	Text string
	At   graph.Position
}

// Add appends a box and returns its index.
func (f *Figure) Add(b Box) graph.ItemIndex {
	f.Boxes = append(f.Boxes, b)
	return graph.ItemIndex(len(f.Boxes) - 1)
}

// check validates the figure. It returns the index of each box by its ID, and a copy of the edges in which
// an edge without an ID has a generated one.
func (f *Figure) check(o diagram.Options) (map[string]graph.ItemIndex, []Edge, error) {
	if err := limit.Edges(len(f.Edges), o.MaxEdges); err != nil {
		return nil, nil, err
	}
	if err := validate.Known(f.Direction, "", directions...); err != nil {
		return nil, nil, err
	}
	index := make(map[string]graph.ItemIndex, len(f.Boxes))
	for i, b := range f.Boxes {
		if err := cmp.Or(validate.Known(b.Direction, b.ID, directions...), checkStyle(b.Style, b.ID)); err != nil {
			return nil, nil, err
		}
		if b.Kind == graph.Group {
			continue
		}
		if b.ID == "" {
			return nil, nil, &diagram.InvalidError{Reason: "an element has no ID"}
		}
		if _, twice := index[b.ID]; twice {
			return nil, nil, &diagram.InvalidError{ID: b.ID, Reason: "ID is used twice"}
		}
		index[b.ID] = graph.ItemIndex(i)
	}
	ids := make([]string, len(f.Edges))
	for i, e := range f.Edges {
		ids[i] = e.ID
	}
	ids, err := validate.NameEdges(ids, func(i int) string { return validate.EdgeName("", f.Edges[i].From, f.Edges[i].To) })
	if err != nil {
		return nil, nil, err
	}
	edges := make([]Edge, len(f.Edges))
	for i, e := range f.Edges {
		e.ID = ids[i]
		if err := checkStyle(e.Style, e.ID); err != nil {
			return nil, nil, err
		}
		edges[i] = e
		for _, end := range []string{e.From, e.To} {
			if _, ok := index[end]; !ok {
				return nil, nil, &diagram.InvalidError{ID: e.ID, Reason: fmt.Sprintf("no element has the ID %q", end)}
			}
		}
	}
	return index, edges, nil
}

func checkStyle(s diagram.Style, id string) error {
	return cmp.Or(
		validate.Known(s.Weight, id, 0, diagram.ThinWeight, diagram.NormalWeight, diagram.ThickWeight),
		validate.Known(s.Dash, id, 0, diagram.NoDash, diagram.ShortDash, diagram.LongDash),
	)
}

var directions = []diagram.Direction{diagram.Free, diagram.Down, diagram.Up, diagram.Right, diagram.Left}
