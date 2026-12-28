package outline_test

import (
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/outline"
)

func TestReviewContrast(t *testing.T) {
	if got := outline.ReviewContrast(diagram.Scene{}); got != (outline.Contrast{}) {
		t.Errorf("empty scene got %+v", got)
	}
	black := diagram.RGB(0, 0, 0)
	scene := diagram.Scene{
		Theme: diagram.Theme{Text: black},
		Boxes: []diagram.Box{{ID: "a", Shape: diagram.Rectangle, Rect: diagram.Rect{Width: 80, Height: 80}, Style: diagram.Style{Fill: black}}},
		Texts: []diagram.Text{
			{Owner: "a", Rect: diagram.Rect{Width: 40, Height: 40}, Lines: []string{"one", "two"}},
			{Owner: "a", Rect: diagram.Rect{Y: 40, Width: 40, Height: 20}, Lines: []string{"three"}},
			{Rect: diagram.Rect{Y: 100, Width: 40, Height: 20}, Lines: []string{"four"}},
		},
	}
	if got, want := outline.ReviewContrast(scene), (outline.Contrast{Minimum: 21, Texts: 3, Corrected: 2}); got != want {
		t.Errorf("automatic ink got %+v, want %+v", got, want)
	}
	scene.Texts[0].Style.Text = black
	if got, want := outline.ReviewContrast(scene), (outline.Contrast{Minimum: 1, Texts: 3, Corrected: 1, Below: 1}); got != want {
		t.Errorf("explicit ink got %+v, want %+v", got, want)
	}
	scene.Boxes[0].Transparency = 50
	got := outline.ReviewContrast(scene)
	if got.Minimum < 5.24 || got.Minimum > 5.25 || got.Corrected != 0 || got.Below != 0 {
		t.Errorf("black on #7f7f7f got %+v, want contrast 5.245 with no corrections", got)
	}
}
