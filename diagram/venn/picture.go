package venn

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	margin  = 6  // between a text and the edge of its region
	below   = 4  // between a label and its items
	keyTop  = 16 // above the key
	keyGap  = 8  // around the number of an entry
	keyRow  = 6  // between two entries
	keyLine = 320
	wraps   = 6 // widths to try for the text of a region

	transparency = 60 // of the fill of a circle, as a percentage
)

// The layers.
const (
	circleLayer = iota
	regionLayer
	textLayer
)

// radii are the sizes of the largest circle to choose from.
var radii = []float64{150, 210, 280}

// picture takes the smallest circles of those with the fewest texts in the key.
func (d Diagram) picture(ctx context.Context, m diagram.Medium, regions []region) (diagram.Scene, error) {
	var best canvas
	for i, radius := range radii {
		c := canvas{m: m, regions: regions, circles: circles(regions, len(d.Sets), radius)}
		if err := c.draw(ctx); err != nil {
			return diagram.Scene{}, err
		}
		if i == 0 || len(c.key) < len(best.key) {
			best = c
		}
		if len(best.key) == 0 {
			break
		}
	}
	best.addKey()
	return best.scene, nil
}

type canvas struct {
	m       diagram.Medium
	regions []region
	circles []circle
	scene   diagram.Scene
	key     []entry
	number  int       // the last one that stands in a region
	lent    []members // the overlaps that have the text of a set
}

// entry is a row of the key.
type entry struct {
	region
	number string // empty for a region without room for it
}

func (c *canvas) draw(ctx context.Context) error {
	for i, o := range c.circles {
		r := c.regions[i]
		c.scene.Boxes = append(c.scene.Boxes, diagram.Box{
			ID: r.id, Layer: circleLayer, Shape: diagram.Circle, Transparency: transparency, Style: r.style,
			Rect: diagram.Rect{X: int(o.x - o.r), Y: int(o.y - o.r), Width: int(2 * o.r), Height: int(2 * o.r)},
		})
		c.scene.Size.Width = max(c.scene.Size.Width, int(o.x+o.r))
		c.scene.Size.Height = max(c.scene.Size.Height, int(o.y+o.r))
	}
	c.addDefects()
	for i, r := range c.regions {
		if err := ctx.Err(); err != nil {
			return err
		}
		fill := diagram.Style{}
		if i >= len(c.circles) {
			fill = c.fill(i)
		}
		if fill.Fill != (diagram.Color{}) {
			if area, found := shape(c.circles, r.in); found {
				area.ID, area.Layer, area.Style = r.id, regionLayer, fill
				c.scene.Areas = append(c.scene.Areas, area)
			}
		}
		c.write(r, fill)
	}
	return nil
}

// fill returns the style of an overlap. One without a fill is part of the last overlap that has one and holds it.
func (c *canvas) fill(i int) diagram.Style {
	r := c.regions[i]
	for _, o := range slices.Backward(c.regions[len(c.circles) : i+1]) {
		if o.in&r.in == o.in && o.style.Fill != (diagram.Color{}) {
			style := r.style
			style.Fill, style.Stroke = o.style.Fill, cmp.Or(r.style.Stroke, o.style.Stroke)
			return style
		}
	}
	return diagram.Style{}
}

// addDefects reports sets that overlap although they have nothing in common, and overlaps that have no place.
func (c *canvas) addDefects() {
	overlaps := c.regions[len(c.circles):]
	report := func(kind diagram.DefectKind, a, b string) {
		c.scene.Defects = append(c.scene.Defects, diagram.Defect{Kind: kind, IDs: []string{a, b}})
	}
	for a, x := range c.circles {
		for b := a + 1; b < len(c.circles); b++ {
			y, both := c.circles[b], members(1<<a|1<<b)
			if math.Hypot(x.x-y.x, x.y-y.y) < x.r+y.r-1 && !slices.ContainsFunc(overlaps, func(r region) bool { return r.in&both == both }) {
				report(diagram.BoxesOverlap, c.regions[a].id, c.regions[b].id)
			}
		}
	}
	for _, r := range overlaps {
		if _, found := shape(c.circles, r.in); !found {
			last := len(c.circles) - 1
			for !r.in.has(last) {
				last--
			}
			var others []string
			for _, s := range c.regions[:last] {
				if s.in&r.in != 0 {
					others = append(others, s.id)
				}
			}
			report(diagram.BoxesApart, strings.Join(others, ","), c.regions[last].id)
		}
	}
}

// block is a label with items below it, one row for each line.
type block struct {
	rows []diagram.Text // from the top left corner of the block
	size diagram.Size
}

