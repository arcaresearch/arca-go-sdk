package arca

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The wallet-atlas fixtures are composed by the server's own WalletSnapshot
// (sdk/testdata/wallet-atlas/regenerate.sh) and shared with the TypeScript,
// Swift and Kotlin SDKs.
const walletAtlasFixtures = "../testdata/wallet-atlas"

func loadWalletAtlasFixture(t *testing.T, name string) (FundingV9WalletSnapshot, []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(walletAtlasFixtures, name+".json"))
	if err != nil {
		t.Skipf("fixtures not present: %v", err)
	}
	var s FundingV9WalletSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return s, raw
}

// A server that sends neither member (every owner while ATLAS is off) gives
// the same snapshot as before, and it re-encodes without them.
func TestWalletSnapshotWithoutAtlasDecodesAsBefore(t *testing.T) {
	without, _ := loadWalletAtlasFixture(t, "00-without-atlas")
	if without.CashBalances != nil || without.Atlas != nil {
		t.Fatalf("a snapshot without the Zero side gained one: %+v %+v", without.CashBalances, without.Atlas)
	}
	raw, err := json.Marshal(without)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"atlas"`) || strings.Contains(string(raw), `"cashBalances"`) {
		t.Fatalf("re-encoding added the new members: %s", raw)
	}
	// Every older frame the SDK is tested on decodes with neither member.
	entries, err := os.ReadDir(walletMoneyFixtures)
	if err != nil {
		t.Skipf("fixtures not present: %v", err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		s := loadWalletMoneyFixture(t, strings.TrimSuffix(e.Name(), ".json"))
		if s.CashBalances != nil || s.Atlas != nil {
			t.Fatalf("%s gained a Zero side", e.Name())
		}
	}
}

// The Zero side is additive: everything else in the snapshot, the USDC
// totals included, is what the same wallet shows without it. The routes
// between the two Cash accounts come with it.
func TestWalletSnapshotZeroSideLeavesTheRestUnchanged(t *testing.T) {
	without, _ := loadWalletAtlasFixture(t, "00-without-atlas")
	with, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	if with.USDTotals == nil || len(with.CashRoutes) != 2 {
		t.Fatalf("01-atlas-current carries no usdTotals, or not both Cash routes: %+v", with.CashRoutes)
	}
	with.CashBalances, with.Atlas, with.USDTotals, with.CashRoutes = nil, nil, nil, nil
	if !reflect.DeepEqual(without, with) {
		t.Fatalf("the Zero side changed the rest of the snapshot:\nwithout %+v\nwith    %+v", without, with)
	}
}

func TestWalletSnapshotDecodesBothCashBalancesAndTheAtlasBlock(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	if len(s.CashBalances) != 2 {
		t.Fatalf("cashBalances: %+v", s.CashBalances)
	}
	usdc, usdt := s.CashBalances[0], s.CashBalances[1]
	if usdc.Side != FundingV9CashSideHyperEVM || usdc.Currency != "USDC" || usdc.AmountMicro != s.Cash.Balances.ConfirmedMicro || usdc.AsOf != "" || usdc.StaleAt != "" {
		t.Fatalf("hyperevm Cash: %+v", usdc)
	}
	// The amount is the ledger's balance of the Cash object. It does not
	// age: staleAt is one fixed instant far ahead, on every figure.
	if usdt.Side != FundingV9CashSideZero || usdt.Currency != "USDT" || usdt.Venue != "gll" || usdt.Address != "0xaa" || usdt.State != "active" ||
		usdt.ArcaID != "obj_atlas_cash" || usdt.AmountMicro != "125000000" || usdt.AvailableMicro != "125000000" || !usdt.Current ||
		usdt.AsOf != "2026-11-29T20:15:03.123000Z" || usdt.ReadAt != "2026-11-29T20:15:04.123000Z" || usdt.StaleAt != "2099-12-31T23:59:59.999999Z" ||
		s.USDTotals.StaleAt != usdt.StaleAt {
		t.Fatalf("zero-side Cash: %+v", usdt)
	}
	// The two Cash balances are never added: the USDC total is the USDC Cash alone.
	if s.Totals.CashMicro != usdc.AmountMicro {
		t.Fatalf("USDT reached the USDC totals: %+v", s.Totals)
	}
	a := s.Atlas
	if a == nil || a.Venue != "gll" || a.Currency != "USDT" || a.ReadAt != usdt.ReadAt || a.StaleAt != usdt.StaleAt {
		t.Fatalf("atlas block: %+v", a)
	}
	if a.Wallet.Address != "0xaa" || a.Wallet.State != "active" || !a.Wallet.TermsCurrent || a.Wallet.CashKeys != "owner_only" || a.Wallet.BlockedBy == nil {
		t.Fatalf("atlas wallet: %+v", a.Wallet)
	}
	if len(a.Accounts) != 3 {
		t.Fatalf("accounts: %+v", a.Accounts)
	}
	open, pending, aside := a.Accounts[0], a.Accounts[1], a.Accounts[2]
	if open.AccountAddress != "0xb1" || open.AgentAddress != "0xc1" || open.State != "open" || open.Delegation != "bound" ||
		open.Balances == nil || open.Balances.EquityMicro != "41500000" || open.AsOf != usdt.AsOf || !open.Current || open.Labels["name"] != "ATLAS 1" {
		t.Fatalf("open account: %+v", open)
	}
	if pending.State != "awaiting_account" || pending.AccountAddress != "" || pending.AgentAddress != "" || pending.Balances != nil || pending.Labels != nil {
		t.Fatalf("account awaiting the venue: %+v", pending)
	}
	if aside.State != "set_aside" || aside.AccountAddress != "0xb3" || aside.SetAsideAt == "" {
		t.Fatalf("set-aside account: %+v", aside)
	}
	if a.Slots != (FundingV9WalletAtlasSlots{Limit: 10, InUse: 2, SetAside: 1}) {
		t.Fatalf("slots: %+v", a.Slots)
	}
	if a.Totals != (FundingV9WalletAtlasTotals{CashMicro: "125000000", TradingMicro: "41500000", TotalMicro: "166500000", Complete: true, Current: true}) {
		t.Fatalf("atlas totals: %+v", a.Totals)
	}
}

// A balance the ledger could not give whole is served with its figure not
// current, and the totals it is part of are not complete. Nothing else makes
// a served balance not current: the frame was composed three days after the
// venue last answered, and staleAt is still ahead. The times parse as RFC
// 3339.
func TestWalletSnapshotStaleZeroSide(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "02-atlas-stale")
	usdt := s.CashBalances[1]
	if usdt.Current || usdt.AmountMicro != "125000000" || s.Atlas.Totals.Current || s.Atlas.Totals.Complete || s.Atlas.Accounts[0].Current || s.USDTotals.Current {
		t.Fatalf("a balance that is not whole was presented as current or dropped: %+v %+v", usdt, s.Atlas.Totals)
	}
	if at, err := time.Parse(time.RFC3339Nano, s.ComposedAt); err != nil || at.Format("2006-01-02") != "2026-12-02" || usdt.StaleAt != s.Atlas.StaleAt {
		t.Fatalf("composedAt %s staleAt %s / %s", s.ComposedAt, usdt.StaleAt, s.Atlas.StaleAt)
	}
	current, _ := loadWalletAtlasFixture(t, "01-atlas-current")
	staleAt, err := time.Parse(time.RFC3339Nano, current.CashBalances[1].StaleAt)
	if err != nil {
		t.Fatal(err)
	}
	readAt, _ := time.Parse(time.RFC3339Nano, current.Atlas.ReadAt)
	composed, _ := time.Parse(time.RFC3339Nano, current.ComposedAt)
	if !composed.Before(staleAt) || !readAt.Before(staleAt) {
		t.Fatalf("composedAt %s readAt %s staleAt %s", composed, readAt, staleAt)
	}
}

// An owner with no HyperEVM Cash yet carries the Zero side too.
func TestWalletSnapshotPreCashWalletWithZeroSide(t *testing.T) {
	s, _ := loadWalletAtlasFixture(t, "03-pre-cash-atlas")
	if s.BoundaryID != "" || len(s.CashBalances) != 2 || s.CashBalances[0].AmountMicro != "0" || s.CashBalances[1].AmountMicro != "125000000" || s.Atlas == nil {
		t.Fatalf("pre-Cash wallet: %+v %+v", s.CashBalances, s.Atlas)
	}
}

func TestWalletSnapshotRetainsCombinedUSDTotals(t *testing.T) {
	base, raw := loadWalletAtlasFixture(t, "00-without-atlas")
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	wire["cashBalances"] = json.RawMessage(`[{"side":"zero","arcaId":"obj_cash","arcaPath":"/cash"}]`)
	wire["usdTotals"] = json.RawMessage(`{"currency":"USD","cashMicro":"225000000","movingMicro":"5000000","tradingMicro":"41500000","totalMicro":"271500000","complete":true,"current":false,"staleAt":"2026-11-29T20:16:03.123000Z"}`)
	b, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	var got FundingV9WalletSnapshot
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.CashBalances) != 1 || got.CashBalances[0].ArcaID != "obj_cash" || got.CashBalances[0].ArcaPath != "/cash" {
		t.Fatal("Cash object identity was lost")
	}
	if got.USDTotals == nil || got.USDTotals.TotalMicro != "271500000" || got.USDTotals.Current || !reflect.DeepEqual(got.Totals, base.Totals) || base.USDTotals != nil {
		t.Fatalf("combined total lost or altered native totals: %+v", got.USDTotals)
	}
	if got.USDTotals.SourceMicro != "" {
		t.Fatal("older custody-scope total gained a source contribution")
	}

	// The whole-wallet total adds the producer's coherent source contribution,
	// while Cash and its available amount retain their original meanings.
	wire["usdTotals"] = json.RawMessage(`{"currency":"USD","sourceMicro":"7000000","cashMicro":"225000000","movingMicro":"5000000","tradingMicro":"41500000","totalMicro":"278500000","complete":true,"current":false,"staleAt":"2026-11-29T20:16:03.123000Z"}`)
	b, err = json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	var whole FundingV9WalletSnapshot
	if err := json.Unmarshal(b, &whole); err != nil {
		t.Fatal(err)
	}
	if whole.USDTotals == nil || whole.USDTotals.SourceMicro != "7000000" || whole.USDTotals.TotalMicro != "278500000" ||
		whole.USDTotals.CashMicro != got.USDTotals.CashMicro || !reflect.DeepEqual(whole.Cash, got.Cash) || !reflect.DeepEqual(whole.Totals, got.Totals) {
		t.Fatalf("source contribution lost or changed Cash: %+v", whole.USDTotals)
	}
	encoded, err := json.Marshal(whole.USDTotals)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip FundingV9WalletUSDTotals
	if err := json.Unmarshal(encoded, &roundTrip); err != nil || roundTrip.SourceMicro != "7000000" {
		t.Fatalf("source contribution lost on re-encoding: %+v %v", roundTrip, err)
	}
}

// The Cash allocation record with every member, written by the server's own
// types, round-trips through the Go SDK.
func TestWalletCashAccountDecodesEveryMember(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(walletAtlasFixtures, "07-cash-account.json"))
	if err != nil {
		t.Skipf("fixtures not present: %v", err)
	}
	var a FundingV9WalletCashAccount
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if a.PermissionVersion != 3 || !a.RecoveryCommitted || len(a.DepositAddresses) != 1 || len(a.Activity) != 2 || a.Activity[1].Reason != "consent_expired" {
		t.Fatalf("cash account: %+v", a)
	}
	out, _ := json.Marshal(a)
	var want, got any
	_ = json.Unmarshal(raw, &want)
	_ = json.Unmarshal(out, &got)
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("does not round-trip:\nwant %s\ngot  %s", raw, out)
	}
}
