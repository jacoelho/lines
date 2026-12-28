package gitgraph

import (
	"context"
	"slices"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// measures are the sizes in one medium.
type measures struct {
	diagram.Medium
	cells  bool
	dot    int
	space  int // between a dot and a text
	widest int // text beside others, a wider one takes several lines
	across spacing
	down   spacing
	tag    diagram.Size   // the border around a tag, on each side
	branch diagram.Size   // around the name of a branch, on each side
	stroke diagram.Stroke // of the links
	list   int            // text beside the lanes in a medium without a width

	guides, joins, dots int // layers of the lines of the lanes, of the links and of the commits
}

func measuresOf(m diagram.Medium) measures {
	if lettering.InCells(m) {
		return measures{
			Medium: m, cells: true, dot: 1, widest: 16, across: spacing{3, 2, 1}, down: spacing{1, 1, 0},
			list: 60, stroke: diagram.Solid, joins: 0, guides: 1, dots: 2, // the first line in a cell sets its colour
		}
	}
	even := spacing{26, 12, 12}
	return measures{
		Medium: m, dot: 18, space: 5, widest: 130, across: even, down: even,
		tag: diagram.Size{Width: 6, Height: 2}, branch: diagram.Size{Width: 10, Height: 5},
		list: 320, stroke: diagram.Thick, guides: 0, joins: 1, dots: 2,
	}
}

// note is a text with its place.
type note struct {
	at    diagram.Rect
	lines []string
	role  diagram.TextRole
	tag   bool
}

func (g measures) label(text string, limit int, role diagram.TextRole) note {
	lines, size := lettering.WrapToSize(g.Medium, text, limit, role)
	return note{lines: lines, role: role, at: diagram.Rect{Width: size.Width, Height: size.Height}}
}

func (g measures) tagged(text string, limit int) note {
	if g.cells {
		text = "[" + text + "]"
	}
	n := g.label(text, limit, diagram.MutedText)
	n.tag = true
	n.at.Width += 2 * g.tag.Width
	n.at.Height += 2 * g.tag.Height
	return n
}

// name returns the name of a branch, without the space around it in a terminal.
func (g measures) name(text string, limit int) note {
	n := g.label(text, limit, diagram.LabelText)
	n.at.Width += 2 * g.branch.Width
	n.at.Height += 2 * g.branch.Height
	return n
}

// picture is a drawing in the making. Its notes belong to a commit each and are in the place of the scene.
type picture struct {
	routes
	measures
	frame
	steps, lanes axis
	starts       []int // of the lane lines
	notes        [][]note
	scene        diagram.Scene
}

// draw places the graph with its lanes in a direction.
func (h history) draw(ctx context.Context, m diagram.Medium, direction diagram.Direction) (diagram.Scene, error) {
	p := picture{measures: measuresOf(m), notes: make([][]note, len(h.Commits))}
	placement, place := h.Placement, p.level
	if direction == diagram.Down || direction == diagram.Up {
		placement, place = InTimeOrder, p.upright
	}
	var err error
	if p.routes, err = h.route(ctx, placement); err != nil {
		return diagram.Scene{}, err
	}
	place(direction)
	p.drawLines()
	p.drawCommits()
	return p.scene, nil
}

// level has the lanes below each other, with the name before the first step, the label of a commit below its dot and the
// tags above.
func (p *picture) level(direction diagram.Direction) {
	type extent struct{ before, after int }
	half := p.dot / 2
	dot := extent{half, p.dot - half}
	steps, lanes := slices.Repeat([]extent{dot}, len(p.leaving)), slices.Repeat([]extent{dot}, len(p.Branches))
	cover := func(e *extent, from, to int) { e.before, e.after = max(e.before, -from), max(e.after, to) }
	start := 0
	names := make([]note, len(p.Branches))
	for i, name := range p.Branches {
		if p.BranchNames == Shown {
			names[i] = p.name(name, p.widest)
			height := names[i].at.Height
			cover(&lanes[i], -(height / 2), height-height/2)
			start = max(start, names[i].at.Width+p.across.least)
		}
	}
	for i, c := range p.Commits {
		add := func(n note) {
			n.at.X = -(n.at.Width / 2)
			cover(&steps[p.step[i]], n.at.X, n.at.X+n.at.Width)
			cover(&lanes[p.lane[i]], n.at.Y, n.at.Y+n.at.Height)
			p.notes[i] = append(p.notes[i], n)
		}
		top := -half - p.space
		for _, tag := range c.Tags {
			n := p.tagged(tag, p.widest)
			n.at.Y = top - n.at.Height
			top = n.at.Y - p.tag.Height
			add(n)
		}
		if c.Label != "" {
			n := p.label(c.Label, p.widest, diagram.LabelText)
			n.at.Y = p.dot - half + p.space
			add(n)
		}
	}
	p.steps = axis{start: start, spacing: p.across}
	p.lanes = axis{spacing: p.down}
	for i, e := range steps {
		p.steps.add(e.before, e.after, len(p.leaving[i])+len(p.coming[i]))
	}
	for i, e := range lanes {
		p.lanes.add(e.before, e.after, len(p.beside[i]))
	}
	p.size(direction, p.breadth())
	for i, n := range names {
		p.starts = append(p.starts, n.at.Width)
		if p.BranchNames == Shown {
			p.drawName(i, n, p.rect(0, p.lanes.middle[i]-n.at.Height/2, n.at.Width, n.at.Height))
		}
	}
	for i, notes := range p.notes {
		for k, n := range notes {
			notes[k].at = p.rect(p.steps.middle[p.step[i]]+n.at.X, p.lanes.middle[p.lane[i]]+n.at.Y, n.at.Width, n.at.Height)
		}
	}
}

// upright has the lanes beside each other, with the names above each other before the first step, and all texts of a
// commit in its row beside the lanes.
func (p *picture) upright(direction diagram.Direction) {
	half := p.dot / 2
	p.lanes = axis{spacing: p.across}
	for i := range p.Branches {
		p.lanes.add(half, p.dot-half, len(p.beside[i]))
	}
	list := p.breadth() + p.across.least
	limit := p.list
	if p.MaxWidth > 0 {
		limit = max(p.widest, p.MaxWidth-list)
	}
	breadth := p.breadth()
	start := 0
	names := make([]note, len(p.Branches))
	for i, name := range p.Branches {
		if p.BranchNames == Shown {
			names[i] = p.name(name, limit)
			names[i].at.X, names[i].at.Y = p.lanes.middle[i]-half, start
			start += names[i].at.Height + p.branch.Height
			breadth = max(breadth, names[i].at.X+names[i].at.Width)
		}
		p.starts = append(p.starts, start)
	}
	if p.BranchNames == Shown {
		start += p.down.least
	}
	p.steps = axis{start: start, spacing: p.down}
	first := p.tag.Height + p.Measure("x", diagram.MemberText).Height/2
	blocks := make([]diagram.Size, len(p.Commits))
	for i, c := range p.Commits {
		p.notes[i], blocks[i] = p.row(c, limit)
		size := blocks[i]
		p.steps.add(max(half, first), max(p.dot-half, size.Height-first), len(p.leaving[i])+len(p.coming[i]))
		if size.Width > 0 {
			breadth = max(breadth, list+size.Width)
		}
	}
	p.size(direction, breadth)
	for i, n := range names {
		if p.BranchNames == Shown {
			p.drawName(i, n, p.rect(n.at.Y, n.at.X, n.at.Height, n.at.Width))
		}
	}
	for i, size := range blocks {
		at := p.rect(p.steps.middle[i]-first, list, size.Height, size.Width)
		p.moveNotes(i, at.X, at.Y)
	}
}

// row places the label and the tags of a commit after each other, in as many rows as the limit needs.
func (p *picture) row(c Commit, limit int) ([]note, diagram.Size) {
	var notes []note
	if c.Label != "" {
		n := p.label(c.Label, limit, diagram.MemberText)
		n.at.Y = p.tag.Height
		notes = append(notes, n)
	}
	for _, tag := range c.Tags {
		notes = append(notes, p.tagged(tag, limit))
	}
	var size diagram.Size
	x, y := 0, 0
	for i := range notes {
		n := &notes[i].at
		if x > 0 && x+n.Width > limit {
			x, y = 0, size.Height+p.tag.Height
		}
		n.X, n.Y = x, y+n.Y
		size.Width, size.Height = max(size.Width, x+n.Width), max(size.Height, n.Y+n.Height)
		x += n.Width + max(1, p.tag.Width)
	}
	return notes, size
}

// breadth returns the extent of all lanes with the links beside them.
func (p *picture) breadth() int {
	last := len(p.Branches) - 1
	if len(p.beside[last]) > 0 {
		return p.lanes.next[last]
	}
	return p.lanes.end[last]
}

// size sets that of the scene, whose steps are known, and the frame that rect and point need.
func (p *picture) size(direction diagram.Direction, breadth int) {
	length := p.steps.start + p.dot
	if n := len(p.steps.end); n > 0 {
		length = p.steps.end[n-1]
	}
	unit := 0
	if p.cells {
		unit = 1
	}
	p.frame = frame{direction: direction, length: length, unit: unit}
	r := p.rect(0, 0, length, breadth)
	p.scene.Size = diagram.Size{Width: r.Width, Height: r.Height}
}

func (p *picture) moveNotes(commit, right, down int) {
	for i := range p.notes[commit] {
		n := &p.notes[commit][i].at
		n.X, n.Y = n.X+right, n.Y+down
	}
}

func (p *picture) drawName(lane int, n note, at diagram.Rect) {
	id := "branch " + p.Branches[lane]
	if !p.cells {
		p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Shape: diagram.Rounded, Layer: p.dots, Rect: at, Style: diagram.Style{Series: lane + 1, Tint: true}})
	}
	p.write(id, n, at, p.branch)
}

