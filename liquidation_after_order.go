package arca

import (
	"strconv"
)

// LiquidationOrderDraft is a drafted order for
// EstimateLiquidationPriceAfterOrder.
type LiquidationOrderDraft struct {
	// Market is the canonical market id, e.g. "gll:4294967297".
	Market string `json:"market"`
	// Side is "buy" or "sell".
	Side string `json:"side"`
	// Size in tokens and the price the order would fill at (decimal strings).
	Size  string `json:"size"`
	Price string `json:"price"`
	// MarginMode is "cross" (default) or "isolated".
	MarginMode string `json:"marginMode,omitempty"`
	// Leverage is required for an isolated order: its pool is notional / leverage.
	Leverage int `json:"leverage,omitempty"`
	// FeeRate is the all-in fee rate; empty uses the market's TakerFeeRate.
	FeeRate string `json:"feeRate,omitempty"`
}

// EstimateLiquidationPriceAfterOrder is the liquidation price the order's
// market would have right after a drafted order fills, on an ATLAS account
// (StateSource "atlas_records"), by the same rule as WithLiquidationEstimates.
// The account is projected first: the order merged into the same-market
// position of the same margin mode at its price, the fee and any realized P&L
// moved into the cross USDT; an isolated order's pool is notional / leverage,
// taken from the cross USDT. The position is estimated at the order's price,
// the others at mids or their own marks.
//
// ok is false when the order closes the position, when an input is missing (a
// cross order needs MarginSummary.CrossUsdtQuantity, which Arca withholds
// while an isolated pool is unknown; an isolated order needs Leverage), for
// an isolated order that reduces a position, when no mark liquidates it, and
// for any account that is not an ATLAS account (a Hyperliquid ticket keeps
// OrderBreakdown's estimate).
func EstimateLiquidationPriceAfterOrder(state ExchangeState, markets map[string]Market, order LiquidationOrderDraft, mids map[string]string) (price string, ok bool) {
	if state.StateSource != "atlas_records" {
		return "", false
	}
	parse := func(s string) (float64, bool) {
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil && s != ""
	}
	rateStr := order.FeeRate
	if rateStr == "" {
		rateStr = markets[order.Market].TakerFeeRate
	}
	q, okQ := parse(order.Size)
	px, okP := parse(order.Price)
	rate, okR := parse(rateStr)
	if !okQ || !okP || !okR || q <= 0 || px <= 0 || rate < 0 {
		return "", false
	}
	isolated := order.MarginMode == "isolated"
	fee := q * px * rate
	fmt12 := func(v float64) string { return fmtNum(v, 12) }

	positions := append([]SimPosition(nil), state.Positions...)
	at := -1
	for i, p := range positions {
		if p.Market == order.Market && (p.MarginMode == MarginModeIsolated) == isolated {
			at = i
			break
		}
	}
	orderSign := 1.0
	if order.Side == "sell" {
		orderSign = -1
	}
	size, entry, sign, realized := q, px, orderSign, 0.0
	var projected SimPosition
	if at >= 0 {
		existing := positions[at]
		projected = existing
		s0, ok0 := parse(existing.Size)
		e0, okE := parse(existing.EntryPrice)
		if !ok0 || !okE || s0 <= 0 {
			return "", false
		}
		sign0 := 1.0
		if existing.Side == Short {
			sign0 = -1
		}
		if sign0 == orderSign {
			size, entry, sign = s0+q, (s0*e0+q*px)/(s0+q), sign0
		} else {
			if isolated {
				return "", false
			}
			closed := q
			if s0 < q {
				closed = s0
			}
			realized = closed * (px - e0) * sign0
			switch {
			case q < s0:
				size, entry, sign = s0-q, e0, sign0
			case q > s0:
				size, entry, sign = q-s0, px, orderSign
			default:
				return "", false
			}
		}
	}
	projected.Market, projected.Size, projected.EntryPrice = order.Market, fmt12(size), fmt12(entry)
	projected.Side = Long
	if sign < 0 {
		projected.Side = Short
	}
	projected.MarginMode = MarginModeCross
	if isolated {
		projected.MarginMode = MarginModeIsolated
	}
	projected.UnrealizedPnl = strPtr(fmt12(sign * size * (px - entry)))
	projected.LiquidationPrice = nil

	summary := state.MarginSummary
	cash, okCash := parse(summary.CrossUsdtQuantity)
	if isolated {
		if order.Leverage <= 0 {
			return "", false
		}
		pool := q * px / float64(order.Leverage)
		before := 0.0
		if at >= 0 {
			b, okB := parse(strDeref(projected.IsolatedMargin))
			if !okB {
				return "", false
			}
			before = b
		}
		projected.IsolatedMargin = strPtr(fmt12(before + pool))
		cash -= pool + fee
	} else {
		cash += realized - fee
	}
	summary.CrossUsdtQuantity = ""
	if okCash {
		summary.CrossUsdtQuantity = fmt12(cash)
	}
	idx := at
	if at >= 0 {
		positions[at] = projected
	} else {
		positions = append(positions, projected)
		idx = len(positions) - 1
	}
	marks := map[string]string{}
	for k, v := range mids {
		marks[k] = v
	}
	marks[order.Market] = order.Price
	next := state
	next.MarginSummary, next.Positions = summary, positions
	out := WithLiquidationEstimates(next, markets, marks)
	if lp := out.Positions[idx].LiquidationPrice; lp != nil {
		return *lp, true
	}
	return "", false
}
