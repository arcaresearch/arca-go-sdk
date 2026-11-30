package arca

import "testing"

// The paper run's check 2: the venue reported a liquidation price of
// -231883.27 for a cross position next to an open isolated one, and the state
// carried it. A zero or negative liquidation price is no price: the read and
// the watch return it as nil, on any venue; a positive one is kept.
func TestANonPositiveLiquidationPriceIsAbsent(t *testing.T) {
	var state ExchangeState
	loadAtlasRead(t, "state-with-figures", &state)
	for _, raw := range []string{"-231883.27", "0", "not a price"} {
		v := raw
		s := state
		s.Positions = append([]SimPosition(nil), state.Positions...)
		s.Positions[0].LiquidationPrice = &v
		if got := WithoutCrossOnlyMarginsForAtlas(s).Positions[0].LiquidationPrice; got != nil {
			t.Fatalf("%q kept as %q", raw, *got)
		}
		hl := s
		hl.StateSource = ""
		if got := WithoutCrossOnlyMarginsForAtlas(hl).Positions[0].LiquidationPrice; got != nil {
			t.Fatalf("Hyperliquid %q kept as %q", raw, *got)
		}
		if *s.Positions[0].LiquidationPrice != raw {
			t.Fatal("the input state was changed")
		}
	}
	price := "21214.3169637942"
	state.Positions[0].LiquidationPrice = &price
	if got := WithoutCrossOnlyMarginsForAtlas(state).Positions[0].LiquidationPrice; got == nil || *got != price {
		t.Fatalf("a positive price was not kept: %v", got)
	}
}
