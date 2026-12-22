package runner

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/platform"
)

// metrics counts what the engine does. The engine itself knows nothing about
// this, so its results can't depend on it.
//
// Labels never contain user or order ids. Prometheus keeps every combination of
// labels in memory, so a label must have only a few possible values.
type metrics struct {
	duration     *prometheus.HistogramVec
	position     platform.KafkaPosition
	trades       *prometheus.CounterVec
	volume       *prometheus.CounterVec
	liquidations *prometheus.CounterVec
	triggers     *prometheus.CounterVec
	openInterest *prometheus.GaugeVec
}

var triggerNames = map[exchangev1.TriggerKind]string{
	exchangev1.TriggerKind_TRIGGER_KIND_TAKE_PROFIT: "take_profit",
	exchangev1.TriggerKind_TRIGGER_KIND_STOP_LOSS:   "stop_loss",
}

func newMetrics(reg prometheus.Registerer, markets []engine.Market) *metrics {
	perMarket := []string{"market"}
	m := &metrics{
		position: platform.NewKafkaPosition(reg),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "engine_command_duration_seconds", Help: "Time the engine takes for one command.",
			Buckets: prometheus.ExponentialBuckets(1e-6, 4, 10), // From 1 microsecond to 0.26 seconds.
		}, []string{"command"}),
		trades:       prometheus.NewCounterVec(prometheus.CounterOpts{Name: "trades_total", Help: "Trades made."}, perMarket),
		volume:       prometheus.NewCounterVec(prometheus.CounterOpts{Name: "trade_volume_usdt_total", Help: "Value of all trades."}, perMarket),
		liquidations: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "liquidations_total", Help: "Positions closed by force."}, perMarket),
		triggers: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "triggers_fired_total", Help: "Positions closed by a take-profit or stop-loss.",
		}, []string{"market", "kind"}),
		openInterest: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "open_interest_usdt", Help: "Value of all long positions, which always equals that of the short ones.",
		}, perMarket),
	}
	reg.MustRegister(m.duration, m.trades, m.volume, m.liquidations, m.triggers, m.openInterest)
	// Start at zero. Otherwise Prometheus would miss the first liquidation,
	// because it can only see a number change after it has seen it once.
	for _, market := range markets {
		m.trades.WithLabelValues(market.Symbol)
		m.volume.WithLabelValues(market.Symbol)
		m.liquidations.WithLabelValues(market.Symbol)
		for _, kind := range triggerNames {
			m.triggers.WithLabelValues(market.Symbol, kind)
		}
	}
	return m
}

// applied counts one new command and its results.
func (m *metrics) applied(cmd *exchangev1.Command, took time.Duration, events *exchangev1.Events) {
	m.duration.WithLabelValues(commandName(cmd)).Observe(took.Seconds())
	if events == nil {
		return
	}
	m.position.Set(events.GetTimeMs())
	for _, ev := range events.GetEvents() {
		switch kind := ev.GetKind().(type) {
		case *exchangev1.Event_Trade:
			t := kind.Trade
			m.trades.WithLabelValues(t.GetSymbol()).Inc()
			m.volume.WithLabelValues(t.GetSymbol()).Add(usdt(fixed.Price(t.GetPrice()), fixed.Qty(t.GetQty())))
		case *exchangev1.Event_LiquidationChanged:
			if l := kind.LiquidationChanged; l.GetFinished() {
				m.liquidations.WithLabelValues(l.GetSymbol()).Inc()
			}
		case *exchangev1.Event_TriggerChanged:
			if t := kind.TriggerChanged; t.GetStatus() == exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED {
				m.triggers.WithLabelValues(t.GetSymbol(), triggerNames[t.GetKind()]).Inc()
			}
		}
	}
}

// positions measures the open positions. It visits every account, so it runs
// only now and then.
func (m *metrics) positions(e *engine.Engine) {
	marks := map[string]fixed.Price{}
	for _, market := range e.MarketViews() {
		marks[market.Symbol] = market.Mark
	}
	for _, o := range e.OpenInterest() {
		m.openInterest.WithLabelValues(o.Symbol).Set(usdt(marks[o.Symbol], o.Long))
	}
}

// commandName returns the name from the .proto file, such as "place_order".
func commandName(cmd *exchangev1.Command) string {
	msg := cmd.ProtoReflect()
	field := msg.WhichOneof(msg.Descriptor().Oneofs().ByName("action"))
	if field == nil {
		return "unknown"
	}
	return string(field.Name())
}

// usdt returns a value for a chart, where small rounding errors don't matter.
// Never use it for money.
func usdt(price fixed.Price, qty fixed.Qty) float64 {
	return float64(price) * float64(qty) / 10_000
}
