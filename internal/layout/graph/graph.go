// Package graph holds the input of a layout, sized boxes and the links between them, and its result.
package graph

import "github.com/jacoelho/lines/diagram"

// Problem is a graph to lay out. A container comes before the items inside it.
type Problem struct {
	Items     []Item                    // by ItemIndex
	Links     []Link                    // by LinkIndex
	Branches  map[ItemIndex][]ItemIndex // destinations of visible links leaving a decision
	Direction diagram.Direction
	Gap       Size
}

type (
	// ItemIndex is the place of an item in a Problem.
	ItemIndex int
	// LinkIndex is the place of a link in a Problem.
	LinkIndex int
)

// NoItem is the parent of an item at the top level.
const NoItem ItemIndex = -1

// Item is a box to place. The size of a container follows from what it holds.
type Item struct {
	ID        string
	Parent    ItemIndex
	Size      Size
	Kind      ItemKind
	Heading   Size                   // text at the top of a container
	Direction diagram.Direction      // of a container, Free takes that of the parent
	Parts     PartOrder              // of a container
	Open      bool                   // links of other items may cross a container, and two such containers may share a border
	Rules     []int                  // heights inside a leaf of its Size at which a line runs across it
	LongSides bool                   // lines should meet one of the two long sides of a leaf, and only those may grow
	Rigid     bool                   // a leaf must not grow to meet a line, because that would distort its outline or contents
	Slants    func(Size, Point) bool // whether the outline of a leaf leaves its rectangle at a point on it, nil for never
}

// SlantsAt reports whether the outline of an item placed at r leaves its rectangle at the point q on it.
func (i Item) SlantsAt(r Rect, q Point) bool {
	return i.Slants != nil && i.Slants(Size{Width: r.Width, Height: r.Height}, Point{X: q.X - r.X, Y: q.Y - r.Y})
}

// ItemKind says whether an item holds others.
type ItemKind int

// The kinds of item.
const (
	Leaf      ItemKind = iota
	Container          // with a border around what it holds
	Group              // holds items without a border or a margin
)

// PartOrder says how the separate parts of a container stand beside each other.
type PartOrder int

// The orders of parts.
const (
	Rearranged PartOrder = iota // those of two items first, or towards what they are joined to outside
	AsGiven
	Apart // as given, and every item is a part of its own, whatever links it to the others
)

// Link joins two items.
type Link struct {
	ID       string
	From, To ItemIndex
	Hidden   bool // it is placed and not judged
	Labels   []Tag
	TailSize Size // of the sign at From, across the link and along it
	HeadSize Size // of the sign at To
	FromDock Dock
	ToDock   Dock
}

// Docked reports whether a link asks for the place of either end.
func (l Link) Docked() bool { return l.FromDock != (Dock{}) || l.ToDock != (Dock{}) }

// Dock asks for the place where a link meets its item. The zero value leaves the place to the router. A link from an
// item to itself has no use for it.
type Dock struct {
	Side diagram.Direction // Free for any side
	// Beside is an item inside this container whose middle the link should meet, 0 for that of the container. The
	// first item of a Problem is inside no other.
	Beside ItemIndex
}

// Tag is a text on a link.
type Tag struct {
	Size Size
	At   Position
}

// Position is a place along a link.
type Position int

// The positions.
const (
	Middle Position = iota
	NearFrom
	NearTo
)

// Drawing is a placed graph. Edges and labels refer to boxes and edges by ID.
type Drawing struct {
	Width, Height int
	Boxes         []Box
	Edges         []Edge
	Labels        []Label
}

type (
	// Point is a position in a drawing.
	Point struct{ X, Y int }
	// Size is an extent in units of the medium.
	Size struct{ Width, Height int }
	// Rect is an area whose X and Y name its top left corner.
	Rect struct{ X, Y, Width, Height int }
)

// Box is a placed item.
type Box struct {
	ID, Parent string // Parent is the container, empty at the top level
	Rect       Rect
	Decision   bool
	Open       bool
}

// Edge is a routed link.
type Edge struct {
	ID, From, To string
	Points       []Point
}

// Label is the text of the edge Owner.
type Label struct {
	Owner string
	Rect  Rect
}

// Right returns the first X beyond r.
func (r Rect) Right() int { return r.X + r.Width }

// Bottom returns the first Y beyond r.
func (r Rect) Bottom() int { return r.Y + r.Height }

