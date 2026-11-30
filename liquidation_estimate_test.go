package arca

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"
)

// The vectors are shared with the TypeScript, Swift and Kotlin SDKs and come
// from an independent reference (sdk/testdata/liquidation-estimate/reference.py),
// checked there against the closed forms.
func TestEstimateLiquidationPriceMatchesTheSharedVectors(t *testing.T) {
	raw, err := os.ReadFile("../testdata/liquidation-estimate/vectors.json")
	if err != nil {
		t.Skipf("vectors not present: %v", err)
	}
	var file struct {
		Tolerance float64 `json:"tolerance"`
		Cases     []struct {
			Name           string                  `json:"name"`
			Side           PositionSide            `json:"side"`
			MarginMode     string                  `json:"marginMode"`
			Size           string                  `json:"size"`
			Mark           string                  `json:"mark"`
			MarginTiers    []MaintenanceMarginTier `json:"marginTiers"`
			CrossBuffer    *string                 `json:"crossBuffer"`
			EntryPrice     *string                 `json:"entryPrice"`
			IsolatedMargin *string                 `json:"isolatedMargin"`
			FeeReserveRate *string                 `json:"feeReserveRate"`
			Expected       *string                 `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 10 {
		t.Fatalf("vector set shrank: %d", len(file.Cases))
	}
	for _, c := range file.Cases {
		got, ok := EstimateLiquidationPrice(LiquidationEstimateInput{Side: c.Side, MarginMode: c.MarginMode, Size: c.Size, Mark: c.Mark,
			MarginTiers: c.MarginTiers, CrossBuffer: c.CrossBuffer, EntryPrice: c.EntryPrice, IsolatedMargin: c.IsolatedMargin, FeeReserveRate: c.FeeReserveRate})
		if c.Expected == nil {
			if ok {
				t.Errorf("%s: want absent, got %v", c.Name, got)
			}
			continue
		}
		want, _ := strconv.ParseFloat(*c.Expected, 64)
		if !ok || math.Abs(got-want) > file.Tolerance*math.Max(1, math.Abs(want)) {
			t.Errorf("%s: got %v (%v), want %v", c.Name, got, ok, want)
		}
	}
}
