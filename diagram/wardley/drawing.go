package wardley

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/validate"
)

const (
	guideLayer = iota
	pipelineLayer
	linkLayer
	dotLayer
)

// measures are the sizes in one medium.
type measures struct {
	diagram.Medium
	cells    bool
	area     diagram.Rect // of the map, right of one axis and above the other
	inset    diagram.Size // between the sides of the area and the ends of the axes
	dot      int
	pipeline diagram.Size // the room beside the variants, and the height of their box
	apart    int          // between things on the map
	beside   int          // between a dot and its label
	step     int          // to the next place that a thing can move to
	widest   int          // text
	padding  diagram.Size // around a text in a box, on each side
}

func measuresOf(m diagram.Medium) measures {
	if lettering.InCells(m) {
		return measures{
			Medium: m, cells: true, area: diagram.Rect{X: 1, Width: across(m, 88, 40), Height: 28}, inset: diagram.Size{Width: 1, Height: 1},
			dot: 1, pipeline: diagram.Size{Width: 2, Height: 3}, apart: 1, beside: 1, step: 1, widest: 20, padding: diagram.Size{Width: 1},
		}
	}
	return measures{
		Medium: m, area: diagram.Rect{X: 1, Width: across(m, 1000, 400), Height: 560}, inset: diagram.Size{Width: 20, Height: 20},
		dot: 14, pipeline: diagram.Size{Width: 12, Height: 34}, apart: 3, beside: 5, step: 7, widest: 150, padding: diagram.Size{Width: 9, Height: 5},
	}
}

// across returns the width of the map beside its left axis.
func across(m diagram.Medium, usual, least int) int {
	if m.MaxWidth == 0 {
		return usual
	}
	return max(least, min(usual, m.MaxWidth-1))
}

func (g measures) x(evolution Share) int {
	return g.area.X + g.inset.Width + scaled(evolution, g.area.Width-2*g.inset.Width-1)
}

func (g measures) y(visibility Share) int {
	return g.area.Y + g.area.Height - 1 - g.inset.Height - scaled(visibility, g.area.Height-2*g.inset.Height-1)
}

func (g measures) at(p Position) diagram.Point {
	return diagram.Point{X: g.x(p.Evolution), Y: g.y(p.Visibility)}
}

func scaled(s Share, length int) int { return (int(s)*length + int(Whole)/2) / int(Whole) }

func around(p diagram.Point, s diagram.Size) diagram.Rect {
	return diagram.Rect{X: p.X - s.Width/2, Y: p.Y - s.Height/2, Width: s.Width, Height: s.Height}
}

