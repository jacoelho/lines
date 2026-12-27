// Package terminal writes diagrams as lines of text for a terminal.
package terminal

import (
	"context"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/limit"
)

// Options for one drawing. The zero value gives Unicode text without colour codes and without a width limit.
type Options struct {
	Layout diagram.Options
	// Width is the columns that the drawing should fit, 0 means no limit. A drawing that is wider gets other places
	// for its boxes and narrower labels, which break at spaces and, in a word that is too long, after slashes. One
	// that still does not fit keeps its natural size.
	Width      int
	Characters Characters
	Coloring   Coloring
	// TextWidth returns the cells one character takes, with its accents or as a whole emoji. Nil counts wide
	// characters and emoji as two.
	TextWidth func(string) int
}

// Characters limits what the output consists of.
type Characters int

// The sets of characters.
const (
	Unicode Characters = iota
	ASCII
)

// Coloring says whether lines contain colour codes.
type Coloring int

// The ways to color.
const (
	Plain Coloring = iota
	Colored
)

// Drawing holds one string for each row, and the cells each node and container covers.
type Drawing struct {
	Lines []string
	Size  diagram.Size
	Nodes map[string]diagram.Rect
}

const maxCells = 10_000_000

// Render arranges a diagram in whole cells. A drawing that does not fit Options.Width keeps its natural size,
// which Size states.
//
// It returns the errors of Arrange, a *diagram.InvalidError for a scene with areas, which cells cannot show, and a *diagram.LimitError for a drawing of more than ten million cells. With a
// *diagram.DefectsError the drawing is complete, and with any other error there is none.
func Render(ctx context.Context, d diagram.Diagram, o Options) (Drawing, error) {
	if o.TextWidth == nil {
		o.TextWidth = clusterWidth
	}
	signs := unicodeSigns
	if o.Characters == ASCII {
		signs = asciiSigns
	}
	scene, err := d.Arrange(ctx, diagram.Medium{
		Measure: func(text string, _ diagram.TextRole) diagram.Size {
			return diagram.Size{Width: o.width(o.printable(text)), Height: 1}
		},
		Gap:         diagram.Size{Width: 4, Height: 3},
		Padding:     diagram.Size{Width: 2, Height: 1},
		MaxWidth:    max(0, o.Width),
		MarkerSize:  markerSize,
		Sign:        func(s diagram.Shape) string { return signs[s] },
		Cardinality: diagram.Written,
	}, o.Layout)
	if err != nil {
		return Drawing{}, err
	}
	if len(scene.Areas) > 0 {
		return Drawing{}, &diagram.InvalidError{ID: scene.Areas[0].ID, Reason: "a terminal cannot draw an area"}
	}
	if err := limit.CheckArea(diagram.Cells, scene.Size.Width, scene.Size.Height, maxCells); err != nil {
		return Drawing{}, err
	}
	c := newCanvas(scene.Size, o)
	c.scene(scene)
	drawing := Drawing{Lines: c.lines(), Size: scene.Size, Nodes: scene.Nodes()}
	if len(scene.Defects) > 0 {
		return drawing, &diagram.DefectsError{Defects: scene.Defects}
	}
	return drawing, nil
}

func markerSize(m diagram.Marker) diagram.Size {
	if m == diagram.NoMarker {
		return diagram.Size{}
	}
	return diagram.Size{Width: 1, Height: 1}
}

// width adds up the characters as they are drawn, so that a text takes the cells that were measured for it.
func (o Options) width(text string) int {
	total := 0
	for c := range clusters(text) {
		total += o.TextWidth(c)
	}
	return total
}

// printable replaces what must not reach the terminal: control characters, which could change its state,
// characters that start a line or turn the order of the text around them, and with ASCII output every other
// character outside ASCII.
func (o Options) printable(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp), o.Characters == ASCII && r > unicode.MaxASCII:
			return '?'
		}
		return r
	}, text)
}