// write puts the text of a note into a place, inside a border.
func (p *picture) write(owner string, n note, at diagram.Rect, border diagram.Size) {
	p.scene.Texts = append(p.scene.Texts, diagram.Text{
		Owner: owner, Lines: n.lines, Role: n.role,
		Rect: diagram.Rect{X: at.X + border.Width, Y: at.Y + border.Height, Width: at.Width - 2*border.Width, Height: at.Height - 2*border.Height},
	})
}

// style has the colour of a lane.
func style(lane int) diagram.Style { return diagram.Style{Series: lane + 1} }

func (p *picture) drawLines() {
	for i, start := range p.starts {
		if across := p.lanes.middle[i]; p.BranchNames == Shown {
			p.scene.Lines = append(p.scene.Lines, diagram.Line{
				Points: []diagram.Point{p.point(start, across), p.point(p.length-p.unit, across)},
				Stroke: diagram.Dashed, Role: diagram.GuideLine, Layer: p.guides,
			})
		}
	}
	var level []diagram.Line // above the others, which share the first or the last stretch with one of these
	for i, l := range p.links {
		line := diagram.Line{
			ID: l.id, From: p.Commits[l.parent].ID, To: p.Commits[l.child].ID, Layer: p.joins,
			Stroke: p.stroke, Style: style(p.lane[l.parent]),
		}
		if l.first {
			line.Style = style(p.lane[l.child])
		}
		if l.picked {
			line.Stroke = diagram.Dotted
		}
		path := p.paths[i]
		for k, c := range path {
			along := p.steps.at(c.step)
			switch k {
			case 0:
				along += p.dot / 2
			case len(path) - 1:
				along -= p.dot / 2
			}
			line.Points = append(line.Points, p.point(along, p.lanes.at(c.lane)))
		}
		if len(path) == 2 {
			level = append(level, line)
		} else {
			p.scene.Lines = append(p.scene.Lines, line)
		}
	}
	p.scene.Lines = append(p.scene.Lines, level...)
}

