package arca

import "strings"

// IsCanonicalMarketID validates the platform identifier shape. It does not
// resolve a display symbol or prove current account tradability.
//
// Two shapes are canonical. GLL (ATLAS) markets are two segments with a
// numeric native id: "gllt:<id>" on testnet and "gll:<id>" on mainnet. A
// mainnet id is an unsigned 64-bit number ("gll:4294967297"), so keep the id
// as a string and never parse its number into a narrower integer. Every other
// exchange is three segments, "<exchange>:<dexIndex>:<symbol>" ("hl:0:BTC").
func IsCanonicalMarketID(id string) bool {
	id = strings.TrimSpace(id)
	if strings.ContainsAny(id, " \t\n") {
		return false
	}
	parts := strings.Split(id, ":")
	digits := func(s string) bool {
		if s == "" {
			return false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	gll := parts[0] == "gllt" || parts[0] == "gll"
	switch len(parts) {
	case 2:
		return gll && digits(parts[1])
	case 3:
		return parts[0] != "" && !gll && parts[2] != "" && digits(parts[1])
	default:
		return false
	}
}
