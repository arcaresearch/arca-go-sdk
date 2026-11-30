package arca

import (
	"math/big"
	"reflect"
	"testing"
)

// The money frame of a wallet with ATLAS accounts. The same
// ComposeWalletMoney runs on the wallet without ATLAS and with it
// (sdk/testdata/wallet-atlas, written by the server's snapshot code): with
// usdTotals served, every ATLAS account the total counts is a row by its
// arcaId, and Cash and the rows add up to the total.

func moneyStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestAtlasWalletMoneyWithoutAtlasComposesAsBefore(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "00-without-atlas")
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if !reflect.DeepEqual(money.AccountOrder, []string{"trading"}) || moneyStr(money.Total.SettledMicro) != "2630000" ||
		money.Total.Source != "totals" || moneyStr(money.Cash.SettledMicro) != "2630000" {
		t.Fatalf("frame without ATLAS changed: order %v total %s (%s) cash %s", money.AccountOrder, moneyStr(money.Total.SettledMicro), money.Total.Source, moneyStr(money.Cash.SettledMicro))
	}
}

func TestAtlasWalletMoneyAccountsAreRowsThatAddUpToTheTotal(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if !reflect.DeepEqual(money.AccountOrder, []string{"trading", "obj_open"}) {
		t.Fatalf("order: %v", money.AccountOrder)
	}
	open, ok := money.Accounts["obj_open"]
	if !ok || moneyStr(open.SettledMicro) != "41500000" || moneyStr(open.AvailableMicro) != "30000000" ||
		open.AsOf != "2026-11-29T20:15:03.123000Z" || !open.Current || open.Source != "atlas_reading" {
		t.Fatalf("ATLAS row: %+v", open)
	}
	if _, ok := money.Accounts["obj_new"]; ok {
		t.Fatal("an account not open at the venue is not counted in usdTotals")
	}
	if _, ok := money.Accounts["obj_aside"]; ok {
		t.Fatal("a set-aside account is not counted in usdTotals")
	}
	if moneyStr(money.Total.SettledMicro) != "169130000" || money.Total.Source != "usd_totals" {
		t.Fatalf("total: %s (%s)", moneyStr(money.Total.SettledMicro), money.Total.Source)
	}
	if moneyStr(money.Cash.SettledMicro) != "127630000" || moneyStr(money.Cash.AvailableMicro) != "2630000" {
		t.Fatalf("cash: settled %s available %s (available stays the HyperEVM side's)", moneyStr(money.Cash.SettledMicro), moneyStr(money.Cash.AvailableMicro))
	}
	sum := new(big.Int)
	for _, f := range append([]MoneyFigure{money.Cash}, money.Accounts["trading"], open) {
		v, _ := new(big.Int).SetString(moneyStr(f.SettledMicro), 10)
		sum.Add(sum, v)
	}
	if sum.String() != "169130000" || !money.Complete || !money.Current {
		t.Fatalf("rows add to %s, complete %v current %v", sum, money.Complete, money.Current)
	}
}

// A verified ATLAS wallet the venue has not funded (2026-11-30): it decodes,
// its Cash is 0, Cash and the total stay known.
func TestAtlasWalletMoneyNotFundedWalletKeepsCashAndTotalKnown(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "04-atlas-not-funded")
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if moneyStr(money.Cash.SettledMicro) != "2630000" || moneyStr(money.Total.SettledMicro) != "2630000" || !money.Complete || len(money.AccountOrder) != 1 {
		t.Fatalf("not funded: cash %s total %s complete %v order %v", moneyStr(money.Cash.SettledMicro), moneyStr(money.Total.SettledMicro), money.Complete, money.AccountOrder)
	}
}

