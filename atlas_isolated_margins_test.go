package arca

import "testing"

// On an ATLAS state with an isolated position the served margins count the
// cross book only while equity counts the isolated pools: they become
// unknown. A cross-only ATLAS state and a Hyperliquid state keep them.
func TestAtlasMarginsAreUnknownWithAnIsolatedPosition(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state-with-figures", &state)
	if got := WithoutCrossOnlyMarginsForAtlas(state); got.MarginSummary.InitialMarginUsed != "30.54" || got.MarginSummary.MaintenanceMarginRequired != "15" {
		t.Fatalf("cross-only ATLAS state lost its margins: %+v", got.MarginSummary)
	}
	isolated := state
	isolated.Positions = append([]SimPosition(nil), state.Positions...)
	isolated.Positions[0].MarginMode = MarginModeIsolated
	got := WithoutCrossOnlyMarginsForAtlas(isolated)
	if got.MarginSummary.InitialMarginUsed != "" || got.MarginSummary.MaintenanceMarginRequired != "" || got.MarginSummary.Equity != "60" || got.MarginSummary.MaintenanceBuffer != "45" {
		t.Fatalf("isolated ATLAS state: %+v", got.MarginSummary)
	}
	hl := isolated
	hl.StateSource = ""
	if WithoutCrossOnlyMarginsForAtlas(hl).MarginSummary.InitialMarginUsed != "30.54" {
		t.Fatal("a Hyperliquid state lost its margins")
	}
}
