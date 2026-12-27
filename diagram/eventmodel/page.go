package eventmodel

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

// side is one at which relations leave or enter a frame.
type side int

const (
	above side = iota
	below
)

// card is a frame with its place.
type card struct {
	Frame
	look    kindLook
	lane    int
	sources []int
	leaves  [2]bool // by side
	enters  [2]bool
	track   [2]int // of the relations that enter
	name    []string
	data    []dataLine
	rect    diagram.Rect
}

type dataLine struct {
	text   string
	indent int
}

type lane struct {
	header string
	band   int
	common bool // it has no namespace
	lines  []string
	rect   diagram.Rect
	tracks int  // in the gutter above the lane
	raised bool // an arrow ends at the top of that gutter
	first  int  // the place of the first of the tracks
}

// spaces are the distances between the parts of an event model.
type spaces struct {
	edge   diagram.Size // from the border of a lane to its frames
	column int          // between two frames
	header int          // from the headers to the first frame
	track  int
	data   int // from a name to the data below it
	tab    int
}

// narrowest is the width at which the two relations at one side of a frame have two places apart from the corners.
const narrowest = 6

func spacesIn(m diagram.Medium) spaces {
	if lettering.InCells(m) {
		return spaces{column: 2, header: 2, track: 1, tab: 1}
	}
	half := diagram.Size{Width: max(1, m.Gap.Width/2), Height: max(1, m.Gap.Height/2)}
	return spaces{edge: half, column: half.Width, header: 2 * half.Width, track: half.Height, data: m.Padding.Height / 2, tab: max(1, m.Measure("x", diagram.MemberText).Width)}
}

// page collects the parts of an event model. Its last lane has no frames and stands for the gutter below the others.
type page struct {
	medium diagram.Medium
	spaces
	frames  []card
	lanes   []lane
	headers int // the width of the headers
	scene   diagram.Scene
}

// sides returns where the relation between two frames leaves the first and enters the second. It enters from the gutter
// that is next to the lane of the second.
func (p *page) sides(source, target int) (leaves, enters side) {
	switch from, to := p.frames[source].lane, p.frames[target].lane; {
	case from < to:
		return below, above
	case from > to:
		return above, below
	}
	return below, below
}

// fit breaks the texts into lines, as wide as the medium allows.
func (p *page) fit(ctx context.Context) error {
	most := p.medium.MaxWidth
	if p.wrap(0) <= most || most <= 0 {
		return nil
	}
	var texts []string
	for _, l := range p.lanes {
		texts = append(texts, l.header)
	}
	for _, f := range p.frames {
		texts = append(texts, f.Name)
		for _, line := range f.Data {
			texts = append(texts, strings.TrimSpace(line))
		}
	}
	limits := lettering.Limits(texts, func(text string) int { return p.medium.Measure(text, diagram.MemberText).Width })
	if len(limits) == 0 {
		return nil
	}
	at := sort.Search(len(limits), func(i int) bool { return ctx.Err() != nil || p.wrap(limits[i]) <= most })
	if err := ctx.Err(); err != nil {
		return err
	}
	p.wrap(limits[min(at, len(limits)-1)])
	return nil
}

// wrap breaks the texts into lines of a width, where 0 means no limit, and returns the width of the whole.
func (p *page) wrap(limit int) int {
	m := p.medium
	p.headers = 0
	for i := range p.lanes {
		l := &p.lanes[i]
		var size diagram.Size
		l.lines, size = lettering.WrapToSize(m, l.header, limit, diagram.MemberText)
		p.headers = max(p.headers, size.Width)
		l.rect.Height = size.Height + 2*m.Padding.Height
	}
	whole := 2*p.edge.Width + p.headers + p.header - p.column
	for i := range p.frames {
		f := &p.frames[i]
		size := m.Measure(f.look.word, diagram.LabelText)
		var name diagram.Size
		f.name, name = lettering.WrapToSize(m, f.Name, limit, diagram.NameText)
		size = diagram.Size{Width: max(size.Width, name.Width), Height: size.Height + name.Height}
		f.data = f.data[:0]
		for _, line := range f.Data {
			text := strings.TrimLeft(line, " \t")
			indent := p.tab * (len(line) - len(text))
			room := limit
			if limit > 0 {
				room = max(1, limit-indent)
			}
			lines, written := lettering.WrapToSize(m, text, room, diagram.MemberText)
			size.Width = max(size.Width, indent+written.Width)
			size.Height += written.Height
			for _, part := range lines {
				f.data = append(f.data, dataLine{text: part, indent: indent})
			}
		}
		if len(f.data) > 0 {
			size.Height += p.data
		}
		f.rect.Width = max(narrowest, size.Width+2*m.Padding.Width)
		f.rect.Height = size.Height + 2*m.Padding.Height
		whole += p.column + f.rect.Width
	}
	return whole
}

func (p *page) placeColumns() {
	x := p.edge.Width + p.headers + p.header
	for i := range p.frames {
		f := &p.frames[i]
		f.rect.X = x
		x += f.rect.Width + p.column
	}
	p.scene.Size.Width = x - p.column + p.edge.Width
}

// port returns the place at a side of a frame where relations leave or enter. Those that enter come from the left, and
// stand there when others leave.
func (f *card) port(s side, entering bool) int {
	switch {
	case !f.leaves[s] || !f.enters[s]:
		return f.rect.X + (f.rect.Width-1)/2
	case entering:
		return f.rect.X + f.rect.Width/3
	}
	return f.rect.X + 2*f.rect.Width/3
}

// reach is the part of a gutter that the relations into one frame need.
type reach struct {
	target     int
	enters     side
	start, end int
	track      int
}

