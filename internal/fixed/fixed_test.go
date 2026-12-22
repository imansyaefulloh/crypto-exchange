package fixed

import (
	"errors"
	"math"
	"math/big"
	"testing"
)

func FuzzMulDiv_MatchesBigIntegers(f *testing.F) {
	f.Add(int64(6_000_000_000), int64(500), int64(1_000_000))
	f.Add(int64(math.MaxInt64), int64(math.MaxInt64), int64(math.MaxInt64))
	f.Add(int64(math.MaxInt64), int64(2), int64(1))
	f.Add(int64(0), int64(5), int64(3))
	f.Fuzz(func(t *testing.T, a, b, c int64) {
		if a < 0 || b < 0 || c <= 0 {
			if _, err := MulDivFloor(a, b, c); err == nil {
				t.Errorf("MulDivFloor(%d, %d, %d) accepted bad input", a, b, c)
			}
			return
		}
		product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
		quotient, rest := new(big.Int).QuoRem(product, big.NewInt(c), new(big.Int))

		floor, err := MulDivFloor(a, b, c)
		check(t, "floor", floor, err, quotient)
		if rest.Sign() > 0 {
			quotient.Add(quotient, big.NewInt(1))
		}
		ceil, err := MulDivCeil(a, b, c)
		check(t, "ceil", ceil, err, quotient)
	})
}

func check(t *testing.T, name string, got int64, err error, want *big.Int) {
	t.Helper()
	if !want.IsInt64() {
		if !errors.Is(err, ErrOverflow) {
			t.Errorf("%s: got %d, %v; want ErrOverflow", name, got, err)
		}
		return
	}
	if err != nil || got != want.Int64() {
		t.Errorf("%s: got %d, %v; want %s", name, got, err, want)
	}
}

func TestMulDiv_DividingByZeroIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := MulDivCeil(1, 1, 0); !errors.Is(err, ErrDivideByZero) {
		t.Errorf("error = %v, want ErrDivideByZero", err)
	}
}

func TestNotional_IsExact(t *testing.T) {
	t.Parallel()
	// 0.1 BTC at 60,000.0 is 600,000 ticks times 100 lots.
	if got, err := Notional(600_000, 100); err != nil || got != 6_000*USDTScale {
		t.Errorf("got %d, %v; want 6000 USDT", got, err)
	}
	if _, err := Notional(math.MaxInt64, 2); !errors.Is(err, ErrOverflow) {
		t.Errorf("error = %v, want ErrOverflow", err)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	good := []struct {
		text     string
		decimals int
		want     int64
	}{
		{"0", 6, 0}, {"1", 6, 1_000_000}, {"1.5", 6, 1_500_000}, {"0.000001", 6, 1},
		{"60000.1", 1, 600_001}, {"60000.10", 1, 600_001}, {"007", 0, 7}, {"9223372036854.775807", 6, math.MaxInt64},
	}
	for _, tt := range good {
		if got, err := Parse(tt.text, tt.decimals); err != nil || got != tt.want {
			t.Errorf("Parse(%q, %d) = %d, %v; want %d", tt.text, tt.decimals, got, err, tt.want)
		}
	}
	for _, text := range []string{
		"", ".", "1.", ".5", "-1", "+1", " 1", "1e3", "1,000", "0x10", "1.0000001",
		"9223372036854.775808", "99999999999999999999", "٣",
	} {
		if got, err := Parse(text, 6); err == nil {
			t.Errorf("Parse(%q) = %d, want an error", text, got)
		}
	}
}

func FuzzFormat_ThenParseGivesTheSameNumber(f *testing.F) {
	f.Add(int64(1), 6)
	f.Add(int64(600_001), 1)
	f.Fuzz(func(t *testing.T, value int64, decimals int) {
		if value < 0 || decimals < 0 || decimals > 18 {
			t.Skip()
		}
		if got, err := Parse(Format(value, decimals), decimals); err != nil || got != value {
			t.Errorf("Format(%d, %d) = %q, which parses to %d, %v", value, decimals, Format(value, decimals), got, err)
		}
	})
}

func TestFormat(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		value    int64
		decimals int
		want     string
	}{
		{1_500_000, 6, "1.500000"}, {-1, 6, "-0.000001"}, {600_001, 1, "60000.1"},
		{7, 0, "7"}, {math.MinInt64, 6, "-9223372036854.775808"},
	} {
		if got := Format(tt.value, tt.decimals); got != tt.want {
			t.Errorf("Format(%d, %d) = %q, want %q", tt.value, tt.decimals, got, tt.want)
		}
	}
}
