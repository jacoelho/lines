package architecture

import (
	"slices"

	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/tracks"
)

// rects turns the cells into rectangles. The gap between two tracks holds the texts that cross it and the bends of the
// lines there.
func (p *plan) rects(g *graph.Problem, sizes []graph.Size) ([]graph.Rect, int) {
	grid := graph.Grid(g.Gap)
	across, down := p.spans()
	tracks.Frame(g, across, down)
	columns, rows := tracks.Of(across, g.Gap.Width), tracks.Of(down, g.Gap.Height)
	p.makeRoom(g, sizes)
	for i, e := range p.elements {
		if e.kind != group {
			columns[across[i].First].Widen(sizes[i].Width)
			rows[down[i].First].Widen(sizes[i].Height)
		}
	}
	bendsAcross, bendsDown := make([]int, len(columns)+1), make([]int, len(rows)+1)
	for i, e := range p.d.Edges {
		link := g.Links[i]
		signs := link.TailSize.Height + link.HeadSize.Height
		from, to := p.at[p.index[e.From.ID]], p.at[p.index[e.To.ID]]
		straight := outward[e.From.Side] == outward[e.To.Side].back() && (from.x == to.x || from.y == to.y)
		for _, end := range []struct {
			at   area
			side Side
		}{{from, e.From.Side}, {to, e.To.Side}} {
			s := outward[end.side]
			column, row := end.at.x+max(0, s.x), end.at.y+max(0, s.y)
			for _, t := range link.Labels {
				switch {
				case s.y != 0:
					columns[end.at.x].Widen(graph.EvenSteps(t.Size.Width, grid.X))
					tracks.Leave(rows, row, graph.RoundUp(t.Size.Height+signs+2*grid.Y, grid.Y))
				default:
					tracks.Leave(columns, column, graph.RoundUp(t.Size.Width+signs+4*grid.X, grid.X))
				}
			}
			switch {
			case straight:
			case s.y != 0:
				bendsDown[row]++
			default:
				bendsAcross[column]++
			}
		}
	}
	for c := range columns {
		tracks.Leave(columns, c, g.Gap.Width+max(0, bendsAcross[c]-2)*grid.X)
	}
	for r := range rows {
		tracks.Leave(rows, r, g.Gap.Height+max(0, bendsDown[r]-2)*grid.Y)
	}
	for i, e := range slices.Backward(p.elements) {
		if e.kind == group {
			tracks.WidenFor(columns, across[i], g.Items[i].Heading.Width+across[i].Lead+across[i].Trail, 2*grid.X)
		}
	}
	return tracks.Rects(g, sizes, across, down, columns, rows), 0
}

// makeRoom lets a service grow until all edges at one side meet it beside each other.
func (p *plan) makeRoom(g *graph.Problem, sizes []graph.Size) {
	grid := graph.Grid(g.Gap)
	type side struct {
		element int
		side    Side
	}
	ends := map[side]int{}
	for i, e := range p.d.Edges {
		sign := max(1, g.Links[i].TailSize.Width, g.Links[i].HeadSize.Width)
		for _, end := range []End{e.From, e.To} {
			at := side{p.index[end.ID], end.Side}
			if end.AtGroup || p.elements[at.element].kind != service {
				continue
			}
			ends[at]++
			size := &sizes[at.element]
			if outward[end.Side].y != 0 {
				size.Width = max(size.Width, graph.EvenSteps(ends[at]*graph.RoundUp(sign, grid.X)+2*grid.X, grid.X))
			} else {
				size.Height = max(size.Height, graph.EvenSteps(ends[at]*graph.RoundUp(sign, grid.Y)+2*grid.Y, grid.Y))
			}
		}
	}
}

// spans returns the columns and rows of each element.
func (p *plan) spans() (across, down []tracks.Span) {
	across, down = make([]tracks.Span, len(p.at)), make([]tracks.Span, len(p.at))
	for i, a := range p.at {
		across[i], down[i] = tracks.Span{First: a.x, Last: a.x + a.width - 1}, tracks.Span{First: a.y, Last: a.y + a.height - 1}
	}
	return across, down
}