func centre(r diagram.Rect) diagram.Point {
	return diagram.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

// spot is a part of the map that something takes.
type spot struct {
	id    string
	label bool
	at    diagram.Rect
}

// end is a component or a variant with its place, where a link can end.
type end struct {
	id        string
	texts     []diagram.Text // the label and what is known about the component
	at        diagram.Rect
	pipeline  diagram.Rect // around the variant, empty for a component
	evolvesTo *Share
	anchor    bool
}

// stroke is a straight line, which a text hides better or worse.
type stroke struct {
	a, b   diagram.Point
	weight int
}

const (
	guideWeight = 1
	linkWeight  = 3
)

// place is where a label can stand, on one side of its dot.
type place struct {
	at   diagram.Rect
	side int // -1 for the left one, 1 for the right one
	cost int // in weights of strokes
}

// sketch is a drawing in the making.
type sketch struct {
	measures
	Diagram
	ids       map[string]struct{}
	ends      []end
	index     map[string]int // of the ends, by ID
	taken     []spot
	pipelines []diagram.Rect
	strokes   []stroke
	scene     diagram.Scene
}

func (d Diagram) draw(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	p := sketch{measures: measuresOf(m), Diagram: d, ids: map[string]struct{}{}, index: map[string]int{}}
	for _, c := range d.Components {
		p.ids[c.ID] = struct{}{}
		for _, v := range c.Pipeline {
			p.ids[v.ID] = struct{}{}
		}
	}
	p.axes()
	for _, place := range []func(context.Context) error{p.components, p.evolutions, p.links, p.signs} {
		if err := place(ctx); err != nil {
			return diagram.Scene{}, err
		}
	}
	p.list()
	p.fit()
	return p.scene, nil
}

// id returns a name for a part without an ID of its own.
func (p *sketch) id(name string) string {
	id := name
	for n := 2; ; n++ {
		if _, taken := p.ids[id]; !taken {
			p.ids[id] = struct{}{}
			return id
		}
		id = fmt.Sprintf("%s#%d", name, n)
	}
}

func (p *sketch) guide(role diagram.LineRole, stroke diagram.Stroke, points ...diagram.Point) {
	p.scene.Lines = append(p.scene.Lines, diagram.Line{Layer: guideLayer, Role: role, Stroke: stroke, Points: points})
}

func (p *sketch) text(owner string, lines []string, role diagram.TextRole, at diagram.Rect) {
	p.scene.Texts = append(p.scene.Texts, diagram.Text{Owner: owner, Lines: lines, Role: role, Rect: at})
}

// axes draws the axes with the stages. The names of narrow stages take several rows.
func (p *sketch) axes() {
	left, right, bottom := p.area.X-1, p.area.X+p.area.Width-1, p.area.Y+p.area.Height
	p.guide(diagram.DividerLine, diagram.Solid, diagram.Point{X: left, Y: p.area.Y}, diagram.Point{X: left, Y: bottom}, diagram.Point{X: right, Y: bottom})
	caption := p.Measure("Visibility", diagram.MutedText)
	p.text("", []string{"Visibility"}, diagram.MutedText, diagram.Rect{X: left, Y: p.area.Y - caption.Height - p.beside/2, Width: caption.Width, Height: caption.Height})

	stages := p.Stages
	if len(stages) == 0 {
		stages = []Stage{{Name: "Genesis"}, {Name: "Custom Built"}, {Name: "Product"}, {Name: "Commodity"}}
	}
	ends, _ := Ends(stages)
	type name struct {
		lines []string
		at    diagram.Rect
		row   int
	}
	var names []name
	var rows []int // where the last name of each row ends
	height, from := 0, left
	for i, stage := range stages {
		to := p.x(ends[i])
		if ends[i] == Whole {
			to = right
		} else {
			a, b := diagram.Point{X: to, Y: p.area.Y}, diagram.Point{X: to, Y: bottom}
			p.guide(diagram.GuideLine, diagram.Dashed, a, b)
			p.strokes = append(p.strokes, stroke{a, b, guideWeight})
		}
		lines, size := lettering.WrapToSize(p.Medium, stage.Name, max(1, to-from-p.apart), diagram.LabelText)
		n := name{lines: lines, at: diagram.Rect{X: max(left, min(right+1-size.Width, (from+to-size.Width)/2)), Width: size.Width, Height: size.Height}}
		for n.row < len(rows) && rows[n.row] > n.at.X {
			n.row++
		}
		if n.row == len(rows) {
			rows = append(rows, 0)
		}
		rows[n.row] = n.at.X + size.Width + p.apart
		names, height, from = append(names, n), max(height, size.Height), to
	}
	below := bottom + 1 + p.beside/2
	for _, n := range names {
		n.at.Y = below + n.row*height
		p.text("", n.lines, diagram.LabelText, n.at)
	}
	caption = p.Measure("Evolution", diagram.MutedText)
	p.text("", []string{"Evolution"}, diagram.MutedText, diagram.Rect{X: right + 1 - caption.Width, Y: below + len(rows)*height, Width: caption.Width, Height: caption.Height})
}

func overlap(a, b diagram.Rect) diagram.Size {
	s := diagram.Size{Width: min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X), Height: min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)}
	if s.Width <= 0 || s.Height <= 0 {
		return diagram.Size{}
	}
	return s
}

func grown(r diagram.Rect, by int) diagram.Rect {
	return diagram.Rect{X: r.X - by, Y: r.Y - by, Width: r.Width + 2*by, Height: r.Height + 2*by}
}

func (g measures) inside(r diagram.Rect) bool {
	return r.X >= g.area.X && r.Y >= g.area.Y && r.X+r.Width <= g.area.X+g.area.Width && r.Y+r.Height <= g.area.Y+g.area.Height
}

var (
	rightLeft = []diagram.Point{{X: 1}, {X: -1}}
	anywhere  = append(rightLeft, []diagram.Point{{Y: 1}, {Y: -1}, {X: 1, Y: 1}, {X: -1, Y: 1}, {X: 1, Y: -1}, {X: -1, Y: -1}}...)
)

