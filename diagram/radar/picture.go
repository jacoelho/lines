package radar

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
)

const (
	leastRadius = 200
	mostRadius  = 1_600 // to which the chart grows for labels that would cover each other
	normalRings = 5
	widestLabel = 120
	widestName  = 200
	outside     = 8 // between the outer ring and the texts around it
	dot         = 8
	beside      = 4
	swatch      = 12
)

const (
	gridLayer = iota
	curveLayer
	dotLayer
)

func (d Diagram) picture(ctx context.Context, m diagram.Medium) (diagram.Scene, error) {
	radius := leastRadius
	labels, free := d.labels(m, radius)
	for !free && radius+radius/2 <= mostRadius {
		radius += radius / 2
		labels, free = d.labels(m, radius)
	}
	s := diagram.Scene{Texts: labels}
	d.grid(&s, radius)
	if err := d.curves(ctx, &s, m, radius); err != nil {
		return diagram.Scene{}, err
	}
	x0, y0, x1, y1 := -radius, -radius, radius, radius
	for _, t := range s.Texts {
		r := t.Rect
		x0, y0, x1, y1 = min(x0, r.X), min(y0, r.Y), max(x1, r.X+r.Width), max(y1, r.Y+r.Height)
	}
	lettering.Move(&s, -x0, -y0)
	s.Size = diagram.Size{Width: x1 - x0, Height: y1 - y0}
	if d.Legend == LegendShown {
		d.legend(&s, m)
	}
	return s, nil
}

// around returns the point at a distance from the centre at (0,0), at a share of the turn clockwise from the top.
func around(turn, distance float64) diagram.Point {
	sin, cos := math.Sincos(2 * math.Pi * turn)
	return diagram.Point{X: int(math.Round(sin * distance)), Y: -int(math.Round(cos * distance))}
}

func (d Diagram) turn(axis int) float64 { return float64(axis) / float64(len(d.Axes)) }

// labels writes the texts of the axes around the outer ring, with its value below the first one, and reports whether they
// stand apart.
func (d Diagram) labels(m diagram.Medium, radius int) (texts []diagram.Text, free bool) {
	free = true
	most := number(d.Max)
	size := m.Measure(most, diagram.MutedText)
	texts = append(texts, diagram.Text{
		Lines: []string{most}, Role: diagram.MutedText,
		Rect: diagram.Rect{X: -size.Width / 2, Y: -radius - beside - size.Height, Width: size.Width, Height: size.Height},
	})
	for i, label := range d.Axes {
		lines, size := lettering.WrapToSize(m, label, widestLabel, diagram.LabelText)
		at := around(d.turn(i), float64(radius+outside))
		sin, cos := math.Sincos(2 * math.Pi * d.turn(i))
		aside := max(-1, min(1, 2*sin)) // only a text near the top or the bottom is centred on its axis
		r := diagram.Rect{
			X: at.X + int(math.Round((aside-1)/2*float64(size.Width))), Y: at.Y - int(math.Round((cos+1)/2*float64(size.Height))),
			Width: size.Width, Height: size.Height,
		}
		if i == 0 {
			r.Y = texts[0].Rect.Y - size.Height
		}
		free = free && !slices.ContainsFunc(texts, func(t diagram.Text) bool { return i > 0 && overlap(r, t.Rect) })
		texts = append(texts, diagram.Text{Lines: lines, Role: diagram.LabelText, Rect: r})
	}
	return texts, free
}

