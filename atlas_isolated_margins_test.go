package arca

import "testing"

// Arca serves an ATLAS account's crossMarginSummary when every position is
// known to be cross. With positions and no cross summary (an isolated
// position, or one whose mode no reading has given) the served margins count
// the cross book only while equity counts the isolated pools: they become
// unknown. A state with the cross summary, one with no positions, and a
// Hyperliquid state keep them.
func TestAtlasMarginsAreUnknownWithoutACrossSummary(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state-with-figures", &state)
	if state.CrossMarginSummary == nil {
		t.Fatal("the cross-only fixture carries no crossMarginSummary")
	}
	if got := WithoutCrossOnlyMarginsForAtlas(state); got.MarginSummary.InitialMarginUsed != "30.54" || got.MarginSummary.MaintenanceMarginRequired != "15" {
		t.Fatalf("cross-only ATLAS state lost its margins: %+v", got.MarginSummary)
	}
	isolated := state
	isolated.CrossMarginSummary = nil
	isolated.Positions = append([]SimPosition(nil), state.Positions...)
	isolated.Positions[0].MarginMode = MarginModeIsolated
	got := WithoutCrossOnlyMarginsForAtlas(isolated)
	if got.MarginSummary.InitialMarginUsed != "" || got.MarginSummary.MaintenanceMarginRequired != "" || got.MarginSummary.Equity != "60" || got.MarginSummary.MaintenanceBuffer != "45" {
		t.Fatalf("isolated ATLAS state: %+v", got.MarginSummary)
	}
	unknownMode := state
	unknownMode.CrossMarginSummary = nil
	if got := WithoutCrossOnlyMarginsForAtlas(unknownMode); got.MarginSummary.InitialMarginUsed != "" {
		t.Fatalf("a position whose mode no reading has given kept the margins: %+v", got.MarginSummary)
	}
	flat := unknownMode
	flat.Positions = nil
	if WithoutCrossOnlyMarginsForAtlas(flat).MarginSummary.InitialMarginUsed != "30.54" {
		t.Fatal("an ATLAS state with no positions lost its margins")
	}
	hl := isolated
	hl.StateSource = ""
	if WithoutCrossOnlyMarginsForAtlas(hl).MarginSummary.InitialMarginUsed != "30.54" {
		t.Fatal("a Hyperliquid state lost its margins")
	}
}
