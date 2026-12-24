package route

import "testing"

func TestTabulatedEstimateMatchesRectangle(t *testing.T) {
	for _, box := range [][4]int{{0, 0, 0, 0}, {0, 12, 0, 9}, {3, 7, 2, 6}, {4, 4, 2, 6}, {3, 7, 5, 5}} {
		for _, steps := range [][2]cost{{1, 1}, {1, 120}, {120, 1}, {7, 13}, {120, 120}} {
			xCosts := axisCosts(nil, 13, box[0], box[1], steps[0])
			yCosts := axisCosts(nil, 10, box[2], box[3], steps[1])
			for x := range 13 {
				for y := range 10 {
					for h := range headings {
						for _, haste := range []cost{1, 4, 16, 64, 256} {
							for _, entrance := range []cost{0, 173, unreached} {
								want := rectangleEstimate(x, y, h, box, steps, haste, entrance)
								if got := remainingCost(xCosts[x], yCosts[y], h, haste, entrance); got != want {
									t.Fatalf("box=%v steps=%v at=(%d,%d) heading=%d haste=%d entrance=%d: got %d, want %d", box, steps, x, y, h, haste, entrance, got, want)
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestAxisCostsReuseAndReplaceTarget(t *testing.T) {
	first := axisCosts(nil, 31, 4, 12, 7)
	storage := &first[0]
	second := axisCosts(first, 31, 17, 21, 13)
	if &second[0] != storage {
		t.Fatal("same-size target update allocated new storage")
	}
	for i, got := range second {
		want := cost(0)
		if i < 17 {
			want = cost(17-i) * 13
		} else if i > 21 {
			want = cost(i-21) * 13
		}
		if got != want {
			t.Fatalf("column %d: got %d, want %d", i, got, want)
		}
	}
}

// rectangleEstimate computes the estimate directly from the rectangle, without the tables.
func rectangleEstimate(x, y int, h heading, box [4]int, steps [2]cost, haste, entrance cost) cost {
	x0, x1, y0, y1 := box[0], box[1], box[2], box[3]
	if x0 <= x && x <= x1 && y0 <= y && y <= y1 {
		return 0
	}
	aside, below := max(0, x0-x, x-x1), max(0, y0-y, y-y1)
	least := steps[0]*cost(aside) + steps[1]*cost(below)
	if h.flat() && below > 0 || !h.flat() && aside > 0 {
		least += bendCost
	}
	return least*haste + entrance
}
