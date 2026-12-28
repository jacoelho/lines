package route

import "github.com/jacoelho/lines/internal/layout/graph"

type attachment struct {
	side    heading
	steps   int
	outside bool
	other   graph.LinkIndex
}

// pairOpposites pairs the visible links between two items when there are only two and they run in opposite directions.
func (r *router) pairOpposites() {
	if !r.grid.Fine() {
		return
	}
	between := map[[2]graph.ItemIndex][]graph.LinkIndex{}
	for i, l := range r.p.Links {
		if !l.Hidden && l.From != l.To {
			ends := [2]graph.ItemIndex{min(l.From, l.To), max(l.From, l.To)}
			between[ends] = append(between[ends], graph.LinkIndex(i))
		}
	}
	for _, links := range between {
		if len(links) == 2 && r.p.Links[links[0]].From != r.p.Links[links[1]].From {
			r.pair(links[0], links[1])
		}
	}
}

// For a pair of opposite links, prefer mirrored attachments on the facing sides.
// Obstacles and other links can still make a different attachment cheaper.
func (r *router) pair(i, j graph.LinkIndex) {
	f, g := r.p.Links[i], r.p.Links[j]
	if f.Docked() || g.Docked() {
		return
	}
	a, b := r.rects[f.From], r.rects[f.To]
	pitch, flow := r.grid.X, down
	if a.Y+a.Height/2 == b.Y+b.Height/2 {
		a, b = a.Transposed(), b.Transposed()
		pitch, flow = r.grid.Y, right
	}
	if a.X+a.Width/2 != b.X+b.Width/2 || a.Y < b.Bottom() && b.Y < a.Bottom() {
		return
	}
	space := min(a.Width, b.Width)/(2*pitch) - 1
	stepsFor := func(width int) int { return graph.RoundUp(width+2*pitch, 4*pitch) / (4 * pitch) }
	signs := max(f.HeadSize.Width+g.TailSize.Width, f.TailSize.Width+g.HeadSize.Width)
	minimum := max((endsApart+1)/2, stepsFor(signs))
	if minimum > space {
		return
	}
	text := r.textAcross(i, flow) + r.textAcross(j, flow)
	steps := max(minimum, stepsFor(text))
	outside := steps > space
	if outside {
		steps = minimum
	}
	if r.paired == nil {
		r.paired = make(map[graph.LinkIndex]attachment)
	}
	if a.Y > b.Y {
		i, j = j, i
	}
	r.paired[i], r.paired[j] = attachment{flow, steps, outside, j}, attachment{flow.opposite(), -steps, outside, i}
}

func (r *router) pairText(l graph.LinkIndex, tag graph.Tag, pair attachment) (graph.Rect, bool) {
	path := r.paths[l]
	a, b := r.point(path[0].at), r.point(path[len(path)-1].at)
	steps := len(path) - 1
	if pair.side.flat() {
		if max(a.X-b.X, b.X-a.X) != steps*r.grid.X {
			return graph.Rect{}, false
		}
	} else if max(a.Y-b.Y, b.Y-a.Y) != steps*r.grid.Y {
		return graph.Rect{}, false
	}
	rect := graph.Rect{X: (a.X + b.X - tag.Size.Width) / 2, Y: (a.Y + b.Y - tag.Size.Height) / 2, Width: tag.Size.Width, Height: tag.Size.Height}
	if pair.outside {
		outward := func(at, pitch, size int) int {
			if pair.steps < 0 {
				return at - pitch - size
			}
			return at + pitch
		}
		if pair.side.flat() {
			rect.Y = outward(a.Y, r.grid.Y, rect.Height)
		} else {
			rect.X = outward(a.X, r.grid.X, rect.Width)
		}
	}
	return rect, r.textCost(l, tag, rect) == 0
}
