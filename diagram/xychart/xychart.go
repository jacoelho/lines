// Package xychart describes charts of bars and lines over one pair of axes.
package xychart

import (
	"context"
	"math"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a chart of one or more plots. In a terminal it is a table with a bar for each value.
//
// The ID of a value is the number of its plot and its number in the plot, both from 1, such as "2:5". A bar without
// length and the dot of a value outside the range have no box. The ID of a plot is its number, which in an image is also that
// of its mark in the legend.
type Diagram struct {
	Title       string
	Accessible  diagram.Accessible
	Orientation Orientation
	Values      Values
	X           XAxis
	Y           YAxis
	Plots       []Plot
}

// Orientation says where the bars lead.
type Orientation int

// The orientations.
const (
	Vertical   Orientation = iota // up, with the X axis at the bottom
	Horizontal                    // to the right, with the X axis at the left and its start at the top
)

// Values says whether an image shows the number of each bar. A terminal always shows all numbers.
type Values int

// The ways to treat values.
const (
	ValuesHidden Values = iota
	ValuesShown
)

// XAxis gives the values of a plot their places, in order.
type XAxis struct {
	Title      string
	Categories []string // one for each place; without them the axis has numbers
	Range      Range    // of an axis with numbers, from the first to the last value; the zero value counts from 1
}

// YAxis measures the values.
type YAxis struct {
	Title string
	Range Range // the zero value is a range that holds all values, and 0 when there are bars
}

// Range is a part of an axis, between numbers from -MaxValue to MaxValue. To is above From by at least a billionth of the
// larger of both. A value outside the range of its axis is cut off at the end of the range.
type Range struct{ From, To float64 }

// Plot is one series of data.
type Plot struct {
	Name   string // for the legend, empty for none
	Kind   Kind
	Points []Point // at least one, and at most one for each category
}

// Kind is the way to draw a plot.
type Kind int

// The kinds of plot.
const (
	Bar Kind = iota
	Line
)

// Point is one value, with a remark that stands beside it.
type Point struct {
	Value float64 // from -MaxValue to MaxValue
	Label string
}

// MaxValue is the largest value of a point or an end of a range.
const MaxValue = 1e15

// Arrange places the chart for a medium.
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
	var s diagram.Scene
	if lettering.InCells(m) {
		s = d.table(m)
	} else {
		var err error
		if s, err = d.plotArea(ctx, m); err != nil {
			return diagram.Scene{}, err
		}
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) validate() error {
	invalid := func(id, reason string) error { return &diagram.InvalidError{ID: id, Reason: reason} }
	if err := validate.Known(d.Orientation, "", Vertical, Horizontal); err != nil {
		return err
	}
	if err := validate.Known(d.Values, "", ValuesHidden, ValuesShown); err != nil {
		return err
	}
	if len(d.Plots) == 0 {
		return invalid("", "a chart needs a plot")
	}
	total := len(d.X.Categories)
	for i, p := range d.Plots {
		total += len(p.Points)
		if err := limit.Elements(total); err != nil {
			return err
		}
		id := strconv.Itoa(i + 1)
		if err := validate.Known(p.Kind, id, Bar, Line); err != nil {
			return err
		}
		if len(p.Points) == 0 {
			return invalid(id, "a plot needs a value")
		}
		for k, point := range p.Points {
			if !inBounds(point.Value) {
				return invalid(pointID(i, k), "value is not a number "+bounds)
			}
		}
		if n := len(d.X.Categories); n > 0 && len(p.Points) > n {
			return invalid(id, "a plot has more values than the X axis has categories")
		}
		if d.X.Range != (Range{}) && (len(p.Points) < 2 || len(p.Points) != len(d.Plots[0].Points)) {
			return invalid(id, "with a range on the X axis, all plots need the same number of values, at least 2")
		}
	}
	if d.X.Range != (Range{}) && len(d.X.Categories) > 0 {
		return invalid("", "the X axis has both categories and a range")
	}
	for _, axis := range []struct {
		name string
		r    Range
	}{{"X", d.X.Range}, {"Y", d.Y.Range}} {
		if axis.r != (Range{}) && !axis.r.Usable() {
			return invalid("", "the range of the "+axis.name+" axis does not lead from one number "+bounds+" to a clearly larger one")
		}
	}
	return nil
}

var bounds = "from -" + number(MaxValue) + " to " + number(MaxValue)

func inBounds(v float64) bool { return v >= -MaxValue && v <= MaxValue }

// Usable reports whether an axis can have the range. Its ends are at most MaxValue from 0, and the second one is
// larger by enough to tell places between them apart.
func (r Range) Usable() bool {
	return inBounds(r.From) && inBounds(r.To) && r.To-r.From >= max(1e-100, 1e-9*max(math.Abs(r.From), math.Abs(r.To)))
}

// slots returns the number of places on the X axis.
func (d Diagram) slots() int {
	n := len(d.X.Categories)
	for _, p := range d.Plots {
		n = max(n, len(p.Points))
	}
	return n
}

// measured returns the range of the Y axis, which ends at round numbers when the diagram does not set it.
func (d Diagram) measured(withZero bool) Range {
	if d.Y.Range != (Range{}) {
		return d.Y.Range
	}
	r := Range{math.Inf(1), math.Inf(-1)}
	if withZero {
		r = Range{}
	}
	for _, p := range d.Plots {
		for _, point := range p.Points {
			r.From, r.To = min(r.From, point.Value), max(r.To, point.Value)
		}
	}
	if !r.Usable() {
		around := math.Abs(r.To) / 10
		if around < 1e-90 {
			around = 1
		}
		r.From, r.To = r.From-around, r.To+around
	}
	s := stepOf(r, usualSteps)
	return Range{min(r.From, s.times(math.Floor(s.count(r.From)))), max(r.To, s.times(math.Ceil(s.count(r.To))))}
}

// at returns the place of a value in units, where the range has the given number of units. A value outside the
// range is at its nearer end.
func (r Range) at(value float64, units int) int {
	share := (value - r.From) / (r.To - r.From)
	return int(math.Round(max(0, min(1, share)) * float64(units)))
}

func (r Range) holds(value float64) bool { return r.From <= value && value <= r.To }

func pointID(plot, point int) string { return strconv.Itoa(plot+1) + ":" + strconv.Itoa(point+1) }

func number(v float64) string { return strconv.FormatFloat(v+0, 'f', -1, 64) }
