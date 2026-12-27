package png_test

import (
	"bytes"
	_ "embed"
	"errors"
	"math"
	"testing"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
)

// threeBoxes shows each of 数, 据 and 库 as a black box, and has no other character.
//
//go:embed testdata/three-boxes.ttf
var threeBoxes []byte

func node(label string) flowchart.Diagram {
	return flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n", Label: label}}}
}

func TestCharacterComesFromTheFirstFontThatHasIt(t *testing.T) {
	fonts := [][]byte{threeBoxes}
	if _, err := png.Render(t.Context(), node("orders 数据库 ✅"), png.Options{Fonts: fonts}); err != nil {
		t.Errorf("text in three fonts gives error %v", err)
	}
	_, err := png.Render(t.Context(), node("数字"), png.Options{Fonts: fonts})
	missing, ok := errors.AsType[*png.GlyphError](err)
	if !ok {
		t.Fatalf("a character that no font has gives error %v, want *png.GlyphError", err)
	}
	if missing.ID != "n" || missing.Rune != '字' {
		t.Errorf("error names %q and %q, want n and 字", missing.ID, missing.Rune)
	}
}

func TestMissingCharacterOfTheTitleIsNamedWithTheTitle(t *testing.T) {
	d := node("n")
	d.Title = "数"
	_, err := png.Render(t.Context(), d, png.Options{})
	if want := `no font has '数' in "数"`; err == nil || err.Error() != want {
		t.Errorf("got error %v, want %s", err, want)
	}
}

func TestHugeScaleGivesALimitError(t *testing.T) {
	for _, scale := range []int{1 << 57, 1 << 62, 1<<62 + 1, math.MaxInt} {
		_, err := png.Render(t.Context(), node("n"), png.Options{Scale: scale})
		if refused, ok := errors.AsType[*diagram.LimitError](err); !ok || refused.Quantity != diagram.Pixels || refused.Got <= refused.Max {
			t.Errorf("scale %d gives error %v, want a *diagram.LimitError with more pixels than the limit", scale, err)
		}
	}
}

func TestEmojiAreDrawnWithoutAFontFromTheCaller(t *testing.T) {
	render := func(label string) []byte {
		image, err := png.Render(t.Context(), node(label), png.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return image.Data
	}
	if bytes.Equal(render("✅"), render("🚀")) {
		t.Error("✅ and 🚀 give the same picture")
	}
}

func TestEmojiGiveSVGAndPNGTheSameSize(t *testing.T) {
	d := node("👩\U0000200d💻 🇵🇹 数")
	fonts := [][]byte{threeBoxes}
	pixels, err := png.Render(t.Context(), d, png.Options{Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	vector, err := svg.Render(t.Context(), d, svg.Options{Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	if pixels.Size != vector.Size {
		t.Errorf("PNG size is %v and SVG size is %v, want them equal", pixels.Size, vector.Size)
	}
}
