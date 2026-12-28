package railroad

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
)

// spacing holds distances in units of a medium.
type spacing struct {
	step    int // along the track, before and after a branch
	between int // expressions of a sequence
	clear   int // from a box to the line above or below it
	branch  int // between the expressions of a choice
	line    int // what a line takes across its way
	dot     int
	below   int // from the name of a rule to its track
	apart   int // between rules
}

var (
	imageSpacing = spacing{step: 12, between: 24, clear: 16, branch: 10, dot: 14, below: 8, apart: 28}
	cellSpacing  = spacing{step: 2, between: 2, line: 1, dot: 1, apart: 1}
)

// track is a placed expression. The way enters at its left side, which is the origin of the positions in it, and leaves at
// its right side, lower by exit.
type track struct {
	id    string
	expr  Expression
	items []track
	text  string
	count string // on the line that leads back

	width, up, down, exit int
	lines                 []string
	size                  diagram.Size // of the lines, or of the count
	at                    []diagram.Point
	turns                 map[int]int // heights of the lines that lead to a further row, by the index of its first item
}

// end is where the way leaves an item.
func (t *track) end(item, line int) diagram.Point {
	p, i := t.at[item], &t.items[item]
	return diagram.Point{X: p.X + i.width - line, Y: p.Y + i.exit}
}

type arranger struct {
	m diagram.Medium
	spacing
	elements int
	scene    diagram.Scene
}

func (a *arranger) rule(index int, r Rule) error {
	id := strconv.Itoa(index)
	if strings.TrimSpace(r.Name) == "" {
		return &diagram.InvalidError{ID: id, Reason: "a rule has no name"}
	}
	a.elements++
	t, err := a.track(id+"/0", r.Expr, 1)
	if err != nil {
		return err
	}
	if a.m.MaxWidth > 0 {
		width := a.m.MaxWidth - 2*(a.dot+a.step)
		if narrow := a.narrowed(t, width); narrow.width <= width {
			t = narrow
		}
	}
	s := &a.scene
	if index > 0 {
		s.Size.Height += a.apart
	}
	name, size := lettering.WrapToSize(a.m, r.Name, a.m.MaxWidth, diagram.NameText)
	s.Texts = append(s.Texts, diagram.Text{
		Owner: id, Lines: name, Role: diagram.NameText,
		Rect: diagram.Rect{Y: s.Size.Height, Width: size.Width, Height: size.Height},
	})
	start := diagram.Point{X: a.dot + a.step, Y: s.Size.Height + size.Height + a.below + max(t.up, a.dot/2)}
	exit := diagram.Point{X: start.X + t.width, Y: start.Y + t.exit}
	dot := func(id string, shape diagram.Shape, x, y int) {
		s.Boxes = append(s.Boxes, diagram.Box{ID: id, Shape: shape, Rect: diagram.Rect{X: x, Y: y - a.dot/2, Width: a.dot, Height: a.dot}})
	}
	dot(id, diagram.StartDot, 0, start.Y)
	dot(id+"/end", diagram.EndDot, exit.X+a.step, exit.Y)
	a.way("", start, diagram.Point{X: -a.step - a.line}, diagram.Point{})
	a.draw(&t, start)
	a.way("", exit, diagram.Point{X: -a.line}, diagram.Point{X: a.step})
	s.Size.Width = max(s.Size.Width, size.Width, exit.X+a.step+a.dot)
	s.Size.Height = max(start.Y+t.down, exit.Y+a.dot-a.dot/2)
	return nil
}

// track places a valid expression at its natural size.
func (a *arranger) track(id string, e Expression, level int) (track, error) {
	if err := limit.Check(diagram.Levels, level, MaxLevels); err != nil {
		return track{}, err
	}
	a.elements++
	if err := limit.Elements(a.elements); err != nil {
		return track{}, err
	}
	invalid := func(reason string) (track, error) { return track{}, &diagram.InvalidError{ID: id, Reason: reason} }
	t := track{id: id, expr: e}
	var inner []Expression
	switch e := e.(type) {
	case Terminal:
		t.text = a.terminal(e.Text)
	case Nonterminal:
		if t.text = e.Name; strings.TrimSpace(e.Name) == "" {
			return invalid("a reference has no name")
		}
	case Special:
		if strings.TrimSpace(e.Text) == "" {
			return invalid("a special expression has no text")
		}
		if t.text = e.Text; a.m.Sign != nil {
			t.text = strings.TrimSpace(a.m.Sign(diagram.Hexagon) + " " + e.Text)
		}
	case Sequence:
		inner = e
	case Choice:
		inner = e
	case Repeat:
		if e.Min < 0 || e.Max < 0 || e.Max > 0 && e.Max < e.Min {
			return invalid(fmt.Sprintf("an expression cannot repeat from %d to %d times", e.Min, e.Max))
		}
		t.count, inner = count(e), []Expression{e.Expr}
	default:
		return invalid("an expression is missing, or is a pointer")
	}
	if len(inner) == 0 && t.text == "" {
		return invalid("a sequence or a choice is empty")
	}
	for i, item := range inner {
		placed, err := a.track(id+"/"+strconv.Itoa(i), item, level+1)
		if err != nil {
			return track{}, err
		}
		t.items = append(t.items, placed)
	}
	a.place(&t, math.MaxInt)
	return t, nil
}

