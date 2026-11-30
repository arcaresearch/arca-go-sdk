package arca

import (
	"math/big"
	"regexp"
	"strings"
)

var orderPriceFormat = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// NormalizedOrderPrice is price as the market's venue accepts it, the same
// call for every venue, so a ticket rounds an order's price once:
//
//   - A market with TickSize (ATLAS): the nearest multiple of the tick, half
//     up, written with the tick's decimal places.
//   - Otherwise (Hyperliquid perpetuals): at most five significant figures,
//     never rounding the integer part, then at most 6 - SzDecimals decimal
//     places, half up.
//
// ok is false for a price that is not a plain positive decimal or that rounds
// to zero. The shared vectors are sdk/testdata/order-price/vectors.json.
func NormalizedOrderPrice(market Market, price string) (string, bool) {
	m, s, ok := parseScaled(price)
	if !ok || m.Sign() <= 0 {
		return "", false
	}
	if market.TickSize != "" {
		tm, ts, ok := parseScaled(market.TickSize)
		if !ok || tm.Sign() <= 0 {
			return "", false
		}
		tm, ts = trimScaled(tm, ts)
		scale := max(s, ts)
		p := new(big.Int).Mul(m, pow10(scale-s))
		t := new(big.Int).Mul(tm, pow10(scale-ts))
		// n = round_half_up(p / t)
		n := new(big.Int).Div(new(big.Int).Add(new(big.Int).Mul(p, big.NewInt(2)), t), new(big.Int).Mul(t, big.NewInt(2)))
		if n.Sign() <= 0 {
			return "", false
		}
		return formatScaled(new(big.Int).Mul(n, tm), ts), true
	}
	integer, fraction, _ := strings.Cut(price, ".")
	integer = strings.TrimLeft(integer, "0")
	var decimals int
	if integer != "" {
		decimals = max(0, 5-len(integer))
	} else {
		zeros := len(fraction) - len(strings.TrimLeft(fraction, "0"))
		decimals = zeros + 5
	}
	decimals = min(decimals, 6-market.SzDecimals)
	if decimals < 0 {
		decimals = 0
	}
	out := roundScaled(m, s, decimals)
	if out.Sign() <= 0 {
		return "", false
	}
	return formatScaled(out, decimals), true
}

func parseScaled(raw string) (*big.Int, int, bool) {
	raw = strings.TrimSpace(raw)
	if !orderPriceFormat.MatchString(raw) {
		return nil, 0, false
	}
	integer, fraction, _ := strings.Cut(raw, ".")
	m, ok := new(big.Int).SetString(integer+fraction, 10)
	return m, len(fraction), ok
}

func trimScaled(m *big.Int, s int) (*big.Int, int) {
	ten := big.NewInt(10)
	for s > 0 {
		q, r := new(big.Int).QuoRem(m, ten, new(big.Int))
		if r.Sign() != 0 {
			break
		}
		m, s = q, s-1
	}
	return m, s
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// roundScaled rounds m×10^-s to d decimal places, half up.
func roundScaled(m *big.Int, s, d int) *big.Int {
	if d >= s {
		return new(big.Int).Mul(m, pow10(d-s))
	}
	div := pow10(s - d)
	q, r := new(big.Int).QuoRem(m, div, new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(div) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// formatScaled writes m×10^-s without trailing fractional zeros.
func formatScaled(m *big.Int, s int) string {
	digits := m.String()
	if s == 0 {
		return digits
	}
	for len(digits) <= s {
		digits = "0" + digits
	}
	out := digits[:len(digits)-s] + "." + digits[len(digits)-s:]
	out = strings.TrimRight(out, "0")
	return strings.TrimSuffix(out, ".")
}
