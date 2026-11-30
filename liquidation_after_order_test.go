package arca

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// The pre-trade estimate for an ATLAS ticket: the account projected after the
// drafted order, then ATLAS's rule, on the route code's fixture, against the
// shared vectors (sdk/testdata/liquidation-after-order/vectors.json).
func TestEstimateLiquidationPriceAfterOrder(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "liquidation-after-order", "vectors.json"))
	if err != nil {
		t.Skipf("vectors not present: %v", err)
	}
	var vectors struct {
		Markets map[string]Market `json:"markets"`
		Cases   []struct {
			Name             string                `json:"name"`
			Order            LiquidationOrderDraft `json:"order"`
			Expected         *float64              `json:"expected"`
			WithoutCrossUsdt bool                  `json:"withoutCrossUsdt"`
			Hyperliquid      bool                  `json:"hyperliquid"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	var state ExchangeState
	loadAtlasRead(t, "state-with-figures", &state)
	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			in := state
			if c.WithoutCrossUsdt {
				in.MarginSummary.CrossUsdtQuantity = ""
			}
			if c.Hyperliquid {
				in.StateSource = ""
			}
			got, ok := EstimateLiquidationPriceAfterOrder(in, vectors.Markets, c.Order, nil)
			if c.Expected == nil {
				if ok {
					t.Fatalf("want none, got %s", got)
				}
				return
			}
			v, err := strconv.ParseFloat(got, 64)
			if !ok || err != nil || math.Abs(v-*c.Expected) > 1e-6 {
				t.Fatalf("got %q (%v), want %v", got, ok, *c.Expected)
			}
		})
	}
	if state.Positions[0].Size != "0.02" {
		t.Fatal("the input state was changed")
	}
}
