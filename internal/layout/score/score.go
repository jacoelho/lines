// Package score compares finished drawings: first by defects, then by overlaps, then by one weighted sum.
package score

import (
	"cmp"
	"maps"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
)

// Weights of the measures. Length and area are counted in gaps and squared gaps.
const (
	crossingWeight   = 6000
	sharedWeight     = 6000
	bendWeight       = 40
	lengthWeight     = 6
	areaWeight       = 4
	symmetryWeight   = 25
	alignmentWeight  = 25
	straightWeight   = 20
	spacingWeight    = 15
	proportionWeight = 5
	throughWeight    = 4 * bendWeight
	returnWeight     = 2 * bendWeight
)

// Best returns the index of the drawing to use and the defects found in it, or -1 when there is none.
// Lengths are weighed in multiples of the gap between boxes, so that one set of weights serves cells
// and pixels. An exact tie goes to the earlier drawing.
func Best(drawings []graph.Drawing, gapX, gapY int) (int, []diagram.Defect) {
	best, bestSum, bestOverlaps := -1, 0, 0
	var bestDefects []diagram.Defect
	for i, d := range drawings {
		defects := Defects(d)
		m := meetings(d)
		sum := weighted(d, gapX, gapY, m, Bends(d))
		if best < 0 || cmp.Or(cmp.Compare(len(defects), len(bestDefects)), cmp.Compare(len(m.overlaps), bestOverlaps), cmp.Compare(sum, bestSum)) < 0 {
			bestOverlaps = len(m.overlaps)
			best, bestSum, bestDefects = i, sum, defects
		}
	}
	return best, bestDefects
}

// Sum is the weighted sum of the measures of d. Less is better.
func Sum(d graph.Drawing, gapX, gapY int) int {
	return weighted(d, gapX, gapY, meetings(d), Bends(d))
}

// Assess shares one intersection scan between refinement's overlap check and layout score.
func Assess(d graph.Drawing, gapX, gapY int) (overlaps []diagram.Defect, bends, sum int) {
	m := meetings(d)
	bends = Bends(d)
	return m.defects(d), bends, weighted(d, gapX, gapY, m, bends)
}

func weighted(d graph.Drawing, gapX, gapY int, m meeting, bends int) int {
	gapX, gapY = max(gapX, 1), max(gapY, 1)
	length := 0
	for _, e := range d.Edges {
		for i := 1; i < len(e.Points); i++ {
			a, b := e.Points[i-1], e.Points[i]
			length += abs(a.X-b.X)*lengthWeight/gapX + abs(a.Y-b.Y)*lengthWeight/gapY
		}
	}
	visual := 0
	grid := graph.Grid(graph.Size{Width: gapX, Height: gapY})
	if grid.Fine() && len(d.Edges) > 0 {
		v := Inspect(d, gapX, gapY)
		visual = v.Symmetry.penalty(symmetryWeight) + v.Alignment.penalty(alignmentWeight) + v.Routing.penalty(straightWeight) + v.Spacing.penalty(spacingWeight)
		visual = visual * bendWeight / 100
		visual += v.Through.penalty(throughWeight) + v.Returns.penalty(returnWeight)
		visual += v.Attachments.penalty(bendWeight)
		visual += v.FanCentre.penalty(3*bendWeight) + (v.Facing.Total-v.Facing.Matches)*bendWeight*5/4
		if bends > 0 {
			long, short := max(d.Width, d.Height), min(d.Width, d.Height)
			excess := max(0, long-2*short) * short * areaWeight / (gapX * gapY)
			visual += min(2*bendWeight, excess*proportionWeight/100)
		}
	}
	return visual + crossingWeight*m.crossings + sharedWeight*m.shared + bendWeight*bends + length + areaWeight*d.Width*d.Height/(gapX*gapY)
}

// Bends counts the bends of all edges.
func Bends(d graph.Drawing) int {
	bends := 0
	for _, e := range d.Edges {
		bends += max(0, len(e.Points)-2)
	}
	return bends
}

type segment struct {
	edge   int
	at     int // the coordinate that both ends share
	lo, hi int
}

// Shared counts the pairs of edges with a common end that run over each other or touch, so that a reader
// cannot tell them apart there. A plain crossing does not count.
func Shared(d graph.Drawing) int {
	return meetings(d).shared
}

