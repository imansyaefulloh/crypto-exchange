package simulator

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	botFunds    = 20_000_000 * fixed.USDTScale
	botLeverage = 1
	checkFunds  = time.Minute
)

// Funder gives the bots their fake money and sets their leverage.
type Funder struct {
	log     *slog.Logger
	engine  exchangev1.EngineQueryServiceClient
	publish func(context.Context, *exchangev1.Command) error
	markets []Market
}

// NewFunder returns a funder that asks the engine first and only then acts.
func NewFunder(log *slog.Logger, engine exchangev1.EngineQueryServiceClient, publish func(context.Context, *exchangev1.Command) error, markets []Market) *Funder {
	return &Funder{log: log, engine: engine, publish: publish, markets: markets}
}

// WaitUntilReady prepares the bots until all of them can trade.
func (f *Funder) WaitUntilReady(ctx context.Context, bots ...uuid.UUID) {
	for _, bot := range bots {
		for ctx.Err() == nil {
			ready, err := f.prepare(ctx, bot)
			if ready {
				break
			}
			if err != nil {
				f.log.WarnContext(ctx, "couldn't prepare a bot, will retry", "bot", bot, "error", err)
			}
			pause(ctx, retryEvery)
		}
	}
}

// Run refills the bots until ctx is cancelled.
func (f *Funder) Run(ctx context.Context, bots ...uuid.UUID) error {
	for ctx.Err() == nil {
		pause(ctx, checkFunds)
		for _, bot := range bots {
			if _, err := f.prepare(ctx, bot); err != nil && ctx.Err() == nil {
				f.log.WarnContext(ctx, "couldn't check a bot", "bot", bot, "error", err)
			}
		}
	}
	return nil
}

// prepare reports whether a bot can trade. If something is missing, it asks the
// engine for it, and the next call sees the result.
func (f *Funder) prepare(ctx context.Context, bot uuid.UUID) (ready bool, err error) {
	account, err := f.engine.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: bot.String()})
	if err != nil {
		return false, fmt.Errorf("ask engine: %w", err)
	}
	ready = true
	leverage := map[string]int64{}
	for _, m := range account.GetMarkets() {
		leverage[m.GetSymbol()] = m.GetLeverage()
	}
	for _, m := range f.markets {
		if leverage[m.Symbol] != botLeverage {
			ready = false
			if err := f.publish(ctx, &exchangev1.Command{UserId: bot.String(), Action: &exchangev1.Command_SetLeverage{
				SetLeverage: &exchangev1.SetLeverage{Symbol: m.Symbol, Leverage: botLeverage},
			}}); err != nil {
				return false, err
			}
		}
	}

	money := fixed.USDT(account.GetAvailable() + account.GetInOrders())
	for _, p := range account.GetPositions() {
		money += fixed.USDT(p.GetMargin())
	}
	if money >= botFunds/2 {
		return ready, nil
	}
	// The engine ignores a deposit id that it already knows. With one id per
	// hour, a restart at a bad moment can't pay twice.
	id := fmt.Sprintf("bot-funds %s %s", bot, time.Now().UTC().Format("2006-01-02T15"))
	return false, f.publish(ctx, &exchangev1.Command{UserId: bot.String(), Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: id, Amount: int64(botFunds - money)},
	}})
}
