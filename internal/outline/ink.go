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
	seen         diagram.Color // of the fill with the transparent ones over it
}

// blend returns the colour that paints over each other make.
func (c Colors) blend(paints []Paint) diagram.Color {
	seen := paints[0].Color(c)
	for _, p := range paints[1:] {
		r0, g0, b0, _ := seen.RGB()
		r1, g1, b1, _ := p.Color(c).RGB()
		mix := func(below, over uint8) uint8 {
			return uint8((int(below)*p.Transparency + int(over)*(100-p.Transparency)) / 100)
		}
		seen = diagram.RGB(mix(r0, r1), mix(g0, g1), mix(b0, b1))
	}
	return seen
}

// readable is the least contrast that WCAG 2 (success criterion 1.4.3) allows, which is that of large text. Small text
// needs 4.5 there, but a colour between the two can be the choice of the author.
const readable = 3

// ink returns the paint of a text on a fill. A page cannot change a fixed fill, so the text on one is fixed as well.
func (c Colors) ink(w written) Paint {
	fill, chosen := w.seen, w.color.Color(c)
	if contrast(chosen, fill) < readable {
		chosen = dark
		if contrast(light, fill) > contrast(dark, fill) {
			chosen = light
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
