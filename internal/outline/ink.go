package outline

import (
	"cmp"
	"math"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

var (
	dark  = diagram.RGB(0x1c, 0x23, 0x33)
	light = diagram.RGB(0xff, 0xff, 0xff)
)

// written is a text colour on a fill. A picture has few of them and many texts.
type written struct {
	color, under Paint
	seen         diagram.Color // of the fill with the transparent paint over it
}

// over returns one paint that looks like a paint on another.
func (c Colors) over(below, above Paint) Paint {
	through := below.Transparency * above.Transparency
	opaque := 100*100 - through
	if above.Transparency == 0 || opaque == 0 {
		return above
	}
	r0, g0, b0, _ := below.Color(c).RGB()
	r1, g1, b1, _ := above.Color(c).RGB()
	mix := func(from, to uint8) uint8 {
		return uint8((int(from)*above.Transparency*(100-below.Transparency) + int(to)*100*(100-above.Transparency)) / opaque)
	}
	return Paint{Fixed: diagram.RGB(mix(r0, r1), mix(g0, g1), mix(b0, b1)), Transparency: through / 100}
}

const readable = 4.5

// ink returns the paint of a text on a fill. A page cannot change a fixed fill, so the text on one is fixed as well.
func (c Colors) ink(w written) Paint {
	fill, chosen := w.seen, w.color.Color(c)
	for _, candidate := range [...]diagram.Color{chosen, dark, light, diagram.RGB(0, 0, 0)} {
		chosen = candidate
		if contrast(candidate, fill) >= readable {
			break
		}
	}
	if w.under.Theme == "" {
		return Paint{Fixed: chosen}
	}
	return Paint{Theme: w.color.Theme, Fixed: chosen}
}

func contrast(a, b diagram.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(c diagram.Color) float64 {
	linear := func(part uint8) float64 {
		v := float64(part) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGB()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// fillAt returns the paint of a box behind a rectangle inside it.
func fillAt(b diagram.Box, r diagram.Rect) Paint {
	fill, middle := boxFill(b), r.Y+r.Height/2-b.Rect.Y
	after, _ := slices.BinarySearchFunc(b.Bands, middle+1, func(band diagram.Band, y int) int { return cmp.Compare(band.Top, y) })
	if after > 0 && middle < b.Bands[after-1].Top+b.Bands[after-1].Height {
		fill = bandFill(b, b.Bands[after-1])
	}
	return fill
}

func (c Colors) resolveTexts(s diagram.Scene, boxes placedBoxes, visit func(diagram.Text, int, []Paint, written, Paint)) {
	grounds := slices.DeleteFunc(slices.Clone(s.Boxes), func(b diagram.Box) bool { return b.Shape != diagram.Container && !sheerCircle(b) })
	inks := map[written]Paint{}
	for _, text := range s.Texts {
		rect, asked, holder := Place(text.Rect), written{color: theme(TextColor)}, ownerOf(text)
		var under []Paint
		box := -1
		if !holder.line {
			box = boxes.around(text.Owner, rect)
		}
		if box >= 0 {
			b := boxes.placed[box]
			fill := fillAt(b, rect)
			under = []Paint{fill}
			switch {
			case b.Shape == diagram.Container || fill.None() || sheerCircle(b):
				under = c.ground(grounds, text.Rect)
			case b.Transparency > 0:
				under = c.ground(append(slices.Clip(grounds), s.Boxes[box]), text.Rect)
			}
			if b.Shape != diagram.Container && b.Shape != diagram.Note {
				asked.color.Fixed = s.Theme.NodeText
			}
		} else {
			under = c.ground(grounds, text.Rect)
		}
		asked.under, asked.seen = under[0], c.over(under[0], under[len(under)-1]).Color(c)
		if text.Style.Text != (diagram.Color{}) {
			asked.color = Paint{Fixed: text.Style.Text}
			visit(text, box, under, asked, asked.color)
			continue
		}
		switch text.Role {
		case diagram.EdgeText:
			asked.color = Paint{Theme: MutedText, Fixed: cmp.Or(s.Theme.MutedText, c[TextColor])}
		case diagram.MutedText:
			asked.color = theme(MutedText)
		case diagram.MessageText, diagram.NumberText:
			asked.color.Fixed = s.Theme.MessageText
		}
		paint, known := inks[asked]
		if !known {
			paint = c.ink(asked)
			inks[asked] = paint
		}
		visit(text, box, under, asked, paint)
	}
}

// Contrast counts scene texts, including those whose colour changed and those still below the readability threshold.
type Contrast struct {
	Minimum                 float64
	Texts, Corrected, Below int
}

// ReviewContrast compares the final ink with the fill used to choose it. An empty scene has zero minimum contrast.
func ReviewContrast(s diagram.Scene) Contrast {
	var result Contrast
	boxes := placeBoxes(s.Boxes)
	colors := colorsOf(s, boxes)
	colors.resolveTexts(s, boxes, func(_ diagram.Text, _ int, _ []Paint, asked written, paint Paint) {
		ink := paint.Color(colors)
		ratio := contrast(ink, asked.seen)
		if result.Texts == 0 || ratio < result.Minimum {
			result.Minimum = ratio
		}
		result.Texts++
		if ink != asked.color.Color(colors) {
			result.Corrected++
		}
		if ratio < readable {
			result.Below++
		}
	})
	return result
}
