package treemap

import (
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
)

// Format says how values are written. The zero value writes 1234.5 as 1,234.5.
type Format struct {
	Prefix   string
	Percent  bool // 0.25 is 25%
	Plain    bool // without commas between thousands
	Decimals Decimals
}

// Decimals is the number of digits after the point. The zero value has as many as the value needs.
type Decimals struct {
	fixed bool
	count int
}

// MaxDecimals is the largest number of digits after the point.
const MaxDecimals = 9

// Fixed returns a number of digits after the point that is the same for every value, from 0 to MaxDecimals.
func Fixed(count int) Decimals { return Decimals{fixed: true, count: count} }

func (f Format) check() error {
	if f.Decimals.count < 0 || f.Decimals.count > MaxDecimals {
		return &diagram.InvalidError{Reason: "the number of decimals is not from 0 to " + strconv.Itoa(MaxDecimals)}
	}
	return nil
}

// digits is how many digits of a sum are exact.
const digits = 15

// smallest is the least value that is written without an exponent.
const smallest = 1e-6

func (f Format) write(value float64) string {
	suffix := ""
	if f.Percent {
		value, suffix = value*100, "%"
	}
	written := strconv.FormatFloat(value, 'g', digits, 64)
	switch exact, err := strconv.ParseFloat(written, 64); {
	case f.Decimals.fixed:
		written = strconv.FormatFloat(value, 'f', f.Decimals.count, 64)
	case err == nil && (value == 0 || value >= smallest):
		written = strconv.FormatFloat(exact, 'f', -1, 64)
	}
	if !f.Plain {
		written = grouped(written)
	}
	return f.Prefix + written + suffix
}

func grouped(number string) string {
	whole, rest := number, ""
	if i := strings.IndexAny(number, ".e"); i >= 0 {
		whole, rest = number[:i], number[i:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole + rest
}
