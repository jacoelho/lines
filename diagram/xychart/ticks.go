package xychart

import (
	"math"
	"strconv"
)

const usualSteps = 5 // steps between them; round ends can add two

// step is the distance between the round numbers of an axis: 1, 2 or 5 times a power of ten.
type step struct {
	digit    float64
	exponent int
}

// stepOf returns the smallest step that divides a range into at most the given number of parts.
func stepOf(r Range, parts int) step {
	raw := (r.To - r.From) / float64(parts)
	s := step{1, int(math.Floor(math.Log10(raw)))}
	for _, digit := range []float64{1, 2, 5} {
		s.digit = digit
		if s.count(raw) <= 1 {
			return s
		}
	}
	return step{1, s.exponent + 1}
}

// count returns how many steps lead from 0 to a value. A value within rounding of a whole step is on it.
func (s step) count(value float64) float64 {
	n := value / s.digit
	if s.exponent < 0 {
		n *= math.Pow10(-s.exponent)
	} else {
		n /= math.Pow10(s.exponent)
	}
	if whole := math.Round(n); math.Abs(n-whole) <= 1e-9*max(1, math.Abs(whole)) {
		return whole
	}
	return n
}

// times returns the value after a number of steps from 0.
func (s step) times(n float64) float64 {
	if s.exponent < 0 {
		return n * s.digit / math.Pow10(-s.exponent)
	}
	return n * s.digit * math.Pow10(s.exponent)
}

type tick struct {
	value float64
	text  string
}

// ticks returns the round numbers inside a range.
func (r Range) ticks(s step) []tick {
	var found []tick
	for n := math.Ceil(s.count(r.From)); n <= math.Floor(s.count(r.To)); n++ {
		value := s.times(n)
		found = append(found, tick{value, strconv.FormatFloat(value+0, 'f', max(0, -s.exponent), 64)})
	}
	return found
}
