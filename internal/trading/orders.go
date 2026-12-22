// Package trading turns requests from users into commands for the engine.
package trading

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

var (
	// ErrMarket means that there is no market with this symbol.
	ErrMarket = errors.New("no such market")
	// ErrPrice means that a price isn't a multiple of the tick size.
	ErrPrice = errors.New("invalid price")
	// ErrQuantity means that a quantity isn't a multiple of the lot size.
	ErrQuantity = errors.New("invalid quantity")
	// ErrOrder means that the side or type of an order is unknown.
	ErrOrder = errors.New("invalid order")
	// ErrLeverage means that the leverage is outside the allowed range.
	ErrLeverage = errors.New("invalid leverage")
	// ErrLeverageInUse means that a position or order depends on the leverage.
	ErrLeverageInUse = errors.New("leverage is in use")
	// ErrKeyReused means that an idempotency key came back with another order.
	ErrKeyReused = errors.New("idempotency key used for another order")
	// ErrUnavailable means that the order can't be processed now. Repeating it
	// with the same key is safe.
	ErrUnavailable = errors.New("trading is unavailable")
)

// keyLifetime is how long repeating a request returns the first order.
const keyLifetime = 10 * time.Minute

// Service sends orders to the engine and shows them to their owners.
type Service struct {
	db      *pgxpool.Pool
	redis   *redis.Client
	publish func(context.Context, *exchangev1.Command) error
	engine  exchangev1.EngineQueryServiceClient

	mu       sync.Mutex
	markets  map[string]*exchangev1.Market
	loadedAt time.Time
}

// New returns a trading service.
func New(pool *pgxpool.Pool, rdb *redis.Client, publish func(context.Context, *exchangev1.Command) error, engine exchangev1.EngineQueryServiceClient) *Service {
	return &Service{db: pool, redis: rdb, publish: publish, engine: engine}
}

// NewOrder is an order as a user writes it.
type NewOrder struct {
	Symbol, Side, Type string
	Price              string // Empty for a market order.
	Qty                string
	ReduceOnly         bool
	// Both are empty when the order has none.
	TakeProfit, StopLoss string
}

// Place sends an order to the engine and returns its id. The engine decides
// later whether it accepts the order.
func (s *Service) Place(ctx context.Context, userID uuid.UUID, o NewOrder, key string) (uuid.UUID, error) {
	p, err := s.parse(ctx, o)
	if err != nil {
		return uuid.UUID{}, err
	}
	id, err := s.orderID(ctx, userID, o, key)
	if err != nil {
		return uuid.UUID{}, err
	}
	p.OrderId = id.String()
	return id, s.send(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_PlaceOrder{PlaceOrder: p}})
}

func (s *Service) parse(ctx context.Context, o NewOrder) (*exchangev1.PlaceOrder, error) {
	m, err := s.market(ctx, o.Symbol)
	if err != nil {
		return nil, err
	}
	p := &exchangev1.PlaceOrder{Symbol: o.Symbol, Side: sides[o.Side], Type: types[o.Type], ReduceOnly: o.ReduceOnly}
	if o.Price != "" {
		if p.Price, err = fixed.Parse(o.Price, int(m.GetPriceDecimals())); err != nil || p.Price == 0 {
			return nil, ErrPrice
		}
	}
	if p.Qty, err = fixed.Parse(o.Qty, int(m.GetQtyDecimals())); err != nil {
		return nil, ErrQuantity
	}
	if p.TakeProfit, p.StopLoss, err = parseTriggers(m, o.TakeProfit, o.StopLoss); err != nil {
		return nil, err
	}
	return p, check(m, p)
}

// check finds mistakes that need no knowledge of the user or the book. The
// engine checks everything again.
func check(m *exchangev1.Market, p *exchangev1.PlaceOrder) error {
	isMarket := p.GetType() == exchangev1.OrderType_ORDER_TYPE_MARKET
	switch {
	case SideWord(p.GetSide()) == "" || TypeWord(p.GetType()) == "":
		return ErrOrder
	case isMarket && p.GetPrice() != 0: // The user would expect it to matter.
		return ErrPrice
	case !isMarket && p.GetPrice() <= 0:
		return ErrPrice
	case p.GetQty() <= 0 || p.GetQty() > m.GetMaxQty():
		return ErrQuantity
	case p.GetReduceOnly() && (p.GetTakeProfit() != 0 || p.GetStopLoss() != 0):
		return ErrTrigger // It never opens a position that could need them.
	case !isMarket && !triggersFit(p.GetSide() == exchangev1.Side_SIDE_BUY, p.GetTakeProfit(), p.GetStopLoss(), p.GetPrice()):
		return ErrTrigger
	}
	return nil
}

// orderID returns the id for this key: a new one, or the one from an earlier
// request. The engine ignores an order id that it already knows, so sending it
// again is safe.
func (s *Service) orderID(ctx context.Context, userID uuid.UUID, o NewOrder, key string) (uuid.UUID, error) {
	hash := func(text string) string {
		sum := sha256.Sum256([]byte(text))
		return hex.EncodeToString(sum[:16])
	}
	id := uuid.NewV7()
	value := id.String() + " " + hash(fmt.Sprintf("%#v", o))
	// This stores the value only if the key is new, and returns the old value
	// otherwise. It is one step, so two requests can't both be first.
	old, err := s.redis.SetArgs(ctx, "order-key:"+userID.String()+":"+hash(key), value,
		redis.SetArgs{Mode: "NX", Get: true, TTL: keyLifetime}).Result()
	if errors.Is(err, redis.Nil) {
		return id, nil
	} else if err != nil {
		return uuid.UUID{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	oldID, oldHash, _ := strings.Cut(old, " ")
	if !strings.HasSuffix(value, " "+oldHash) {
		return uuid.UUID{}, ErrKeyReused
	}
	return uuid.Parse(oldID)
}

// Cancel asks the engine to cancel one order.
func (s *Service) Cancel(ctx context.Context, userID, orderID uuid.UUID) error {
	return s.send(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_CancelOrder{
		CancelOrder: &exchangev1.CancelOrder{OrderId: orderID.String()},
	}})
}

// CancelAll asks the engine to cancel all orders in a market, or everywhere
// when symbol is empty.
func (s *Service) CancelAll(ctx context.Context, userID uuid.UUID, symbol string) error {
	if symbol != "" {
		if _, err := s.market(ctx, symbol); err != nil {
			return err
		}
	}
	return s.send(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_CancelAllOrders{
		CancelAllOrders: &exchangev1.CancelAllOrders{Symbol: symbol},
	}})
}

func (s *Service) send(ctx context.Context, cmd *exchangev1.Command) error {
	if err := s.publish(ctx, cmd); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}
