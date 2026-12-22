package markets

import (
	"strings"
	"testing"
)

func TestDefault_MatchesTheSpec(t *testing.T) {
	t.Parallel()
	all := Default()
	if len(all) != 2 {
		t.Fatalf("got %d markets, want 2", len(all))
	}
	btc, eth := all[0], all[1]
	if btc.IndexPrice != 600_000 || btc.MaxQty != 10_000 || eth.IndexPrice != 300_000 || eth.MaxQty != 20_000 {
		t.Errorf("got %+v and %+v", btc, eth)
	}
}

func TestParse_RefusesBadMarkets(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][2]string{
		"tick times lot isn't 0.0001 USDT": {`"price_decimals": 1`, `"price_decimals": 2`},
		"price between two ticks":          {`"60000"`, `"60000.12"`},
		"unknown setting":                  {`"max_order"`, `"maximum"`},
		"default above the maximum":        {`"default_leverage": 10`, `"default_leverage": 51`},
		"no maintenance margin":            {`"maintenance_ppm": 5000`, `"maintenance_ppm": 0`},
		"the same symbol twice":            {`ETHUSDT`, `BTCUSDT`},
	} {
		if _, err := parse([]byte(strings.Replace(string(source), change[0], change[1], 1))); err == nil {
			t.Errorf("%s: error = nil, want an error", name)
		}
	}
}