// overlap reports whether two texts cover each other or read as one line.
func overlap(a, b diagram.Rect) bool {
	return a.X < b.X+b.Width+beside && b.X < a.X+a.Width+beside && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// grid draws the rings and the axes.
func (d Diagram) grid(s *diagram.Scene, radius int) {
	rings := cmp.Or(d.Rings, normalRings)
	for ring := 1; ring <= rings; ring++ {
		distance := int(math.Round(float64(radius*ring) / float64(rings)))
		area := diagram.Area{Layer: gridLayer, Finish: diagram.Hollow, Start: diagram.Point{Y: -distance}}
		if d.Grid == Circles || len(d.Axes) < 3 {
			for _, y := range []int{distance, -distance} {
				area.Edges = append(area.Edges, diagram.AreaEdge{To: diagram.Point{Y: y}, Bend: diagram.Clockwise})
			}
		} else {
			for i := 1; i < len(d.Axes); i++ {
				area.Edges = append(area.Edges, diagram.AreaEdge{To: around(d.turn(i), float64(distance))})
			}
		}
		s.Areas = append(s.Areas, area)
	}
	for i := range d.Axes {
		s.Lines = append(s.Lines, diagram.Line{
			Layer: gridLayer, Role: diagram.GuideLine, Points: []diagram.Point{{}, around(d.turn(i), float64(radius))},
		})
	}
}

func (d Diagram) curves(ctx context.Context, s *diagram.Scene, m diagram.Medium, radius int) error {
	least := number(d.Min)
	size := m.Measure(least, diagram.MutedText)
	centre := diagram.Rect{X: beside + dot/2, Y: beside, Width: size.Width, Height: size.Height}
	s.Texts = append(s.Texts, diagram.Text{Lines: []string{least}, Role: diagram.MutedText, Rect: centre})
	taken := []diagram.Rect{centre}
	places := make([][]diagram.Rect, len(d.Curves))
	for k, c := range d.Curves {
		if err := ctx.Err(); err != nil {
			return err
		}
		style := diagram.Style{Series: k + 1}
		var points []diagram.Point
		for i, value := range c.Values {
			at := around(d.turn(i), d.share(value)*float64(radius))
			points = append(points, at)
			r := diagram.Rect{X: at.X - dot/2, Y: at.Y - dot/2, Width: dot, Height: dot}
			places[k] = append(places[k], r)
			s.Boxes = append(s.Boxes, diagram.Box{ID: valueID(k, i), Layer: dotLayer, Shape: diagram.StartDot, Rect: r, Style: style})
		}
		taken = append(taken, places[k]...)
		area := diagram.Area{ID: curveID(k), Layer: curveLayer, Start: points[0], Finish: diagram.Sheer, Style: style}
		if len(d.Curves) > 1 {
			area.Finish = diagram.Wash
		}
		for _, p := range points[1:] {
			area.Edges = append(area.Edges, diagram.AreaEdge{To: p})
		}
		if len(points) > 2 {
			s.Areas = append(s.Areas, area)
			points = append(points, points[0])
		}
		if points = slices.Compact(points); len(points) > 1 {
			s.Lines = append(s.Lines, diagram.Line{ID: curveID(k), Layer: curveLayer, Points: points, Style: style})
		}
	}
	if len(d.Curves) <= diagram.SeriesColors || d.Legend == LegendHidden {
		return nil
	}
	for k := diagram.SeriesColors - 1; k < len(d.Curves); k++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		text := strconv.Itoa(k + 1)
		at := freePlace(places[k], m.Measure(text, diagram.LabelText), taken)
		taken = append(taken, at)
		s.Texts = append(s.Texts, diagram.Text{Owner: curveID(k), Lines: []string{text}, Role: diagram.LabelText, Rect: at})
	}
	return nil
}

// freePlace returns the place for a text beside one of the dots where it covers the fewest others.
func freePlace(dots []diagram.Rect, size diagram.Size, taken []diagram.Rect) diagram.Rect {
	var best diagram.Rect
	fewest := math.MaxInt
	for _, r := range dots {
		middle := r.Y + (r.Height-size.Height)/2
		for _, x := range []int{r.X + r.Width + beside, r.X - beside - size.Width} {
			at := diagram.Rect{X: x, Y: middle, Width: size.Width, Height: size.Height}
			covered := 0
			for _, other := range taken {
				if overlap(at, other) {
					covered++
				}
			}
			if covered < fewest {
				fewest, best = covered, at
			}
		}
	}
	return best
}

// legend names the curves at the right of the chart. The curves that share a colour have their number there too.
func (d Diagram) legend(s *diagram.Scene, m diagram.Medium) {
	x, y := s.Size.Width+m.Gap.Width, 0
	for k, c := range d.Curves {
		name := c.Label
		if len(d.Curves) > diagram.SeriesColors && k+1 >= diagram.SeriesColors {
			name = strconv.Itoa(k+1) + " " + name
		}
		lines, size := lettering.WrapToSize(m, name, widestName, diagram.LabelText)
		first := m.Measure(lines[0], diagram.LabelText).Height
		id := "legend-" + strconv.Itoa(k+1)
		s.Boxes = append(s.Boxes, diagram.Box{
			ID: id, Shape: diagram.Bar, Style: diagram.Style{Series: k + 1},
			Rect: diagram.Rect{X: x, Y: y + (first-swatch)/2, Width: swatch, Height: swatch},
		})
		s.Texts = append(s.Texts, diagram.Text{
			Owner: id, Lines: lines, Role: diagram.LabelText,
			Rect: diagram.Rect{X: x + swatch + beside + 2, Y: y, Width: size.Width, Height: size.Height},
		})
		s.Size.Width = max(s.Size.Width, x+swatch+beside+2+size.Width)
		y += size.Height + beside
	}
	s.Size.Height = max(s.Size.Height, y)
}