// terminal returns what a terminal shows. Cells cannot show its shape well, so they have the quotes of a grammar. An image
// has them where the text would be hard to see or would look like a quoted one.
func (a *arranger) terminal(text string) string {
	quoted := len(text) > 1 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`)
	if lettering.InCells(a.m) || quoted || text == "" || strings.TrimSpace(text) != text || strings.ContainsFunc(text, unicode.IsControl) {
		return strconv.Quote(text)
	}
	return text
}

// count returns how often an expression repeats, where the lines beside it do not say so.
func count(r Repeat) string {
	switch {
	case r.Max == 1, r.Max == 0 && r.Min <= 1:
		return ""
	case r.Max == 0:
		return fmt.Sprintf("at least %d", r.Min)
	case r.Min == 0:
		return fmt.Sprintf("at most %d", r.Max)
	case r.Min == r.Max:
		return fmt.Sprintf("%d times", r.Min)
	}
	return fmt.Sprintf("%d to %d", r.Min, r.Max)
}

// narrowed returns a track that takes at most a width, or else as little as it can.
func (a *arranger) narrowed(t track, width int) track {
	if t.width <= width {
		return t
	}
	inner := width - 4*a.step
	if _, sequence := t.expr.(Sequence); sequence {
		inner = width - 2*a.step
	}
	t.items = slices.Clone(t.items)
	for i, item := range t.items {
		t.items[i] = a.narrowed(item, inner)
	}
	a.place(&t, width)
	return t
}

// place gives a track its size and its items their positions.
func (a *arranger) place(t *track, width int) {
	t.at = make([]diagram.Point, len(t.items))
	switch e := t.expr.(type) {
	case Sequence:
		a.placeSequence(t, width)
	case Choice:
		a.placeChoice(t)
	case Repeat:
		a.placeRepeat(t, e)
	default:
		limit := max(1, width-2*a.m.Padding.Width)
		if _, exact := e.(Terminal); exact && strings.Contains(t.text, "  ") {
			limit = 0 // a break would lose the spaces
		}
		t.lines, t.size = lettering.WrapToSize(a.m, t.text, limit, diagram.LabelText)
		height := t.size.Height + 2*a.m.Padding.Height
		t.width = t.size.Width + 2*a.m.Padding.Width
		t.up, t.down = height/2, height-height/2
	}
}

// placeSequence puts the items in one row, or in several with room at both sides for the lines that lead from one row to
// the next.
func (a *arranger) placeSequence(t *track, width int) {
	whole := -a.between
	for _, item := range t.items {
		whole += a.between + item.width
	}
	t.width, t.up, t.down, t.exit, t.turns = whole, 0, 0, 0, map[int]int{}
	side := 0
	if whole > width {
		side = a.step
		t.width = 0
	}
	for first := 0; first < len(t.items); {
		row, after := track{}, first
		for x := side; after < len(t.items); after++ {
			item := &t.items[after]
			if side > 0 && after > first && x+item.width+side > width {
				break
			}
			t.at[after] = diagram.Point{X: x, Y: row.exit}
			row.up, row.down = max(row.up, item.up-row.exit), max(row.down, row.exit+item.down)
			row.exit += item.exit
			row.width = x + item.width + side
			x += item.width + a.between
		}
		y := 0
		if first > 0 {
			t.turns[first] = t.down + a.clear
			y = t.turns[first] + a.line + a.clear + row.up
		} else {
			t.up = row.up
		}
		for i := first; i < after; i++ {
			t.at[i].Y += y
		}
		t.width, t.down, t.exit = max(t.width, row.width), y+row.down, y+row.exit
		first = after
	}
}

func (a *arranger) placeChoice(t *track) {
	t.width, t.up, t.down, t.exit = 0, t.items[0].up, 0, t.items[0].exit
	for i, item := range t.items {
		t.at[i].X = 2 * a.step
		if i > 0 {
			t.at[i].Y = t.down + a.branch + item.up
		}
		t.down = t.at[i].Y + item.down
		t.width = max(t.width, item.width+4*a.step)
	}
}

func (a *arranger) placeRepeat(t *track, r Repeat) {
	item := &t.items[0]
	t.width, t.up, t.down, t.exit = item.width, item.up, item.down, item.exit
	if r.Min > 0 && r.Max == 1 {
		return
	}
	t.at[0].X = 2 * a.step
	if t.count != "" {
		t.size = a.m.Measure(t.count, diagram.EdgeText)
	}
	t.width = max(t.width, t.size.Width) + 4*a.step
	if r.Min == 0 {
		t.up += a.clear + a.line
	}
	if r.Max != 1 {
		t.down += max(a.clear, t.size.Height/2) + max(a.line, t.size.Height-t.size.Height/2)
		if a.line == 0 && t.count == "" {
			t.down += a.step / 2
		}
	}
}

// way adds a line through points that are relative to an origin.
func (a *arranger) way(id string, origin diagram.Point, points ...diagram.Point) {
	for i := range points {
		points[i].X += origin.X
		points[i].Y += origin.Y
	}
	a.scene.Lines = append(a.scene.Lines, diagram.Line{ID: id, Points: points})
}

func (a *arranger) draw(t *track, at diagram.Point) {
	last := t.width - a.line
	switch e := t.expr.(type) {
	case Sequence:
		a.drawSequence(t, at, last)
	case Choice:
		for i, p := range t.at {
			end := t.end(i, a.line)
			if i == 0 {
				a.way("", at, diagram.Point{}, p)
				a.way("", at, end, diagram.Point{X: last, Y: end.Y})
				continue
			}
			left, right := a.step, last-a.step
			a.way("", at, diagram.Point{}, diagram.Point{X: left}, diagram.Point{X: left, Y: p.Y}, p)
			a.way("", at, end, diagram.Point{X: right, Y: end.Y}, diagram.Point{X: right, Y: t.exit}, diagram.Point{X: last, Y: t.exit})
		}
	case Repeat:
		a.drawRepeat(t, e, at, last)
	default:
		shape := diagram.Stadium
		switch e.(type) {
		case Nonterminal:
			shape = diagram.Rectangle
		case Special:
			shape = diagram.Hexagon
		}
		r := diagram.Rect{X: at.X, Y: at.Y - t.up, Width: t.width, Height: t.up + t.down}
		lettering.AddBox(&a.scene, diagram.Box{ID: t.id, Shape: shape, Rect: r}, t.lines, t.size, diagram.LabelText)
	}
	for i := range t.items {
		a.draw(&t.items[i], diagram.Point{X: at.X + t.at[i].X, Y: at.Y + t.at[i].Y})
	}
}

func (a *arranger) drawSequence(t *track, at diagram.Point, last int) {
	if t.at[0].X > 0 {
		a.way("", at, diagram.Point{}, t.at[0])
	}
	for i, p := range t.at {
		if i == 0 {
			continue
		}
		end := t.end(i-1, a.line)
		if turn, further := t.turns[i]; further {
			a.way("", at, end, diagram.Point{X: last, Y: end.Y}, diagram.Point{X: last, Y: turn}, diagram.Point{Y: turn}, diagram.Point{Y: p.Y}, p)
			continue
		}
		a.way("", at, end, p)
	}
	if end := t.end(len(t.items)-1, a.line); end.X < last {
		a.way("", at, end, diagram.Point{X: last, Y: end.Y})
	}
}

func (a *arranger) drawRepeat(t *track, r Repeat, at diagram.Point, last int) {
	if t.at[0].X == 0 {
		return
	}
	item, end := t.at[0], t.end(0, a.line)
	left, right := a.step, last-a.step
	a.way("", at, diagram.Point{}, item)
	a.way("", at, end, diagram.Point{X: last, Y: end.Y})
	if r.Min == 0 {
		above := -t.up
		a.way("", at, diagram.Point{}, diagram.Point{X: left}, diagram.Point{X: left, Y: above}, diagram.Point{X: right, Y: above},
			diagram.Point{X: right, Y: end.Y}, diagram.Point{X: last, Y: end.Y})
	}
	if r.Max == 1 {
		return
	}
	below := t.items[0].down + max(a.clear, t.size.Height/2)
	if a.line == 0 && r.Min == 0 {
		left += a.step / 2
		right -= a.step / 2
	}
	a.way(t.id, at, end, diagram.Point{X: right, Y: end.Y}, diagram.Point{X: right, Y: below}, diagram.Point{X: left, Y: below}, diagram.Point{X: left}, item)
	if a.line == 0 && t.count == "" && right-left >= 2*a.step {
		mid := (left + right) / 2
		a.scene.Lines = append(a.scene.Lines, diagram.Line{Head: diagram.ArrowMarker, Points: []diagram.Point{
			{X: at.X + mid + a.step/2, Y: at.Y + below}, {X: at.X + mid - a.step/2, Y: at.Y + below},
		}})
	}
	if t.count != "" {
		a.scene.Texts = append(a.scene.Texts, diagram.Text{
			Owner: t.id, Lines: []string{t.count}, Role: diagram.EdgeText,
			Rect: diagram.Rect{X: at.X + (t.width-t.size.Width)/2, Y: at.Y + below - t.size.Height/2, Width: t.size.Width, Height: t.size.Height},
		})
	}
}
