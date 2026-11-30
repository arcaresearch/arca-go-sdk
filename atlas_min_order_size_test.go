package arca

import (
	"context"
	"testing"
)

// The minimum order size respects a market's own minimum quantity (an ATLAS
// market's MinOrderSize, one lot), for every order; a market without one
// (Hyperliquid) is unchanged.
func TestMinOrderSizeRespectsTheVenuesMinimumQuantity(t *testing.T) {
	a := &Arca{}
	atlas := &Market{Name: "gll:4294967297", SzDecimals: 4, MinOrderNotionalUsd: 10, MinOrderSize: "0.0005"}
	hl := &Market{Name: "hl:0:BTC", SzDecimals: 4, MinOrderNotionalUsd: 10}
	for _, c := range []struct {
		m          *Market
		reduceOnly bool
		want       string
	}{{atlas, false, "0.0005"}, {atlas, true, "0.0005"}, {hl, false, "0.0002"}, {hl, true, "0.0001"}} {
		got, err := a.MinOrderSize(context.Background(), MinOrderSizeOptions{Market: c.m, Price: "60000", ReduceOnly: c.reduceOnly})
		if err != nil || got.MinSize != c.want {
			t.Errorf("%s reduceOnly=%v: %q %v, want %s", c.m.Name, c.reduceOnly, got.MinSize, err, c.want)
		}
	}
}
