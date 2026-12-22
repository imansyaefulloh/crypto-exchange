package runner

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
)

func newTestMetrics() (*metrics, *prometheus.Registry) {
	reg := prometheus.NewRegistry()
	return newMetrics(reg, []engine.Market{{Symbol: "BTCUSDT-PERP"}}), reg
}

func expectMetrics(t *testing.T, reg *prometheus.Registry, want string, names ...string) {
	t.Helper()
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), names...); err != nil {
		t.Error(err)
	}
}

func TestMetrics_CountWhatHappenedInAMarket(t *testing.T) {
	t.Parallel()
	const btc = "BTCUSDT-PERP"
	m, reg := newTestMetrics()

	m.applied(&exchangev1.Command{Action: &exchangev1.Command_PlaceOrder{}}, 50*time.Microsecond, &exchangev1.Events{TimeMs: 1500, Events: []*exchangev1.Event{
		{Kind: &exchangev1.Event_Trade{Trade: &exchangev1.Trade{Symbol: btc, Price: 600_000, Qty: 100}}},
		{Kind: &exchangev1.Event_LiquidationChanged{LiquidationChanged: &exchangev1.LiquidationChanged{Symbol: btc}}},
		{Kind: &exchangev1.Event_LiquidationChanged{LiquidationChanged: &exchangev1.LiquidationChanged{Symbol: btc, Finished: true}}},
		{Kind: &exchangev1.Event_TriggerChanged{TriggerChanged: &exchangev1.TriggerChanged{
			Symbol: btc, Kind: exchangev1.TriggerKind_TRIGGER_KIND_STOP_LOSS, Status: exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED,
		}}},
		{Kind: &exchangev1.Event_TriggerChanged{TriggerChanged: &exchangev1.TriggerChanged{
			Symbol: btc, Kind: exchangev1.TriggerKind_TRIGGER_KIND_TAKE_PROFIT, Status: exchangev1.TriggerStatus_TRIGGER_STATUS_CANCELLED,
		}}},
	}})

	expectMetrics(t, reg, `
# HELP kafka_position_timestamp_seconds When the last handled message was written to Kafka.
# TYPE kafka_position_timestamp_seconds gauge
kafka_position_timestamp_seconds 1.5
# HELP liquidations_total Positions closed by force.
# TYPE liquidations_total counter
liquidations_total{market="BTCUSDT-PERP"} 1
# HELP trade_volume_usdt_total Value of all trades.
# TYPE trade_volume_usdt_total counter
trade_volume_usdt_total{market="BTCUSDT-PERP"} 6000
# HELP trades_total Trades made.
# TYPE trades_total counter
trades_total{market="BTCUSDT-PERP"} 1
# HELP triggers_fired_total Positions closed by a take-profit or stop-loss.
# TYPE triggers_fired_total counter
triggers_fired_total{kind="stop_loss",market="BTCUSDT-PERP"} 1
triggers_fired_total{kind="take_profit",market="BTCUSDT-PERP"} 0
`, "kafka_position_timestamp_seconds", "liquidations_total", "trade_volume_usdt_total", "trades_total", "triggers_fired_total")
}

func TestMetrics_MeasureEachKindOfCommand(t *testing.T) {
	t.Parallel()
	m, reg := newTestMetrics()

	m.applied(&exchangev1.Command{Action: &exchangev1.Command_PlaceOrder{}}, time.Microsecond, nil)
	m.applied(&exchangev1.Command{Action: &exchangev1.Command_IndexTick{}}, time.Microsecond, nil)
	m.applied(&exchangev1.Command{}, time.Microsecond, nil) // An unreadable message.

	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]uint64{}
	for _, family := range families {
		if family.GetName() == "engine_command_duration_seconds" {
			for _, metric := range family.GetMetric() {
				got[metric.GetLabel()[0].GetValue()] = metric.GetHistogram().GetSampleCount()
			}
		}
	}
	if len(got) != 3 || got["place_order"] != 1 || got["index_tick"] != 1 || got["unknown"] != 1 {
		t.Errorf("measured %v, want one of each kind", got)
	}
}

func TestMetrics_HaveNoPositionBeforeTheFirstMessage(t *testing.T) {
	t.Parallel()
	_, reg := newTestMetrics()

	// A zero would look like a delay of more than 50 years.
	if n, err := testutil.GatherAndCount(reg, "kafka_position_timestamp_seconds"); err != nil || n != 0 {
		t.Errorf("got %d values, %v; want none", n, err)
	}
}
