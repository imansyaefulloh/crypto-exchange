package simulator

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

var testMarket = Market{Symbol: "BTC", MaxQty: 10_000}

// fakeAccount is the engine as the funder sees it.
type fakeAccount struct {
	exchangev1.EngineQueryServiceClient
	available, margin int64
	leverage          int64
	deposits          map[string]int64
}

func (f *fakeAccount) GetAccount(context.Context, *exchangev1.GetAccountRequest, ...grpc.CallOption) (*exchangev1.GetAccountResponse, error) {
	resp := &exchangev1.GetAccountResponse{Available: f.available, Positions: []*exchangev1.Position{{Symbol: "BTC", Margin: f.margin}}}
	if f.leverage != 0 {
		resp.Markets = []*exchangev1.MarketUse{{Symbol: "BTC", Leverage: f.leverage}}
	}
	return resp, nil
}

func (f *fakeAccount) publish(_ context.Context, cmd *exchangev1.Command) error {
	if l := cmd.GetSetLeverage(); l != nil {
		f.leverage = l.GetLeverage()
	}
	// Like the engine, it ignores a deposit that it already knows.
	if d := cmd.GetDeposit(); d != nil && f.deposits[d.GetDepositId()] == 0 {
		f.deposits[d.GetDepositId()] = d.GetAmount()
		f.available += d.GetAmount()
	}
	return nil
}

func TestFunder_NeverPaysTwice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		account := &fakeAccount{deposits: map[string]int64{}}
		prepare := func() bool {
			ready, err := NewFunder(slog.New(slog.DiscardHandler), account, account.publish, []Market{testMarket}).prepare(t.Context(), MakerID)
			if err != nil {
				t.Fatal(err)
			}
			return ready
		}
		if prepare() {
			t.Error("ready before the engine has confirmed the deposit")
		}
		if !prepare() || account.available != int64(botFunds) || account.leverage != 1 {
			t.Errorf("after the first start: %+v", account)
		}
		account.available = 0 // Our question overtook the deposit, or the engine is behind.
		prepare()
		if account.available != 0 || len(account.deposits) != 1 {
			t.Error("a restart paid the same deposit again")
		}
		time.Sleep(2 * time.Hour)
		account.available, account.margin = int64(botFunds)/4, int64(botFunds)/2
		if prepare(); len(account.deposits) != 1 {
			t.Error("money in positions was forgotten")
		}
		account.margin = 0
		if prepare(); account.available != int64(botFunds) {
			t.Errorf("a low balance became %d, want %d", account.available, botFunds)
		}
	})
}

func TestBotIDsAreDifferent(t *testing.T) {
	t.Parallel()
	if MakerID == NoiseID || MakerID == uuid.Nil() {
		t.Error("bots need their own ids")
	}
}
