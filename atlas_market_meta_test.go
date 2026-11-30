package arca

import (
	"encoding/json"
	"testing"
)

// An ATLAS market's metadata carries the venue's own order and margin rules
// (platform-go's TestEnrichMetaWithDisplayInfo_KeepsAVenuesOwnMinimumNotional
// is the source of this document); a Hyperliquid market carries none of them.
// The decoded tiers feed EstimateLiquidationPrice as they are.
func TestATLASMarketMetaCarriesTheVenuesRules(t *testing.T) {
	var meta struct {
		Universe []Market `json:"universe"`
	}
	if err := json.Unmarshal([]byte(`{"universe":[{"name":"hl:0:BTC","symbol":"BTC","exchange":"hl","index":0,"szDecimals":5,"maxLeverage":40,"onlyIsolated":false,"minOrderNotionalUsd":10},{"name":"gll:4294967297","symbol":"BTC","exchange":"gll","index":0,"szDecimals":5,"maxLeverage":40,"onlyIsolated":false,"minOrderNotionalUsd":25,"tickSize":"1","minOrderSize":"0.00001","takerFeeRate":"0.00045","marginTiers":[{"notionalCapUsd":5000000,"imrBps":250,"mmrBps":125}]}]}`), &meta); err != nil {
		t.Fatal(err)
	}
	hl, atlas := meta.Universe[0], meta.Universe[1]
	if hl.TickSize != "" || hl.MinOrderSize != "" || hl.MarginTiers != nil || hl.TakerFeeRate != "" || hl.MinOrderNotionalUsd != 10 {
		t.Fatalf("hyperliquid market: %+v", hl)
	}
	if atlas.TickSize != "1" || atlas.MinOrderSize != "0.00001" || atlas.TakerFeeRate != "0.00045" || atlas.MinOrderNotionalUsd != 25 ||
		len(atlas.MarginTiers) != 1 || atlas.MarginTiers[0].NotionalCapUSD == nil || *atlas.MarginTiers[0].NotionalCapUSD != 5000000 || atlas.MarginTiers[0].MMRBps != 125 || atlas.MarginTiers[0].IMRBps != 250 {
		t.Fatalf("atlas market: %+v", atlas)
	}
	buffer := "300"
	price, ok := EstimateLiquidationPrice(LiquidationEstimateInput{Side: Long, MarginMode: "cross", Size: "0.02", Mark: "60000", MarginTiers: atlas.MarginTiers, CrossBuffer: &buffer})
	if !ok || price < 44810.12 || price > 44810.13 {
		t.Fatalf("estimate from the decoded tiers: %v %v", price, ok)
	}
}
