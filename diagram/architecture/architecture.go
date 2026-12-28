// Package architecture describes the services of a system in groups, joined by lines at named sides of their boxes.
package architecture

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/figure"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is an architecture diagram. IDs are unique over groups, services and junctions. The sides of the edges decide
// where the boxes stand.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Groups     []Group
	Services   []Service
	Junctions  []Junction
	Edges      []Edge
	Alignments []Alignment
}

// Group holds services, junctions and further groups, so that each of them has one group and no cycle can be written.
type Group struct {
	ID        string
	Label     string // empty shows the ID
	Icon      string // as for a service
	Groups    []Group
	Services  []Service
	Junctions []Junction
}

// Service is a part of the system.
type Service struct {
	ID    string
	Label string // empty shows the ID
	Icon  string // cloud, database, disk, internet or server. Other names and all icons in a terminal appear as words.
}

// Junction is a point where edges join.
type Junction struct {
	ID string
}

// Edge joins two services or junctions. An empty ID becomes "from->to", then "from->to#2" for the next one.
type Edge struct {
	ID         string
	From, To   End
	Label      string
	Tail, Head bool // an arrow at From, and one at To
}

// End is the place where an edge meets a service or junction, or the border of the group around it.
type End struct {
	ID      string
	Side    Side
	AtGroup bool // the edge ends at the group of the service, beside the service
}

// Side is a side of a box.
type Side int

// The sides.
const (
	Top Side = iota + 1
	Bottom
	Left
	Right
)

// Alignment puts services and junctions on one line, in their order from left to right or from top to bottom.
type Alignment struct {
	Axis    Axis
	Members []string // IDs
}

// Axis is the direction of an alignment.
type Axis int

// The axes.
const (
	Row Axis = iota
	Column
)

const mostLevels = 100

var sides = map[Side]diagram.Direction{Top: diagram.Up, Bottom: diagram.Down, Left: diagram.Left, Right: diagram.Right}

// Arrange places the architecture diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := limit.Edges(len(d.Edges), o.MaxEdges); err != nil {
		return diagram.Scene{}, err
	}
	p := newPlan(d)
	edges, err := p.prepare(ctx)
	if err != nil {
		return diagram.Scene{}, err
	}
	f := figure.Figure{Title: d.Title, Accessible: d.Accessible, Edges: edges}
	for _, e := range p.elements {
		f.Add(e.box(m.IconSize))
	}
	if i := p.broken(); i >= 0 {
		return diagram.Scene{}, &diagram.InvalidError{ID: d.Alignments[i].Members[1], Reason: "the edges, groups and other alignments do not allow its alignment"}
	}
	s, err := f.ArrangeAt(ctx, m, o, p.rects)
	if err != nil {
		return diagram.Scene{}, err
	}
	if m.MaxWidth > 0 && s.Size.Width > m.MaxWidth {
		p.stacked = true
		beside := p.at
		if err := p.place(ctx); err != nil {
			return diagram.Scene{}, err
		}
		if !slices.Equal(p.at, beside) {
			narrow, err := f.ArrangeAt(ctx, m, o, p.rects)
			if ctx.Err() != nil {
				return diagram.Scene{}, ctx.Err()
			}
			if err == nil && narrow.Size.Width < s.Size.Width {
				s = narrow
			}
		}
	}
	s.Defects = p.withoutJoins(s)
	return s, nil
}

// withoutJoins returns the defects of a drawing that say more than that edges run together at a junction, which is what
// a junction is for.
func (p *plan) withoutJoins(s diagram.Scene) []diagram.Defect {
	ends := make(map[string][2]string, len(s.Lines))
	for _, l := range s.Lines {
		ends[l.ID] = [2]string{l.From, l.To}
	}
	return slices.DeleteFunc(s.Defects, func(d diagram.Defect) bool {
		if d.Kind != diagram.EdgesOverlap {
			return false
		}
		a, b := ends[d.IDs[0]], ends[d.IDs[1]]
		return slices.ContainsFunc(a[:], func(id string) bool {
			return p.elements[p.index[id]].kind == junction && slices.Contains(b[:], id)
		})
	})
}

// BrokenAlignment returns the index of the first alignment that does not hold together with the edges between its
// members, the groups and the other alignments. It returns -1 when all of them hold, and for a diagram that Arrange
// refuses for another reason.
func (d Diagram) BrokenAlignment() int {
	if len(d.Alignments) == 0 {
		return -1
	}
	p := newPlan(d)
	if _, err := p.prepare(context.Background()); err != nil {
		return -1
	}
	return p.broken()
}

