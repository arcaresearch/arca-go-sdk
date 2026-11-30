package arca

import (
	"encoding/json"
	"os"
	"testing"
)

// One call rounds an order's price for both venues: Hyperliquid's rule where
// the market has no tick, the tick where it has one. Shared vectors with the
// TypeScript, Swift and Kotlin SDKs (sdk/testdata/order-price/reference.py).
func TestNormalizedOrderPriceMatchesTheSharedVectors(t *testing.T) {
	raw, err := os.ReadFile("../testdata/order-price/vectors.json")
	if err != nil {
		t.Skipf("vectors not present: %v", err)
	}
	var file struct {
		Cases []struct {
			Name     string  `json:"name"`
			Market   Market  `json:"market"`
			Price    string  `json:"price"`
			Expected *string `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		got, ok := NormalizedOrderPrice(c.Market, c.Price)
		if c.Expected == nil {
			if ok {
				t.Errorf("%s: want none, got %s", c.Name, got)
			}
			continue
		}
		if !ok || got != *c.Expected {
			t.Errorf("%s: got %q %v, want %s", c.Name, got, ok, *c.Expected)
		}
	}
}
