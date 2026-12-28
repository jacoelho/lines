// Package diagram defines what diagram kinds and outputs share: a Diagram arranges itself for a Medium into a Scene,
// and an output such as svg, png or terminal renders the Scene.
package diagram

import (
	"context"
	"fmt"
	"strings"
)

// Diagram is a value of one kind of diagram, or a Themed that holds one. Arrange places it for a medium and changes neither argument. It returns
// an *InvalidError for a value that is no diagram, a *LimitError for one that is too large, and the error of ctx when
// that ends first. Defects are not an error of Arrange: the scene lists them.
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
	IconSize   int               // side of an icon, zero for an output that shows its name

	// Slants reports whether the outline of a shape leaves its rectangle at a point on the edge of the
	// rectangle, measured from its top left corner. Lines avoid such points, except where
	// two opposite lines between the same boxes mirror each other. When Slants is nil, a line may meet any point
	// of the rectangle, also beside the tip of a diamond. Several goroutines may call it at once.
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

// Scene is a finished arrangement. Every element carries the ID it had in the diagram, except a class namespace with
// the ID of a class. An element covers those of a lower layer. In one layer boxes cover areas, lines cover boxes, and a
// line with a text covers the lines without one. In a terminal, texts and line ends are above everything, a line leaves
// the signs of a bar or a dot visible, and two lines on one cell join. In an image, a text outside its box is above
// everything.
type Scene struct {
	Size       Size
	Accessible Accessible
	Theme      Theme // of an image
	Areas      []Area
	Boxes      []Box // a container comes before the boxes inside it
	Lines      []Line
	Texts      []Text   // each is drawn with the element that owns it
	Defects    []Defect // the places that are hard to read
}

// Accessible describes a drawing to people who do not see it. An SVG document holds both texts, and no output draws
// them.
type Accessible struct{ Title, Description string }

// Nodes returns the rectangle of each box by ID, containers included. A participant of a sequence diagram can have
// two boxes with one ID, and the first is the upper one. A slice of a pie has the rectangle of its square or bar in the
// table, and none when its value is 0. The rows of the flows of a Sankey diagram in a terminal are not among them.
// A leaf of a treemap has the rectangle of its tile or bar, and none when it is too small for a tile; a section has none in a terminal.
// An overlap of a Venn diagram has one in a terminal with bars, or that of its text when it has a fill. The frames, their tabs, the notes, the bars, the groups and the
// regions of a sequence diagram have IDs that the arrangement makes, such as "note 1".
func (s Scene) Nodes() map[string]Rect {
	found := make(map[string]Rect, len(s.Boxes))
	for _, b := range s.Boxes {
		if _, known := found[b.ID]; !known && b.ID != "" {
			found[b.ID] = b.Rect
		}
	}
	return found
}

// Box is a placed node or container.
type Box struct {
	ID     string
	Parent string // ID of the container, empty at the top level
	Layer  int
	Rect   Rect
	Shape  Shape
	Style  Style
	Bands  []Band // of a table, from top to bottom
	Icon   *Icon  // inside the box, nil for none

	Transparency int // of the fill in an image, as a percentage; a terminal leaves out a fill that has one
}

// Icon is a square picture inside a box.
type Icon struct {
	Kind IconKind
	At   Point // from the top left of the box
	Size int
}

// IconKind names a picture an image can draw.
type IconKind int

// The built-in icons.
const (
	CloudIcon IconKind = iota + 1
	DatabaseIcon
	DiskIcon
	InternetIcon
	ServerIcon
)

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
	HeaderBand BandKind = iota // a line sets it apart from the rows below
	StripeBand                 // every other row
)

// Area is a filled shape that is no box, such as a slice of a pie or a flow between two nodes. Its outline goes from
// Start along the edges and back to Start. A terminal cannot draw one.
type Area struct {
	ID     string
	Layer  int
	Start  Point
	Edges  []AreaEdge
	Finish Finish
	Style  Style
}

// Finish says how the edge and the fill of an area look.
type Finish int

// The finishes.
const (
	Stroked Finish = iota
	Gapped         // a gap in the colour of the background takes the place of the stroke
	Sheer          // what is below shows through the fill, and there is no stroke
	Hollow         // a thin line in the colour of the border of a container, without a fill
	Wash           // a light fill for background bands or overlapping series, without a stroke
)

