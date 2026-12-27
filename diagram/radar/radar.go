// Package radar describes radar charts: curves of values on axes that leave one centre.
package radar

import (
	"cmp"
	"context"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a radar chart. The first axis points up and the others follow clockwise at equal angles. In a terminal it is
// a table with a bar for each value.
type Diagram struct {
	Title      string
	Accessible diagram.Accessible
	Axes       []string // the texts at their ends, from 1 to MaxAxes
	Curves     []Curve
	// Min is the value at the centre and Max the one at the outer ring. When Max is 0, the largest value of the curves is
	// there, or Min+1 when none is above Min. A value outside is drawn at the centre or at the outer ring.
	Min, Max float64
	Rings    int // up to MaxRings, 0 means 5
	Grid     Grid
	Legend   Legend
}

// Curve has one value for each axis, in the order of the axes. A value is from 0 to MaxValue.
type Curve struct {
	Label  string
	Values []float64
}

// Grid is the shape of the rings.
type Grid int

// The shapes of the rings.
const (
	Circles Grid = iota
	Polygons
)

// Legend says whether the drawing has the names of the curves.
type Legend int

// The ways to treat the names of the curves.
const (
	LegendShown Legend = iota
	LegendHidden
)

// The largest amounts in a chart.
const (
	MaxValue = 1e15
	MaxAxes  = 100
	MaxRings = 32
)

// Arrange places the radar chart for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, _ diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.validate(); err != nil {
		return diagram.Scene{}, err
	}
	ranged := d
	ranged.Max = cmp.Or(d.Max, d.largest())
	var s diagram.Scene
	if lettering.InCells(m) {
		s = ranged.table(m)
	} else {
		var err error
		if s, err = ranged.picture(ctx, m); err != nil {
			return diagram.Scene{}, err
		}
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) validate() error {
	if len(d.Axes) == 0 {
		return &diagram.InvalidError{Reason: "a radar chart needs an axis"}
	}
	if err := limit.Check(diagram.Elements, len(d.Axes), MaxAxes); err != nil {
		return err
	}
	if err := limit.Elements(len(d.Curves)); err != nil {
		return err
	}
	if err := limit.Elements(len(d.Axes) * len(d.Curves)); err != nil {
		return err
	}
	for i, label := range d.Axes {
		if label == "" {
			return &diagram.InvalidError{ID: "axis-" + strconv.Itoa(i+1), Reason: "the axis has no label"}
		}
	}
	for i, c := range d.Curves {
		if c.Label == "" {
			return &diagram.InvalidError{ID: curveID(i), Reason: "the curve has no label"}
		}
		if len(c.Values) != len(d.Axes) {
			return &diagram.InvalidError{ID: curveID(i), Reason: "the curve does not have one value for each axis"}
		}
		for _, v := range c.Values {
			if !usable(v) {
				return &diagram.InvalidError{ID: curveID(i), Reason: "a value is not a number from 0 to " + number(MaxValue)}
			}
		}
	}
	if !usable(d.Min) || !usable(d.Max) || d.Max != 0 && d.Min >= d.Max {
		return &diagram.InvalidError{Reason: "Min and Max are not two numbers from 0 to " + number(MaxValue) + " with Min below Max"}
	}
	if d.Rings < 0 || d.Rings > MaxRings {
		return &diagram.InvalidError{Reason: "the number of rings is not from 0 to " + strconv.Itoa(MaxRings)}
	}
	if err := validate.Known(d.Grid, "", Circles, Polygons); err != nil {
		return err
	}
	return validate.Known(d.Legend, "", LegendShown, LegendHidden)
}

func usable(value float64) bool { return value >= 0 && value <= MaxValue }

func (d Diagram) largest() float64 {
	most := d.Min
	for _, c := range d.Curves {
		for _, v := range c.Values {
			most = max(most, v)
		}
	}
	if most == d.Min {
		return d.Min + 1
	}
	return most
}

// share returns the place of a value between the centre, 0, and the outer ring, 1.
func (d Diagram) share(value float64) float64 {
	return max(0, min(1, (value-d.Min)/(d.Max-d.Min)))
}

func number(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

func curveID(i int) string { return "curve-" + strconv.Itoa(i+1) }

func valueID(curve, axis int) string { return curveID(curve) + "." + strconv.Itoa(axis+1) }
