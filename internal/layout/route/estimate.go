package route

// axisCosts tabulates the original rectangle-distance calculation once per row or column. The router
// reuses the storage across searches; only the target and stride determine these unscaled distances.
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

// remainingCost preserves the rectangle heuristic exactly, including zero within the target and an
// entrance cost that is not multiplied by haste. Positive strides make zero distance mean inside.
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
