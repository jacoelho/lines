package graph

// Fan recognises a single split or merge with distinct leaves.
func Fan[T comparable](boxes, links int, ends func(int) (T, T)) (hub T, inward, ok bool) {
	if links < 3 || links+1 != boxes {
		return hub, false, false
	}
	a, b := ends(0)
	c, _ := ends(1)
	hub, inward = a, a != c
	if inward {
		hub = b
	}
	seen := make(map[T]bool, links)
	for i := range links {
		from, to := ends(i)
		if inward {
			from, to = to, from
		}
		if from != hub || to == hub || seen[to] {
			return hub, false, false
		}
		seen[to] = true
	}
	return hub, inward, true
}