// Review finding 5 (2026-11-30): combined Cash took its figure from
// USDTotals but its freshness and time from the HyperEVM Cash alone, so a
// stale ATLAS part showed as current. Combined Cash is current only while
// every part is, and as of its oldest part.
func TestAtlasWalletMoneyCombinedCashIsNotCurrentWhenTheAtlasPartIsStale(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "02-atlas-stale")
	stale := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if stale.Cash.Current || stale.Cash.AsOf != "2026-11-29T20:15:03.123000Z" {
		t.Fatalf("stale ATLAS part: cash current %v asOf %s", stale.Cash.Current, stale.Cash.AsOf)
	}
	c, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	current := ComposeWalletMoney(c, ComposeWalletMoneyOptions{})
	if !current.Cash.Current || current.Cash.AsOf != "2026-11-29T20:15:03.123000Z" {
		t.Fatalf("current: cash current %v asOf %s", current.Cash.Current, current.Cash.AsOf)
	}
	w, _ := loadWalletAtlasFixture(t, "00-without-atlas")
	if got := ComposeWalletMoney(w, ComposeWalletMoneyOptions{}).Cash.AsOf; got != "2026-11-29T20:15:04.000000Z" {
		t.Fatalf("without ATLAS: asOf %s", got)
	}
}

func TestAtlasWalletMoneyStaleReadingIsNotCurrent(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "02-atlas-stale")
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if moneyStr(money.Total.SettledMicro) != "169130000" || money.Total.Current || money.Current {
		t.Fatalf("stale frame: total %s current %v/%v", moneyStr(money.Total.SettledMicro), money.Total.Current, money.Current)
	}
}

// A total the SDK cannot vouch for at all (components served empty) is
// unknown, never the USDC side alone.
func TestAtlasWalletMoneyUnprovenTotalIsUnknown(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	usd := *s.USDTotals
	usd.CashMicro, usd.MovingMicro, usd.TradingMicro, usd.TotalMicro, usd.Complete, usd.Current = "", "", "", "", false, false
	s.USDTotals = &usd
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if money.Total.SettledMicro != nil || money.Cash.SettledMicro != nil || money.Complete {
		t.Fatalf("unproven total shown as %s, cash %s, complete %v", moneyStr(money.Total.SettledMicro), moneyStr(money.Cash.SettledMicro), money.Complete)
	}
}

// 2026-11-30, Gobi Live: an unfunded ATLAS wallet made usdTotals appear, the
// server could not prove the source wallet's part and served the total empty,
// and the owner's known Cash and total showed as unavailable. From that
// server's frame the total is the custody total, not current; from a server
// with the fix it is served.
func TestAtlasWalletMoneyAnUnprovenSourceDoesNotBlankTheTotal(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "06-atlas-unproven-source-before-fix")
	before := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if moneyStr(before.Total.SettledMicro) != "400240000" || before.Total.Current || before.Total.Source != "usd_custody" ||
		moneyStr(before.Cash.SettledMicro) != "2630000" || len(before.AccountOrder) != 2 {
		t.Fatalf("before the fix: total %s current %v source %s cash %s order %v", moneyStr(before.Total.SettledMicro), before.Total.Current, before.Total.Source, moneyStr(before.Cash.SettledMicro), before.AccountOrder)
	}
	f, _ := loadWalletAtlasFixture(t, "05-atlas-unproven-source")
	fixed := ComposeWalletMoney(f, ComposeWalletMoneyOptions{})
	if moneyStr(fixed.Total.SettledMicro) != "400240000" || fixed.Total.Source != "usd_totals" {
		t.Fatalf("with the fix: total %s source %s", moneyStr(fixed.Total.SettledMicro), fixed.Total.Source)
	}
	// A source balance that is known but could not be placed (a deposit in
	// flight) keeps the total unknown, never the smaller custody total.
	gapSnap, _ := loadWalletAtlasFixture(t, "06-atlas-unproven-source-before-fix")
	a := *gapSnap.Accounting
	source := "1000000000"
	a.SourceMicro = &source
	gapSnap.Accounting = &a
	gap := ComposeWalletMoney(gapSnap, ComposeWalletMoneyOptions{})
	if gap.Total.SettledMicro != nil || moneyStr(gap.Cash.SettledMicro) != "2630000" {
		t.Fatalf("deposit gap: total %s cash %s", moneyStr(gap.Total.SettledMicro), moneyStr(gap.Cash.SettledMicro))
	}
}
