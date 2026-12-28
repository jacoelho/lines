// Package swimlane describes a process in lanes, one for each party that does some of its steps.
package swimlane

import (
	"context"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a swimlane diagram. IDs are unique over nodes, lanes and the containers in them.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Direction  diagram.Direction // of the process, Free means down
	Lanes      []Lane
	Nodes      []flowchart.Node // in no lane
	Edges      []flowchart.Edge // between nodes or containers in lanes, and none ends at a lane
}

// Lane is a band along the whole process.
type Lane struct {
	ID         string
	Label      string // empty shows the ID
	Nodes      []flowchart.Node
	Containers []flowchart.Container // without a direction of their own
	Style      diagram.Style
}

const mostLevels = 100

// Arrange places the swimlane diagram for a medium. One that leads to a side and is wider than the medium leads down
// instead, when that is narrower.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	f, err := d.figure(o)
	if err != nil {
		return diagram.Scene{}, err
	}
	cells := lettering.InCells(m)
	arrange := func(p *graph.Problem, sizes []graph.Size) ([]graph.Rect, int) {
		return place(p, sizes, !cells && sideways(p.Direction))
	}
	s, err := f.ArrangeAt(ctx, m, o, arrange)
	if err != nil {
		return diagram.Scene{}, err
	}
	if m.MaxWidth > 0 && s.Size.Width > m.MaxWidth && sideways(f.Direction) {
		f.Direction = diagram.Down
		down, err := f.ArrangeAt(ctx, m, o, arrange)
		if err != nil {
			return diagram.Scene{}, err
		}
		if down.Size.Width < s.Size.Width {
			s = down
		}
	}
	if cells && len(d.Lanes) > 1 {
		d.joinBorders(&s)
	}
	return s, nil
}

// joinBorders draws the outline of all lanes again, because each lane in cells covers a border of the one before it.
func (d Diagram) joinBorders(s *diagram.Scene) {
	nodes := s.Nodes()
	all := graph.Rect(nodes[d.Lanes[0].ID])
	for _, l := range d.Lanes[1:] {
		all = all.Union(graph.Rect(nodes[l.ID]))
	}
	right, bottom := all.Right()-1, all.Bottom()-1
	s.Lines = append(s.Lines, diagram.Line{Role: diagram.DividerLine, Points: []diagram.Point{
		{X: all.X, Y: all.Y}, {X: right, Y: all.Y}, {X: right, Y: bottom}, {X: all.X, Y: bottom}, {X: all.X, Y: all.Y},
	}})
}

func sideways(d diagram.Direction) bool { return d == diagram.Right || d == diagram.Left }

// figure checks what a flowchart allows and lanes do not.
func (d Diagram) figure(o diagram.Options) (figure.Figure, error) {
	if err := limit.Edges(len(d.Edges), o.MaxEdges); err != nil {
		return figure.Figure{}, err
	}
	drawn := flowchart.Diagram{Title: d.Title, Accessible: d.Accessible, Direction: d.Direction, Nodes: d.Nodes, Edges: d.Edges}
	if d.Direction == diagram.Free {
		drawn.Direction = diagram.Down
	}
	lanes := make(map[string]bool, len(d.Lanes))
	count := len(d.Nodes) + len(d.Lanes)
	for _, l := range d.Lanes {
		lanes[l.ID] = true
		count += len(l.Nodes)
		if err := checkContainers(l.Containers, 1, &count); err != nil {
			return figure.Figure{}, err
		}
		drawn.Containers = append(drawn.Containers, flowchart.Container{ID: l.ID, Label: l.Label, Nodes: l.Nodes, Containers: l.Containers, Style: l.Style})
	}
	if err := limit.Elements(count); err != nil {
		return figure.Figure{}, err
	}
	for _, e := range d.Edges {
		if lanes[e.From] || lanes[e.To] {
			return figure.Figure{}, &diagram.InvalidError{ID: validate.EdgeName(e.ID, e.From, e.To), Reason: "an edge ends at a lane"}
		}
	}
	f, err := drawn.Figure()
	for i, b := range f.Boxes {
		if b.Parent == graph.NoItem && b.Kind == graph.Container {
			f.Boxes[i].Open = true
			f.Boxes[i].Sections[0][0].Cells[0].Role = diagram.NameText
		}
	}
	return f, err
}

func checkContainers(all []flowchart.Container, level int, count *int) error {
	if err := limit.Check(diagram.Levels, level, mostLevels); err != nil {
		return err
	}
	*count += len(all)
	for _, c := range all {
		if c.Direction != diagram.Free {
			return &diagram.InvalidError{ID: c.ID, Reason: "a container in a lane has a direction of its own"}
		}
		*count += len(c.Nodes)
		if err := checkContainers(c.Containers, level+1, count); err != nil {
			return err
		}
	}
	return nil
}
