// Package markets reads the settings of the markets.
package markets

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"

	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/fixed"
)

//go:embed markets.json
var source []byte

// eightHours is the usual time between two funding payments, in milliseconds.
const eightHours = 8 * 60 * 60 * 1000

// Default returns the markets in markets.json. The file is part of the program,
// so a mistake in it is found by the tests and can't happen on the server.
func Default() []engine.Market {
	all, err := parse(source)
	if err != nil {
		panic(err)
	}
	return all
}

func parse(data []byte) ([]engine.Market, error) {
	var file []struct {
		Symbol          string    `json:"symbol"`
		IndexPrice      string    `json:"index_price"`
		PriceDecimals   int32     `json:"price_decimals"`
		QtyDecimals     int32     `json:"qty_decimals"`
		MaxOrder        string    `json:"max_order"`
		MaxLeverage     int64     `json:"max_leverage"`
		DefaultLeverage int64     `json:"default_leverage"`
		Maintenance     fixed.PPM `json:"maintenance_ppm"`
		MakerFee        fixed.PPM `json:"maker_fee_ppm"`
		TakerFee        fixed.PPM `json:"taker_fee_ppm"`
		LiquidationFee  fixed.PPM `json:"liquidation_fee_ppm"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&file); err != nil {
		return nil, fmt.Errorf("read markets: %w", err)
	}
	seen := map[string]bool{}
	all := make([]engine.Market, 0, len(file))
	for _, f := range file {
		fail := func(problem string) error { return fmt.Errorf("market %s: %s", f.Symbol, problem) }
		if f.Symbol == "" || seen[f.Symbol] {
			return nil, fail("needs its own symbol")
		}
		seen[f.Symbol] = true
		// One tick times one lot is then 0.0001 USDT, as package fixed expects.
		if f.PriceDecimals < 0 || f.QtyDecimals < 0 || f.PriceDecimals+f.QtyDecimals != 4 {
			return nil, fail("price and quantity need 4 decimals together")
		}
		price, err := fixed.Parse(f.IndexPrice, int(f.PriceDecimals))
		if err != nil || price == 0 {
			return nil, fail("bad index price")
		}
		maxQty, err := fixed.Parse(f.MaxOrder, int(f.QtyDecimals))
		if err != nil || maxQty == 0 {
			return nil, fail("bad maximum order")
		}
		if f.DefaultLeverage < 1 || f.DefaultLeverage > f.MaxLeverage || f.MaxLeverage > 100 {
			return nil, fail("bad leverage")
		}
		if f.Maintenance <= 0 || f.MakerFee < 0 || f.TakerFee < f.MakerFee || f.LiquidationFee < 0 {
			return nil, fail("bad rates")
		}
		all = append(all, engine.Market{
			Symbol: f.Symbol, IndexPrice: fixed.Price(price), PriceDecimals: f.PriceDecimals, QtyDecimals: f.QtyDecimals,
			MaxQty: fixed.Qty(maxQty), MaxLeverage: f.MaxLeverage, DefaultLeverage: f.DefaultLeverage,
			Maintenance: f.Maintenance, MakerFee: f.MakerFee, TakerFee: f.TakerFee, LiquidationFee: f.LiquidationFee,
			FundingEvery: eightHours,
		})
	}
	return all, nil
}
