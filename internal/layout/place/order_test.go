package place

import (
	"slices"
	"testing"
)

func TestElementsWithoutAPullKeepTheirPlacesWhileOthersAreOrdered(t *testing.T) {
	const none = -1
	all := []across{5, none, 3, 1, none}
	sortPulled(all, func(v across) (across, bool) { return v, v != none })
	if want := []across{1, none, 3, 5, none}; !slices.Equal(all, want) {
		t.Errorf("got %v, want %v", all, want)
	}
}
