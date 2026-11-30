package arca

import (
	"math"
	"strconv"
)

// WithLiquidationEstimates fills each position's LiquidationPrice on an ATLAS
// account (StateSource "atlas_records") with EstimateLiquidationPrice at the
// current marks, so it moves with the price: mids, else the reading's own mark
// (entry plus open P&L over size). markets is the market metadata by canonical
// id (Market.MarginTiers, Market.TakerFeeRate).
//
//   - A cross position needs MarginSummary.CrossUsdtQuantity, which Arca serves
//     only when the venue's own figures confirm the arithmetic, and the mark,
//     entry, size and tiers of every cross position, since the buffer is the
//     whole cross book's.
//   - An isolated position needs its IsolatedMargin, entry, tiers and the
//     market's TakerFeeRate (the pool's fee reserve).
//
// Where an input is missing the position keeps what Arca served (the venue's
// own figure as of the reading, or nothing). Where the inputs are complete and
// no mark liquidates the position, the field is cleared. Any other account is
// returned unchanged.
func WithLiquidationEstimates(state ExchangeState, markets map[string]Market, mids map[string]string) ExchangeState {
	if state.StateSource != "atlas_records" || len(state.Positions) == 0 {
		return state
	}
	parse := func(s string) (float64, bool) {
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	type leg struct {
		mark, entry, size, signed float64
		tiers                     []MaintenanceMarginTier
		ok                        bool
	}
	legs := make([]leg, len(state.Positions))
	for i, p := range state.Positions {
		size, okSize := parse(p.Size)
		entry, okEntry := parse(p.EntryPrice)
		mark, okMark := parse(mids[p.Market])
		if !okMark || mark <= 0 {
			if pnl, okPnl := parse(strDeref(p.UnrealizedPnl)); okPnl && okSize && okEntry && size > 0 {
				signed := size
				if p.Side == Short {
					signed = -size
				}
				mark, okMark = entry+pnl/signed, true
			}
		}
		l := leg{mark: mark, entry: entry, size: size, signed: size, tiers: markets[p.Market].MarginTiers}
		if p.Side == Short {
			l.signed = -size
		}
		l.ok = okSize && okEntry && okMark && size > 0 && mark > 0 && len(l.tiers) > 0
		legs[i] = l
	}
	// The cross book's buffer at current marks.
	crossBuffer, crossOK := 0.0, false
	if cash, ok := parse(state.MarginSummary.CrossUsdtQuantity); ok {
		crossBuffer, crossOK = cash, true
		for i, p := range state.Positions {
			if p.MarginMode != MarginModeCross && p.MarginMode != "" {
				continue
			}
			mm, okMM := progressiveMaintenance(legs[i].tiers, legs[i].size*legs[i].mark)
			if !legs[i].ok || !okMM {
				crossOK = false
				break
			}
			crossBuffer += legs[i].signed*(legs[i].mark-legs[i].entry) - mm
		}
	}
	out := state
	out.Positions = make([]SimPosition, len(state.Positions))
	copy(out.Positions, state.Positions)
	for i := range out.Positions {
		p := &out.Positions[i]
		l := legs[i]
		if !l.ok {
			continue
		}
		in := LiquidationEstimateInput{Side: p.Side, Size: p.Size, Mark: strconv.FormatFloat(l.mark, 'f', -1, 64), MarginTiers: l.tiers}
		if p.MarginMode == MarginModeIsolated {
			rate := markets[p.Market].TakerFeeRate
			if p.IsolatedMargin == nil || rate == "" {
				continue
			}
			entry := p.EntryPrice
			in.MarginMode, in.IsolatedMargin, in.EntryPrice, in.FeeReserveRate = "isolated", p.IsolatedMargin, &entry, &rate
		} else {
			if !crossOK {
				continue
			}
			buffer := strconv.FormatFloat(crossBuffer, 'f', -1, 64)
			in.MarginMode, in.CrossBuffer = "cross", &buffer
		}
		if price, ok := EstimateLiquidationPrice(in); ok {
			p.LiquidationPrice = strPtr(fmtNum(price, 8))
		} else {
			p.LiquidationPrice = nil
		}
	}
	return out
}

// progressiveMaintenance is the maintenance margin of a notional over the
// tiers, each slice at its own rate. ok is false for unusable tiers.
func progressiveMaintenance(tiers []MaintenanceMarginTier, notional float64) (float64, bool) {
	if len(tiers) == 0 {
		return 0, false
	}
	total, lower := 0.0, 0.0
	for _, t := range sortedTiers(tiers) {
		if t.MMRBps < 0 || (t.NotionalCapUSD != nil && *t.NotionalCapUSD <= 0) {
			return 0, false
		}
		hi := notional
		if t.NotionalCapUSD != nil && float64(*t.NotionalCapUSD) < hi {
			hi = float64(*t.NotionalCapUSD)
		}
		if hi > lower {
			total += (hi - lower) * float64(t.MMRBps) / 10000
		}
		if t.NotionalCapUSD == nil || notional <= float64(*t.NotionalCapUSD) {
			break
		}
		lower = float64(*t.NotionalCapUSD)
	}
	return total, true
}

func sortedTiers(tiers []MaintenanceMarginTier) []MaintenanceMarginTier {
	out := append([]MaintenanceMarginTier(nil), tiers...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			less := b.NotionalCapUSD != nil && (a.NotionalCapUSD == nil || *b.NotionalCapUSD < *a.NotionalCapUSD)
			if !less {
				break
			}
			out[j-1], out[j] = b, a
		}
	}
	return out
}
