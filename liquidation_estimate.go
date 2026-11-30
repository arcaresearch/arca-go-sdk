package arca

import (
	"math"
	"sort"
	"strconv"
)

// MaintenanceMarginTier is one slice of a market's progressive margin, as
// Market.MarginTiers carries it for an ATLAS market: notional up to
// NotionalCapUSD whole USD (nil on the last, unbounded tier) is charged
// MMRBps basis points of maintenance margin and IMRBps of initial margin. The
// slices add up: a position whose notional crosses a cap pays each slice at
// its own rate.
type MaintenanceMarginTier struct {
	NotionalCapUSD *int64 `json:"notionalCapUsd,omitempty"`
	IMRBps         int64  `json:"imrBps"`
	MMRBps         int64  `json:"mmrBps"`
}

// LiquidationEstimateInput is what EstimateLiquidationPrice needs for one
// position. Strings are decimals as the API carries them.
//
//   - Cross ("cross"): CrossBuffer is the cross book's distance to liquidation
//     at current marks: cross margin balance less cross maintenance margin.
//   - Isolated ("isolated"): IsolatedMargin is the pool's quantity,
//     EntryPrice the position's entry, FeeReserveRate the worst taker fee
//     rate (a fraction, 0.00045 for 4.5 bps), which the pool's maintenance
//     line carries.
type LiquidationEstimateInput struct {
	Side           PositionSide
	MarginMode     string
	Size           string
	Mark           string
	MarginTiers    []MaintenanceMarginTier
	CrossBuffer    *string
	EntryPrice     *string
	IsolatedMargin *string
	FeeReserveRate *string
}

// EstimateLiquidationPrice is the mark at which a position is liquidated,
// with every other position held at its current mark, by the venue rule:
// the cross book is liquidated when its margin balance falls to its
// maintenance margin, an isolated pool when its margin balance falls to its
// maintenance margin plus the fee reserve; maintenance margin is progressive
// over the market's tiers. With one tier this is Hyperliquid's own formula.
//
// It is an estimate, computed from the inputs as given. ok is false when an
// input is missing or unreadable, or when no mark liquidates the position (a
// long whose buffer exceeds what it can lose): the field is then absent,
// never a guess. A position already past its line returns the current mark.
func EstimateLiquidationPrice(in LiquidationEstimateInput) (price float64, ok bool) {
	num := func(p *string) (float64, bool) {
		if p == nil {
			return 0, false
		}
		v, err := strconv.ParseFloat(*p, 64)
		return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	size, okSize := num(&in.Size)
	mark, okMark := num(&in.Mark)
	if !okSize || !okMark || size <= 0 || mark <= 0 || len(in.MarginTiers) == 0 {
		return 0, false
	}
	type tier struct {
		cap     float64
		bounded bool
		rate    float64
	}
	tiers := make([]tier, 0, len(in.MarginTiers))
	for _, t := range in.MarginTiers {
		if t.MMRBps < 0 {
			return 0, false
		}
		tt := tier{rate: float64(t.MMRBps) / 10000}
		if t.NotionalCapUSD != nil {
			if *t.NotionalCapUSD <= 0 {
				return 0, false
			}
			tt.cap, tt.bounded = float64(*t.NotionalCapUSD), true
		}
		tiers = append(tiers, tt)
	}
	sort.SliceStable(tiers, func(i, j int) bool {
		if tiers[i].bounded != tiers[j].bounded {
			return tiers[i].bounded
		}
		return tiers[i].cap < tiers[j].cap
	})
	maintenance := func(notional float64) float64 {
		total, lower := 0.0, 0.0
		for _, t := range tiers {
			hi := notional
			if t.bounded && t.cap < hi {
				hi = t.cap
			}
			if hi > lower {
				total += (hi - lower) * t.rate
			}
			if !t.bounded || notional <= t.cap {
				break
			}
			lower = t.cap
		}
		return total
	}
	signed := size
	if in.Side == Short {
		signed = -size
	} else if in.Side != Long {
		return 0, false
	}
	var b0, fee float64
	switch in.MarginMode {
	case "cross":
		v, ok := num(in.CrossBuffer)
		if !ok {
			return 0, false
		}
		b0 = v
	case "isolated":
		pool, okPool := num(in.IsolatedMargin)
		entry, okEntry := num(in.EntryPrice)
		f, okFee := num(in.FeeReserveRate)
		if !okPool || !okEntry || !okFee || f < 0 {
			return 0, false
		}
		fee = f
		b0 = pool + signed*(mark-entry) - maintenance(size*mark) - fee*size*mark
	default:
		return 0, false
	}
	buffer := func(m float64) float64 {
		return b0 + signed*(m-mark) - (maintenance(size*m) - maintenance(size*mark)) - fee*size*(m-mark)
	}
	if b0 <= 0 {
		return mark, true
	}
	// The buffer is linear in the mark between tier boundaries: walk the
	// boundaries away from the current mark and solve inside the segment
	// where it reaches zero.
	var caps []float64
	for _, t := range tiers {
		if t.bounded {
			caps = append(caps, t.cap/size)
		}
	}
	points := []float64{mark}
	if in.Side == Long {
		for i := len(caps) - 1; i >= 0; i-- {
			if caps[i] < mark {
				points = append(points, caps[i])
			}
		}
		points = append(points, 0)
	} else {
		for _, c := range caps {
			if c > mark {
				points = append(points, c)
			}
		}
	}
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		if buffer(b) <= 0 {
			return a + (b-a)*buffer(a)/(buffer(a)-buffer(b)), true
		}
	}
	if in.Side == Long {
		return 0, false
	}
	a := points[len(points)-1]
	slope := buffer(a+1) - buffer(a)
	if slope >= 0 {
		return 0, false
	}
	return a - buffer(a)/slope, true
}