// WashTransparency is that of a Wash fill, as a percentage. A box for text on such an area has it too.
const WashTransparency = 80

// AreaEdge is one side of an area. Centre is that of the circle on which a clockwise side runs. Such a side between two
// equal points has no length, so a full circle needs two sides.
type AreaEdge struct {
	To     Point
	Bend   Bend
	Centre Point
}

// Bend says how a side of an area runs.
type Bend int

// The bends.
const (
	Straight Bend = iota
	Clockwise
	Wave // level at both ends, with the slope between them
)

// Line is a routed edge, or a line that joins no boxes.
type Line struct {
	ID       string
	From, To string // empty for an end that is at no box, which can have a marker as well
	Layer    int
	Points   []Point // from the border of From to the border of To
	Cubic    bool    // in an image, four points with the inner two controlling a Bézier curve
	Stroke   Stroke
	Role     LineRole
	Tail     Marker // at From
	Head     Marker // at To
	Style    Style
}

// Text is a placed label of one or more lines.
type Text struct {
	Owner string // ID of the box or line it belongs to, empty for a text of the whole drawing, such as the title
	Rect  Rect
	Lines []string
	Role  TextRole
	Style Style
}

// InvalidError reports a diagram value that cannot be drawn. ID names the element at fault, and is empty
// when the whole diagram is.
type InvalidError struct{ ID, Reason string }

func (e *InvalidError) Error() string {
	if e.ID == "" {
		return e.Reason
	}
	return fmt.Sprintf("%q: %s", e.ID, e.Reason)
}

// LimitError reports a diagram that is too large. Work can stop at the limit, so the whole diagram may have more
// than Got.
type LimitError struct {
	Quantity Quantity
	Got, Max int
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("%d %v, the limit is %d", e.Got, e.Quantity, e.Max)
}

// Quantity is something that has a limit.
type Quantity int

// The quantities. Options set the first three limits, and the others are fixed.
const (
	InputBytes  Quantity = iota + 1 // of Mermaid text
	Edges                           // messages of a sequence diagram included
	Pixels                          // of a PNG image
	Layers                          // that edges pass between their ends
	GridSquares                     // of the grid that edges run on
	Cells                           // of a terminal drawing
	Levels                          // of parts inside each other, such as namespaces
	Elements                        // parts of a diagram without edges, such as slices
)

func (q Quantity) String() string {
	switch q {
	case InputBytes:
		return "input bytes"
	case Edges:
		return "edges"
	case Pixels:
		return "pixels"
	case Layers:
		return "layers passed by edges"
	case GridSquares:
		return "grid squares"
	case Cells:
		return "terminal cells"
	case Levels:
		return "levels of nesting"
	case Elements:
		return "elements"
	}
	return fmt.Sprintf("Quantity(%d)", int(q))
}

// DefectsError reports that a drawing is hard to read in places. An output returns it together with the complete
// drawing, so a caller can ignore it and use the drawing.
type DefectsError struct{ Defects []Defect }

func (e *DefectsError) Error() string {
	texts := make([]string, len(e.Defects))
	for i, d := range e.Defects {
		texts[i] = d.String()
	}
	noun := "defects"
	if len(texts) == 1 {
		noun = "defect"
	}
	return fmt.Sprintf("%d %s: %s", len(texts), noun, strings.Join(texts, "; "))
}

// Defect is a place that is hard to read and that no seed avoided. IDs holds the two elements that it concerns, in
// the order that the kind states.
type Defect struct {
	Kind DefectKind
	IDs  []string
}

