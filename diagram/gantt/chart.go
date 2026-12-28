package gantt

import (
	"cmp"
	"context"
	"math/bits"
	"slices"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// look holds the lengths that depend on the medium.
type look struct {
	chart     int // width between the ends of the axis
	least     int // of that, however little room there is
	name      int // widest line, 0 for no limit
	indent    int // of a task in a named section
	padding   int // inside the frame of a section
	between   int // sections, and the chart and its dates
	rows      int // space between two of them
	gap       int // between two texts beside each other
	bar       int // height
	thinnest  int // bar
	flag      int // from a line to its text
	milestone int // width and height
}

var (
	imageLook = look{chart: 680, least: 200, name: 220, padding: 12, between: 8, rows: 8, gap: 16, bar: 16, thinnest: 3, flag: 6, milestone: 18}
	cellLook  = look{chart: 60, least: lettering.FewestBars, indent: 2, gap: 2, bar: 1, thinnest: 1, flag: 1, milestone: 1}
)

const (
	mostDates = 10
	leastGrid = 4 // between a grid line without a date and the one before it
)

// Layers of the chart.
const (
	frameLayer = iota
	gridLayer
	barLayer
	markerLayer
)

// Places in the series of colours. The ninth is grey.
const (
	plannedColor  = 1
	activeColor   = 4
	criticalColor = 8
	greyColor     = diagram.SeriesColors
)

// entry is a task with its texts broken into lines.
type entry struct {
	Task
	name, state         []string
	nameSize, stateSize diagram.Size
}

// drawing holds a chart while its parts are placed.
type drawing struct {
	look
	d        Diagram
	m        diagram.Medium
	cells    bool
	from, to int64 // the time of the tasks in milliseconds
	entries  [][]entry
	sections []diagram.Text // names
	left     int            // of the axis
	states   int            // left of the texts of progress
	right    int            // edge of what may not grow when there is a width
	s        diagram.Scene
}

func (d Diagram) chart(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	c := &drawing{look: imageLook, d: d, m: m, cells: lettering.InCells(m)}
	if c.cells {
		c.look = cellLook
	} else if !d.Compact {
		c.bar = m.Measure("x", diagram.MemberText).Height + c.rows
	}
	c.from, c.to = d.extent()
	if err := c.columns(); err != nil {
		return diagram.Scene{}, err
	}
	dates, err := c.dates()
	if err != nil {
		return diagram.Scene{}, err
	}
	y := 0
	if d.Axis.Top {
		y = c.write(dates, 0) + c.between
	}
	flags, y, err := c.flags(ctx, y)
	if err != nil {
		return diagram.Scene{}, err
	}
	top := y
	if y, err = c.rowsOfSections(ctx, y); err != nil {
		return diagram.Scene{}, err
	}
	y = c.excluded(top, y)
	bottom := y - 1
	if !c.cells {
		bottom = y
	}
	for _, date := range dates {
		if date.line {
			c.vertical(diagram.Line{Layer: gridLayer, Role: diagram.GuideLine, Stroke: diagram.Dotted}, date.x, top, bottom)
		}
	}
	for _, f := range flags {
		start := f.text.Rect.Y
		if f.text.Rect.X <= f.x {
			start += f.text.Rect.Height
		}
		c.vertical(f.line, f.x, start, bottom)
	}
	c.s.Size.Height = max(y, c.write(dates, y+c.between))
	return c.s, nil
}

// extent returns the time that the axis covers in milliseconds, which is a day when all tasks are at one point in time.
func (d Diagram) extent() (from, to int64) {
	from, to = latest.UnixMilli(), earliest.UnixMilli()
	for _, s := range d.Sections {
		for _, t := range s.Tasks {
			from, to = min(from, t.Span.Start.UnixMilli()), max(to, t.Span.Start.UnixMilli())
			if t.Kind != Marker {
				to = max(to, t.Span.End.UnixMilli())
			}
		}
	}
	if from == to {
		to += dayLength
	}
	return from, to
}

// columns breaks the names into lines and sets where the axis starts and how long it is.
func (c *drawing) columns() error {
	named := slices.ContainsFunc(c.d.Sections, func(s Section) bool { return s.Name != "" })
	if !named {
		c.indent = 0
	}
	stateWidth := 0
	if c.m.MaxWidth > 0 {
		c.name = max(1, c.m.MaxWidth/3)
		stateWidth = max(1, c.m.MaxWidth/6)
	}
	ids, err := c.d.ids()
	if err != nil {
		return err
	}
	var sections, names, states int
	for _, s := range c.d.Sections {
		lines, size := lettering.WrapToSize(c.m, s.Name, c.name, diagram.NameText)
		c.sections = append(c.sections, diagram.Text{Lines: lines, Role: diagram.NameText, Rect: diagram.Rect{Width: size.Width, Height: size.Height}})
		sections = max(sections, size.Width)
		var entries []entry
		for _, t := range s.Tasks {
			t.ID, ids = ids[0], ids[1:]
			e := entry{Task: t}
			e.name, e.nameSize = lettering.WrapToSize(c.m, t.Name, c.name, diagram.MemberText)
			if text := t.state(); text != "" {
				e.state, e.stateSize = lettering.WrapToSize(c.m, text, stateWidth, diagram.MutedText)
			}
			if t.Kind != Marker {
				names, states = max(names, e.nameSize.Width), max(states, e.stateSize.Width)
			}
			entries = append(entries, e)
		}
		c.entries = append(c.entries, entries)
	}
	column := sections
	if c.cells && !c.d.Compact {
		c.states = c.padding + c.indent + names + c.gap
		if states > 0 {
			names += c.gap + states
		}
		column = max(column, c.indent+names)
	}
	if c.cells && len(c.d.Excluded) > 0 {
		column = max(column, c.m.Measure(excludedName, diagram.MutedText).Width)
	}
	c.left = c.padding
	if column > 0 {
		c.left += column + c.gap
	}
	inset := c.inset()
	c.left += inset
	if c.m.MaxWidth > 0 {
		c.chart = max(c.least, min(c.chart, c.m.MaxWidth-c.left-inset-c.padding))
	}
	c.right = c.left + c.chart + inset + c.padding
	c.s.Size.Width = c.right
	return nil
}

// inset is the room for half a milestone at both ends of the axis. In a terminal a milestone is inside the last cell.
func (c *drawing) inset() int { return c.milestone / 2 }

// ids returns the ID of each task.
func (d Diagram) ids() ([]string, error) {
	var ids, names []string
	for _, s := range d.Sections {
		for _, t := range s.Tasks {
			ids, names = append(ids, t.ID), append(names, t.Name)
		}
	}
	return validate.NameEdges(ids, func(i int) string { return names[i] })
}

// state returns the words for what the colour of a task says.
func (t Task) state() string {
	var words []string
	if t.Kind == Marker {
		return ""
	}
	if t.Critical {
		words = append(words, "critical")
	}
	switch t.Progress {
	case Active:
		words = append(words, "active")
	case Done:
		words = append(words, "done")
	}
	return strings.Join(words, ", ")
}

func (t Task) style() diagram.Style {
	switch {
	case t.Progress == Done:
		return diagram.Style{Series: greyColor}
	case t.Critical:
		return diagram.Style{Series: criticalColor}
	case t.Progress == Active:
		return diagram.Style{Series: activeColor}
	}
	return diagram.Style{Series: plannedColor}
}

// x returns the place of a time, which is inside the time of the tasks.
func (c *drawing) x(at int64) int {
	high, low := bits.Mul64(uint64(at-c.from), uint64(c.chart))
	place, _ := bits.Div64(high, low, uint64(c.to-c.from))
	return c.left + int(place)
}

// point is x for something that needs a cell of its own.
func (c *drawing) point(at int64) int {
	if c.cells {
		return min(c.x(at), c.left+c.chart-1)
	}
	return c.x(at)
}

// stretch returns the place of a bar.
func (c *drawing) stretch(from, to int64) (x, width int) {
	x, end := c.x(from), c.x(to)
	x = min(x, c.left+c.chart-c.thinnest)
	return x, max(c.thinnest, end-x)
}

// vertical draws a line that stops at each text in its way. In a terminal texts cover lines.
func (c *drawing) vertical(l diagram.Line, x, top, bottom int) {
	part := func(to int) {
		l.Points = []diagram.Point{{X: x, Y: top}, {X: x, Y: to}}
		c.s.Lines = append(c.s.Lines, l)
		l.ID = ""
	}
	if !c.cells {
		var crossed []diagram.Rect
		for _, t := range c.s.Texts {
			if r := t.Rect; r.X <= x && x < r.X+r.Width && r.Y < bottom && r.Y+r.Height > top {
				crossed = append(crossed, r)
			}
		}
		slices.SortFunc(crossed, func(a, b diagram.Rect) int { return cmp.Compare(a.Y, b.Y) })
		for _, r := range crossed {
			if r.Y > top {
				part(r.Y)
			}
			top = r.Y + r.Height
		}
	}
	part(max(top, bottom))
}

// text writes lines below each other, all from the same left side.
func (c *drawing) text(owner string, lines []string, role diagram.TextRole, x, y int) {
	for _, line := range lines {
		size := c.m.Measure(line, role)
		c.s.Texts = append(c.s.Texts, diagram.Text{Owner: owner, Lines: []string{line}, Role: role, Rect: diagram.Rect{X: x, Y: y, Width: size.Width, Height: size.Height}})
		c.s.Size.Width = max(c.s.Size.Width, x+size.Width)
		y += size.Height
	}
}

// inside moves what would be beyond the edge back when there is a width to keep.
func (c *drawing) inside(x, width int) int {
	if c.m.MaxWidth > 0 {
		x = min(x, c.right-width)
	}
	return max(0, x)
}

// date is a place on the axis. Its text is empty when it has no room.
type date struct {
	x, left int
	lines   []string
	size    diagram.Size
	line    bool
}

func (c *drawing) dates() ([]date, error) {
	if every := c.d.Axis.Every; every != (Interval{}) {
		found := c.d.Axis.dates(every, c.from, c.to, mostElements)
		if err := limit.Elements(len(found)); err != nil {
			return nil, err
		}
		dates, _ := c.placed(found, every)
		return dates, nil
	}
	var dates []date
	for _, every := range usual {
		found := c.d.Axis.dates(every, c.from, c.to, mostDates)
		if len(found) > mostDates {
			continue
		}
		if len(found) < 2 && dates != nil {
			break
		}
		var all bool
		if dates, all = c.placed(found, every); all {
			break
		}
	}
	return dates, nil
}

// mostElements is enough for limit.Elements to refuse the dates.
const mostElements = 5_000

// placed gives dates their places, and reports whether all of them have room for their text. Without a date on the axis
// its start gets one.
func (c *drawing) placed(times []int64, every Interval) (dates []date, all bool) {
	if len(times) == 0 {
		times = []int64{c.from}
	}
	format := c.d.Axis.formatFor(every, c.from, c.to)
	free, before := 0, -leastGrid
	all = true
	for _, at := range times {
		d := date{x: c.point(at)}
		lines, size := lettering.WrapToSize(c.m, stamp(format, timeOf(at)), 0, diagram.MutedText)
		if left := c.inside(d.x-size.Width/2, size.Width); left >= free {
			d.left, d.lines, d.size = left, lines, size
			free = left + size.Width + c.gap
		} else {
			all = false
		}
		if d.line = d.lines != nil || d.x-before >= leastGrid; d.line {
			before = d.x
			dates = append(dates, d)
		}
	}
	return dates, all
}

// write writes the dates and returns the place below them.
func (c *drawing) write(dates []date, y int) int {
	bottom := y
	for _, d := range dates {
		if d.lines != nil {
			c.s.Texts = append(c.s.Texts, diagram.Text{Lines: d.lines, Role: diagram.MutedText, Rect: diagram.Rect{X: d.left, Y: y, Width: d.size.Width, Height: d.size.Height}})
			c.s.Size.Width = max(c.s.Size.Width, d.left+d.size.Width)
			bottom = max(bottom, y+d.size.Height)
		}
	}
	return bottom
}

// flag is a line through all rows with a text at its top.
type flag struct {
	x    int
	line diagram.Line
	text diagram.Text
}

// flags writes the names of the markers and of the present above the rows, each to the right of its line. A name stands
// lower than the names to its left that reach its line, so that no line runs through a name.
func (c *drawing) flags(ctx context.Context, top int) (flags []flag, bottom int, err error) {
	add := func(id, name string, at int64, stroke diagram.Stroke) {
		lines, size := lettering.WrapToSize(c.m, name, c.name, diagram.MutedText)
		f := flag{x: c.point(at), line: diagram.Line{ID: id, Layer: markerLayer, Stroke: stroke}}
		f.text = diagram.Text{Owner: id, Lines: lines, Role: diagram.MutedText}
		f.text.Rect = diagram.Rect{X: c.inside(f.x+c.flag, size.Width), Width: size.Width, Height: size.Height}
		flags = append(flags, f)
	}
	for _, entries := range c.entries {
		for _, e := range entries {
			if e.Kind == Marker {
				add(e.ID, e.Name, e.Span.Start.UnixMilli(), diagram.Dashed)
			}
		}
	}
	if now := c.d.Now; !now.IsZero() && !now.Before(timeOf(c.from)) && !now.After(timeOf(c.to)) {
		add("", "now", now.UnixMilli(), diagram.Thick)
	}
	slices.SortStableFunc(flags, func(a, b flag) int { return cmp.Compare(a.x, b.x) })
	bottom = top
	for i := range flags {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		r := &flags[i].text.Rect
		r.Y = top
		for _, other := range flags[:i] {
			if o := other.text.Rect; o.X+o.Width+c.gap/2 > min(r.X, flags[i].x) {
				r.Y = max(r.Y, o.Y+o.Height)
			}
		}
		bottom = max(bottom, r.Y+r.Height)
		c.text(flags[i].text.Owner, flags[i].text.Lines, diagram.MutedText, r.X, r.Y)
	}
	if len(flags) > 0 {
		bottom += c.between
	}
	return flags, bottom, nil
}

func (c *drawing) rowsOfSections(ctx context.Context, y int) (bottom int, err error) {
	for i, entries := range c.entries {
		if i > 0 {
			y += c.between
		}
		top := y
		y += c.between
		name := c.sections[i]
		named := c.d.Sections[i].Name != ""
		if named && (c.cells || c.d.Compact) {
			c.text("", name.Lines, name.Role, c.padding, y)
			if !c.d.Compact {
				y += name.Rect.Height + c.rows
			}
		}
		if c.d.Compact {
			below, err := c.shared(ctx, entries, y)
			if err != nil {
				return 0, err
			}
			y = max(below, y+name.Rect.Height+c.rows)
		} else {
			y = c.separateRows(entries, y)
		}
		if named && !c.cells && !c.d.Compact {
			y = max(y, top+c.between+name.Rect.Height+c.rows)
			name.Rect.X = c.padding
			name.Rect.Y = top + (y+c.between-c.rows-top-name.Rect.Height)/2
			c.s.Texts = append(c.s.Texts, name)
		}
		y += c.between - c.rows
		y = max(y, top+c.bar+c.between)
		if !c.cells {
			c.s.Boxes = append(c.s.Boxes, diagram.Box{Layer: frameLayer, Shape: diagram.Container, Rect: diagram.Rect{Y: top, Width: c.right, Height: y - top}})
		}
	}
	return y, nil
}

func (c *drawing) cellRow(e entry, y int) int {
	c.text(e.ID, e.name, diagram.MemberText, c.padding+c.indent, y)
	c.text(e.ID, e.state, diagram.MutedText, c.states, y)
	height := c.m.Measure("x", diagram.MemberText).Height
	b := c.box(e.Task)
	b.Rect.Y = y + (height-b.Rect.Height)/2
	c.s.Boxes = append(c.s.Boxes, b)
	return y + max(e.nameSize.Height, e.stateSize.Height, height) + c.rows
}

func (c *drawing) imageRow(e entry, y int) int {
	b := c.box(e.Task)
	gap := c.gap / 2
	inside := e.Kind == Work && e.nameSize.Width+2*gap <= b.Rect.Width && e.nameSize.Height <= b.Rect.Height
	width := e.stateSize.Width
	if !inside {
		if width > 0 {
			width += gap
		}
		width += e.nameSize.Width
	}
	left, right := c.left-c.inset(), c.right-c.padding
	x := b.Rect.X + b.Rect.Width + gap
	if width > 0 && x+width > right {
		x = b.Rect.X - gap - width
	}
	height := max(c.bar, b.Rect.Height, e.nameSize.Height, e.stateSize.Height)
	if x < left {
		x = max(left, min(b.Rect.X, right-max(e.nameSize.Width, e.stateSize.Width)))
		if !inside {
			c.text(e.ID, e.name, diagram.MemberText, x, y)
			y += e.nameSize.Height
		}
		c.text(e.ID, e.state, diagram.MutedText, x, y)
		y += e.stateSize.Height
		height = max(c.bar, b.Rect.Height)
	} else {
		if !inside {
			c.text(e.ID, e.name, diagram.MemberText, x, y+(height-e.nameSize.Height)/2)
			x += e.nameSize.Width + gap
		}
		c.text(e.ID, e.state, diagram.MutedText, x, y+(height-e.stateSize.Height)/2)
	}
	b.Rect.Y = y + (height-b.Rect.Height)/2
	c.s.Boxes = append(c.s.Boxes, b)
	if inside {
		c.text(e.ID, e.name, diagram.MemberText, b.Rect.X+(b.Rect.Width-e.nameSize.Width)/2, b.Rect.Y+(b.Rect.Height-e.nameSize.Height)/2)
	}
	return y + height + c.rows
}

// box returns the bar or the sign of a task, with a place on the axis only.
func (c *drawing) box(t Task) diagram.Box {
	from, to := t.Span.Start.UnixMilli(), t.Span.End.UnixMilli()
	b := diagram.Box{ID: t.ID, Layer: barLayer, Shape: diagram.Bar, Style: t.style()}
	if t.Kind == Work {
		b.Rect.X, b.Rect.Width = c.stretch(from, to)
		b.Rect.Height = c.bar
		return b
	}
	b.Shape = diagram.Diamond
	if c.cells {
		b.Shape = diagram.StartDot
	}
	b.Rect = diagram.Rect{X: c.point(from+(to-from)/2) - c.milestone/2, Width: c.milestone, Height: c.milestone}
	return b
}

// shared draws tasks above each other only where their bars or names would touch, and returns the place below.
func (c *drawing) shared(ctx context.Context, entries []entry, y int) (int, error) {
	type taken struct{ from, to int }
	type placed struct {
		entry
		box   diagram.Box
		label int
	}
	type row struct {
		taken  []taken
		placed []placed
		name   int // height of the tallest name
	}
	var rows []row
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if e.Kind == Marker {
			continue
		}
		width := e.stateSize.Width
		if width > 0 {
			width += c.gap / 2
		}
		most := max(1, c.chart-width)
		if c.name > 0 {
			most = min(most, c.name)
		}
		e.name, e.nameSize = lettering.WrapToSize(c.m, e.Name, most, diagram.MemberText)
		width += e.nameSize.Width
		p := placed{entry: e, box: c.box(e.Task)}
		p.label = max(c.left, min(p.box.Rect.X, c.left+c.chart-width))
		room := taken{min(p.label, p.box.Rect.X), max(p.label+width+c.gap, p.box.Rect.X+p.box.Rect.Width)}
		i := slices.IndexFunc(rows, func(r row) bool {
			return !slices.ContainsFunc(r.taken, func(t taken) bool { return t.from < room.to && room.from < t.to })
		})
		if i < 0 {
			i = len(rows)
			rows = append(rows, row{})
		}
		r := &rows[i]
		r.taken, r.placed = append(r.taken, room), append(r.placed, p)
		r.name = max(r.name, e.nameSize.Height, e.stateSize.Height)
	}
	height := max(c.bar, c.milestone)
	for _, r := range rows {
		for _, p := range r.placed {
			c.text(p.ID, p.name, diagram.MemberText, p.label, y+r.name-p.nameSize.Height)
			c.text(p.ID, p.state, diagram.MutedText, p.label+p.nameSize.Width+c.gap/2, y+r.name-p.stateSize.Height)
			p.box.Rect.Y = y + r.name + (height-p.box.Rect.Height)/2
			c.s.Boxes = append(c.s.Boxes, p.box)
		}
		y += r.name + height + c.rows
	}
	return y, nil
}

