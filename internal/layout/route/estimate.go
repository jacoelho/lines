package route

// axisCosts returns, for each row or column, stride times its distance from the range low..high. It reuses
// dst when that is large enough.
func axisCosts(dst []cost, length, low, high int, stride cost) []cost {
	if cap(dst) < length {
		dst = make([]cost, length)
	} else {
		dst = dst[:length]
	}
	for i := range dst {
		dst[i] = stride * cost(max(0, low-i, i-high))
	}
	return dst
}

// remainingCost is zero inside the target, which is the only place without a distance because strides are
// positive. haste does not multiply entrance.
func remainingCost(across, below cost, h heading, haste, entrance cost) cost {
	least := across + below
	if least == 0 {
		return 0
	}
	if h.flat() && below > 0 || !h.flat() && across > 0 {
		least += bendCost
	}
	return least*haste + entrance
}
