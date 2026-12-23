package typeface_test

import (
	"testing"

	"golang.org/x/image/math/fixed"

	"github.com/jacoelho/lines/internal/typeface"
)

func load(t *testing.T) (*typeface.Typeface, func(string) fixed.Int26_6) {
	t.Helper()
	face, err := typeface.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	return face, func(text string) fixed.Int26_6 {
		t.Helper()
		width, err := face.Width(text, typeface.Style{Size: 14})
		if err != nil {
			t.Fatal(err)
		}
		return width
	}
}

func TestJoinedEmojiIsAsWideAsOneEmoji(t *testing.T) {
	face, width := load(t)
	for name, text := range map[string]string{
		"profession":           "👩\U0000200d💻",
		"profession with tone": "👩🏽\U0000200d💻",
		"family":               "👨\U0000200d👩\U0000200d👧",
		"skin tone":            "👍🏽",
		"country flag":         "🇵🇹",
		"region flag":          "🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f",
		"keycap":               "1\U0000fe0f\U000020e3",
		"emoji variant":        "❤\U0000fe0f",
	} {
		t.Run(name, func(t *testing.T) {
			if r, missing := face.Missing(text); missing {
				t.Errorf("%s has no glyph for %U", text, r)
			}
			if got, want := width(text), width("💻"); got != want {
				t.Errorf("%s is %v wide, want %v", text, got, want)
			}
		})
	}
}

func TestTextAroundEmojiKeepsItsWidth(t *testing.T) {
	_, width := load(t)
	if got, want := width("ok 1 ✅ done"), width("ok 1 ")+width("✅")+width(" done"); got != want {
		t.Errorf("mixed text is %v wide, want %v", got, want)
	}
}

func TestPrivateCharacterIsMissing(t *testing.T) {
	face, _ := load(t)
	if _, missing := face.Missing("\U000f0800"); !missing {
		t.Error("a private character shows a glyph of the emoji font, want it missing")
	}
}

func TestBoldTextIsMeasuredInTheBoldFont(t *testing.T) {
	face, _ := load(t)
	regular, err := face.Width("Repository", typeface.Style{Size: 14})
	if err != nil {
		t.Fatal(err)
	}
	bold, err := face.Width("Repository", typeface.Style{Size: 14, Weight: typeface.Bold})
	if err != nil {
		t.Fatal(err)
	}
	if bold <= regular {
		t.Errorf("bold text is %v wide and regular text %v, want bold wider", bold, regular)
	}
}
