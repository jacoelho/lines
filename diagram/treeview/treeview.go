// Package treeview describes trees of files and directories.
package treeview

import (
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a tree with one row for each node, or several trees below each other. Only a highlighted node has a box, and
// only in an image. Its ID is node-3 for the node in the third row.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Roots      []Node
}

// Node is a file, a directory or anything else that has a name and a place in a tree.
type Node struct {
	Name        string // empty only for a directory, which is then a slash alone
	Directory   bool   // draws a slash after the name
	Emphasis    Emphasis
	Description string // stands beside the name
	Children    []Node
}

// Emphasis says whether a node stands out.
type Emphasis int

// The emphases.
const (
	Plain Emphasis = iota
	Highlighted
)

// Arrange places the tree for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	p := page{medium: m, spaces: spacesIn(m)}
	if err := p.addTrees(ctx, d.Roots); err != nil {
		return diagram.Scene{}, err
	}
	p.scene.Accessible = d.Accessible
	lettering.AddTitle(&p.scene, d.Title, m)
	return p.scene, nil
}

// spaces are the distances between the parts of a tree.
type spaces struct {
	indent int          // from the name of a parent to those of its children
	guide  int          // from a name to the guide that leads down from it
	reach  int          // from the end of a guide to the name that it leads to
	edge   diagram.Size // from a highlighted text to the border around it
	rows   int
}

func spacesIn(m diagram.Medium) spaces {
	if lettering.InCells(m) {
		return spaces{indent: 4, reach: 2}
	}
	unit := max(1, m.Gap.Width/12)
	return spaces{indent: 12 * unit, guide: 3 * unit, reach: 3 * unit, edge: diagram.Size{Width: 2 * unit, Height: unit}, rows: unit}
}

// level is a list of siblings, of which some have their rows.
type level struct {
	nodes  []Node
	parent diagram.Point // where the guides of the siblings start
	x      int
	guided bool
}

// page collects the rows of the trees.
type page struct {
	medium diagram.Medium
	spaces
	scene  diagram.Scene
	placed int
}

// addTrees gives every node its row, a parent before its children.
func (p *page) addTrees(ctx context.Context, roots []Node) error {
	open := []level{{nodes: roots, x: p.edge.Width}}
	for len(open) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		l := &open[len(open)-1]
		if len(l.nodes) == 0 {
			open = open[:len(open)-1]
			continue
		}
		n := l.nodes[0]
		l.nodes = l.nodes[1:]
		p.placed++
		if err := limit.Elements(p.placed); err != nil {
			return err
		}
		if err := n.check(p.id()); err != nil {
			return err
		}
		first, last := p.addRow(n, l.x)
		if l.guided {
			p.addGuide(l.parent, diagram.Point{X: l.x - p.reach, Y: first}, len(l.nodes) == 0)
		}
		open = append(open, level{nodes: n.Children, parent: diagram.Point{X: l.x + p.guide, Y: last}, x: l.x + p.indent, guided: true})
	}
	return nil
}

func (p *page) id() string { return "node-" + strconv.Itoa(p.placed) }

func (n Node) check(id string) error {
	if n.Name != "" {
		id = n.Name
	} else if !n.Directory {
		return &diagram.InvalidError{ID: id, Reason: "a node that is no directory has a name"}
	}
	return validate.Known(n.Emphasis, id, Plain, Highlighted)
}

// addGuide joins a parent and a child. The guide of the last child leads down from the parent, and those of the others
// start on it.
func (p *page) addGuide(from, to diagram.Point, last bool) {
	corner := diagram.Point{X: from.X, Y: to.Y}
	points := []diagram.Point{corner, to}
	if last {
		points = []diagram.Point{from, corner, to}
	}
	p.scene.Lines = append(p.scene.Lines, diagram.Line{Role: diagram.GuideLine, Points: points})
}

// addRow writes a node below the rows before it. It returns the middle of the first line of the name, and the place
// below the last one from which guides can lead down.
func (p *page) addRow(n Node, x int) (middle, below int) {
	name, role := n.Name, diagram.MemberText
	if n.Directory {
		name, role = name+"/", diagram.NameText
	}
	cells := lettering.InCells(p.medium)
	if cells && n.Emphasis == Highlighted {
		name = "* " + name
	}
	s := &p.scene
	top := s.Size.Height
	if p.placed > 1 {
		top += p.rows
	}
	row := diagram.Rect{X: x, Y: top + p.edge.Height}
	owner := ""
	if !cells && n.Emphasis == Highlighted {
		owner = p.id()
	}
	lines, size := lettering.WrapToSize(p.medium, name, p.room(x), role)
	p.write(owner, lines, role, diagram.Point{X: x, Y: row.Y})
	row.Width, row.Height = size.Width, size.Height
	line := p.medium.Measure(lines[0], role).Height
	if n.Description != "" {
		at := p.besideOrBelow(n.Description, row, line)
		about, size := lettering.WrapToSize(p.medium, n.Description, p.room(at.X), diagram.MutedText)
		p.write(owner, about, diagram.MutedText, at)
		row.Width = max(row.Width, at.X+size.Width-x)
		row.Height = max(row.Height, at.Y+size.Height-row.Y)
	}
	whole := diagram.Rect{X: x - p.edge.Width, Y: top, Width: row.Width + 2*p.edge.Width, Height: row.Height + 2*p.edge.Height}
	if owner != "" {
		s.Boxes = append(s.Boxes, diagram.Box{ID: owner, Rect: whole, Shape: diagram.Note})
	}
	s.Size = diagram.Size{Width: max(s.Size.Width, whole.X+whole.Width), Height: whole.Y + whole.Height}
	below = row.Y + size.Height + p.edge.Height
	if cells {
		below = row.Y + size.Height - 1
	}
	return row.Y + line/2, below
}

// besideOrBelow returns the place of a description: right of the name, or below it when a medium has too little width
// there.
func (p *page) besideOrBelow(description string, name diagram.Rect, line int) diagram.Point {
	gap := max(2, p.indent/2)
	beside := diagram.Point{X: name.X + name.Width + gap, Y: name.Y + (line-p.medium.Measure("x", diagram.MutedText).Height)/2}
	if p.medium.MaxWidth == 0 {
		return beside
	}
	_, whole := lettering.WrapToSize(p.medium, description, 0, diagram.MutedText)
	_, word := lettering.WrapToSize(p.medium, description, 1, diagram.MutedText)
	if room := p.room(beside.X); whole.Width <= room || word.Width <= room && room >= p.medium.MaxWidth/3 {
		return beside
	}
	return diagram.Point{X: name.X + p.indent, Y: name.Y + name.Height}
}

// room returns the width for a text that starts at x, where 0 means no limit.
func (p *page) room(x int) int {
	if p.medium.MaxWidth == 0 {
		return 0
	}
	return max(1, p.medium.MaxWidth-x-p.edge.Width)
}

// write adds a text for each line, so that all lines start at the same place.
func (p *page) write(owner string, lines []string, role diagram.TextRole, at diagram.Point) {
	for _, line := range lines {
		size := p.medium.Measure(line, role)
		p.scene.Texts = append(p.scene.Texts, diagram.Text{
			Owner: owner, Lines: []string{line}, Role: role, Rect: diagram.Rect{X: at.X, Y: at.Y, Width: size.Width, Height: size.Height},
		})
		at.Y += size.Height
	}
}
