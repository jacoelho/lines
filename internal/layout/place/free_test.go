package place

import "testing"

func TestDraftCrossings(t *testing.T) {
	for _, tc := range []struct {
		name       string
		a, b, c, d place
		want       int
	}{
		{"between grid points", place{0, 0}, place{1, 1}, place{1, 0}, place{0, 1}, crossCost},
		{"along axes", place{0, -1}, place{0, 1}, place{-1, 0}, place{1, 0}, crossCost},
		{"shared endpoint", place{0, 0}, place{1, 1}, place{0, 0}, place{1, 0}, 0},
		{"ends on join", place{0, 0}, place{2, 2}, place{1, 1}, place{1, 0}, 0},
		{"collinear", place{0, 0}, place{3, 0}, place{1, 0}, place{2, 0}, 0},
		{"outside packed range", place{30000, -30000}, place{30002, -29998}, place{30000, -29998}, place{30002, -30000}, crossCost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := draftOf([]place{tc.a, tc.b, tc.c, tc.d}, [2]pieceIndex{0, 1}, [2]pieceIndex{2, 3})
			if got := d.addCrossings([]joinIndex{0}, 0, crossCost); got != tc.want {
				t.Fatalf("crossing cost %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDraftJoinsOverPiece(t *testing.T) {
	for _, tc := range []struct {
		name        string
		piece, p, q place
		want        int
	}{
		{"inside flat join", place{1, 0}, place{0, 0}, place{2, 0}, 1},
		{"inside steep join", place{0, 1}, place{0, 2}, place{0, 0}, 1},
		{"inside diagonal join", place{1, 1}, place{0, 0}, place{2, 2}, 1},
		{"beside diagonal join", place{1, 2}, place{0, 0}, place{3, 3}, 0},
		{"beyond flat join", place{3, 0}, place{0, 0}, place{2, 0}, 0},
		{"outside packed range", place{30001, -30000}, place{30000, -30000}, place{30002, -30000}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := draftOf([]place{tc.piece, tc.p, tc.q}, [2]pieceIndex{1, 2})
			if got := d.joinsOver(0); got != tc.want {
				t.Fatalf("%d joins over the piece, want %d", got, tc.want)
			}
		})
	}
}

func draftOf(at []place, ends ...[2]pieceIndex) *draft {
	d := &draft{at: at, ends: ends, boxes: make([]box, len(ends)), next: newBitRows(1, len(ends))}
	for i := range ends {
		d.span([]joinIndex{joinIndex(i)})
	}
	return d
}

func TestBoardKeepsOccupantsAcrossGrowth(t *testing.T) {
	var b board
	places := []place{{0, 0}, {45, 1}, {-27, 2}, {0, -51}, {46, 63}, {-71, -65}}
	for i, p := range places {
		if b.on(p) != noPiece {
			t.Fatalf("new cell %v is occupied", p)
		}
		b.set(p, pieceIndex(i))
	}
	for i, p := range places {
		if got := b.on(p); got != pieceIndex(i) {
			t.Errorf("at %v got %d, want %d", p, got, i)
		}
	}
}
