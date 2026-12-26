package route

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestReachedPredecessorRange(t *testing.T) {
	states := maxSquares * int(headings)
	if states > int(predecessorMask) {
		t.Fatalf("%d states need more than %d predecessor values", states, predecessorMask)
	}
	last := stateOf(cell(maxSquares-1), headings-1)
	if last != state(states-1) {
		t.Fatalf("last state is %d, want %d", last, states-1)
	}
	for _, from := range []state{noState, 0, 1, last, state(predecessorMask) - 1} {
		for generation := 1; generation <= 255; generation++ {
			round := reached(generation) * roundStep
			packed := round | reached(from+1)
			if got := packed.from(); got != from {
				t.Fatalf("round %d: predecessor %d became %d", generation, from, got)
			}
			if got := packed & ^predecessorMask; got != round {
				t.Fatalf("predecessor %d changed round %d to %d", from, round, got)
			}
		}
	}
}

func TestReachedKeepsFullCosts(t *testing.T) {
	r := &router{best: make([]cost, 1), reached: make([]reached, 1)}
	for _, d := range []cost{1 << 48, 1 << 55, 1<<63 - 2} {
		r.nextRound()
		if !r.improve(0, noState, d) || r.best[0] != d {
			t.Fatalf("first cost %d was not stored exactly", d)
		}
		for _, worse := range []cost{d, d + 1} {
			if r.improve(0, 0, worse) {
				t.Fatalf("cost %d replaced equal or cheaper cost %d", worse, d)
			}
			if r.best[0] != d || r.reached[0].from() != noState {
				t.Fatal("rejected improvement changed the distance or predecessor")
			}
		}
		if !r.improve(0, 0, d-1) || r.best[0] != d-1 || r.reached[0].from() != 0 {
			t.Fatalf("cheaper cost %d was not stored exactly", d-1)
		}
	}
}

func TestReachedRoundWrapClearsOnlyMetadata(t *testing.T) {
	r := &router{best: make([]cost, 3), reached: make([]reached, 3)}
	r.nextRound()
	r.improve(0, noState, 7)
	for range 254 {
		r.nextRound()
	}
	if r.round != 255*roundStep {
		t.Fatalf("last generation is %d, want %d", r.round, 255*roundStep)
	}
	r.improve(1, 0, 1<<55)
	before := slices.Clone(r.best)
	r.nextRound()
	if r.round != roundStep {
		t.Fatalf("wrapped generation is %d, want %d", r.round, roundStep)
	}
	for s, packed := range r.reached {
		if packed != 0 {
			t.Fatalf("state %d retains metadata %d after wrapping", s, packed)
		}
	}
	if !slices.Equal(r.best, before) {
		t.Fatalf("wrapping changed distances from %v to %v", before, r.best)
	}
	for s, old := range before {
		if !r.improve(state(s), noState, old+100) {
			t.Fatalf("state %d rejected cost %d using a stale cost", s, old+100)
		}
	}
}

func TestReachedMatchesSeparateRecords(t *testing.T) {
	type record struct {
		dist  cost
		from  state
		round int
	}
	const states = 64
	r := &router{best: make([]cost, states), reached: make([]reached, states)}
	want := make([]record, states)
	rng := rand.New(rand.NewPCG(1, 2))
	for round := 1; round <= 700; round++ {
		r.nextRound()
		// Leave some states stale across generation wraps, while testing both rejected and
		// accepted updates to states reached more than once in a round.
		for range 50 {
			s := state(rng.IntN(states))
			from := state(rng.IntN(states+1)) - 1
			d := cost(rng.IntN(32))
			if round%3 == 0 {
				d += 1 << 55
			}
			b := &want[s]
			improves := b.round != round || d < b.dist
			if improves {
				*b = record{d, from, round}
			}
			if got := r.improve(s, from, d); got != improves {
				t.Fatalf("round %d state %d: improve(%d, %d) = %t, want %t", round, s, from, d, got, improves)
			}
			if r.best[s] != b.dist || r.reached[s].from() != b.from {
				t.Fatalf("round %d state %d: got (%d, %d), want (%d, %d)", round, s, r.best[s], r.reached[s].from(), b.dist, b.from)
			}
		}
	}
}

func TestReachedTraceAfterRoundWrap(t *testing.T) {
	const columns, rows = 8, 8
	r := &router{
		columns: columns, rows: rows,
		best: make([]cost, columns*rows*int(headings)), reached: make([]reached, columns*rows*int(headings)),
		delta: [headings]cell{right: 1, down: columns, left: -1, up: -columns},
	}
	for range 256 {
		r.nextRound()
	}
	start := stateOf(r.at(1, 1), right)
	first := stateOf(r.at(4, 1), right)
	second := stateOf(r.at(4, 5), down)
	last := stateOf(r.at(2, 5), left)
	r.improve(start, noState, 1)
	r.improve(first, start, 2)
	r.improve(second, first, 3)
	r.improve(last, second, 4)
	want := []step{
		{r.at(1, 1), arm(right)},
		{r.at(2, 1), flatThrough},
		{r.at(3, 1), flatThrough},
		{r.at(4, 1), arm(left) | arm(down)},
		{r.at(4, 2), steepThrough},
		{r.at(4, 3), steepThrough},
		{r.at(4, 4), steepThrough},
		{r.at(4, 5), arm(up) | arm(left)},
		{r.at(3, 5), flatThrough},
		{r.at(2, 5), arm(right)},
	}
	for _, previous := range [][]step{nil, make([]step, len(want)+1)} {
		if got := r.trace(last, previous); !slices.Equal(got, want) {
			t.Fatalf("trace = %v, want %v", got, want)
		}
	}
}