func (c *canvas) block(r region, limit int) block {
	var b block
	add := func(text string, role diagram.TextRole, style diagram.Style) {
		for _, line := range lettering.Wrap(text, limit, func(s string) int { return c.m.Measure(s, role).Width }) {
			size := c.m.Measure(line, role)
			b.rows = append(b.rows, diagram.Text{
				Owner: r.id, Lines: []string{line}, Role: role, Style: style,
				Rect: diagram.Rect{Y: b.size.Height, Width: size.Width, Height: size.Height},
			})
			b.size = diagram.Size{Width: max(b.size.Width, size.Width), Height: b.size.Height + size.Height}
		}
	}
	if r.label != "" {
		role := diagram.LabelText
		if r.style.Series > 0 {
			role = diagram.NameText
		}
		add(r.label, role, r.style)
		if len(r.items) > 0 {
			b.size.Height += below
		}
	}
	for _, item := range r.items {
		add(item.Label, diagram.MemberText, diagram.Style{Text: item.Color})
	}
	for i := range b.rows {
		b.rows[i].Rect.X = (b.size.Width - b.rows[i].Rect.Width) / 2
	}
	return b
}

// write puts the text of a region into it. A set that is completely inside others has its text in an overlap that has
// none. Without room for the text a number stands in the region.
func (c *canvas) write(r region, fill diagram.Style) {
	if r.label == "" && len(r.items) == 0 || c.fit(r, fill) {
		return
	}
	number := strconv.Itoa(c.number + 1)
	if c.put(r, c.block(region{id: r.id, label: number, style: r.style}, 0), fill, 0) {
		c.number++
		c.key = append(c.key, entry{r, number})
		return
	}
	for i, o := range c.regions {
		if r.style.Series == 0 || i < len(c.circles) || o.in&r.in == 0 || o.label != "" || len(o.items) > 0 || slices.Contains(c.lent, o.in) {
			continue
		}
		inside := r
		inside.id, inside.in = o.id, o.in
		if c.fit(inside, c.fill(i)) {
			c.lent = append(c.lent, o.in)
			return
		}
	}
	c.key = append(c.key, entry{r, ""})
}

// fit reports whether the text of a region has room in it, and places it when it has.
func (c *canvas) fit(r region, fill diagram.Style) bool {
	texts := []string{r.label}
	for _, item := range r.items {
		texts = append(texts, item.Label)
	}
	widths := append([]int{0}, lettering.Limits(texts, func(s string) int { return c.m.Measure(s, diagram.NameText).Width })...)
	last := -1
	for i := range wraps {
		at := i * (len(widths) - 1) / (wraps - 1)
		if at != last && c.put(r, c.block(r, widths[at]), fill, margin) {
			return true
		}
		last = at
	}
	return false
}

// put reports whether a block has room in its region, and places it when it has.
func (c *canvas) put(r region, b block, fill diagram.Style, around float64) bool {
	x, y, room := spot(c.circles, r.in, float64(b.size.Width), float64(b.size.Height))
	if room < around {
		return false
	}
	corner := point(x-float64(b.size.Width)/2, y-float64(b.size.Height)/2)
	if fill.Fill != (diagram.Color{}) {
		c.scene.Boxes = append(c.scene.Boxes, diagram.Box{
			ID: r.id, Layer: textLayer, Shape: diagram.PlainText, Style: diagram.Style{Fill: fill.Fill},
			Rect: diagram.Rect{X: corner.X, Y: corner.Y, Width: b.size.Width, Height: b.size.Height},
		})
	}
	c.add(b, corner.X, corner.Y)
	return true
}

func (c *canvas) add(b block, x, y int) {
	for _, text := range b.rows {
		text.Rect.X += x
		text.Rect.Y += y
		c.scene.Texts = append(c.scene.Texts, text)
	}
}

// addKey lists the regions without room for their text, with the names of their sets.
func (c *canvas) addKey() {
	if len(c.key) == 0 {
		return
	}
	width := max(keyLine, c.scene.Size.Width)
	numbers := c.m.Measure(strconv.Itoa(c.number), diagram.NameText).Width
	y := c.scene.Size.Height + keyTop
	for _, e := range c.key {
		x := numbers + keyGap
		row := e.region
		row.id, row.style = "", diagram.Style{}
		if row.label = e.names; e.label != "" && e.label != e.names {
			row.label += ": " + e.label
		}
		row.items = slices.Clone(e.items)
		for i := range row.items {
			row.items[i].Color = diagram.Color{}
		}
		b := c.block(row, width-x)
		for i := range b.rows {
			b.rows[i].Rect.X = 0
		}
		height := b.rows[0].Rect.Height
		if e.number != "" {
			size := c.m.Measure(e.number, diagram.NameText)
			c.scene.Texts = append(c.scene.Texts, diagram.Text{
				Lines: []string{e.number}, Role: diagram.NameText,
				Rect: diagram.Rect{X: numbers - size.Width, Y: y, Width: size.Width, Height: size.Height},
			})
		} else if e.style.Series > 0 {
			c.scene.Boxes = append(c.scene.Boxes, diagram.Box{
				Shape: diagram.Circle, Transparency: transparency, Style: e.style,
				Rect: diagram.Rect{X: 0, Y: y + (height-numbers)/2, Width: numbers, Height: numbers},
			})
		}
		c.add(b, x, y)
		c.scene.Size.Width = max(c.scene.Size.Width, x+b.size.Width)
		y += b.size.Height + keyRow
	}
	c.scene.Size.Height = y - keyRow
}