func (d Defect) String() string {
	format := ""
	switch d.Kind {
	case BoxesOverlap:
		format = "boxes %q and %q overlap"
	case BoxCoversLabel:
		format = "label of %q is under box %q"
	case LabelsOverlap:
		format = "labels of %q and %q overlap"
	case EdgeCrossesLabel:
		format = "label of %q is crossed by edge %q"
	case EdgeThroughBox:
		format = "edge %q runs through box %q"
	case EdgesOverlap:
		format = "edges %q and %q overlap"
	case BoxesApart:
		format = "boxes %q and %q do not overlap"
	}
	if format == "" || len(d.IDs) != 2 {
		return fmt.Sprintf("DefectKind(%d) %q", int(d.Kind), d.IDs)
	}
	if d.Kind == LabelsOverlap && d.IDs[0] == d.IDs[1] {
		return fmt.Sprintf("labels of %q overlap each other", d.IDs[0])
	}
	return fmt.Sprintf(format, d.IDs[0], d.IDs[1])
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

// SeriesColors is the number of colours that a theme has to tell series of data apart.
const SeriesColors = 9

// Style sets the look of an element. The zero value takes its colours from the theme and its lines from the element.
type Style struct {
	Fill, Stroke, Text Color
	Tint               bool // in images, mix the series fill with the background while keeping its outline at full strength

	Weight Weight
	Dash   Dash
	Series int // place in a series of data, from 1; its colour in the theme takes the place of a Fill or Stroke that is not set
}

// Weight is the width of the lines of an element.
type Weight int

// The weights. The zero value is that of the element.
const (
	ThinWeight Weight = iota + 1
	NormalWeight
	ThickWeight
)

// Dash is the pattern of the lines of an element.
type Dash int

// The patterns. The zero value is that of the element.
const (
	NoDash Dash = iota + 1
	ShortDash
	LongDash
)

// SeriesColor returns the index in Theme.Series of the colour of the series, and false for an element of no series. All
// series after the last colour share it, so no two of the others look like one.
func (s Style) SeriesColor() (index int, ok bool) {
	return min(s.Series, SeriesColors) - 1, s.Series > 0
}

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
	Bar               // fork, join
	StartDot          // filled circle
	EndDot            // ringed circle
	Note              // remark
	Tab               // behind the word of a frame, in its corner
	Activation        // time in which a participant is active, on its lifeline
	LeanLeft          // parallelogram that leans to the left
	Trapezoid         // the bottom is the wide side
	InvertedTrapezoid // the top is the wide side
	DoubleCircle
	Asymmetric // rectangle with a notch in its left side
	Ellipse
	Document  // rectangle with a wave below
	Documents // stack of them
	StackedRectangle
	Triangle
	FlippedTriangle
	SlopedRectangle // rectangle with a slope above
	Delay           // rectangle with a round right side
	HorizontalCylinder
	LinedCylinder
	DataStore        // lines above and below
	PlainText        // text without an outline
	Card             // rectangle without its top left corner
	LinedRectangle   // a line beside its left side
	DividedRectangle // a line below its top
	WindowPane       // both lines
	LinedDocument
	TaggedDocument // a line across its bottom right corner
	TaggedRectangle
	PaperTape  // waves above and below
	StoredData // both sides bend to the left
	Display    // pointed left side and round right side
	LoopLimit  // rectangle without its top corners
	LeftBrace
	RightBrace
	Braces
	Cloud
	Bang      // star with many short points
	Hourglass // symbol without a text, like the ones after it
	Bolt
	CrossedCircle
	Person    // stick figure, a symbol
	Boundary  // symbol of a circle joined to a wall
	Control   // symbol of a circle with an arrow head
	Entity    // symbol of a circle on a line
	AreaLabel // text on an area with the same style, without a box of its own
	C4Person  // circular head above a rounded text box
)

// C4HeadDiameter is the height reserved above a C4 person’s text box.
const C4HeadDiameter = 24

// LineRole says what a line is for, which sets its width and colour.
type LineRole int

// The roles of a line.
const (
	EdgeLine    LineRole = iota
	DividerLine          // between the parts of a node
	GuideLine            // lifeline, or between the parts of a container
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
	OpenArrowMarker // two strokes that meet at the tip
)

// TextRole says what a text is for, which sets its size and weight.
type TextRole int

// The roles of text.
const (
	LabelText TextRole = iota
	TitleText
	EdgeText
	MemberText
	NameText    // name of a class
	MutedText   // what is less important than the names beside it
	MessageText // of a line in a sequence diagram
	NumberText  // of a message
)

// DefectKind says what makes a place hard to read.
type DefectKind int

// The kinds of defect. A label is the text of an edge or of a point, and has its ID.
const (
	BoxesOverlap     DefectKind = iota + 1
	BoxCoversLabel              // the label, then the box that hides text of it
	LabelsOverlap               // text of one can hide the other; both IDs are equal for two labels of one edge
	EdgeCrossesLabel            // the label, then the edge; often the text can still be read
	EdgeThroughBox              // the edge, then the box
	EdgesOverlap                // two edges run over each other for a stretch
	BoxesApart                  // boxes that should overlap have no common place; an ID can be a list with commas
)
