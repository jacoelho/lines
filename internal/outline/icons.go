package outline

import "github.com/jacoelho/lines/diagram"

const iconSize = 24

func iconMarks(b diagram.Box) []Mark {
	icon := b.Icon
	origin := Point{float64(b.Rect.X + icon.At.X), float64(b.Rect.Y + icon.At.Y)}
	scale := float64(icon.Size) / iconSize
	marks := iconDrawing(icon.Kind, strokeOf(NodeStroke, b.Style))
	for i, m := range marks {
		marks[i].Width *= scale
		for _, segment := range m.Path {
			for j, p := range segment.Points {
				segment.Points[j] = origin.along(p, scale)
			}
		}
	}
	return marks
}

func iconDrawing(kind diagram.IconKind, stroke Paint) []Mark {
	line := func(p Path) Mark { return Mark{Path: p, Stroke: stroke, Width: lineWidth} }
	dot := func(dx, dy float64) Mark { return Mark{Path: ellipse(Point{dx, dy}, 1, 1), Fill: stroke} }
	rack := func(top int) Mark {
		return line(roundedRect(diagram.Rect{X: 2, Y: top, Width: 20, Height: 8}, 2))
	}
	switch kind {
	case diagram.ServerIcon:
		return []Mark{rack(3), dot(6, 7), dot(9.5, 7), rack(13), dot(6, 17), dot(9.5, 17)}
	case diagram.InternetIcon:
		return []Mark{
			line(ellipse(Point{12, 12}, 10, 10)),
			line(ellipse(Point{12, 12}, 4.5, 10)),
			line(polyline(Point{2, 12}, Point{22, 12})),
		}
	case diagram.DiskIcon:
		return []Mark{
			rack(12),
			line(polyline(Point{2, 14}, Point{6, 4}, Point{18, 4}, Point{22, 14})),
			dot(6, 16), line(polyline(Point{13, 16}, Point{18, 16})),
		}
	case diagram.DatabaseIcon:
		shelf := func(height float64) Mark {
			return line(Path{
				{MoveTo, []Point{{3, height}}},
				{CurveTo, []Point{{3, height + 4}, {21, height + 4}, {21, height}}},
			})
		}
		return []Mark{
			line(ellipse(Point{12, 5}, 9, 3)),
			line(polyline(Point{3, 5}, Point{3, 19})),
			line(polyline(Point{21, 5}, Point{21, 19})),
			shelf(12), shelf(19),
		}
	case diagram.CloudIcon:
		return []Mark{line(Path{
			{MoveTo, []Point{{7, 19}}},
			{CurveTo, []Point{{0, 19}, {0, 9}, {6, 9}}},
			{CurveTo, []Point{{8, 2}, {18, 3}, {18, 10}}},
			{CurveTo, []Point{{24, 10}, {24, 19}, {17, 19}}},
			{Verb: Close},
		})}
	}
	return nil
}
