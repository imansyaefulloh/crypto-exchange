// Package fixed holds exact numbers for prices, quantities, and money.
//
// A float can't represent 0.1 exactly, and tiny errors add up to missing
// money. Here every value is a whole number of its smallest unit instead.
package fixed

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// These are separate types, so the compiler refuses to add a price to a
// quantity.
type (
	// Price counts ticks, the smallest price step of a market.
	Price int64
	// Qty counts lots, the smallest quantity step of a market.
	Qty int64
	// USDT counts millionths of a USDT.
	USDT int64
	// PPM is a rate in parts per million. A fee of 0.05% is 500.
	PPM int64
)

const (
	// USDTDecimals is the number of digits after the point in money.
	USDTDecimals = 6
	// USDTScale is one whole USDT.
	USDTScale = 1_000_000
	// PPMScale is a rate of 100%.
	PPMScale = 1_000_000
	// unitValue is one tick times one lot. Every market must be set up so that
	// this is 0.0001 USDT, which makes the value of a trade exact.
	unitValue = 100
)

var (
	// ErrOverflow means a result doesn't fit in 64 bits.
	ErrOverflow = errors.New("number is too large")
	// ErrDivideByZero means a calculation divided by zero.
	ErrDivideByZero = errors.New("division by zero")
	// ErrNegative means a calculation got a negative number it can't use.
	ErrNegative = errors.New("number is negative")
)

// Notional returns the value of a trade: price times quantity.
func Notional(p Price, q Qty) (USDT, error) {
	units, err := MulDivFloor(int64(p), int64(q), 1)
	if err != nil {
		return 0, err
	}
	value, err := MulDivFloor(units, unitValue, 1)
	return USDT(value), err
}

// Parse reads a decimal such as "1.50" and returns it in units of
// 10^-decimals. It refuses anything it can't represent exactly.
func Parse(text string, decimals int) (int64, error) {
	whole, fraction, hasPoint := strings.Cut(text, ".")
	fraction = strings.TrimRight(fraction, "0")
	if hasPoint && strings.HasSuffix(text, ".") || len(fraction) > decimals || !allDigits(whole) || (fraction != "" && !allDigits(fraction)) {
		return 0, fmt.Errorf("%q is not a number with up to %d decimals", text, decimals)
	}
	value, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", decimals-len(fraction)), 10, 64)
	if err != nil {
		return 0, ErrOverflow
	}
	return value, nil
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// Format is the opposite of Parse.
func Format(value int64, decimals int) string {
	digits, sign := strconv.FormatInt(value, 10), ""
	if value < 0 {
		digits, sign = digits[1:], "-"
	}
	if decimals == 0 {
		return sign + digits
	}
	if missing := decimals + 1 - len(digits); missing > 0 {
		digits = strings.Repeat("0", missing) + digits
	}
	point := len(digits) - decimals
	return sign + digits[:point] + "." + digits[point:]
}

func (u USDT) String() string { return Format(int64(u), USDTDecimals) }
