package arca

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The ATLAS exchange-read fixtures are written by the platform's own route
// code (sdk/testdata/atlas-exchange-reads/regenerate.sh) and shared with the
// TypeScript, Swift and Kotlin SDKs.
const atlasExchangeReadFixtures = "../testdata/atlas-exchange-reads"

func loadAtlasRead(t *testing.T, name string, out any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(atlasExchangeReadFixtures, name+".json"))
	if err != nil {
		t.Skipf("fixtures not present: %v", err)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// An ATLAS account's reads leave out what Arca has no record of; they decode,
// and what is left out reads as unknown ("" or nil), never as zero.
func TestATLASExchangeReadsDecodeWithFiguresLeftOut(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state", &state)
	if state.StateSource != "atlas_records" || state.MarginSummary.Equity != "41.5" || state.MarginSummary.AvailableToWithdraw != "30" ||
		state.MarginSummary.InitialMarginUsed != "" || state.MarginSummary.TotalUnrealizedPnl != "" {
		t.Fatalf("state: %+v", state.MarginSummary)
	}
	if len(state.Positions) != 1 || state.Positions[0].Market != "gll:4294967297" || state.Positions[0].MarginUsed != "" || state.Positions[0].UnrealizedPnl != nil {
		t.Fatalf("positions: %+v", state.Positions)
	}
	if len(state.OpenOrders) != 2 || state.OpenOrders[0].CreatedAt != "" || state.OpenOrders[0].AvgFillPrice != nil || state.OpenOrders[1].VenueStatus != "accepted" {
		t.Fatalf("open orders: %+v", state.OpenOrders)
	}

	var pending ExchangeState
	loadAtlasRead(t, "state-awaiting-account", &pending)
	if pending.Account.ID != "" || pending.MarginSummary != (SimMarginSummary{}) || len(pending.Positions) != 0 {
		t.Fatalf("an account the venue has not confirmed: %+v", pending)
	}

	var orders OrderListResponse
	loadAtlasRead(t, "orders", &orders)
	if len(orders.Orders) != 2 || orders.Orders[0].PlacedOutsideArca == nil || *orders.Orders[0].PlacedOutsideArca || !*orders.Orders[1].PlacedOutsideArca {
		t.Fatalf("placedOutsideArca: %+v", orders.Orders)
	}
	// The reads serve the values every venue shares; the venue's own word is
	// kept beside them only where it differs.
	arca, outside := orders.Orders[0], orders.Orders[1]
	if arca.Side != Buy || arca.OrderType != "LIMIT" || arca.Status != "OPEN" || arca.TimeInForce != "GTC" || arca.VenueStatus != "" || arca.VenueTimeInForce != "" {
		t.Fatalf("an order in the shared vocabulary: %+v", arca)
	}
	if outside.Status != "PENDING" || outside.VenueStatus != "accepted" || outside.TimeInForce != "ALO" || outside.VenueTimeInForce == "" {
		t.Fatalf("the venue's words beside the shared ones: %+v", outside)
	}

	var positions PositionListResponse
	loadAtlasRead(t, "positions", &positions)
	if len(positions.Positions) != 1 || positions.Positions[0].EntryPrice != "59000" {
		t.Fatalf("positions: %+v", positions)
	}
}

// Re-marking an ATLAS account keeps its summary as served: its margin figures
// are unknown, so recomputing totals would present a guess as a figure.
func TestATLASRevaluationKeepsTheServedSummary(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state", &state)
	got := RevalueExchangeState(state, map[string]string{"gll:4294967297": "61000"})
	if got.MarginSummary != state.MarginSummary {
		t.Fatalf("summary changed: %+v -> %+v", state.MarginSummary, got.MarginSummary)
	}
	if got.Positions[0].UnrealizedPnl == nil || *got.Positions[0].UnrealizedPnl != "40" || got.Positions[0].ReturnOnEquity != nil {
		t.Fatalf("the position is re-marked, its return on equity left unknown: %+v", got.Positions[0])
	}
}