func (p *picture) drawCommits() {
	half := p.dot / 2
	for i, c := range p.Commits {
		at := p.rect(p.steps.middle[p.step[i]]-half, p.lanes.middle[p.lane[i]]-half, p.dot, p.dot)
		box := diagram.Box{ID: c.ID, Shape: diagram.StartDot, Layer: p.dots, Rect: at, Style: style(p.lane[i])}
		switch {
		case c.Kind == Highlight:
			box.Shape = diagram.Bar
		case c.Kind == Picked:
			box.Shape = diagram.Diamond
			p.sign("o", c.ID, at)
		case c.Kind == Reverse:
			p.sign("x", c.ID, at)
			p.cross(at)
		case len(p.parents[i]) > 1:
			box.Shape = diagram.EndDot
		}
		p.scene.Boxes = append(p.scene.Boxes, box)
	}
	for i, notes := range p.notes {
		id := p.Commits[i].ID
		for _, n := range notes {
			if !n.tag {
				p.write(id, n, n.at, diagram.Size{})
				continue
			}
			if !p.cells {
				p.scene.Boxes = append(p.scene.Boxes, diagram.Box{ID: id, Shape: diagram.Note, Layer: p.dots, Rect: n.at})
			}
			p.write(id, n, n.at, p.tag)
		}
	}
}

// sign writes a letter over a dot that a terminal cannot tell from others.
func (p *picture) sign(letter, id string, at diagram.Rect) {
	if p.cells {
		p.scene.Texts = append(p.scene.Texts, diagram.Text{Owner: id, Lines: []string{letter}, Rect: at})
	}
}

// cross draws two lines in the colour of the background over a dot in an image.
func (p *picture) cross(at diagram.Rect) {
	if p.cells {
		return
	}
	in := at.Width / 4
	left, top, right, bottom := at.X+in, at.Y+in, at.X+at.Width-in, at.Y+at.Height-in
	for _, ends := range [][2]diagram.Point{{{X: left, Y: top}, {X: right, Y: bottom}}, {{X: left, Y: bottom}, {X: right, Y: top}}} {
		p.scene.Areas = append(p.scene.Areas, diagram.Area{
			Layer: p.dots + 1, Start: ends[0], Edges: []diagram.AreaEdge{{To: ends[1]}}, Finish: diagram.Gapped,
		})
	}
}
