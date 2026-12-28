package gitgraph

import (
	"cmp"
	"context"
	"slices"
	"sort"

	"github.com/jacoelho/lines/diagram"
)

// stop is a place on one axis: with track 0 the middle of a step or a lane, with a track above 0 one in the gap after it,
// counted from the start of the gap, and with a track below 0 one counted from its end.
type stop struct{ at, track int }

func compareStops(a, b stop) int {
	return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.track, b.track))
}

// corner is a point of a route.
type corner struct{ step, lane stop }

// span is the part of a track that a link takes.
type span struct {
	from, to      stop
	parent, child int
}

func (s span) meets(o span) bool {
	return compareStops(s.from, o.to) <= 0 && compareStops(o.from, s.to) <= 0
}

// tracks are lines beside each other in a gap.
type tracks [][]span

// add puts a span on the first track that is free there, and returns the number of the track from 1. Spans can share a
// place when the given function allows it.
func (t *tracks) add(s span, share func(a, b span) bool) int {
	if compareStops(s.from, s.to) > 0 {
		s.from, s.to = s.to, s.from
	}
	free := func(track []span) bool {
		return !slices.ContainsFunc(track, func(o span) bool { return s.meets(o) && !share(s, o) })
	}
	i := slices.IndexFunc(*t, free)
	if i < 0 {
		i = len(*t)
		*t = append(*t, nil)
	}
	(*t)[i] = append((*t)[i], s)
	return i + 1
}

func sameParent(a, b span) bool { return a.parent == b.parent }
func sameEnd(a, b span) bool    { return a.parent == b.parent || a.child == b.child }

// routes hold the ways of the links. No link passes the dot of a commit that it does not join, and links with
// different parents never run over each other, except where they reach the same commit.
type routes struct {
	history
	step    []int    // of each commit
	onLane  [][]int  // the steps with a commit, by lane
	taken   [][]span // of each lane, by the links that run along it
	leaving []tracks // across the lanes in the gap after each step, of links from the commits before the gap
	coming  []tracks // of links to the commits after the gap
	beside  []tracks // along the gap after each lane
	paths   [][]corner
}

func (h history) route(ctx context.Context, p Placement) (routes, error) {
	r := routes{history: h, step: make([]int, len(h.Commits))}
	r.onLane, r.taken = make([][]int, len(h.Branches)), make([][]span, len(h.Branches))
	r.beside = make([]tracks, len(h.Branches))
	steps := 0
	for i, lane := range h.lane {
		if p == InTimeOrder {
			r.step[i] = i
		} else if before := r.onLane[lane]; len(before) > 0 {
			r.step[i] = before[len(before)-1] + 1
		}
		for _, parent := range h.parents[i] {
			r.step[i] = max(r.step[i], r.step[parent]+1)
		}
		r.onLane[lane] = append(r.onLane[lane], r.step[i])
		steps = max(steps, r.step[i]+1)
	}
	r.leaving, r.coming = make([]tracks, steps), make([]tracks, steps)
	for _, l := range h.links {
		if err := ctx.Err(); err != nil {
			return routes{}, err
		}
		r.paths = append(r.paths, r.path(l))
	}
	return r, nil
}

// path leads a link along the lane of its child when that is free, for a merge rather along the lane of its parent, and
// else between two lanes.
func (r *routes) path(l link) []corner {
	from, to := stop{at: r.lane[l.parent]}, stop{at: r.lane[l.child]}
	start, end := r.step[l.parent], r.step[l.child]
	s := span{parent: l.parent, child: l.child}
	leave := func(to stop) stop {
		s.from, s.to = from, to
		return stop{start, r.leaving[start].add(s, sameEnd)}
	}
	come := func(from stop) stop {
		s.from, s.to = from, to
		return stop{end - 1, -r.coming[end-1].add(s, sameEnd)}
	}
	path := []corner{{stop{at: start}, from}}
	cross := func(at, to stop) {
		path = append(path, corner{at, path[len(path)-1].lane}, corner{at, to})
	}
	alongChild := func() bool { return r.along(to.at, l) }
	alongParent := func() bool { return r.along(from.at, l) }
	switch {
	case from == to && alongChild():
	case from != to && (end == start+1 || l.first && alongChild()):
		cross(leave(to), to)
	case from != to && alongParent():
		cross(come(from), to)
	case from != to && !l.first && alongChild():
		cross(leave(to), to)
	default:
		gap := to.at
		if from.at < to.at {
			gap--
		}
		s.from, s.to = stop{at: start}, stop{at: end}
		between := stop{gap, r.beside[gap].add(s, sameParent)}
		cross(leave(between), between)
		cross(come(between), to)
	}
	return append(path, corner{stop{at: end}, to})
}

// along takes a lane for a link, and reports whether it was free: without the dot of another commit and without a link
// from another parent.
func (r *routes) along(lane int, l link) bool {
	start, end := r.step[l.parent], r.step[l.child]
	steps := r.onLane[lane]
	if i := sort.SearchInts(steps, start+1); i < len(steps) && steps[i] < end {
		return false
	}
	s := span{from: stop{at: start}, to: stop{at: end - 1}, parent: l.parent, child: l.child}
	if slices.ContainsFunc(r.taken[lane], func(o span) bool { return s.meets(o) && !sameParent(s, o) }) {
		return false
	}
	r.taken[lane] = append(r.taken[lane], s)
	return true
}

// axis turns stops into positions.
type axis struct {
	middle, end []int // of each step or lane
	next        []int // start of the one after the gap
	start       int   // of the first one
	spacing
}

// spacing is the room between two steps or two lanes, with the tracks there.
type spacing struct{ least, apart, inset int }

func (s spacing) width(tracks int) int {
	if tracks == 0 {
		return s.least
	}
	return max(s.least, (tracks-1)*s.apart+2*s.inset+1)
}

// add appends a step or a lane with an extent before and after its middle, and the gap after it.
func (a *axis) add(before, after, tracks int) {
	start := a.start
	if n := len(a.next); n > 0 {
		start = a.next[n-1]
	}
	a.middle = append(a.middle, start+before)
	a.end = append(a.end, start+before+after)
	a.next = append(a.next, start+before+after+a.width(tracks))
}

func (a axis) at(s stop) int {
	switch {
	case s.track > 0:
		return a.end[s.at] + a.inset + (s.track-1)*a.apart
	case s.track < 0:
		return a.next[s.at] - 1 - a.inset + (s.track+1)*a.apart
	}
	return a.middle[s.at]
}

// frame turns positions along and across the lanes into those of a scene.
type frame struct {
	direction diagram.Direction
	length    int // along the lanes
	unit      int // a point is a cell in a terminal, and has no extent in an image
}

func (f frame) rect(along, across, length, breadth int) diagram.Rect {
	if f.direction == diagram.Left || f.direction == diagram.Up {
		along = f.length - along - length
	}
	if f.direction == diagram.Down || f.direction == diagram.Up {
		return diagram.Rect{X: across, Y: along, Width: breadth, Height: length}
	}
	return diagram.Rect{X: along, Y: across, Width: length, Height: breadth}
}

func (f frame) point(along, across int) diagram.Point {
	r := f.rect(along, across, f.unit, f.unit)
	return diagram.Point{X: r.X, Y: r.Y}
}
