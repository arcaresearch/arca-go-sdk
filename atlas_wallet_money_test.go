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

// Review finding, 2026-11-30: the money frame read in-flight legs only from
// moving and operations, never from AtlasOperations, so an ATLAS move showed
// nothing arriving or departing; predictions could not name an ATLAS end and
// were never retired by the frame; change was never set on an ATLAS account.
func TestAtlasWalletMoneyShowsAnAtlasMoveInFlight(t *testing.T) {
	r, _ := loadWalletAtlasFixture(t, "08-atlas-move-reserved")
	reserved := ComposeWalletMoney(r, ComposeWalletMoneyOptions{})
	if len(reserved.Cash.Departing) != 1 || reserved.Cash.Departing[0].OperationID != "opr_atlas_move" || reserved.Cash.Departing[0].Stage != MoneyLegReserved ||
		reserved.Cash.Departing[0].AmountMicro != "10000000" || reserved.Cash.Departing[0].Counterparty.ArcaID != "obj_open" {
		t.Fatalf("reserved cash legs: %+v", reserved.Cash.Departing)
	}
	if a := reserved.Accounts["obj_open"].Arriving; len(a) != 1 || a[0].Stage != MoneyLegReserved || a[0].Counterparty.Kind != MoneyCounterpartyCash {
		t.Fatalf("reserved account legs: %+v", a)
	}
	if len(reserved.Total.Arriving)+len(reserved.Total.Departing) != 0 {
		t.Fatalf("an ATLAS move inside the wallet reached the total: %+v", reserved.Total)
	}
	b, _ := loadWalletAtlasFixture(t, "09-atlas-move-booked")
	booked := ComposeWalletMoney(b, ComposeWalletMoneyOptions{})
	if len(booked.Cash.Departing) != 0 || len(booked.Accounts["obj_open"].Arriving) != 1 || booked.Accounts["obj_open"].Arriving[0].Stage != MoneyLegInTransit {
		t.Fatalf("booked legs: cash %+v account %+v", booked.Cash.Departing, booked.Accounts["obj_open"].Arriving)
	}
	d, _ := loadWalletAtlasFixture(t, "10-atlas-move-completed")
	done := ComposeWalletMoney(d, ComposeWalletMoneyOptions{Previous: &booked})
	c := done.Accounts["obj_open"].Change
	if len(done.Accounts["obj_open"].Arriving) != 0 || c == nil || c.Cause.OperationID != "opr_atlas_move" || c.OperationStatus != "succeeded" {
		t.Fatalf("completed: legs %+v change %+v", done.Accounts["obj_open"].Arriving, c)
	}
}

// 2026-12-01, the owner's first deposit to a Polygon deposit address: nothing
// showed for the two minutes it took to reach ATLAS. The deposit is a stored
// operation from the moment it is at the deposit address, listed in Moving and
// counted in the wallet's total from then on. It is one arriving leg, in
// transit, on Cash and on the total through every stage; Cash does not hold
// it until ATLAS credits it. The frame whose Cash includes it retires the
// leg and names Cash's rise as that deposit's, and the total is what it was.
func TestAtlasWalletMoneyShowsADepositOnItsWayUntilTheCashShowsIt(t *testing.T) {
	var previous *WalletMoney
	id := ""
	for _, name := range []string{"11-atlas-deposit-received", "12-atlas-deposit-in-transit", "13-atlas-deposit-delivered"} {
		s, _ := loadWalletAtlasFixture(t, name)
		money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{Previous: previous})
		if moneyStr(money.Cash.SettledMicro) != "127630000" || moneyStr(money.Total.SettledMicro) != "194130000" || !money.Cash.Current || !money.Total.Current {
			t.Fatalf("%s: a deposit on its way is in the total and not yet in Cash: cash %s %v total %s %v", name, moneyStr(money.Cash.SettledMicro), money.Cash.Current, moneyStr(money.Total.SettledMicro), money.Total.Current)
		}
		a := money.Cash.Arriving
		if len(a) != 1 || a[0].AmountMicro != "25000000" || a[0].Kind != "external_to_cash" || a[0].Stage != MoneyLegInTransit || !a[0].Counterparty.CrossesWallet() {
			t.Fatalf("%s: cash arriving %+v", name, a)
		}
		if id == "" {
			id = a[0].OperationID
		}
		if a[0].OperationID != id || !money.Cash.InMotion() || money.Cash.ArrivingMicro() != "25000000" {
			t.Fatalf("%s: one deposit, one id through every stage: %+v", name, a)
		}
		if len(money.Total.Arriving) != 1 || money.Total.Arriving[0].OperationID != id || len(money.Cash.Departing)+len(money.Total.Departing) != 0 || len(money.Accounts["obj_open"].Arriving) != 0 {
			t.Fatalf("%s: total %+v account %+v", name, money.Total, money.Accounts["obj_open"].Arriving)
		}
		previous = &money
	}
	s, _ := loadWalletAtlasFixture(t, "14-atlas-deposit-landed")
	landed := ComposeWalletMoney(s, ComposeWalletMoneyOptions{Previous: previous})
	if moneyStr(landed.Cash.SettledMicro) != "152630000" || moneyStr(landed.Total.SettledMicro) != "194130000" || !landed.Cash.Current ||
		len(landed.Cash.Arriving)+len(landed.Total.Arriving) != 0 || landed.Cash.InMotion() {
		t.Fatalf("landed: cash %+v total %+v", landed.Cash, landed.Total)
	}
	// Cash rose by the deposit; the total already counted it.
	for delta, figure := range map[string]MoneyFigure{"25000000": landed.Cash, "0": landed.Total} {
		c := figure.Change
		if c == nil || c.Cause.OperationID != id || c.DeltaMicro != delta || c.Retired == nil || c.Retired.AmountMicro != "25000000" || c.OperationStatus == "failed" {
			t.Fatalf("landed change of %s: %+v", figure.Kind, c)
		}
	}
}

