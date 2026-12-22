package engine

import (
	"fmt"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// BenchmarkEngine places orders from 100 users around one price. About half of
// them trade. One operation is one order.
func BenchmarkEngine(b *testing.B) {
	e := New(testMarkets)
	users := make([]string, 100)
	offset := int64(0)
	apply := func(cmd *exchangev1.Command) {
		e.Apply(cmd, offset, offset/1000)
		offset++
	}
	for i := range users {
		users[i] = fmt.Sprint("user", i)
		apply(deposit(users[i], fmt.Sprint("d", i), 100_000_000*usdt))
	}
	// Creating the commands isn't the engine's work, so it happens first.
	const batch = 10_000
	commands := make([]*exchangev1.Command, 0, batch)
	next := 0
	refill := func() {
		commands = commands[:0]
		for range batch {
			side, price := buy, 600_000-int64(next*7%20)+8
			if next%2 == 1 {
				side, price = sell, 600_000+int64(next*7%20)-8
			}
			commands = append(commands, limit(users[next*31%len(users)], fmt.Sprint(next), btc, side, price, int64(1+next%5)))
			next++
		}
	}
	b.ReportAllocs()
	used := batch
	for b.Loop() {
		if used == batch {
			b.StopTimer()
			refill()
			used = 0
			b.StartTimer()
		}
		apply(commands[used])
		used++
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "orders/s")
	b.ReportMetric(float64(e.Markets[btc].Trades)/float64(b.N), "trades/order")
}