const (
	mostSteps  = 30
	gridPlaces = 14
)

// settle returns the free place that is nearest to a wanted one, and takes it. The position of a dot has a meaning, so
// only a text can go to any part of the map.
func (p *sketch) settle(id string, r diagram.Rect, ways []diagram.Point, text bool) diagram.Rect {
	r.X = max(p.area.X, min(r.X, p.area.X+p.area.Width-r.Width))
	r.Y = max(p.area.Y, min(r.Y, p.area.Y+p.area.Height-r.Height))
	covered := func(r diagram.Rect) int {
		wanted := grown(r, p.apart)
		return slices.IndexFunc(p.taken, func(s spot) bool { return overlap(wanted, s.at) != diagram.Size{} })
	}
	place := r
	if covered(r) >= 0 {
		found := false
		for steps := 1; steps <= mostSteps && !found; steps++ {
			for _, way := range ways {
				moved := r
				moved.X, moved.Y = r.X+way.X*steps*p.step, r.Y+way.Y*steps*p.step
				if p.inside(moved) && covered(moved) < 0 {
					place, found = moved, true
					break
				}
			}
		}
		if text {
			swept, free := p.sweep(r, func(r diagram.Rect) bool { return covered(r) < 0 })
			if free && (!found || p.distance(swept, r) < p.distance(place, r)) {
				place, found = swept, true
			}
		}
		if !found {
			if by := slices.IndexFunc(p.taken, func(s spot) bool { return overlap(r, s.at) != diagram.Size{} }); by >= 0 {
				p.defect(diagram.BoxesOverlap, id, p.taken[by].id)
			}
		}
	}
	p.taken = append(p.taken, spot{id: id, at: place})
	return place
}

// distance returns how far apart two places are, where a cell is about twice as high as it is wide.
func (g measures) distance(a, b diagram.Rect) int {
	down := max(a.Y-b.Y, b.Y-a.Y)
	if g.cells {
		down *= 2
	}
	return max(a.X-b.X, b.X-a.X) + down
}

// sweep returns the nearest free place among those of a coarse grid over the map, or the wanted place when none is free.
func (p *sketch) sweep(wanted diagram.Rect, free func(diagram.Rect) bool) (diagram.Rect, bool) {
	best, least := wanted, math.MaxInt
	for i := range gridPlaces + 1 {
		for k := range gridPlaces + 1 {
			r := wanted
			r.X = p.area.X + (p.area.Width-r.Width)*i/gridPlaces
			r.Y = p.area.Y + (p.area.Height-r.Height)*k/gridPlaces
			far := p.distance(r, wanted)
			if far < least && p.inside(r) && free(r) {
				best, least = r, far
			}
		}
	}
	return best, least < math.MaxInt
}

func (p *sketch) defect(kind diagram.DefectKind, ids ...string) {
	p.scene.Defects = append(p.scene.Defects, diagram.Defect{Kind: kind, IDs: ids})
}

// components places the dots, and each pipeline below the dot of its component.
func (p *sketch) components(ctx context.Context) error {
	for _, c := range p.Components {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.Kind == Anchor {
			at := p.sign(c.ID, diagram.Stadium, c.Label, diagram.NameText, p.at(c.At))
			p.add(end{id: c.ID, at: at, evolvesTo: c.EvolvesTo, anchor: true})
			continue
		}
		at := p.at(c.At)
		if len(c.Pipeline) > 0 {
			at.Y = min(at.Y, p.area.Y+p.area.Height-p.pipeline.Height)
			at.X = p.variants(c, at.Y)
		}
		shape, diameter := diagram.StartDot, p.dot
		if !p.cells && len(c.Pipeline) > 0 {
			shape = diagram.Rectangle
		} else if !p.cells && c.Sourcing != Unstated {
			shape, diameter = diagram.EndDot, p.dot+p.dot/2
		}
		dot := diagram.Size{Width: diameter, Height: diameter}
		e := end{id: c.ID, evolvesTo: c.EvolvesTo, at: p.settle(c.ID, around(at, dot), anywhere, false), texts: p.write(c)}
		p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: c.ID, Layer: dotLayer, Shape: shape, Rect: e.at})
		p.add(e)
	}
	return nil
}