func TestAtlasWalletMoneyPredictionNamesAtlasEndsAndIsRetired(t *testing.T) {
	prediction := MoneyPrediction{RequestID: "req-1", OperationID: "opr_atlas_move", Kind: "cash_to_trading", AmountMicro: "10000000",
		From: FundingV9WalletEndpoint{Kind: "cash", Address: "0xaa"}, To: FundingV9WalletEndpoint{Kind: "trading", ArcaID: "obj_open"}}
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	before := ComposeWalletMoney(s, ComposeWalletMoneyOptions{Predictions: []MoneyPrediction{prediction}})
	if len(before.Cash.Departing) != 1 || !before.Cash.Departing[0].Predicted || before.Cash.Departing[0].Counterparty.ArcaID != "obj_open" ||
		len(before.Accounts["obj_open"].Arriving) != 1 || before.Accounts["obj_open"].Arriving[0].Counterparty.Kind != MoneyCounterpartyCash {
		t.Fatalf("prediction: cash %+v account %+v", before.Cash.Departing, before.Accounts["obj_open"].Arriving)
	}
	f, _ := loadWalletAtlasFixture(t, "08-atlas-move-reserved")
	framed := ComposeWalletMoney(f, ComposeWalletMoneyOptions{Predictions: []MoneyPrediction{prediction}})
	if len(framed.Cash.Departing) != 1 || framed.Cash.Departing[0].Predicted {
		t.Fatalf("a framed move kept its prediction: %+v", framed.Cash.Departing)
	}
}

func TestAtlasWalletMoneyAttributesAnAtlasReadingChangeToTheVenue(t *testing.T) {
	before, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	after, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	after.Watermark.Sequence++
	accounts := append([]FundingV9WalletAtlasAccount(nil), after.Atlas.Accounts...)
	balances := *accounts[0].Balances
	balances.EquityMicro = "42000000"
	accounts[0].Balances = &balances
	atlas := *after.Atlas
	atlas.Accounts = accounts
	after.Atlas = &atlas
	prev := ComposeWalletMoney(before, ComposeWalletMoneyOptions{})
	money := ComposeWalletMoney(after, ComposeWalletMoneyOptions{Previous: &prev})
	if c := money.Accounts["obj_open"].Change; c == nil || !c.Cause.Venue || c.DeltaMicro != "500000" {
		t.Fatalf("change: %+v", c)
	}
}

// Moves contract revision 10: a crossing carried in chunks has one moving row
// per chunk still in transit, all under the crossing's id. At one end they
// are one leg (one id per operation and direction), of their summed amount,
// at the least advanced chunk's stage.
func TestAtlasWalletMoneyChunkedCrossingIsOneLegPerEnd(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	hyperevm := FundingV9WalletEndpoint{Kind: "cash", ArcaID: s.CashTarget.ArcaID, ArcaPath: s.CashTarget.ArcaPath, BoundaryID: s.BoundaryID}
	atlas := FundingV9WalletEndpoint{Kind: "cash", Address: s.Atlas.Wallet.Address}
	s.Moving = append(s.Moving,
		FundingV9WalletMoving{OperationID: "opr_crossing", Kind: "cash_to_cash", Leg: "in_transit", AmountMicro: "25000000000", From: hyperevm, To: atlas, Currency: "USDC"},
		FundingV9WalletMoving{OperationID: "opr_crossing", Kind: "cash_to_cash", Leg: "reserved", AmountMicro: "15000000000", From: hyperevm, To: atlas, Currency: "USDC"})
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	var arriving, departing []MoneyLeg
	for _, l := range money.Cash.Arriving {
		if l.OperationID == "opr_crossing" {
			arriving = append(arriving, l)
		}
	}
	for _, l := range money.Cash.Departing {
		if l.OperationID == "opr_crossing" {
			departing = append(departing, l)
		}
	}
	if len(arriving) != 1 || arriving[0].AmountMicro != "40000000000" || arriving[0].Stage != MoneyLegReserved {
		t.Fatalf("arriving: %+v", arriving)
	}
	if len(departing) != 1 || departing[0].AmountMicro != "15000000000" || departing[0].Stage != MoneyLegReserved {
		t.Fatalf("departing: %+v", departing)
	}
	for _, l := range append(money.Total.Arriving, money.Total.Departing...) {
		if l.OperationID == "opr_crossing" {
			t.Fatalf("a crossing between the owner's two Cash accounts reached the total: %+v", l)
		}
	}
}

