package candles

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/gen/db"
)

const (
	// MaxCandles limits a request. The database reads exactly this range, so it
	// never has to look at a whole year.
	MaxCandles = 1000
	maxTrades  = 50
)

// Service reads candles and trades. Create it with New.
type Service struct {
	db   *pgxpool.Pool
	live *live
}

// New returns a service that has no live candles before Start.
func New(pool *pgxpool.Pool) *Service {
	return &Service{db: pool, live: newLive()}
}

// Position says how far the saved data goes.
type Position struct{ Record, Command int64 }

// Start loads the newest candles. The caller must then add every trade after
// the returned position. Both come from the same moment, so no trade is missed
// and none counts twice.
func (s *Service) Start(ctx context.Context, symbols []string) (Position, error) {
	position := Position{Record: -1, Command: -1}
	var saved []Candle
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		p, err := q.LookAtEventProgress(ctx, "worker")
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read progress: %w", err)
		} else if err == nil {
			position = Position{Record: p.RecordOffset, Command: p.CommandOffset}
		}
		for _, symbol := range symbols {
			last, err := q.LastTradeTime(ctx, symbol)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			} else if err != nil {
				return fmt.Errorf("read the last trade: %w", err)
			}
			for _, interval := range Intervals {
				end := last.UTC().Truncate(interval.Length).Add(interval.Length)
				found, err := load(ctx, q, symbol, interval, end, 2)
				if err != nil {
					return err
				}
				saved = append(saved, found...)
			}
		}
		return nil
	})
	if err != nil {
		return Position{}, fmt.Errorf("load candles: %w", err)
	}
	s.live.seed(saved)
	return position, nil
}

// Add adds a trade to the live candles. Bought says whether the taker was the
// buyer. It returns candles that have ended.
func (s *Service) Add(symbol string, price, qty int64, bought bool, at time.Time) []Candle {
	return s.live.add(symbol, price, qty, bought, at)
}

// Changed returns the current candles that changed since the last call.
func (s *Service) Changed() []Candle { return s.live.changed() }

// History returns the candles of the last n intervals before a time, oldest
// first. Without a time, it ends with the current candle. Intervals without a
// trade have no candle.
func (s *Service) History(ctx context.Context, symbol string, interval Interval, before time.Time, n int) ([]Candle, error) {
	recent := s.live.recent(symbol, interval.Name)
	if before.IsZero() {
		if len(recent) == 0 {
			return nil, nil // There has never been a trade.
		}
		before = recent[len(recent)-1].Start.Add(interval.Length)
	}
	from := before.Add(-time.Duration(n) * interval.Length)
	saved, err := load(ctx, db.New(s.db), symbol, interval, before, n)
	if err != nil {
		return nil, err
	}
	recent = slices.DeleteFunc(recent, func(c Candle) bool { return c.Start.Before(from) || !c.Start.Before(before) })
	return merge(saved, recent), nil
}

func load(ctx context.Context, q *db.Queries, symbol string, interval Interval, before time.Time, n int) ([]Candle, error) {
	rows, err := q.ListCandles(ctx, db.ListCandlesParams{
		Symbol: symbol, Interval: interval.Name, FromTime: before.Add(-time.Duration(n) * interval.Length), BeforeTime: before,
		// The time can be in the middle of a candle, which needs all of its parts.
		Part: interval.part(), Length: pgtype.Interval{Microseconds: interval.Length.Microseconds(), Valid: true}, PartsBefore: before.Add(interval.Length),
	})
	if err != nil {
		return nil, fmt.Errorf("read candles: %w", err)
	}
	candles := make([]Candle, 0, len(rows))
	for _, r := range rows {
		candles = append(candles, Candle{
			Symbol: symbol, Interval: interval.Name, Start: r.Start.UTC(), Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume, Bought: r.Bought,
		})
	}
	return candles, nil
}

// Trades returns the newest public trades, newest first.
func (s *Service) Trades(ctx context.Context, symbol string) ([]db.Trade, error) {
	trades, err := db.New(s.db).ListTrades(ctx, db.ListTradesParams{Symbol: symbol, PageSize: maxTrades})
	if err != nil {
		return nil, fmt.Errorf("read trades: %w", err)
	}
	return trades, nil
}