func (p *sketch) add(e end) {
	p.index[e.id] = len(p.ends)
	p.ends = append(p.ends, e)
}

// variants places those of a component in a box with its top at the given height, and returns the middle of the box.
func (p *sketch) variants(c Component, top int) int {
	first, left, right := len(p.ends), p.area.X+p.area.Width, 0
	id := p.id("pipeline " + c.ID)
	for _, v := range c.Pipeline {
		wanted := around(diagram.Point{X: p.x(v.Evolution), Y: top + p.pipeline.Height/2}, diagram.Size{Width: p.dot, Height: p.dot})
		at := p.settle(v.ID, wanted, rightLeft, false)
		left, right = min(left, at.X), max(right, at.X+at.Width)
		p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: v.ID, Parent: id, Layer: dotLayer, Shape: diagram.StartDot, Rect: at})
		p.add(end{id: v.ID, evolvesTo: v.EvolvesTo, at: at, texts: p.write(Component{Label: v.Label})})
	}
	left, right = max(left-p.pipeline.Width, p.area.X), min(right+p.pipeline.Width, p.area.X+p.area.Width)
	box := diagram.Rect{X: left, Y: top, Width: right - left, Height: p.pipeline.Height}
	for i := first; i < len(p.ends); i++ {
		p.ends[i].pipeline = box
	}
	p.pipelines = append(p.pipelines, box)
	p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Layer: pipelineLayer, Shape: diagram.Container, Rect: box})
	x1, y1 := box.X+box.Width-1, box.Y+box.Height-1
	corners := []diagram.Point{{X: box.X, Y: box.Y}, {X: x1, Y: box.Y}, {X: x1, Y: y1}, {X: box.X, Y: y1}, {X: box.X, Y: box.Y}}
	for i, corner := range corners[1:] {
		p.strokes = append(p.strokes, stroke{corners[i], corner, linkWeight})
	}
	return centre(box).X
}

var sourcings = map[Sourcing]string{Build: "build", Buy: "buy", Outsource: "outsource", Market: "market"}

// write returns the texts beside a component, below each other.
func (p *sketch) write(c Component) []diagram.Text {
	var texts []diagram.Text
	add := func(text string, role diagram.TextRole) {
		if text != "" {
			lines, size := lettering.WrapToSize(p.Medium, text, p.widest, role)
			texts = append(texts, diagram.Text{Lines: lines, Role: role, Rect: diagram.Rect{Width: size.Width, Height: size.Height}})
		}
	}
	details := sourcings[c.Sourcing]
	if c.Inertia {
		details = strings.TrimPrefix(details+", inertia", ", ")
	}
	if p.cells && details != "" {
		details = "(" + details + ")"
	}
	add(c.Label, diagram.LabelText)
	add(details, diagram.MutedText)
	return texts
}

// sign places a text in a box. A terminal shows only a note with its border.
func (p *sketch) sign(id string, shape diagram.Shape, text string, role diagram.TextRole, at diagram.Point) diagram.Rect {
	lines, size := lettering.WrapToSize(p.Medium, text, p.widest, role)
	padding := p.padding
	switch {
	case p.cells && shape == diagram.Note:
		padding = diagram.Size{Width: 2, Height: 1}
	case p.cells:
		shape = diagram.PlainText
	}
	box := diagram.Size{Width: size.Width + 2*padding.Width, Height: size.Height + 2*padding.Height}
	if shape == diagram.Circle && !p.cells {
		box.Width = max(box.Width, box.Height)
		box.Height = box.Width
	}
	r := p.settle(id, around(at, box), anywhere, true)
	p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Layer: dotLayer, Shape: shape, Rect: r})
	p.text(id, lines, role, around(centre(r), size))
	return r
}

// evolutions draws where components evolve to.
func (p *sketch) evolutions(ctx context.Context) error {
	for _, e := range p.ends {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.evolvesTo == nil {
			continue
		}
		from, x := centre(e.at), p.x(*e.evolvesTo)
		ways := rightLeft
		if x < from.X {
			ways = []diagram.Point{{X: -1}, {X: 1}}
		}
		id := p.id(e.id + " evolved")
		at := p.settle(id, around(diagram.Point{X: x, Y: from.Y}, diagram.Size{Width: p.dot, Height: p.dot}), ways, false)
		p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Layer: dotLayer, Shape: diagram.Circle, Rect: at})
		if p.cells {
			p.text(id, []string{"o"}, diagram.LabelText, at)
		}
		p.join(diagram.Line{
			ID: validate.EdgeName("", e.id, id), From: e.id, To: id, Stroke: diagram.Dotted, Head: diagram.ArrowMarker,
		}, e, end{at: at})
	}
	return nil
}

