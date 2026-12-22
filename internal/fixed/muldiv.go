package fixed

import "math/bits"

// MulDivFloor returns a × b ÷ c, rounded down. The product may need up to 128
// bits, so a × b can't overflow in between.
func MulDivFloor(a, b, c int64) (int64, error) {
	quotient, _, err := mulDiv(a, b, c)
	return quotient, err
}

// MulDivCeil returns a × b ÷ c, rounded up.
func MulDivCeil(a, b, c int64) (int64, error) {
	quotient, rest, err := mulDiv(a, b, c)
	if err != nil || rest == 0 {
		return quotient, err
	}
	if quotient+1 < quotient {
		return 0, ErrOverflow
	}
	return quotient + 1, nil
}

func mulDiv(a, b, c int64) (quotient int64, rest uint64, err error) {
	if c == 0 {
		return 0, 0, ErrDivideByZero
	}
	if a < 0 || b < 0 || c < 0 {
		return 0, 0, ErrNegative
	}
	high, low := bits.Mul64(uint64(a), uint64(b))
	// bits.Div64 panics when the answer needs more than 64 bits.
	if high >= uint64(c) {
		return 0, 0, ErrOverflow
	}
	q, r := bits.Div64(high, low, uint64(c))
	if q > 1<<63-1 {
		return 0, 0, ErrOverflow
	}
	return int64(q), r, nil
}
