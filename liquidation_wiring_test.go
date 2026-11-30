package arca

import (
	"math"
	"strconv"
	"testing"
)

// The liquidation estimate wired into an ATLAS state, on the fixture the
// platform's route code writes once Arca holds a reading with the venue's
// margin figures (sdk/testdata/atlas-exchange-reads/state-with-figures.json),
// with the market's tiers as market metadata serves them.
func TestWithLiquidationEstimatesOnAnAtlasState(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state-with-figures", &state)
	cap := int64(5000000)
	markets := map[string]Market{"gll:4294967297": {Name: "gll:4294967297", TakerFeeRate: "0.00045",
		MarginTiers: []MaintenanceMarginTier{{NotionalCapUSD: &cap, IMRBps: 250, MMRBps: 125}, {IMRBps: 500, MMRBps: 250}}}}

	// Check 1: at the state's own mark (entry + open P&L / size), the tiered
	// maintenance the SDK computes reproduces the served
	// maintenanceMarginRequired, and the buffer the estimate solves from
	// equals the ledger's cross buffer (cross USDT + open P&L - maintenance),
	// one computation at the same marks. The venue's maintenanceBuffer is not
	// the reference: its marks and reading time are its own.
	p := state.Positions[0]
	size, _ := strconv.ParseFloat(p.Size, 64)
	entry, _ := strconv.ParseFloat(p.EntryPrice, 64)
	pnl, _ := strconv.ParseFloat(*p.UnrealizedPnl, 64)
	mark := entry + pnl/size
	cash, _ := strconv.ParseFloat(state.MarginSummary.CrossUsdtQuantity, 64)
	mm, _ := progressiveMaintenance(markets[p.Market].MarginTiers, size*mark)
	servedMM, _ := strconv.ParseFloat(state.MarginSummary.MaintenanceMarginRequired, 64)
	if math.Abs(mm-servedMM) > 1e-9 {
		t.Fatalf("tiered maintenance %v, served %v", mm, servedMM)
	}
	totalPnl, _ := strconv.ParseFloat(state.MarginSummary.TotalUnrealizedPnl, 64)
	if got, ledger := cash+size*(mark-entry)-mm, cash+totalPnl-servedMM; math.Abs(got-ledger) > 1e-9 {
		t.Fatalf("computed buffer %v, the ledger's %v", got, ledger)
	}

	// At the reading's mark (no mids): Hyperliquid's one-tier formula,
	// 60000 - 45 / (0.02 x (1 - 0.0125)).
	got := WithLiquidationEstimates(state, markets, nil)
	want := 60000 - 45/(0.02*(1-0.0125))
	if v, _ := strconv.ParseFloat(strDeref(got.Positions[0].LiquidationPrice), 64); math.Abs(v-want) > 1e-6 {
		t.Fatalf("liquidation price %v, want %v", strDeref(got.Positions[0].LiquidationPrice), want)
	}
	// It moves with the mark: at 61000 the buffer grows by 0.02 x 1000 less
	// the extra maintenance, and the price follows.
	moved := WithLiquidationEstimates(state, markets, map[string]string{"gll:4294967297": "61000"})
	buffer := 40 + 0.02*(61000-59000) - 0.02*61000*0.0125
	want = 61000 - buffer/(0.02*(1-0.0125))
	if v, _ := strconv.ParseFloat(strDeref(moved.Positions[0].LiquidationPrice), 64); math.Abs(v-want) > 1e-6 {
		t.Fatalf("liquidation price at 61000: %v, want %v", strDeref(moved.Positions[0].LiquidationPrice), want)
	}
	if state.Positions[0].LiquidationPrice != nil {
		t.Fatal("the input state was changed")
	}

	// Without crossUsdtQuantity (the venue's figures did not confirm the
	// arithmetic) or without the market's tiers: nothing is estimated.
	var bare ExchangeState
	loadAtlasRead(t, "state", &bare)
	if WithLiquidationEstimates(bare, markets, map[string]string{"gll:4294967297": "61000"}).Positions[0].LiquidationPrice != nil {
		t.Fatal("estimated without crossUsdtQuantity")
	}
	if WithLiquidationEstimates(state, map[string]Market{}, nil).Positions[0].LiquidationPrice != nil {
		t.Fatal("estimated without tiers")
	}
	// A Hyperliquid state is returned as it came.
	hl := state
	hl.StateSource = ""
	if WithLiquidationEstimates(hl, markets, nil).Positions[0].LiquidationPrice != nil {
		t.Fatal("a Hyperliquid state was given an ATLAS estimate")
	}
}
