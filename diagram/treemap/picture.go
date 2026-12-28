package treemap

import (
	"context"
	"math"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	border  = 2  // between a tile and what is around it
	inset   = 8  // between the edge of a tile and its text
	least   = 16 // width and height that the children of a section need
	keyTop  = 12 // above the key
	keyGap  = 32 // between its columns
	keyName = 280

	transparency = 60 // of a tile without a fill of its own, as a percentage
)

// areas are the sizes of the whole treemap to choose from.
var areas = []diagram.Size{{Width: 960, Height: 600}, {Width: 1360, Height: 850}, {Width: 1920, Height: 1200}}

// picture takes the smallest area of those with the fewest texts in the key.
func (d Diagram) picture(ctx context.Context, m diagram.Medium, nodes []*node) (diagram.Scene, error) {
	var best canvas
	for i, area := range areas {
		c := canvas{Diagram: d, m: m, scene: diagram.Scene{Size: area}}
		if err := c.place(ctx, nodes, diagram.Rect{Width: area.Width, Height: area.Height}, inside{}); err != nil {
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
	Diagram
	m      diagram.Medium
	scene  diagram.Scene
	key    []entry
	number int // the last one that stands on a tile
}

// entry is a row of the key.
type entry struct {
	*node
	name   string // with the names of the sections around it when there is no number
	number string // empty for what has no tile, or one without room for a number
	indent int
}

// inside says what is below a tile.
type inside struct {
	section string
	path    string // names of the sections, each with a slash after it
	filled  bool   // with a colour of its own
}

func (c *canvas) place(ctx context.Context, nodes []*node, area diagram.Rect, in inside) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, tile := range divide(nodes, area) {
		n := nodes[i]
		tile = diagram.Rect{X: tile.X + border, Y: tile.Y + border, Width: tile.Width - 2*border, Height: tile.Height - 2*border}
		switch {
		case tile.Width < 1 || tile.Height < 1:
			c.list(n, "", in)
		case len(n.children) == 0:
			c.leaf(n, tile, in)
		default:
			if err := c.section(ctx, n, tile, in); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *canvas) leaf(n *node, tile diagram.Rect, in inside) {
	c.tile(n, tile, in)
	room := diagram.Size{Width: tile.Width - 2*inset, Height: tile.Height - inset}
	value := c.written(n)
	for _, roles := range [][2]diagram.TextRole{{diagram.TitleText, diagram.NameText}, {diagram.NameText, diagram.LabelText}, {diagram.LabelText, diagram.MutedText}} {
		name, size := lettering.WrapToSize(c.m, n.label, max(1, room.Width), roles[0])
		var below diagram.Size
		if value != "" {
			below = c.m.Measure(value, roles[1])
		}
		if max(size.Width, below.Width) > room.Width || size.Height+below.Height > room.Height {
			continue
		}
		y := tile.Y + (tile.Height-size.Height-below.Height)/2
		c.text(n, name, roles[0], diagram.Rect{X: tile.X + (tile.Width-size.Width)/2, Y: y, Width: size.Width, Height: size.Height})
		if value != "" {
			c.text(n, []string{value}, roles[1], diagram.Rect{X: tile.X + (tile.Width-below.Width)/2, Y: y + size.Height, Width: below.Width, Height: below.Height})
		}
		return
	}
	c.list(n, c.mark(n, tile), in)
}

// section draws a header with the children below it. Without room for them the tile stands for all of them.
func (c *canvas) section(ctx context.Context, n *node, tile diagram.Rect, in inside) error {
	value := c.written(n)
	var sum diagram.Size
	if value != "" {
		sum = c.m.Measure(value, diagram.LabelText)
		sum.Width += inset
	}
	room := tile.Width - 2*inset - sum.Width
	name, size := lettering.WrapToSize(c.m, n.label, max(1, room), diagram.NameText)
	short := size.Width > room || size.Height > tile.Height/2
	if short {
		name = []string{strconv.Itoa(c.number + 1)}
		value, size = "", lettering.Measure(c.m, name, diagram.NameText)
	}
	header := max(size.Height, sum.Height) + inset
	below := diagram.Rect{X: tile.X + inset - border, Y: tile.Y + header, Width: tile.Width - 2*(inset-border), Height: tile.Height - header - inset + border}
	if below.Width < least || below.Height < least {
		c.tile(n, tile, in)
		c.list(n, c.mark(n, tile), in)
		return nil
	}
	c.scene.Boxes = append(c.scene.Boxes, diagram.Box{ID: n.id, Parent: in.section, Shape: diagram.Container, Rect: tile, Style: n.style})
	if short {
		c.number++
		c.key = append(c.key, entry{node: n, name: n.label, number: name[0]})
	}
	for i, line := range name {
		one := c.m.Measure(line, diagram.NameText)
		c.text(n, []string{line}, diagram.NameText, diagram.Rect{X: tile.X + inset, Y: tile.Y + inset/2 + i*one.Height, Width: one.Width, Height: one.Height})
	}
	if value != "" {
		c.text(n, []string{value}, diagram.LabelText, diagram.Rect{
			X: tile.X + tile.Width - sum.Width, Y: tile.Y + inset/2, Width: sum.Width - inset, Height: sum.Height,
		})
	}
	return c.place(ctx, n.children, below, inside{section: n.id, path: in.path + n.label + " / ", filled: in.filled || n.style.Fill != (diagram.Color{})})
}

func (c *canvas) tile(n *node, r diagram.Rect, in inside) {
	b := diagram.Box{ID: n.id, Parent: in.section, Rect: r, Style: n.style}
	if n.style.Fill == (diagram.Color{}) {
		b.Transparency = transparency
		if in.filled {
			c.scene.Boxes = append(c.scene.Boxes, diagram.Box{Parent: in.section, Shape: diagram.Container, Rect: r})
		}
	}
	c.scene.Boxes = append(c.scene.Boxes, b)
}

func (c *canvas) text(n *node, lines []string, role diagram.TextRole, r diagram.Rect) {
	c.scene.Texts = append(c.scene.Texts, diagram.Text{Owner: n.id, Lines: lines, Role: role, Rect: r, Style: n.style})
}

// mark puts the next number on a tile and returns it, or nothing when it has no room.
func (c *canvas) mark(n *node, tile diagram.Rect) string {
	number := strconv.Itoa(c.number + 1)
	size := c.m.Measure(number, diagram.LabelText)
	if size.Width+2*border > tile.Width || size.Height > tile.Height {
		return ""
	}
	c.number++
	c.text(n, []string{number}, diagram.LabelText, diagram.Rect{
		X: tile.X + (tile.Width-size.Width)/2, Y: tile.Y + (tile.Height-size.Height)/2, Width: size.Width, Height: size.Height,
	})
	return number
}

// list puts a node and everything in it into the key.
func (c *canvas) list(n *node, number string, in inside) {
	name := n.label
	if number == "" {
		name = in.path + name
	}
	c.key = append(c.key, entry{node: n, name: name, number: number})
	c.listInside(n, 1)
}

func (c *canvas) listInside(n *node, level int) {
	for _, child := range n.children {
		c.key = append(c.key, entry{node: child, name: child.label, indent: level * 2 * inset})
		c.listInside(child, level+1)
	}
}

// addKey writes the key in columns below the tiles. An entry has a number, a name and a value.
func (c *canvas) addKey() {
	if len(c.key) == 0 {
		return
	}
	type cell struct {
		name  []string
		size  diagram.Size
		value string
	}
	cells := make([]cell, len(c.key))
	var numbers, names, values, tall int
	for i, e := range c.key {
		lines, size := lettering.WrapToSize(c.m, e.name, keyName, diagram.MemberText)
		cells[i] = cell{lines, size, c.written(e.node)}
		if e.number != "" {
			numbers = max(numbers, c.m.Measure(e.number, diagram.MemberText).Width+inset)
		}
		names = max(names, e.indent+size.Width)
		if cells[i].value != "" {
			values = max(values, inset+c.m.Measure(cells[i].value, diagram.MutedText).Width)
		}
		tall += size.Height
	}
	width := numbers + names + values
	columns := max(1, (c.scene.Size.Width+keyGap)/(width+keyGap))
	high := int(math.Ceil(float64(tall) / float64(columns)))
	top := c.scene.Size.Height + keyTop
	x, y := 0, top
	for i, e := range c.key {
		if y-top >= high {
			x, y = x+width+keyGap, top
		}
		line := c.m.Measure(e.name, diagram.MemberText).Height
		write := func(lines []string, role diagram.TextRole, x, width, height int) {
			c.scene.Texts = append(c.scene.Texts, diagram.Text{Owner: e.id, Lines: lines, Role: role, Rect: diagram.Rect{X: x, Y: y, Width: width, Height: height}})
		}
		if e.number != "" {
			write([]string{e.number}, diagram.MemberText, x, numbers-inset, line)
		}
		write(cells[i].name, diagram.MemberText, x+numbers+e.indent, cells[i].size.Width, cells[i].size.Height)
		if value := cells[i].value; value != "" {
			size := c.m.Measure(value, diagram.MutedText)
			write([]string{value}, diagram.MutedText, x+width-size.Width, size.Width, size.Height)
		}
		y += cells[i].size.Height
		c.scene.Size.Width = max(c.scene.Size.Width, x+width)
		c.scene.Size.Height = max(c.scene.Size.Height, y)
	}
}