// signs places the numbers, the forces and the notes.
func (p *sketch) signs(ctx context.Context) error {
	for i, a := range p.Annotations {
		if err := ctx.Err(); err != nil {
			return err
		}
		number := strconv.Itoa(a.Number)
		if p.cells {
			number = "(" + number + ")"
		}
		p.sign(p.id(fmt.Sprint("annotation ", i+1)), diagram.Circle, number, diagram.LabelText, p.at(a.At))
	}
	for i, f := range p.Forces {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.force(p.id(fmt.Sprint("force ", i+1)), f)
	}
	for i, n := range p.Notes {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.sign(p.id(fmt.Sprint("note ", i+1)), diagram.Note, n.Text, diagram.MutedText, p.at(n.At))
	}
	return nil
}

func (p *sketch) force(id string, f Force) {
	if p.cells {
		arrow := ">> "
		if f.Effect == Slows {
			arrow = "<< "
		}
		p.sign(id, diagram.PlainText, arrow+f.Name, diagram.LabelText, p.at(f.At))
		return
	}
	lines, size := lettering.WrapToSize(p.Medium, f.Name, p.widest, diagram.LabelText)
	head, overhang := 2*p.padding.Width, 2*p.padding.Height
	box := diagram.Size{Width: size.Width + 2*p.padding.Width + head, Height: size.Height + 2*(p.padding.Height+overhang)}
	r := p.settle(id, around(p.at(f.At), box), anywhere, true)
	tail, tip, shoulder := r.X, r.X+r.Width, r.X+r.Width-head
	series := 1
	if f.Effect == Slows {
		tail, tip, shoulder = tip, tail, r.X+head
		series = 8
	}
	top, bottom := r.Y+overhang, r.Y+r.Height-overhang
	style := diagram.Style{Series: series, Tint: true}
	p.scene.Areas = append(p.scene.Areas, diagram.Area{Layer: dotLayer, Style: style, Start: diagram.Point{X: tail, Y: top}, Edges: []diagram.AreaEdge{
		{To: diagram.Point{X: shoulder, Y: top}},
		{To: diagram.Point{X: shoulder, Y: r.Y}},
		{To: diagram.Point{X: tip, Y: centre(r).Y}},
		{To: diagram.Point{X: shoulder, Y: r.Y + r.Height}},
		{To: diagram.Point{X: shoulder, Y: bottom}},
		{To: diagram.Point{X: tail, Y: bottom}},
	}})
	p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Layer: dotLayer, Shape: diagram.AreaLabel, Rect: r, Style: style})
	p.text(id, lines, diagram.LabelText, around(diagram.Point{X: (tail + shoulder) / 2, Y: centre(r).Y}, size))
}

// links draws the links, and then every label where it covers least.
func (p *sketch) links(ctx context.Context) error {
	ids, err := validate.NameEdges(make([]string, len(p.Links)), func(i int) string {
		return validate.EdgeName("", p.Links[i].From, p.Links[i].To)
	})
	if err != nil {
		return err
	}
	paths := make([][]diagram.Point, len(p.Links))
	for i, l := range p.Links {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := diagram.Line{ID: ids[i], From: l.From, To: l.To}
		if l.Dashed {
			line.Stroke = diagram.Dashed
		}
		if l.Flow == Forward || l.Flow == BothWays {
			line.Head = diagram.ArrowMarker
		}
		if l.Flow == Backward || l.Flow == BothWays {
			line.Tail = diagram.ArrowMarker
		}
		paths[i] = p.join(line, p.ends[p.index[l.From]], p.ends[p.index[l.To]])
	}
	for i, l := range p.Links {
		if err := ctx.Err(); err != nil {
			return err
		}
		if l.Label != "" {
			p.remark(ids[i], l.Label, paths[i])
		}
	}
	for _, e := range p.ends {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.name(e)
	}
	return nil
}

