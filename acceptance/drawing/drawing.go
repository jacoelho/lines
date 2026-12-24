// Package drawing brings a diagram.Scene into a plain form that tests can compare and measure, and holds the
// sample diagrams that several tests draw.
package drawing

import (
	"embed"
	"math"
	"slices"
	"testing"

	"github.com/jacoelho/lines/diagram"
)

//go:embed testdata
var testdata embed.FS

// Point is a position in a drawing.
type Point struct {
	X float64
	Y float64
}

// Box is a node or something that holds nodes. Kind is "node", "container", "start", "end", "note" or
// "frame". Parent is the ID of the innermost container or frame around the box, or empty.
type Box struct {
	ID     string
	Parent string
	Kind   string
	Texts  []string
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Edge is a line between two boxes.
type Edge struct {
	From   string
	To     string
	Texts  []string
	Points []Point
}

// Drawing is a finished picture. Width and Height are the extent of everything drawn, with labels.
// Texts holds every visible text, sorted, repeated as drawn.
type Drawing struct {
	Width  float64
	Height float64
	Boxes  []Box
	Edges  []Edge
	Texts  []string
}

// Sample returns the Mermaid text of a sample diagram.
func Sample(tb testing.TB, name string) string {
	tb.Helper()
	text, err := testdata.ReadFile("testdata/" + name + ".mmd")
	if err != nil {
		tb.Fatal(err)
	}
	return string(text)
}

type limit struct {
	crossings int
	nodeAreas float64
}

// limits holds the most that a drawing of each sample may have. The areas are 1.5 times what TALA, the layout
// engine of D2, needs for the same diagram, and the crossings are what it has.
var limits = map[string]limit{
	"cycle":    {crossings: 0, nodeAreas: 90.7},
	"groups":   {crossings: 0, nodeAreas: 64.2},
	"hub":      {crossings: 0, nodeAreas: 118.0},
	"hub-free": {crossings: 1, nodeAreas: 88.3},
	"mesh":     {crossings: 1, nodeAreas: 69.9},
	"nested":   {crossings: 0, nodeAreas: 143.5},
	"reverse":  {crossings: 0, nodeAreas: 55.4},
	"services": {crossings: 0, nodeAreas: 67.0},
}

// CheckCompact reports a drawing of a sample that has too many crossings or takes too much space.
func CheckCompact(tb testing.TB, sample string, d Drawing) {
	tb.Helper()
	most, known := limits[sample]
	if !known {
		tb.Fatalf("no limits for the sample %q", sample)
	}
	if got := d.Crossings(); got > most.crossings {
		tb.Errorf("%s has %d crossings, want at most %d", sample, got, most.crossings)
	}
	if got := d.NodeAreas(); !(got <= most.nodeAreas) {
		tb.Errorf("%s takes %.1f node areas, want at most %.1f", sample, got, most.nodeAreas)
	}
}

// FromScene brings s into the form of a Drawing. A scene does not tell notes, frames and activations
// from other boxes, so a frame has the kind "container", and a note or an activation the kind "node". The
// line between two regions is no edge, but counts for the extent.
func FromScene(s diagram.Scene) Drawing {
	d := Drawing{}
	var extent extent
	for _, b := range s.Boxes {
		kind := "node"
		switch b.Shape {
		case diagram.Container:
			kind = "container"
		case diagram.StartDot:
			kind = "start"
		case diagram.EndDot:
			kind = "end"
		}
		extent.addRect(b.Rect)
		d.Boxes = append(d.Boxes, Box{
			ID: b.ID, Parent: b.Parent, Kind: kind,
			X: float64(b.Rect.X), Y: float64(b.Rect.Y), Width: float64(b.Rect.Width), Height: float64(b.Rect.Height),
		})
	}
	edges := map[string]int{}
	for _, l := range s.Lines {
		var points []Point
		for _, p := range l.Points {
			extent.add(p.X, p.Y)
			points = append(points, Point{float64(p.X), float64(p.Y)})
		}
		if l.From == "" && l.To == "" {
			continue
		}
		edges[l.ID] = len(d.Edges)
		d.Edges = append(d.Edges, Edge{From: l.From, To: l.To, Points: points})
	}
	for _, t := range s.Texts {
		extent.addRect(t.Rect)
		d.Texts = append(d.Texts, t.Lines...)
		if box := owner(d.Boxes, t); box != nil {
			box.Texts = append(box.Texts, t.Lines...)
		} else if i, ok := edges[t.Owner]; ok {
			d.Edges[i].Texts = append(d.Edges[i].Texts, t.Lines...)
		}
	}
	slices.Sort(d.Texts)
	d.Width, d.Height = extent.size()
	return d
}

// owner returns the box that t belongs to. A participant has two boxes with one ID, and the text belongs
// to the nearer one.
func owner(boxes []Box, t diagram.Text) *Box {
	centre := Point{float64(t.Rect.X) + float64(t.Rect.Width)/2, float64(t.Rect.Y) + float64(t.Rect.Height)/2}
	var found *Box
	best := math.Inf(1)
	for i, b := range boxes {
		distance := math.Hypot(b.X+b.Width/2-centre.X, b.Y+b.Height/2-centre.Y)
		if b.ID == t.Owner && distance < best {
			found, best = &boxes[i], distance
		}
	}
	return found
}

type extent struct {
	used                   bool
	left, top, right, down int
}

func (e *extent) add(x, y int) {
	if !e.used {
		*e = extent{true, x, y, x, y}
	}
	e.left, e.top = min(e.left, x), min(e.top, y)
	e.right, e.down = max(e.right, x), max(e.down, y)
}

func (e *extent) addRect(r diagram.Rect) {
	e.add(r.X, r.Y)
	e.add(r.X+r.Width, r.Y+r.Height)
}

func (e *extent) size() (width, height float64) {
	return float64(e.right - e.left), float64(e.down - e.top)
}

// Box returns the first box with the given ID.
func (d Drawing) Box(id string) (Box, bool) {
	for _, b := range d.Boxes {
		if b.ID == id {
			return b, true
		}
	}
	return Box{}, false
}

// NodeAreas returns the area of everything drawn, with labels, over the mean area of the nodes that are
// not containers. It is NaN without such a node.
func (d Drawing) NodeAreas() float64 {
	var sum, count float64
	for _, b := range d.Boxes {
		if b.Kind == "node" {
			sum += b.Width * b.Height
			count++
		}
	}
	return d.Width * d.Height / (sum / count)
}

// Crossings counts the places where two edges without a common end meet. A place is a point
// or a stretch of line, however often the stretch bends.
func (d Drawing) Crossings() int {
	total := 0
	for i, a := range d.Edges {
		for _, b := range d.Edges[i+1:] {
			if a.From != b.From && a.From != b.To && a.To != b.From && a.To != b.To {
				total += meetings(a.Points, b.Points)
			}
		}
	}
	return total
}

type segment struct{ a, b Point }

const tolerance = 0.01

// meetings returns the number of separate places that two lines share.
func meetings(p, q []Point) int {
	var shared []segment
	for i := 1; i < len(p); i++ {
		for j := 1; j < len(q); j++ {
			if s, ok := intersect(segment{p[i-1], p[i]}, segment{q[j-1], q[j]}); ok {
				shared = append(shared, s)
			}
		}
	}
	places := 0
	seen := make([]bool, len(shared))
	for i := range shared {
		if seen[i] {
			continue
		}
		places++
		seen[i] = true
		for queue := []int{i}; len(queue) > 0; queue = queue[1:] {
			for j := range shared {
				if !seen[j] && touch(shared[queue[0]], shared[j]) {
					seen[j] = true
					queue = append(queue, j)
				}
			}
		}
	}
	return places
}

func intersect(s, t segment) (segment, bool) {
	if s.a == s.b || t.a == t.b {
		return segment{}, false
	}
	r, u, w := sub(s.b, s.a), sub(t.b, t.a), sub(t.a, s.a)
	length := math.Hypot(r.X, r.Y)
	turn := cross(r, u)
	if math.Abs(turn) > 1e-9*length*math.Hypot(u.X, u.Y) {
		along, across := cross(w, u)/turn, cross(w, r)/turn
		if along < -1e-9 || along > 1+1e-9 || across < -1e-9 || across > 1+1e-9 {
			return segment{}, false
		}
		p := at(s, along)
		return segment{p, p}, true
	}
	if math.Abs(cross(w, r))/length > 1e-6 {
		return segment{}, false
	}
	from, to := dot(w, r)/(length*length), dot(sub(t.b, s.a), r)/(length*length)
	from, to = max(0, min(from, to)), min(1, max(from, to))
	if from > to+1e-9 {
		return segment{}, false
	}
	return segment{at(s, from), at(s, to)}, true
}

func touch(s, t segment) bool {
	return min(distance(s.a, t), distance(s.b, t), distance(t.a, s), distance(t.b, s)) <= tolerance
}

func distance(p Point, s segment) float64 {
	r, w := sub(s.b, s.a), sub(p, s.a)
	along := 0.0
	if square := dot(r, r); square > 0 {
		along = max(0, min(1, dot(w, r)/square))
	}
	nearest := at(s, along)
	return math.Hypot(p.X-nearest.X, p.Y-nearest.Y)
}

func at(s segment, along float64) Point {
	return Point{s.a.X + along*(s.b.X-s.a.X), s.a.Y + along*(s.b.Y-s.a.Y)}
}

func sub(p, q Point) Point     { return Point{p.X - q.X, p.Y - q.Y} }
func dot(p, q Point) float64   { return p.X*q.X + p.Y*q.Y }
func cross(p, q Point) float64 { return p.X*q.Y - p.Y*q.X }
