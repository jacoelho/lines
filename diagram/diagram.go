// Package diagram defines what diagram kinds and outputs share: a Diagram arranges itself for a Medium into a Scene,
// and an output such as svg, png or terminal renders the Scene.
package diagram

import "context"

// Diagram is a value of one of the five kinds. Arrange places it for a medium and changes neither argument.
type Diagram interface {
	Arrange(ctx context.Context, m Medium, o Options) (Scene, error)
}

// Options control the search for a layout. The zero value tries seeds 1, 2 and 3 and allows 5,000 edges.
type Options struct {
	Seeds    []uint64
	MaxEdges int
}

// Medium says what a scene is made for. All lengths are whole units: a cell, or a fraction of a pixel.
type Medium struct {
	Measure  func(text string, role TextRole) Size // one line of text
	Gap      Size                                  // least space between boxes, across and down, at least 2 each
	Padding  Size                                  // space between a box and its text
	MaxWidth int                                   // 0 means no limit

	MarkerSize func(Marker) Size // room for a marker across its line and along it, nil for none

	// Slants reports whether the outline of a shape leaves its rectangle at a point on the edge of the
	// rectangle, measured from its top left corner. Lines avoid such points. When Slants is nil, a line may
	// meet any point of the rectangle, also beside the tip of a diamond. Several goroutines may call it at once.
	Slants func(Shape, Size, Point) bool

	Sign        func(Shape) string // text before the label of a shape that the output cannot draw, nil for none
	Cardinality Cardinality
}

// Cardinality says how an output shows the numbers at the ends of an entity relation.
type Cardinality int

// The ways to show a cardinality.
const (
	CrowsFoot Cardinality = iota // as markers
	Written                      // as text beside the end
)

// Scene is a finished arrangement. Every element carries the ID it had in the diagram.
type Scene struct {
	Size     Size
	Boxes    []Box // a container comes before the boxes inside it
	Lines    []Line
	Texts    []Text
	Warnings []Warning
}

// Nodes returns the rectangle of each box by ID, containers included. A participant of a sequence diagram can have
// two boxes with one ID, and the first is the upper one. The frames, notes and bars of a sequence diagram have IDs
// that the arrangement makes, such as "note 1".
func (s Scene) Nodes() map[string]Rect {
	found := make(map[string]Rect, len(s.Boxes))
	for _, b := range s.Boxes {
		if _, known := found[b.ID]; !known {
			found[b.ID] = b.Rect
		}
	}
	return found
}

// Box is a placed node or container.
type Box struct {
	ID     string
	Parent string // ID of the container, empty at the top level
	Rect   Rect
	Shape  Shape
	Style  Style
	Bands  []Band // of a table, from top to bottom
}

// Band is a strip across the whole width of a box, which sets rows of a table apart.
type Band struct {
	Kind   BandKind
	Top    int // from the top of the box
	Height int
}

// BandKind says what sets a band apart.
type BandKind int

// The kinds of band.
const (
	HeaderBand BandKind = iota // a line runs along its lower edge
	StripeBand                 // every other row
)

// Line is a routed edge.
type Line struct {
	ID       string
	From, To string
	Points   []Point // from the border of From to the border of To
	Stroke   Stroke
	Tail     Marker // at From
	Head     Marker // at To
	Style    Style
}

// Text is a placed label of one or more lines.
type Text struct {
	Owner string // ID of the box or line it belongs to, empty for the title
	Rect  Rect
	Lines []string
	Role  TextRole
	Style Style
}

// Warning names a defect that no seed avoided, and the elements it concerns.
type Warning struct {
	Defect Defect
	IDs    []string
}

// InvalidError reports a diagram value that cannot be drawn. ID names the element at fault, and is empty
// when the whole diagram is, as with too many edges.
type InvalidError struct{ ID, Reason string }

func (e *InvalidError) Error() string {
	if e.ID == "" {
		return e.Reason
	}
	return e.ID + ": " + e.Reason
}

type (
	// Point is a position in a scene.
	Point struct{ X, Y int }
	// Size is an extent in units of the medium.
	Size struct{ Width, Height int }
	// Rect is an area whose X and Y name its top left corner.
	Rect struct{ X, Y, Width, Height int }
)

// Color is a colour or, as the zero value, the colour of the theme.
type Color struct {
	r, g, b uint8
	set     bool
}

// RGB returns a fixed colour, which no theme changes.
func RGB(r, g, b uint8) Color { return Color{r, g, b, true} }

// RGB returns the parts of c, and false when c is the colour of the theme.
func (c Color) RGB() (r, g, b uint8, ok bool) { return c.r, c.g, c.b, c.set }

// Style sets the colours of an element. The zero value takes all of them from the theme.
type Style struct{ Fill, Stroke, Text Color }

// Direction is the way in which edges lead.
type Direction int

// The directions.
const (
	Free Direction = iota // no direction: boxes are placed freely or in layers, whichever is better, or a container takes that of its parent
	Down
	Up
	Right
	Left
)

// Shape is the outline of a box.
type Shape int

// The shapes.
const (
	Rectangle Shape = iota
	Rounded
	Stadium
	Subroutine
	Cylinder
	Circle
	Diamond
	Hexagon
	Parallelogram
	Container
	Bar      // fork, join, activation
	StartDot // filled circle
	EndDot   // ringed circle
	Note     // remark
)

// Stroke is the pattern of a line.
type Stroke int

// The strokes.
const (
	Solid Stroke = iota
	Dotted
	Thick
	Dashed
)

// Marker is the sign at an end of a line.
type Marker int

// The markers.
const (
	NoMarker Marker = iota
	ArrowMarker
	CircleMarker
	CrossMarker
	TriangleMarker // inheritance, realisation
	FilledDiamondMarker
	OpenDiamondMarker
	OneMarker // crow's foot signs
	ZeroOrOneMarker
	OneOrMoreMarker
	ZeroOrMoreMarker
)

// TextRole says what a text is for, which sets its size and weight.
type TextRole int

// The roles of text.
const (
	LabelText TextRole = iota
	TitleText
	EdgeText
	MemberText
	NameText  // name of a class
	MutedText // what is less important than the names beside it
)

// Defect is something that makes a drawing hard to read.
type Defect int

// The defects.
const (
	BoxesOverlap Defect = iota + 1
	TextHidden
	EdgeThroughBox
	EdgesOverlap // two edges run over each other for a stretch
)
