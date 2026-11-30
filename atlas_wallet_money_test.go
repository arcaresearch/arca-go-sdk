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

func TestAtlasWalletMoneyStaleReadingIsNotCurrent(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "02-atlas-stale")
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if moneyStr(money.Total.SettledMicro) != "169130000" || money.Total.Current || money.Current {
		t.Fatalf("stale frame: total %s current %v/%v", moneyStr(money.Total.SettledMicro), money.Total.Current, money.Current)
	}
}

// A total the server could not prove is served empty: unknown, never the
// USDC side alone.
func TestAtlasWalletMoneyUnprovenTotalIsUnknown(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	usd := *s.USDTotals
	usd.TotalMicro, usd.Complete, usd.Current = "", false, false
	s.USDTotals = &usd
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if money.Total.SettledMicro != nil || money.Complete {
		t.Fatalf("unproven total shown as %s, complete %v", moneyStr(money.Total.SettledMicro), money.Complete)
	}
}