// Overlaps lists the pairs of edges that run over each other for a stretch.
func Overlaps(d graph.Drawing) []diagram.Defect {
	return meetings(d).defects(d)
}

func (m meeting) defects(d graph.Drawing) []diagram.Defect {
	var found []diagram.Defect
	for _, p := range m.overlaps {
		found = append(found, diagram.Defect{Kind: diagram.EdgesOverlap, IDs: []string{d.Edges[p.a].ID, d.Edges[p.b].ID}})
	}
	return found
}

type pair struct{ a, b int }

type meeting struct {
	crossings, shared int
	overlaps          []pair
}

func meetings(d graph.Drawing) meeting {
	across, down := sortedSegments(d)
	met, touched, over := map[pair][]graph.Rect{}, map[pair]struct{}{}, map[pair]struct{}{}
	meet := func(a, b int, r graph.Rect, how manner) {
		if a == b {
			return
		}
		key := pair{min(a, b), max(a, b)}
		if r.Width+r.Height > 0 {
			over[key] = struct{}{}
		}
		if !commonEnd(d.Edges[a], d.Edges[b]) {
			met[key] = append(met[key], r)
		} else if how == touching {
			touched[key] = struct{}{}
		}
	}
	perpendicularMeetings(across, down, meet)
	parallelMeetings(across, down, meet)
	m := meeting{shared: len(touched), overlaps: slices.Collect(maps.Keys(over))}
	for _, places := range met {
		m.crossings += clusters(places)
	}
	slices.SortFunc(m.overlaps, func(p, q pair) int { return cmp.Or(cmp.Compare(p.a, q.a), cmp.Compare(p.b, q.b)) })
	return m
}

func sortedSegments(d graph.Drawing) ([]segment, []segment) {
	var across, down []segment
	for i, e := range d.Edges {
		for j := 1; j < len(e.Points); j++ {
			a, b := e.Points[j-1], e.Points[j]
			if a.Y == b.Y {
				across = append(across, segment{i, a.Y, min(a.X, b.X), max(a.X, b.X)})
			} else {
				down = append(down, segment{i, a.X, min(a.Y, b.Y), max(a.Y, b.Y)})
			}
		}
	}
	byPlace := func(a, b segment) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.lo, b.lo), cmp.Compare(a.edge, b.edge))
	}
	slices.SortFunc(across, byPlace)
	slices.SortFunc(down, byPlace)

	return across, down
}

type manner int

const (
	through manner = iota
	touching
)

func perpendicularMeetings(across, down []segment, meet func(int, int, graph.Rect, manner)) {
	for _, h := range across {
		from, _ := slices.BinarySearchFunc(down, h.lo, func(s segment, at int) int { return cmp.Compare(s.at, at) })
		for _, v := range down[from:] {
			if v.at > h.hi {
				break
			}
			if v.lo <= h.at && h.at <= v.hi {
				how := touching
				if h.lo < v.at && v.at < h.hi && v.lo < h.at && h.at < v.hi {
					how = through
				}
				meet(h.edge, v.edge, graph.Rect{X: v.at, Y: h.at}, how)
			}
		}
	}
}

func parallelMeetings(across, down []segment, meet func(int, int, graph.Rect, manner)) {
	for flat, segments := range [][]segment{across, down} {
		for i, a := range segments {
			for _, b := range segments[i+1:] {
				if b.at != a.at || b.lo > a.hi {
					break
				}
				hi := min(a.hi, b.hi)
				if flat == 0 {
					meet(a.edge, b.edge, graph.Rect{X: b.lo, Y: a.at, Width: hi - b.lo}, touching)
				} else {
					meet(a.edge, b.edge, graph.Rect{X: a.at, Y: b.lo, Height: hi - b.lo}, touching)
				}
			}
		}
	}
}

func clusters(places []graph.Rect) int {
	root := make([]int, len(places))
	for i := range root {
		root[i] = i
	}
	find := func(i int) int {
		for root[i] != i {
			i = root[i]
		}
		return i
	}
	n := len(places)
	for i, a := range places {
		for j, b := range places[:i] {
			touch := a.X <= b.Right() && b.X <= a.Right() && a.Y <= b.Bottom() && b.Y <= a.Bottom()
			if p, q := find(i), find(j); touch && p != q {
				root[p] = q
				n--
			}
		}
	}
	return n
}