// assignTracks gives the relations into a frame a track that they share, in the gutter beside the frame.
func (p *page) assignTracks() {
	p.lanes = append(p.lanes, lane{})
	gutters := make([][]*reach, len(p.lanes))
	for i := range p.frames {
		f := &p.frames[i]
		var reaches [2]*reach
		for _, source := range f.sources {
			leaves, enters := p.sides(source, i)
			start := p.frames[source].port(leaves, false)
			if r := reaches[enters]; r != nil {
				r.start = min(r.start, start)
				continue
			}
			reaches[enters] = &reach{target: i, enters: enters, start: start, end: f.port(enters, true)}
			gutter := f.lane + int(enters)
			gutters[gutter] = append(gutters[gutter], reaches[enters])
			p.lanes[gutter].raised = p.lanes[gutter].raised || enters == below
		}
	}
	for i, reaches := range gutters {
		p.lanes[i].tracks = share(reaches)
		for _, r := range reaches {
			p.frames[r.target].track[r.enters] = r.track
		}
	}
}

// share gives reaches that do not meet the same track, and returns the number of tracks.
func share(reaches []*reach) int {
	slices.SortFunc(reaches, func(a, b *reach) int { return cmp.Compare(a.start, b.start) })
	ending := slices.SortedFunc(slices.Values(reaches), func(a, b *reach) int { return cmp.Compare(a.end, b.end) })
	tracks := 0
	var free []int
	for _, r := range reaches {
		for ending[0].end < r.start {
			free = append(free, ending[0].track)
			ending = ending[1:]
		}
		if n := len(free); n > 0 {
			r.track, free = free[n-1], free[:n-1]
			continue
		}
		r.track = tracks
		tracks++
	}
	return tracks
}

// placeLanes puts the lanes below each other, with gutters for the tracks between them.
func (p *page) placeLanes() {
	for _, f := range p.frames {
		l := &p.lanes[f.lane]
		l.rect.Height = max(l.rect.Height, f.rect.Height)
	}
	cells := lettering.InCells(p.medium)
	y := 0
	for i := range p.lanes {
		l := &p.lanes[i]
		if l.tracks > 0 {
			l.first = y
			if l.raised || !cells {
				l.first += p.track
			}
			y = l.first + l.tracks*p.track
			if cells && i < len(p.lanes)-1 {
				y++
			}
		} else if i > 0 && i < len(p.lanes)-1 {
			y += p.track
		}
		if i < len(p.lanes)-1 {
			l.rect = diagram.Rect{Y: y, Width: p.scene.Size.Width, Height: l.rect.Height + 2*p.edge.Height}
			y += l.rect.Height
		}
	}
	p.scene.Size.Height = y
	for i := range p.frames {
		f := &p.frames[i]
		f.rect.Y = p.lanes[f.lane].rect.Y + p.edge.Height
	}
}

func (p *page) draw() {
	s, cells, padding := &p.scene, lettering.InCells(p.medium), p.medium.Padding
	for _, l := range p.lanes[:len(p.lanes)-1] {
		if !cells {
			s.Boxes = append(s.Boxes, diagram.Box{Rect: l.rect, Shape: diagram.Container})
		}
		size := lettering.Measure(p.medium, l.lines, diagram.MemberText)
		s.Texts = append(s.Texts, diagram.Text{Lines: l.lines, Role: diagram.MemberText, Rect: diagram.Rect{
			X: p.edge.Width, Y: l.rect.Y + p.edge.Height + padding.Height, Width: size.Width, Height: size.Height,
		}})
	}
	for i := range p.frames {
		f := &p.frames[i]
		box := diagram.Box{ID: f.ID, Layer: 1, Rect: f.rect, Shape: diagram.Rounded}
		if !cells {
			box.Style.Series = f.look.series
		}
		s.Boxes = append(s.Boxes, box)
		p.write(f)
		for _, source := range f.sources {
			p.relate(source, i)
		}
	}
}

func (p *page) write(f *card) {
	padding := p.medium.Padding
	inside := diagram.Rect{X: f.rect.X + padding.Width, Y: f.rect.Y + padding.Height, Width: f.rect.Width - 2*padding.Width}
	add := func(lines []string, role diagram.TextRole, indent int) {
		r := inside
		r.X += indent
		r.Width -= indent
		r.Height = lettering.Measure(p.medium, lines, role).Height
		p.scene.Texts = append(p.scene.Texts, diagram.Text{Owner: f.ID, Lines: lines, Role: role, Rect: r})
		inside.Y += r.Height
	}
	add([]string{f.look.word}, diagram.LabelText, 0)
	add(f.name, diagram.NameText, 0)
	inside.Y += p.data
	for _, line := range f.data {
		add([]string{line.text}, diagram.MemberText, line.indent)
	}
}

// relate draws a relation, straight from its source to the gutter beside the target, and along the track there.
func (p *page) relate(source, target int) {
	from, to := &p.frames[source], &p.frames[target]
	leaves, enters := p.sides(source, target)
	start := diagram.Point{X: from.port(leaves, false), Y: from.rect.Y}
	end := diagram.Point{X: to.port(enters, true), Y: to.rect.Y}
	cells := lettering.InCells(p.medium)
	if leaves == below {
		start.Y += from.rect.Height
		if cells {
			start.Y--
		}
	}
	switch {
	case enters == below:
		end.Y += to.rect.Height
	case cells:
		end.Y--
	}
	y := p.lanes[to.lane+int(enters)].first + to.track[enters]*p.track
	p.scene.Lines = append(p.scene.Lines, diagram.Line{
		ID: from.ID + "->" + to.ID, From: from.ID, To: to.ID, Layer: 1, Head: diagram.ArrowMarker,
		Points: []diagram.Point{start, {X: start.X, Y: y}, {X: end.X, Y: y}, end},
	})
}