// join draws a line between two places.
func (p *sketch) join(l diagram.Line, from, to end) []diagram.Point {
	l.Layer = linkLayer
	if p.cells {
		l.Points = p.steps(from, to)
	} else {
		l.Points = []diagram.Point{border(from.at, centre(to.at)), border(to.at, centre(from.at))}
	}
	p.scene.Lines = append(p.scene.Lines, l)
	for i, b := range l.Points[1:] {
		p.strokes = append(p.strokes, stroke{l.Points[i], b, linkWeight})
	}
	return l.Points
}

// border returns where the line from the centre of a rectangle to a point leaves it.
func border(r diagram.Rect, to diagram.Point) diagram.Point {
	c, w, h := centre(r), r.Width/2, r.Height/2
	dx, dy := to.X-c.X, to.Y-c.Y
	wide, high := max(dx, -dx), max(dy, -dy)
	switch {
	case wide <= w && high <= h:
		return c
	case wide*h >= high*w:
		return diagram.Point{X: c.X + dx*w/wide, Y: c.Y + dy*w/wide}
	}
	return diagram.Point{X: c.X + dx*h/high, Y: c.Y + dy*h/high}
}

// steps returns level and upright stretches in cells that share few cells with what is there. At an anchor they are
// upright, because its text would hide a level one.
func (p *sketch) steps(from, to end) []diagram.Point {
	a, b := centre(from.at), centre(to.at)
	if a.Y == b.Y {
		a.X = max(from.at.X, min(b.X, from.at.X+from.at.Width-1))
		b.X = max(to.at.X, min(a.X, to.at.X+to.at.Width-1))
	}
	if a.X == b.X || a.Y == b.Y {
		return []diagram.Point{a, b}
	}
	middle := diagram.Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	best, least := []diagram.Point{a, {X: b.X, Y: a.Y}, b}, math.MaxInt
	for _, way := range []struct {
		usable bool
		points []diagram.Point
	}{
		{!from.anchor, best},
		{!to.anchor, []diagram.Point{a, {X: a.X, Y: b.Y}, b}},
		{middle.Y != a.Y && middle.Y != b.Y, []diagram.Point{a, {X: a.X, Y: middle.Y}, {X: b.X, Y: middle.Y}, b}},
		{!from.anchor && !to.anchor && middle.X != a.X && middle.X != b.X, []diagram.Point{a, {X: middle.X, Y: a.Y}, {X: middle.X, Y: b.Y}, b}},
	} {
		if !way.usable {
			continue
		}
		if shared := p.shared(way.points) + len(way.points); shared < least {
			best, least = way.points, shared
		}
	}
	return best
}

// shared counts the cells of a path where a box or a line in the same direction is, a box as several cells.
func (p *sketch) shared(path []diagram.Point) int {
	const box = 5
	cells := 0
	for i, b := range path[1:] {
		stretch := extent(path[i], b)
		for _, s := range p.taken {
			covered := overlap(stretch, s.at)
			cells += box * covered.Width * covered.Height
		}
		for _, s := range p.strokes {
			if other := extent(s.a, s.b); (stretch.Height == 1) == (other.Height == 1) {
				covered := overlap(stretch, other)
				cells += covered.Width * covered.Height
			}
		}
	}
	return cells
}

// extent returns the rectangle around a straight line that is one unit wide.
func extent(a, b diagram.Point) diagram.Rect {
	return diagram.Rect{X: min(a.X, b.X), Y: min(a.Y, b.Y), Width: max(a.X, b.X) - min(a.X, b.X) + 1, Height: max(a.Y, b.Y) - min(a.Y, b.Y) + 1}
}

// burden is what a text at some place would hide, where a line counts less than any area.
type burden struct{ area, lines int }

func (b burden) less(o burden) bool {
	return cmp.Or(cmp.Compare(b.area, o.area), cmp.Compare(b.lines, o.lines)) < 0
}

func (g measures) burdenOf(r diagram.Rect, taken []spot, strokes []stroke) burden {
	var b burden
	for _, s := range taken {
		covered := overlap(g.widened(r), s.at)
		b.area += covered.Width * covered.Height
	}
	for _, s := range strokes {
		if crosses(s.a, s.b, r) {
			b.lines += s.weight
		}
	}
	return b
}