const excludedName = "excluded"

// excluded shades the excluded days behind the rows. A terminal has a row for them, except when two of them would touch
// that do not follow each other. It returns the place below.
func (c *drawing) excluded(top, bottom int) int {
	spans := slices.SortedStableFunc(slices.Values(c.d.Excluded), func(a, b Span) int { return a.Start.Compare(b.Start) })
	var boxes []diagram.Box
	reached, end := int64(0), 0
	for _, s := range spans {
		from, to := max(c.from, s.Start.UnixMilli()), min(c.to, s.End.UnixMilli())
		if from >= to {
			continue
		}
		if !c.cells {
			if x, end := c.x(from), c.x(to); x < end {
				c.s.Areas = append(c.s.Areas, shade(diagram.Rect{X: x, Y: top, Width: end - x, Height: bottom - top}))
			}
			continue
		}
		x, width := c.stretch(from, to)
		if len(boxes) > 0 && from > reached && x <= end {
			return bottom
		}
		reached, end = max(reached, to), max(end, x+width)
		boxes = append(boxes, diagram.Box{Layer: barLayer, Shape: diagram.Bar, Style: diagram.Style{Series: greyColor}, Rect: diagram.Rect{X: x, Y: bottom, Width: width, Height: 1}})
	}
	if len(boxes) == 0 {
		return bottom
	}
	c.s.Boxes = append(c.s.Boxes, boxes...)
	c.text("", []string{excludedName}, diagram.MutedText, 0, bottom)
	return bottom + 1
}

func shade(r diagram.Rect) diagram.Area {
	a := diagram.Area{Layer: gridLayer, Finish: diagram.Wash, Style: diagram.Style{Series: greyColor}, Start: diagram.Point{X: r.X, Y: r.Y}}
	for _, corner := range []diagram.Point{{X: r.X + r.Width, Y: r.Y}, {X: r.X + r.Width, Y: r.Y + r.Height}, {X: r.X, Y: r.Y + r.Height}} {
		a.Edges = append(a.Edges, diagram.AreaEdge{To: corner})
	}
	return a
}

func (c *drawing) separateRows(entries []entry, y int) int {
	for _, e := range entries {
		if e.Kind == Marker {
			continue
		}
		if c.cells {
			y = c.cellRow(e, y)
		} else {
			y = c.imageRow(e, y)
		}
	}
	return y
}