// Overlaps reports whether the insides of r and s meet.
func (r Rect) Overlaps(s Rect) bool {
	return r.X < s.Right() && s.X < r.Right() && r.Y < s.Bottom() && s.Y < r.Bottom()
}

// Union returns the smallest rectangle around r and s.
func (r Rect) Union(s Rect) Rect {
	x, y := min(r.X, s.X), min(r.Y, s.Y)
	return Rect{X: x, Y: y, Width: max(r.Right(), s.Right()) - x, Height: max(r.Bottom(), s.Bottom()) - y}
}

// Transposed returns r with its axes exchanged.
func (r Rect) Transposed() Rect { return Rect{X: r.Y, Y: r.X, Width: r.Height, Height: r.Width} }

// Crosses reports whether the horizontal or vertical segment from a to b enters the inside of r.
func (r Rect) Crosses(a, b Point) bool {
	return min(a.X, b.X) < r.Right() && max(a.X, b.X) > r.X && min(a.Y, b.Y) < r.Bottom() && max(a.Y, b.Y) > r.Y
}

// Pitch is the distance between neighbouring lines of the grid on which boxes and lines stand.
type Pitch struct{ X, Y int }

// Fine reports whether both axes have steps between units. A grid of cells has none.
func (p Pitch) Fine() bool { return p.X > 1 && p.Y > 1 }

// Grid returns the pitch for a gap: four steps to a gap, or one unit when a gap is smaller than that.
func Grid(gap Size) Pitch { return Pitch{max(1, gap.Width/4), max(1, gap.Height/4)} }

// Port returns the offset of the line on which a straight edge meets a side of the given length.
func Port[L ~int](length, pitch L) L {
	if pitch == 1 {
		return (length - 1) / 2
	}
	return length / 2 / pitch * pitch
}

// RoundUp returns the smallest multiple of step that is not below v.
func RoundUp[L ~int](v, step L) L { return (v + step - 1) / step * step }

// EvenSteps rounds a length up so that its middle is on the grid. Cells need no rounding.
func EvenSteps(length, pitch int) int {
	if pitch == 1 {
		return length
	}
	return RoundUp(length, 2*pitch)
}

// Directions returns the direction inside each item, which is its own or else that of what holds it.
func (p *Problem) Directions() []diagram.Direction {
	inside := make([]diagram.Direction, len(p.Items))
	for i, it := range p.Items {
		inside[i] = it.Direction
		if it.Direction == diagram.Free {
			inside[i] = p.Direction
			if it.Parent != NoItem {
				inside[i] = inside[it.Parent]
			}
		}
	}
	return inside
}

// Ancestor reports whether item a is a container around item b.
func (p *Problem) Ancestor(a, b ItemIndex) bool {
	for b = p.Items[b].Parent; b != NoItem; b = p.Items[b].Parent {
		if a == b {
			return true
		}
	}
	return false
}

// Frame is the room between the border of a container and what it holds.
type Frame struct{ Side, Top, Bottom int }

// Frame returns the room that a container needs, with its heading above what it holds.
func (p *Problem) Frame(container ItemIndex) Frame {
	grid := Grid(p.Gap)
	side, end := max(p.Gap.Width-grid.X, grid.X), max(p.Gap.Height-grid.Y, grid.Y)
	return Frame{Side: side, Top: end + RoundUp(p.Items[container].Heading.Height, grid.Y), Bottom: end}
}

// HolderID returns the ID of the nearest container around an item, or "" at the top level.
func (p *Problem) HolderID(i ItemIndex) string {
	for i = p.Items[i].Parent; i != NoItem; i = p.Items[i].Parent {
		if p.Items[i].Kind != Group {
			return p.Items[i].ID
		}
	}
	return ""
}

// Bundles returns the links with texts between the same two items, where there are three or more. Each of
// their texts stands on its own line, so the lines need the room. The order of the bundles varies.
func Bundles(links []Link) [][]LinkIndex {
	pairs := map[[2]ItemIndex][]LinkIndex{}
	for i, l := range links {
		if !l.Hidden && l.From != l.To && len(l.Labels) > 0 {
			pair := [2]ItemIndex{min(l.From, l.To), max(l.From, l.To)}
			pairs[pair] = append(pairs[pair], LinkIndex(i))
		}
	}
	var bundles [][]LinkIndex
	for _, bundle := range pairs {
		if len(bundle) >= 3 {
			bundles = append(bundles, bundle)
		}
	}
	return bundles
}
