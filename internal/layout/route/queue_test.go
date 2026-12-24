package route

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// A flat multiset provides the queue's specification independently of buckets,
// heaps, insertion order, and duplicate representation. Its minimum is exactly
// the original queue's documented order: estimate first, then state.
func popMinimum(entries *[]entry) entry {
	i := 0
	for j, e := range *entries {
		if e < (*entries)[i] {
			i = j
		}
	}
	last := len(*entries) - 1
	e := (*entries)[i]
	(*entries)[i] = (*entries)[last]
	*entries = (*entries)[:last]
	return e
}

func checkQueueEntries(t *testing.T, q *queue, want []entry) {
	t.Helper()
	if q.size != len(want) {
		t.Fatalf("queue size = %d, want %d", q.size, len(want))
	}
	gotStates := q.unordered()
	wantStates := make([]state, len(want))
	for i, e := range want {
		wantStates[i] = e.state()
	}
	slices.Sort(gotStates)
	slices.Sort(wantStates)
	if !slices.Equal(gotStates, wantStates) {
		t.Fatalf("unordered lost or duplicated states: got %v, want %v", gotStates, wantStates)
	}
}

func TestQueuePreservesTotalOrder(t *testing.T) {
	var q queue
	q.reset(100)
	var want []entry
	push := func(estimate cost, s state) {
		q.push(estimate, s)
		want = append(want, newEntry(estimate, s))
	}
	pop := func() {
		t.Helper()
		got, expected := q.pop(), popMinimum(&want)
		if got != expected {
			t.Fatalf("pop = (%d,%d), want (%d,%d)", got.estimate(), got.state(), expected.estimate(), expected.state())
		}
	}
	// Include duplicate entries, duplicate states at stale estimates, the
	// largest state value, and estimates in multiple far-heap windows.
	for i := range 1024 {
		push(120, state((i*79)%137))
		push(100+cost(i%67), state(i%211))
	}
	push(120, state(1<<stateBits-1))
	push(100+maxSpan-1, 1)
	push(100+maxSpan, 2)
	push(100+5*maxSpan, 3)
	for len(want) > 0 && q.limit < 120 {
		pop()
	}
	// Newly discovered entries can precede the active batch's estimate, or
	// split its state order. They must merge with it without losing duplicates.
	push(90, 99)
	push(120, 0)
	push(120, 0)
	push(120, 73)
	push(120, state(1<<stateBits-1))
	checkQueueEntries(t, &q, want)
	for len(want) > 0 {
		pop()
	}
	checkQueueEntries(t, &q, want)
}

func TestQueueMixedOperations(t *testing.T) {
	random := rand.New(rand.NewPCG(47, 91))
	var q queue
	var want []entry
	q.reset(300)
	for operation := range 12000 {
		switch action := random.IntN(100); {
		case action == 0:
			q.reset(cost(random.IntN(maxSpan * 2)))
			want = want[:0]
		case len(want) == 0 || action < 61:
			// Some estimates are below the active limit, others cross both
			// the allocated bucket span and the far-heap horizon.
			estimate := cost(random.IntN(maxSpan * 5))
			if action%3 == 0 {
				estimate = max(0, q.limit+cost(random.IntN(9))-4)
			}
			s := state(random.IntN(64)) // deliberately many duplicates
			q.push(estimate, s)
			want = append(want, newEntry(estimate, s))
		default:
			got, expected := q.pop(), popMinimum(&want)
			if got != expected {
				t.Fatalf("operation %d: pop = (%d,%d), want (%d,%d)", operation, got.estimate(), got.state(), expected.estimate(), expected.state())
			}
		}
		if operation%97 == 0 {
			checkQueueEntries(t, &q, want)
		}
	}
	for len(want) > 0 {
		got, expected := q.pop(), popMinimum(&want)
		if got != expected {
			t.Fatalf("final drain: pop = (%d,%d), want (%d,%d)", got.estimate(), got.state(), expected.estimate(), expected.state())
		}
	}
	checkQueueEntries(t, &q, want)
}

func TestQueuePreservesReprioritization(t *testing.T) {
	var q queue
	q.reset(0)
	var want []entry
	for i := range 2048 {
		s := state(i % 213)
		estimate := cost(i%31)*maxSpan + cost(i%7)
		q.push(estimate, s)
		want = append(want, newEntry(estimate, s))
	}
	for _, haste := range []cost{4, 16, 64, 256} {
		for range min(113, len(want)) {
			got, expected := q.pop(), popMinimum(&want)
			if got != expected {
				t.Fatalf("haste %d: pop = (%d,%d), want (%d,%d)", haste, got.estimate(), got.state(), expected.estimate(), expected.state())
			}
		}
		checkQueueEntries(t, &q, want)
		// draw rekeys every waiting occurrence using the state's current
		// distance and a new heuristic, including duplicates and stale entries.
		estimate := func(s state) cost { return 19*cost(s%17) + haste*(cost(s)*23+51) }
		waiting := q.unordered()
		least := unreached
		for _, s := range waiting {
			least = min(least, estimate(s))
		}
		q.reset(least)
		for _, s := range waiting {
			q.push(estimate(s), s)
		}
		for i, e := range want {
			want[i] = newEntry(estimate(e.state()), e.state())
		}
		checkQueueEntries(t, &q, want)
	}
	for len(want) > 0 {
		got, expected := q.pop(), popMinimum(&want)
		if got != expected {
			t.Fatalf("final drain: pop = (%d,%d), want (%d,%d)", got.estimate(), got.state(), expected.estimate(), expected.state())
		}
	}
	checkQueueEntries(t, &q, want)
}
