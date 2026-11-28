package arca

import "testing"

// The bug: IsCanonicalMarketID knew only the testnet prefix, so every GLL
// mainnet market id ("gll:<u64>") was reported as not canonical.
func TestIsCanonicalMarketID_AcceptsGLLMainnet(t *testing.T) {
	for _, id := range []string{
		"gll:4294967297",           // BTCUSDT-PERP on mainnet
		"gll:18446744073709551615", // the largest 64-bit id
		"gll:1",
	} {
		if !IsCanonicalMarketID(id) {
			t.Errorf("IsCanonicalMarketID(%q) = false, want true", id)
		}
	}
}

func TestIsCanonicalMarketID_Shapes(t *testing.T) {
	for id, want := range map[string]bool{
		"hl:0:BTC":       true,
		"hl:1:TSLA":      true,
		"gllt:3":         true,
		"gll:4294967297": true,

		"":                 false,
		"BTC":              false,
		"hl:BTC":           false, // Hyperliquid is always three segments
		"hl:x:BTC":         false,
		"hl:0:":            false,
		":0:BTC":           false,
		"gll:":             false,
		"gll:BTC":          false,
		"gll:0:BTC":        false, // GLL ids are two segments on both networks
		"gllt:0:BTC":       false,
		"gll:42 ":          true, // surrounding space is trimmed
		"gll:4 2":          false,
		"gll:-1":           false,
		"gll:4294967297:x": false,
	} {
		if got := IsCanonicalMarketID(id); got != want {
			t.Errorf("IsCanonicalMarketID(%q) = %v, want %v", id, got, want)
		}
	}
}