// An operation the snapshot lists in moving (a crossing, by its one id) is
// drawn from its moving rows alone, never also from atlasOperations.
func TestAtlasWalletMoneyAnOperationInMovingIsDrawnOnce(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "08-atlas-move-reserved")
	hyperevm := FundingV9WalletEndpoint{Kind: "cash", ArcaID: s.CashTarget.ArcaID, ArcaPath: s.CashTarget.ArcaPath, BoundaryID: s.BoundaryID}
	atlas := FundingV9WalletEndpoint{Kind: "cash", Address: s.Atlas.Wallet.Address}
	s.Moving = append(s.Moving, FundingV9WalletMoving{OperationID: "opr_atlas_move", Kind: "cash_to_cash", Leg: "reserved", AmountMicro: "10000000", From: hyperevm, To: atlas, Currency: "USDC"})
	money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	for _, l := range money.Accounts["obj_open"].Arriving {
		if l.OperationID == "opr_atlas_move" {
			t.Fatalf("drawn from atlasOperations as well: %+v", l)
		}
	}
	if len(money.Cash.Departing) != 1 || money.Cash.Departing[0].AmountMicro != "10000000" {
		t.Fatalf("cash departing: %+v", money.Cash.Departing)
	}
}

// Production, 2026-12-04: a move from a Hyperliquid account into an ATLAS
// account had $2.00 in the owner's own HyperCore address, on its way to ATLAS
// Cash. Its row named that address external and its To ATLAS Cash, and the
// money frame drew "+$2.00 arriving" on Cash and on the total. The row now
// names the owner's address "your_wallet" and carries the move's
// Destination: the arrival is drawn there alone, never on the total.
func TestAtlasWalletMoneyDrawsAMoveArrivingAtItsDestinationAlone(t *testing.T) {
	for _, name := range []string{"15-any-move-leaving-trading", "16-any-move-in-your-wallet"} {
		s, _ := loadWalletAtlasFixture(t, name)
		id := s.Moving[0].OperationID
		money := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
		if moneyStr(money.Total.SettledMicro) != "174130000" {
			t.Fatalf("%s: total %s", name, moneyStr(money.Total.SettledMicro))
		}
		a := money.Accounts["obj_open"].Arriving
		if len(a) != 1 || a[0].OperationID != id || a[0].Kind != "move" || a[0].Stage != MoneyLegInTransit || a[0].AmountMicro != "2000000" || a[0].Counterparty.CrossesWallet() {
			t.Fatalf("%s: the ATLAS account's arriving %+v", name, a)
		}
		if n := len(money.Total.Arriving) + len(money.Total.Departing) + len(money.Cash.Arriving) + len(money.Cash.Departing) + len(money.Accounts["trading"].Departing); n != 0 {
			t.Fatalf("%s: drawn elsewhere: total %+v cash %+v trading %+v", name, money.Total, money.Cash, money.Accounts["trading"])
		}
	}
	s, _ := loadWalletAtlasFixture(t, "16-any-move-in-your-wallet")
	if c := ComposeWalletMoney(s, ComposeWalletMoneyOptions{}).Accounts["obj_open"].Arriving[0].Counterparty; c.Kind != MoneyCounterpartyUnknown {
		t.Fatalf("the owner's own address as a counterparty: %+v", c)
	}
	// Stopped in the owner's own address: counted in the total, drawn nowhere.
	s, _ = loadWalletAtlasFixture(t, "17-any-move-stopped-in-your-wallet")
	stopped := ComposeWalletMoney(s, ComposeWalletMoneyOptions{})
	if moneyStr(stopped.Total.SettledMicro) != "174130000" {
		t.Fatalf("stopped: total %s", moneyStr(stopped.Total.SettledMicro))
	}
	for _, f := range []MoneyFigure{stopped.Total, stopped.Cash, stopped.Accounts["obj_open"], stopped.Accounts["trading"]} {
		if len(f.Arriving)+len(f.Departing) != 0 {
			t.Fatalf("stopped: drawn on %s: %+v", f.Kind, f)
		}
	}
}