// widened returns a rectangle with room for the space before and after its text.
func (g measures) widened(r diagram.Rect) diagram.Rect {
	return diagram.Rect{X: r.X - g.apart, Y: r.Y, Width: r.Width + 2*g.apart, Height: r.Height}
}

// crosses reports whether a straight line has a part in a rectangle.
func crosses(a, b diagram.Point, r diagram.Rect) bool {
	if overlap(extent(a, b), r) == (diagram.Size{}) {
		return false
	}
	above, below := false, false
	for _, corner := range []diagram.Point{{X: r.X, Y: r.Y}, {X: r.X + r.Width - 1, Y: r.Y}, {X: r.X, Y: r.Y + r.Height - 1}, {X: r.X + r.Width - 1, Y: r.Y + r.Height - 1}} {
		turn := (b.X-a.X)*(corner.Y-a.Y) - (b.Y-a.Y)*(corner.X-a.X)
		above, below = above || turn <= 0, below || turn >= 0
	}
	return above && below
}

// lightest returns the place with the least burden, the first one of several.
func (p *sketch) lightest(places []place) (place, burden) {
	reach := places[0].at
	for _, o := range places[1:] {
		x, y := min(reach.X, o.at.X), min(reach.Y, o.at.Y)
		reach = diagram.Rect{X: x, Y: y, Width: max(reach.X+reach.Width, o.at.X+o.at.Width) - x, Height: max(reach.Y+reach.Height, o.at.Y+o.at.Height) - y}
	}
	var taken []spot
	for _, s := range p.taken {
		if (overlap(p.widened(reach), s.at) != diagram.Size{}) {
			taken = append(taken, s)
		}
	}
	var strokes []stroke
	for _, s := range p.strokes {
		if crosses(s.a, s.b, reach) {
			strokes = append(strokes, s)
		}
	}
	var best place
	least := burden{area: math.MaxInt}
	for _, o := range places {
		b := p.burdenOf(o.at, taken, strokes)
		b.lines += o.cost
		if b.less(least) {
			best, least = o, b
		}
	}
	return best, least
}

// name writes the label of a component beside its dot, or that of a variant above or below its pipeline too.
func (p *sketch) name(e end) {
	if len(e.texts) == 0 {
		return
	}
	var size diagram.Size
	for _, t := range e.texts {
		size.Width, size.Height = max(size.Width, t.Rect.Width), size.Height+t.Rect.Height
	}
	core := e.at
	ways := []diagram.Point{{X: 1}, {X: -1}, {Y: -1}, {Y: 1}, {X: 1, Y: -1}, {X: 1, Y: 1}, {X: -1, Y: -1}, {X: -1, Y: 1}}
	if e.pipeline != (diagram.Rect{}) {
		core.Y, core.Height = e.pipeline.Y, e.pipeline.Height
		ways = []diagram.Point{{Y: 1}, {X: 1}, {X: -1}, {Y: -1}, {X: 1, Y: 1}, {X: -1, Y: 1}}
	}
	side := func(way, from, length, size, gap int) int {
		switch {
		case way < 0:
			return from - gap - size
		case way > 0:
			return from + length + gap
		}
		return from + (length-size)/2
	}
	var places []place
	for ring := range 8 {
		for _, way := range ways {
			gap := p.beside + ring*p.step
			above := gap
			if p.cells {
				above--
			}
			r := diagram.Rect{X: side(way.X, core.X, core.Width, size.Width, gap), Y: side(way.Y, core.Y, core.Height, size.Height, above), Width: size.Width, Height: size.Height}
			if way.X != 0 && way.Y != 0 && ring == 0 {
				r.X = side(way.X, core.X, core.Width, size.Width, 0)
				r.Y = side(way.Y, core.Y, core.Height, size.Height, 0)
			}
			if p.inside(r) {
				places = append(places, place{at: r, side: way.X, cost: ring})
			}
		}
	}
	if len(places) == 0 {
		r := around(centre(e.at), size)
		r.X = max(p.area.X, min(r.X, p.area.X+p.area.Width-r.Width))
		places = []place{{at: r}}
	}
	if e.pipeline == (diagram.Rect{}) {
		places = p.outside(places)
	}
	chosen, least := p.lightest(places)
	at := chosen.at
	p.take(e.id, at, least)
	for _, t := range e.texts {
		t.Owner = e.id
		t.Rect.X, t.Rect.Y = at.X, at.Y
		switch chosen.side {
		case 0:
			t.Rect.X += (at.Width - t.Rect.Width) / 2
		case -1:
			t.Rect.X += at.Width - t.Rect.Width
		}
		at.Y += t.Rect.Height
		p.scene.Texts = append(p.scene.Texts, t)
	}
}

