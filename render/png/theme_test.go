package png

import (
	"maps"
	"slices"
	"testing"

	"github.com/jacoelho/lines/internal/outline"
)

func TestThemeCanSetEveryColourOfAPicture(t *testing.T) {
	got, want := slices.Sorted(maps.Keys(Theme{}.colors())), slices.Sorted(maps.Keys(outline.Theme))
	if !slices.Equal(got, want) {
		t.Errorf("Theme sets %v, want %v", got, want)
	}
}