func commonEnd(a, b graph.Edge) bool {
	return a.From == b.From || a.From == b.To || a.To == b.From || a.To == b.To
}

// nesting tells which boxes hold which.
type nesting struct {
	parent map[string]string
	holds  map[string]bool
}

func nestingOf(boxes []graph.Box) nesting {
	n := nesting{parent: make(map[string]string, len(boxes)), holds: map[string]bool{}}
	for _, b := range boxes {
		n.parent[b.ID] = b.Parent
		n.holds[b.Parent] = true
	}
	return n
}

func (n nesting) inside(id, container string) bool {
	for steps := 0; id != "" && steps <= len(n.parent); steps++ {
		id = n.parent[id]
		if id == container {
			return true
		}
	}
	return false
}

// Defects lists what no score excuses: boxes that overlap, hidden texts and edges through foreign boxes.
func Defects(d graph.Drawing) []diagram.Defect {
	n := nestingOf(d.Boxes)
	found := overlappingBoxes(d.Boxes, n)
	found = append(found, edgesThroughBoxes(d, n)...)
	return append(found, hiddenLabels(d, n)...)
}

func overlappingBoxes(boxes []graph.Box, n nesting) []diagram.Defect {
	var found []diagram.Defect
	order := make([]int, len(boxes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(boxes[a].Rect.X, boxes[b].Rect.X) })
	for i, p := range order {
		a := boxes[p]
		for _, q := range order[i+1:] {
			b := boxes[q]
			if b.Rect.X >= a.Rect.Right() {
				break
			}
			if a.Rect.Overlaps(b.Rect) && (!a.Open || !b.Open) && !n.inside(a.ID, b.ID) && !n.inside(b.ID, a.ID) {
				found = append(found, diagram.Defect{Kind: diagram.BoxesOverlap, IDs: []string{boxes[min(p, q)].ID, boxes[max(p, q)].ID}})
			}
		}
	}
	return found
}

func edgesThroughBoxes(d graph.Drawing, n nesting) []diagram.Defect {
	var found []diagram.Defect
	for _, e := range d.Edges {
		for _, b := range d.Boxes {
			if b.Open || b.ID == e.From || b.ID == e.To || n.inside(e.From, b.ID) || n.inside(e.To, b.ID) {
				continue
			}
			if passes(e, b.Rect) {
				found = append(found, diagram.Defect{Kind: diagram.EdgeThroughBox, IDs: []string{e.ID, b.ID}})
			}
		}
	}
	return found
}

func hiddenLabels(d graph.Drawing, n nesting) []diagram.Defect {
	ends := make(map[string]graph.Edge, len(d.Edges))
	for _, e := range d.Edges {
		ends[e.ID] = e
	}
	var found []diagram.Defect
	for i, l := range d.Labels {
		own := ends[l.Owner]
		for _, b := range d.Boxes {
			around := b.Open || n.inside(own.From, b.ID) || n.inside(own.To, b.ID) || n.holds[b.ID] && (b.ID == own.From || b.ID == own.To)
			if !around && b.Rect.Overlaps(l.Rect) {
				found = append(found, diagram.Defect{Kind: diagram.BoxCoversLabel, IDs: []string{l.Owner, b.ID}})
			}
		}
		for _, e := range d.Edges {
			if e.ID != l.Owner && passes(e, l.Rect) {
				found = append(found, diagram.Defect{Kind: diagram.EdgeCrossesLabel, IDs: []string{l.Owner, e.ID}})
			}
		}
		for _, other := range d.Labels[i+1:] {
			if l.Rect.Overlaps(other.Rect) {
				found = append(found, diagram.Defect{Kind: diagram.LabelsOverlap, IDs: []string{l.Owner, other.Owner}})
			}
		}
	}
	return found
}

func passes(e graph.Edge, r graph.Rect) bool {
	for i := 1; i < len(e.Points); i++ {
		if r.Crosses(e.Points[i-1], e.Points[i]) {
			return true
		}
	}
	return false
}

func abs(v int) int { return max(v, -v) }