// outside returns the places that are free of all pipelines, or all of them when none is.
func (p *sketch) outside(places []place) []place {
	var free []place
	for _, o := range places {
		if !slices.ContainsFunc(p.pipelines, func(box diagram.Rect) bool { return overlap(o.at, box) != diagram.Size{} }) {
			free = append(free, o)
		}
	}
	if len(free) == 0 {
		return places
	}
	return free
}

// take adds a label, and reports what it covers.
func (p *sketch) take(id string, at diagram.Rect, b burden) {
	if b.area > 0 {
		for _, s := range p.taken {
			if overlap(p.widened(at), s.at) == (diagram.Size{}) {
				continue
			}
			kind := diagram.BoxCoversLabel
			if s.label {
				kind = diagram.LabelsOverlap
			}
			p.defect(kind, id, s.id)
			break
		}
	}
	p.taken = append(p.taken, spot{id: id, label: true, at: at})
}

// remark writes the label of a link on it, near its middle.
func (p *sketch) remark(id, text string, path []diagram.Point) {
	lines, size := lettering.WrapToSize(p.Medium, text, p.widest, diagram.EdgeText)
	var places []place
	for _, share := range []Share{5000, 4000, 6000, 3000, 7000, 2000, 8000} {
		r := around(along(path, share), size)
		r.X = max(p.area.X, min(r.X, p.area.X+p.area.Width-r.Width))
		r.Y = max(p.area.Y, min(r.Y, p.area.Y+p.area.Height-r.Height))
		places = append(places, place{at: r})
	}
	chosen, least := p.lightest(places)
	p.take(id, chosen.at, least)
	p.text(id, lines, diagram.EdgeText, chosen.at)
}

// along returns the point after a share of a path.
func along(path []diagram.Point, share Share) diagram.Point {
	length := func(a, b diagram.Point) int { return max(a.X-b.X, b.X-a.X) + max(a.Y-b.Y, b.Y-a.Y) }
	whole := 0
	for i, b := range path[1:] {
		whole += length(path[i], b)
	}
	left := scaled(share, whole)
	for i, b := range path[1:] {
		a := path[i]
		if n := length(a, b); left <= n && n > 0 {
			return diagram.Point{X: a.X + (b.X-a.X)*left/n, Y: a.Y + (b.Y-a.Y)*left/n}
		}
		left -= length(a, b)
	}
	return path[len(path)-1]
}

// list writes the texts of the numbers below the map.
func (p *sketch) list() {
	y := 0
	for _, t := range p.scene.Texts {
		y = max(y, t.Rect.Y+t.Rect.Height)
	}
	y += p.Gap.Height / 2
	for _, a := range p.Annotations {
		lines, size := lettering.WrapToSize(p.Medium, strings.TrimSpace(fmt.Sprintf("%d  %s", a.Number, a.Text)), p.area.Width, diagram.MemberText)
		p.text("", lines, diagram.MemberText, diagram.Rect{X: p.area.X, Y: y, Width: size.Width, Height: size.Height})
		y += size.Height
	}
}

// fit moves everything into the scene.
func (p *sketch) fit() {
	left, top, right, bottom := 0, 0, 0, 0
	cover := func(r diagram.Rect) {
		left, top = min(left, r.X), min(top, r.Y)
		right, bottom = max(right, r.X+r.Width), max(bottom, r.Y+r.Height)
	}
	cover(diagram.Rect{X: p.area.X - 1, Y: p.area.Y, Width: p.area.Width + 1, Height: p.area.Height + 1})
	for _, b := range p.scene.Boxes {
		cover(b.Rect)
	}
	for _, t := range p.scene.Texts {
		cover(t.Rect)
	}
	lettering.Move(&p.scene, -left, -top)
	p.scene.Size = diagram.Size{Width: right - left, Height: bottom - top}
}