var pictures = map[string]diagram.IconKind{
	"cloud": diagram.CloudIcon, "database": diagram.DatabaseIcon, "disk": diagram.DiskIcon,
	"internet": diagram.InternetIcon, "server": diagram.ServerIcon,
}

func (e element) box(iconSize int) figure.Box {
	b := figure.Box{ID: e.id, Parent: graph.ItemIndex(e.parent)}
	switch e.kind {
	case junction:
		b.Shape, b.Look = diagram.StartDot, figure.Small
		return b
	case group:
		b.Kind, b.Shape = graph.Container, diagram.Container
	}
	if iconSize > 0 {
		b.Icon = pictures[e.icon]
	}
	label := cmp.Or(e.label, e.id)
	text := figure.Section{figure.Line(label, diagram.LabelText)}
	if word := iconWord(e.icon); b.Icon == 0 && word != "" && !strings.Contains(strings.ToLower(label), strings.ToLower(word)) {
		text = append(text, figure.Line(word, diagram.MutedText))
	}
	b.Sections = []figure.Section{text}
	return b
}

// iconWord returns the name of an icon without the collection that it comes from, as in logos:aws-lambda.
func iconWord(icon string) string { return icon[strings.LastIndexByte(icon, ':')+1:] }

func (p *plan) checkElements() error {
	if err := limit.Elements(len(p.elements)); err != nil {
		return err
	}
	for i, e := range p.elements {
		if err := limit.Check(diagram.Levels, e.level, mostLevels); err != nil {
			return err
		}
		if p.index[e.id] != i {
			return &diagram.InvalidError{ID: e.id, Reason: "ID is used twice"}
		}
	}
	return nil
}

// edges returns the edges to draw, and refuses invalid ends and members of alignments.
func (p *plan) edges() ([]figure.Edge, error) {
	var all []figure.Edge
	for _, e := range p.d.Edges {
		edge, err := p.edge(e)
		if err != nil {
			return nil, err
		}
		all = append(all, edge)
	}
	for _, a := range p.d.Alignments {
		if err := p.checkMembers(a); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (p *plan) edge(e Edge) (figure.Edge, error) {
	drawn := figure.Edge{ID: e.ID, Stroke: diagram.Solid, Texts: []figure.Text{{Text: e.Label}}}
	name := validate.EdgeName(e.ID, e.From.ID, e.To.ID)
	refuse := func(format string, args ...any) (figure.Edge, error) {
		return figure.Edge{}, &diagram.InvalidError{ID: name, Reason: fmt.Sprintf(format, args...)}
	}
	if e.From.ID == e.To.ID {
		return refuse("an edge joins a service to itself")
	}
	for _, end := range []struct {
		End
		id   *string
		dock *figure.Dock
	}{{e.From, &drawn.From, &drawn.FromDock}, {e.To, &drawn.To, &drawn.ToDock}} {
		side, err := validate.Lookup(sides, end.Side, name)
		if err != nil {
			return figure.Edge{}, err
		}
		i, known := p.index[end.ID]
		if !known || p.elements[i].kind == group {
			return refuse("no service or junction has the ID %q", end.ID)
		}
		*end.id, end.dock.Side = end.ID, side
		if !end.AtGroup {
			continue
		}
		around := p.elements[i].parent
		if p.elements[i].kind != service || around == top {
			return refuse("%q is not a service in a group", end.ID)
		}
		if p.elements[p.index[e.From.ID]].parent == p.elements[p.index[e.To.ID]].parent {
			return refuse("an edge at the border of a group has both ends in it")
		}
		*end.id, end.dock.Beside = p.elements[around].id, end.ID
	}
	if e.Tail {
		drawn.Tail = diagram.ArrowMarker
	}
	if e.Head {
		drawn.Head = diagram.ArrowMarker
	}
	return drawn, nil
}

func (p *plan) checkMembers(a Alignment) error {
	if err := validate.Known(a.Axis, "", Row, Column); err != nil {
		return err
	}
	if len(a.Members) < 2 {
		return &diagram.InvalidError{Reason: "an alignment has fewer than two members"}
	}
	for k, id := range a.Members {
		if i, known := p.index[id]; !known || p.elements[i].kind == group {
			return &diagram.InvalidError{ID: id, Reason: "an alignment has a member that is no service or junction"}
		}
		if slices.Contains(a.Members[:k], id) {
			return &diagram.InvalidError{ID: id, Reason: "an alignment has a member twice"}
		}
	}
	return nil
}

func (p *plan) prepare(ctx context.Context) ([]figure.Edge, error) {
	if err := p.checkElements(); err != nil {
		return nil, err
	}
	edges, err := p.edges()
	if err != nil {
		return nil, err
	}
	if err := p.place(ctx); err != nil {
		return nil, err
	}
	return edges, nil
}
