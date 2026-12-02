package arca

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readMovesAnyFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "moves-any", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFundingV9AnyMoveQuoteReadsTheContractExample(t *testing.T) {
	var q FundingV9AnyMoveQuote
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote.json"), &q); err != nil {
		t.Fatal(err)
	}
	if q.AmountRaw != "10000000" || q.Fee.AmountRaw != "1030000" || q.Fee.OneTimeSetupRaw != "1000000" || q.DebitRaw != "11030000" ||
		q.TypicalSeconds != 30 || q.MaxSeconds != 1800 || q.Signatures != 3 || q.ExpiresAt != 1796001660 {
		t.Fatalf("quote %+v", q)
	}
	r, err := FundingV9AnyMoveRequestFromQuote("req-1", FundingV9TradingEnd("hyperliquid", "obj_hl"), FundingV9TradingEnd("gll", "obj_at"), q)
	if err != nil {
		t.Fatal(err)
	}
	if r.Ends != "any" || r.FeeRaw != "1030000" || r.QuoteExpiresAt != 1796001660 || r.AmountRaw != "10000000" {
		t.Fatalf("request %+v", r)
	}
}

// Part of Cash cannot reach an ATLAS account yet: the quote says so beside
// its maximum, and says nothing on a route that can take all of it.
func TestFundingV9AnyMoveQuoteSaysWhyItsMaximumIsLess(t *testing.T) {
	var short, whole FundingV9AnyMoveQuote
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote-cash-above-atlas-cash.json"), &short); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote.json"), &whole); err != nil {
		t.Fatal(err)
	}
	if short.MaxReason != FundingV9MaxReasonCashPartUnreachable || short.MaxDebitRaw != "10000000" || whole.MaxReason != "" {
		t.Fatalf("maxReason %q (maxDebitRaw %s) and %q", short.MaxReason, short.MaxDebitRaw, whole.MaxReason)
	}
}

// A server that does not send the revision 11 fields yet still decodes.
func TestFundingV9AnyMoveQuoteFromAnOlderServer(t *testing.T) {
	var q FundingV9AnyMoveQuote
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote-older-server.json"), &q); err != nil {
		t.Fatal(err)
	}
	if q.Fee.AmountRaw != "" || q.Signatures != 0 || q.MaxSeconds != 0 {
		t.Fatalf("quote %+v", q)
	}
	// No fee figure: the request helper refuses rather than echoing "".
	if _, err := FundingV9AnyMoveRequestFromQuote("req-1", FundingV9CashEnd(), FundingV9TradingEnd("gll", "obj_at"), q); err == nil {
		t.Fatal("a quote with no fee was accepted")
	}
}

func TestFundingV9AnyMoveRequestFromQuoteRefusesInconsistentTerms(t *testing.T) {
	var good FundingV9AnyMoveQuote
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote.json"), &good); err != nil {
		t.Fatal(err)
	}
	cash, atlas := FundingV9CashEnd(), FundingV9TradingEnd("gll", "obj_at")
	if _, err := FundingV9AnyMoveRequestFromQuote("req", movesAnyHL, atlas, good); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*FundingV9AnyMoveQuote){
		"debit is not amount plus fee": func(q *FundingV9AnyMoveQuote) { q.DebitRaw = "10000000" },
		"setup larger than the fee":    func(q *FundingV9AnyMoveQuote) { q.Fee.OneTimeSetupRaw = "2000000" },
		"amount above the maximum":     func(q *FundingV9AnyMoveQuote) { q.MaxRaw = "9000000" },
		"no expiry":                    func(q *FundingV9AnyMoveQuote) { q.ExpiresAt = 0 },
		"no amount":                    func(q *FundingV9AnyMoveQuote) { q.AmountRaw = "" },
		"no legs":                      func(q *FundingV9AnyMoveQuote) { q.Legs = nil },
	}
	for name, mutate := range cases {
		q := good
		q.Legs = append([]FundingV9MoveQuoteLeg(nil), good.Legs...)
		mutate(&q)
		if _, err := FundingV9AnyMoveRequestFromQuote("req", movesAnyHL, atlas, q); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, ends := range map[string][2]FundingV9MoveEnd{
		"cash to cash":        {cash, cash},
		"same account":        {atlas, atlas},
		"cash naming a venue": {{Kind: "cash", Venue: "gll"}, atlas},
		"unknown venue":       {cash, FundingV9TradingEnd("hyperevm", "obj_x")},
		"trading with no id":  {cash, FundingV9TradingEnd("hyperliquid", "")},
	} {
		if _, err := FundingV9AnyMoveRequestFromQuote("req", ends[0], ends[1], good); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFundingV9AnyMoveAdmissionReadsLegsAndOwnerAction(t *testing.T) {
	var adm FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-waiting.json"), &adm); err != nil {
		t.Fatal(err)
	}
	op := adm.Operation
	if op.Stage != FundingV9MoveStageWaitingForSignature || op.Status != "pending" || op.Move == nil {
		t.Fatalf("operation %+v", op)
	}
	m := op.Move
	if m.From.Kind != "trading" || m.From.Venue != "hyperliquid" || m.From.ArcaID != "obj_hl" || m.To.Venue != "gll" || m.To.ArcaID != "obj_at" {
		t.Fatalf("ends %+v %+v", m.From, m.To)
	}
	if m.Fee == nil || m.Fee.OneTimeSetupRaw != "1000000" || m.TypicalSeconds != 30 || m.MaxSeconds != 1800 || m.RestsIn != nil {
		t.Fatalf("move %+v", m)
	}
	if len(m.Legs) != 3 || m.Legs[0].State != FundingV9MoveLegWaitingForSignature || m.Legs[2].Signer != FundingV9MoveSignerAtlasWallet {
		t.Fatalf("legs %+v", m.Legs)
	}
	if adm.OwnerAction == nil || adm.OwnerAction.LegIndex == nil || *adm.OwnerAction.LegIndex != 0 || len(adm.OwnerAction.TypedData) == 0 || len(adm.OwnerAction.Request) != 0 {
		t.Fatalf("owner action %+v", adm.OwnerAction)
	}
}

func TestFundingV9AnyMoveStoppedSaysWhereTheMoneyRests(t *testing.T) {
	var adm FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-stopped.json"), &adm); err != nil {
		t.Fatal(err)
	}
	m := adm.Operation.Move
	if adm.Operation.Stage != FundingV9MoveStageStopped || adm.Operation.Status != "stopped" || adm.OwnerAction != nil {
		t.Fatalf("admission %+v", adm)
	}
	if m.RestsIn == nil || m.RestsIn.Place != FundingV9MoveRestsInYourWallet || m.RestsIn.AmountRaw != "11030000" || m.RestsIn.ArcaID != "" {
		t.Fatalf("rests in %+v", m.RestsIn)
	}
	if m.Legs[1].State != FundingV9MoveLegStopped {
		t.Fatalf("legs %+v", m.Legs)
	}
}

// A revision 10 ATLAS owner action has no legIndex and still decodes as before.
func TestFundingV9AtlasOwnerActionWithoutLegIndex(t *testing.T) {
	var a FundingV9AtlasOwnerAction
	if err := json.Unmarshal([]byte(`{"request":{"txId":"0x01"},"typedData":{},"notice":"n"}`), &a); err != nil || a.LegIndex != nil || len(a.Request) == 0 {
		t.Fatalf("action %+v err %v", a, err)
	}
}

func TestFundingV9AnyMoveRoutesSendTheContractBodies(t *testing.T) {
	var bodies = map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/custody/v9/funding/")
		bodies[path] = body
		w.Header().Set("Content-Type", "application/json")
		switch path {
		case "moves/quote":
			w.Write(append(append([]byte(`{"success":true,"data":`), readMovesAnyFixture(t, "quote.json")...), '}'))
		case "moves/retire":
			w.Write([]byte(`{"success":true,"data":{"status":"retired","requestId":"req-1","operationId":"opr_01jfmoveany0000000000000"}}`))
		default:
			w.Write(append(append([]byte(`{"success":true,"data":`), readMovesAnyFixture(t, "admission-waiting.json")...), '}'))
		}
	}))
	defer srv.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: srv.URL + "/api/v1", credential: "fixture"}), resolvedRealmID: "realm"}
	ctx := context.Background()
	from, to := FundingV9TradingEnd("hyperliquid", "obj_hl"), FundingV9TradingEnd("gll", "obj_at")

	q, err := a.QuoteFundingV9AnyMove(ctx, FundingV9AnyMoveQuoteRequest{From: from, To: to, AmountRaw: "10000000"})
	if err != nil || q.Signatures != 3 || q.MaxDebitRaw != "251030000" {
		t.Fatalf("quote %+v err %v", q, err)
	}
	if b := bodies["moves/quote"]; b["ends"] != "any" || b["realmId"] != "realm" || b["from"].(map[string]any)["venue"] != "hyperliquid" {
		t.Fatalf("quote body %v", b)
	} else if _, ok := b["debitRaw"]; ok {
		t.Fatalf("an amount quote sent debitRaw: %v", b)
	}
	// What leaves the source, fees included, in place of what arrives.
	if _, err := a.QuoteFundingV9AnyMove(ctx, FundingV9AnyMoveQuoteRequest{From: from, To: to, DebitRaw: "11030000"}); err != nil {
		t.Fatal(err)
	}
	if b := bodies["moves/quote"]; b["debitRaw"] != "11030000" || b["amountRaw"] != nil {
		t.Fatalf("debit quote body %v", b)
	}
	if _, err := a.QuoteFundingV9AnyMove(ctx, FundingV9AnyMoveQuoteRequest{From: from, To: to, AmountRaw: "10000000", DebitRaw: "11030000"}); err == nil {
		t.Fatal("a quote with both amountRaw and debitRaw was sent")
	}
	req, err := FundingV9AnyMoveRequestFromQuote("req-1", from, to, q)
	if err != nil {
		t.Fatal(err)
	}
	adm, err := a.CreateFundingV9AnyMove(ctx, req)
	if err != nil || adm.OwnerAction == nil {
		t.Fatalf("admission %+v err %v", adm, err)
	}
	b := bodies["moves"]
	if b["ends"] != "any" || b["feeRaw"] != "1030000" || b["oneTimeSetupRaw"] != "1000000" || b["quoteExpiresAt"] != float64(1796001660) || b["requestId"] != "req-1" {
		t.Fatalf("create body %v", b)
	}
	if _, ok := b["fromArcaId"]; ok {
		t.Fatalf("create body carries a revision 10 selector: %v", b)
	}
	if cash, _ := json.Marshal(FundingV9CashEnd()); string(cash) != `{"kind":"cash"}` {
		t.Fatalf("cash end %s", cash)
	}

	if _, err := a.SubmitFundingV9MoveLegSignature(ctx, adm.Operation.OperationID, 0, "0xsig"); err != nil {
		t.Fatal(err)
	}
	if b := bodies["moves/opr_01jfmoveany0000000000000/signature"]; b["legIndex"] != float64(0) || b["signature"] != "0xsig" || b["realmId"] != "realm" {
		t.Fatalf("signature body %v", b)
	} else if _, ok := b["txId"]; ok {
		t.Fatalf("signature body carries txId: %v", b)
	}
	if _, err := a.SubmitFundingV9MoveLegSignature(ctx, "opr_other", 0, "0xsig"); err == nil {
		t.Fatal("an answer for another move was accepted")
	}
	if _, err := a.SubmitFundingV9MoveLegSignature(ctx, "opr_x", -1, "0xsig"); err == nil {
		t.Fatal("a negative leg index was sent")
	}

	_, retired, err := a.RetireFundingV9AnyMove(ctx, req)
	if err != nil || !retired || bodies["moves/retire"]["ends"] != "any" {
		t.Fatalf("retired %v err %v body %v", retired, err, bodies["moves/retire"])
	}

	if _, err := a.QuoteFundingV9AnyMove(ctx, FundingV9AnyMoveQuoteRequest{From: FundingV9CashEnd(), To: FundingV9CashEnd()}); err == nil {
		t.Fatal("Cash to Cash was quoted")
	}
}

var movesAnyHL = FundingV9TradingEnd("hyperliquid", "obj_hl")

func movesAnyQuote(t *testing.T) FundingV9AnyMoveQuote {
	t.Helper()
	var q FundingV9AnyMoveQuote
	if err := json.Unmarshal(readMovesAnyFixture(t, "quote.json"), &q); err != nil {
		t.Fatal(err)
	}
	return q
}

// The contract's invariant on the leg that pays the solver, and its pin.
func TestCheckFundingV9AnyMoveQuoteBackstopsTheSolverLeg(t *testing.T) {
	if err := CheckFundingV9AnyMoveQuote(movesAnyHL, movesAnyQuote(t)); err != nil {
		t.Fatal(err)
	}
	solver := func(q *FundingV9AnyMoveQuote) *FundingV9MoveQuoteLeg { return &q.Legs[1] }
	cases := map[string]func(q *FundingV9AnyMoveQuote){
		"another solver": func(q *FundingV9AnyMoveQuote) {
			l := solver(q)
			e := *l.Expect
			e.Destination = "0x3333333333333333333333333333333333333333"
			l.Expect = &e
		},
		"the pin in mixed case": func(q *FundingV9AnyMoveQuote) {
			l := solver(q)
			e := *l.Expect
			e.Destination = "0xB070aee25ce435e3c6cbfd2376639f7e23358ecf"
			l.Expect = &e
		},
		"less than the amount to the solver": func(q *FundingV9AnyMoveQuote) {
			l := solver(q)
			e := *l.Expect
			l.SendRaw, e.AmountRaw = "9999999", "9999999"
			l.Expect = &e
		},
		"the setup spent on the solver": func(q *FundingV9AnyMoveQuote) {
			l := solver(q)
			e := *l.Expect
			l.SendRaw, e.AmountRaw = "10030001", "10030001"
			l.Expect = &e
		},
		"a SendAsset amount other than sendRaw": func(q *FundingV9AnyMoveQuote) {
			l := solver(q)
			e := *l.Expect
			e.AmountRaw = "10000000"
			l.Expect = &e
		},
		"a signed leg with no expected document": func(q *FundingV9AnyMoveQuote) { q.Legs[2].Expect = nil },
		"an unknown document kind": func(q *FundingV9AnyMoveQuote) {
			e := *q.Legs[0].Expect
			e.Kind = "permit"
			q.Legs[0].Expect = &e
		},
		"a signature count that is not the signed legs'": func(q *FundingV9AnyMoveQuote) { q.Signatures = 2 },
		"legs out of order":                 func(q *FundingV9AnyMoveQuote) { q.Legs[0].Index, q.Legs[1].Index = 1, 0 },
		"an unknown signer":                 func(q *FundingV9AnyMoveQuote) { q.Legs[0].Signer = "arca" },
		"a leg sending more than the debit": func(q *FundingV9AnyMoveQuote) { q.Legs[0].SendRaw = "11030001" },
		"a V9 Move from another of the owner's accounts": func(q *FundingV9AnyMoveQuote) {
			e := *q.Legs[0].Expect
			e.From.ArcaID = "obj_other"
			q.Legs[0].Expect = &e
		},
		"a V9 Move with no local id": func(q *FundingV9AnyMoveQuote) {
			e := *q.Legs[0].Expect
			e.From.LocalID = ""
			q.Legs[0].Expect = &e
		},
	}
	for name, mutate := range cases {
		q := movesAnyQuote(t)
		mutate(&q)
		if err := CheckFundingV9AnyMoveQuote(movesAnyHL, q); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := FundingV9AnyMoveRequestFromQuote("req", FundingV9TradingEnd("hyperliquid", "obj_hl"), FundingV9TradingEnd("gll", "obj_at"), q); err == nil {
			t.Errorf("%s: a request was made", name)
		}
	}
}

func TestCheckFundingV9MoveOwnerActionMatchesTheReviewedLeg(t *testing.T) {
	q := movesAnyQuote(t)
	var adm FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-waiting.json"), &adm); err != nil {
		t.Fatal(err)
	}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, q, *adm.OwnerAction); err != nil {
		t.Fatal(err)
	}
	other := *adm.OwnerAction
	one := 1
	other.LegIndex = &one
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, other) == nil {
		t.Error("an action for leg 1 carrying leg 0's document was accepted")
	}
	changed := *adm.OwnerAction
	e := *changed.Expect
	e.AmountRaw = "11030001"
	changed.Expect = &e
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, changed) == nil {
		t.Error("a changed amount was accepted")
	}
	swapped := *adm.OwnerAction
	se := *swapped.Expect
	se.From.LocalID = "0x08"
	swapped.Expect = &se
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, swapped) == nil {
		t.Error("an action from another local id was accepted")
	}
	if CheckFundingV9MoveOwnerAction(FundingV9TradingEnd("hyperliquid", "obj_other"), q, *adm.OwnerAction) == nil {
		t.Error("a quote checked against another source was accepted")
	}
	if adm.OwnerAction.Expect.From.ArcaID != "obj_hl" || adm.OwnerAction.Expect.From.LocalID == "" {
		t.Errorf("from %+v", adm.OwnerAction.Expect.From)
	}
	noLeg := *adm.OwnerAction
	noLeg.LegIndex = nil
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, noLeg) == nil {
		t.Error("a revision 10 action was accepted as a leg")
	}
}

// A move between any two ends is listed once in the snapshot's operations,
// with its move; the owner action is not there.
func TestFundingV9WalletOperationCarriesTheMove(t *testing.T) {
	var row FundingV9WalletOperation
	if err := json.Unmarshal(readMovesAnyFixture(t, "wallet-operation.json"), &row); err != nil {
		t.Fatal(err)
	}
	if row.Kind != "move" || row.Stage != "stopped" || row.Move == nil || len(row.Move.Legs) != 3 || row.Move.RestsIn == nil || row.Move.RestsIn.Place != "your_wallet" {
		t.Fatalf("row %+v", row)
	}
}

// A move that ended short in Cash names what arrived and what did not.
func TestFundingV9MoveEndingReads(t *testing.T) {
	var m FundingV9MoveState
	raw := `{"offers":[],"ending":{"kind":"failed_partial","deliveredRaw":"140365","remainderRaw":"859635","retry":false}}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m.Offers == nil || m.Ending == nil ||
		*m.Ending != (FundingV9MoveEnding{Kind: "failed_partial", DeliveredRaw: "140365", RemainderRaw: "859635"}) {
		t.Fatalf("%+v %v", m.Ending, err)
	}
}

func TestFundingV9MoveFinishAndMoveBack(t *testing.T) {
	var bodies = map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies[strings.TrimPrefix(r.URL.Path, "/api/v1/custody/v9/funding/")] = body
		w.Header().Set("Content-Type", "application/json")
		w.Write(append(append([]byte(`{"success":true,"data":`), readMovesAnyFixture(t, "admission-stopped.json")...), '}'))
	}))
	defer srv.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: srv.URL + "/api/v1", credential: "fixture"}), resolvedRealmID: "realm"}
	ctx := context.Background()
	id := "opr_01jfmoveany0000000000000"
	if _, err := a.FinishFundingV9Move(ctx, id); err != nil {
		t.Fatal(err)
	}
	if b := bodies["moves/"+id+"/finish"]; len(b) != 1 || b["realmId"] != "realm" {
		t.Fatalf("finish body %v", b)
	}
	if _, err := a.FinishFundingV9Move(ctx, "opr_other"); err == nil {
		t.Fatal("an answer for another move was accepted")
	}
	req, err := FundingV9AnyMoveRequestFromQuote("req-back", movesAnyHL, FundingV9TradingEnd("hyperliquid", "obj_hl2"), movesAnyQuote(t))
	if err != nil {
		t.Fatal(err)
	}
	req.BackOf = id
	if _, err := a.CreateFundingV9AnyMove(ctx, req); err != nil {
		t.Fatal(err)
	}
	if bodies["moves"]["backOf"] != id {
		t.Fatalf("create body %v", bodies["moves"])
	}
	var m FundingV9MoveState
	if err := json.Unmarshal([]byte(`{"backOf":"opr_a","movedBackBy":"opr_b"}`), &m); err != nil || m.BackOf != "opr_a" || m.MovedBackBy != "opr_b" {
		t.Fatalf("move %+v err %v", m, err)
	}
}

// A snapshot row may carry each leg's sendRaw and expect and the waiting
// leg's owner action; all are read when present, so an app can follow a move
// from the stream alone.
func TestFundingV9WalletOperationReadsAWaitingMoveWhole(t *testing.T) {
	var row FundingV9WalletOperation
	if err := json.Unmarshal(readMovesAnyFixture(t, "wallet-operation-waiting.json"), &row); err != nil {
		t.Fatal(err)
	}
	if row.Move == nil || row.Move.Legs[1].SendRaw != "10030000" || row.Move.Legs[1].Expect == nil || row.Move.Legs[1].Expect.Destination != FundingV9MoveSolverAddress {
		t.Fatalf("move %+v", row.Move)
	}
	if row.OwnerAction == nil || row.OwnerAction.LegIndex == nil || *row.OwnerAction.LegIndex != 0 {
		t.Fatalf("owner action %+v", row.OwnerAction)
	}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, movesAnyQuote(t), *row.OwnerAction); err != nil {
		t.Fatal(err)
	}
	var bare FundingV9WalletOperation
	if err := json.Unmarshal(readMovesAnyFixture(t, "wallet-operation.json"), &bare); err != nil || bare.OwnerAction != nil || bare.Move.Legs[0].Expect != nil {
		t.Fatalf("row %+v err %v", bare, err)
	}
}

// An atlas_transfer leg's owner action carries the revision 10 request beside
// its typed data, so the existing ATLAS check verifies the pair.
func TestFundingV9AtlasTransferLegOwnerActionKeepsItsRequest(t *testing.T) {
	var a FundingV9AtlasOwnerAction
	raw := `{"legIndex":2,"request":{"action":"transfer","txId":"0x01"},"typedData":{"primaryType":"AtlasTransaction"},"expect":{"kind":"atlas_transfer","destination":"0x2222222222222222222222222222222222222222","token":"USDT","amountRaw":"10000000","from":{"address":"0x4444444444444444444444444444444444444444"}},"notice":"n"}`
	if err := json.Unmarshal([]byte(raw), &a); err != nil || a.LegIndex == nil || *a.LegIndex != 2 || !strings.Contains(string(a.Request), `"txId":"0x01"`) {
		t.Fatalf("action %+v err %v", a, err)
	}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, movesAnyQuote(t), a); err != nil {
		t.Fatal(err)
	}
}

func TestFundingV9AnyMoveQuoteReadsExpectedAndEnableTradingFirst(t *testing.T) {
	q := movesAnyQuote(t)
	if q.ExpectedRaw != "10000000" || q.Legs[1].EnableTradingFirst {
		t.Fatalf("quote %+v", q)
	}
	low := movesAnyQuote(t)
	low.ExpectedRaw = "9999999"
	if CheckFundingV9AnyMoveQuote(movesAnyHL, low) == nil {
		t.Error("an expected amount below the amount was accepted")
	}
	// A new wallet signs Enable Trading first on the HyperCore to ATLAS leg:
	// one more signature.
	fresh := movesAnyQuote(t)
	fresh.Legs[1].EnableTradingFirst = true
	if CheckFundingV9AnyMoveQuote(movesAnyHL, fresh) == nil {
		t.Error("a signature count missing Enable Trading was accepted")
	}
	fresh.Signatures = 4
	if err := CheckFundingV9AnyMoveQuote(movesAnyHL, fresh); err != nil {
		t.Fatal(err)
	}
	one := 1
	enable := FundingV9AtlasOwnerAction{LegIndex: &one, Document: FundingV9MoveDocumentAtlasEnableTrading,
		Request: json.RawMessage(`{"action":"enableTrading"}`), TypedData: json.RawMessage(`{"primaryType":"X"}`), ExpiresAt: 1796001750}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, fresh, enable); err != nil {
		t.Fatal(err)
	}
	if CheckFundingV9MoveOwnerAction(movesAnyHL, movesAnyQuote(t), enable) == nil {
		t.Error("Enable Trading on a leg the quote does not mark was accepted")
	}
	noRequest := enable
	noRequest.Request = nil
	if CheckFundingV9MoveOwnerAction(movesAnyHL, fresh, noRequest) == nil {
		t.Error("Enable Trading with no request was accepted")
	}
}

func TestFundingV9MoveOwnerActionDocumentAndServiceTransfer(t *testing.T) {
	q := movesAnyQuote(t)
	var adm FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-waiting.json"), &adm); err != nil {
		t.Fatal(err)
	}
	if adm.OwnerAction.Document != "v9_move" || adm.OwnerAction.ExpiresAt != 1796001750 {
		t.Fatalf("action %+v", adm.OwnerAction)
	}
	wrong := *adm.OwnerAction
	wrong.Document = "atlas_transfer"
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, wrong) == nil {
		t.Error("a document other than the expected kind was accepted")
	}
	// An ATLAS transfer with no request is submitted by the transfer service:
	// it may pay only the service's ATLAS account.
	two := 2
	expect := *q.Legs[2].Expect
	relayed := FundingV9AtlasOwnerAction{LegIndex: &two, Document: "atlas_transfer", Expect: &expect, TypedData: json.RawMessage(`{"primaryType":"AtlasTransaction"}`)}
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, relayed) == nil {
		t.Error("a service-submitted transfer to a trading account was accepted")
	}
	relayed.Request = json.RawMessage(`{"action":"transfer"}`)
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, q, relayed); err != nil {
		t.Fatal(err)
	}
	service := movesAnyQuote(t)
	se := *service.Legs[2].Expect
	se.Destination = FundingV9MoveAtlasServiceAccount
	service.Legs[2].Expect = &se
	submitted := FundingV9AtlasOwnerAction{LegIndex: &two, Document: "atlas_transfer", Expect: &se, TypedData: json.RawMessage(`{"primaryType":"AtlasTransaction"}`)}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, service, submitted); err != nil {
		t.Fatal(err)
	}
}

// A stopped move says what it offers; absent means nothing, never both.
func TestFundingV9MoveOffers(t *testing.T) {
	var stopped, waiting FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-stopped.json"), &stopped); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-waiting.json"), &waiting); err != nil {
		t.Fatal(err)
	}
	if got := stopped.Operation.Move.Offers; len(got) != 1 || got[0] != FundingV9MoveOfferFinish {
		t.Fatalf("offers %v", got)
	}
	if waiting.Operation.Move.Offers != nil {
		t.Fatalf("a waiting move offers %v", waiting.Operation.Move.Offers)
	}
	var row FundingV9WalletOperation
	if err := json.Unmarshal(readMovesAnyFixture(t, "wallet-operation.json"), &row); err != nil || len(row.Move.Offers) != 1 {
		t.Fatalf("row %+v err %v", row.Move, err)
	}
	var later FundingV9MoveState
	if err := json.Unmarshal([]byte(`{"offers":["finish","move_back","split"]}`), &later); err != nil || len(later.Offers) != 3 || later.Offers[2] != "split" {
		t.Fatalf("move %+v err %v", later, err)
	}
}

// Every leg that pays the solver, the ATLAS-out transfer included, is held to
// deliverRaw <= amountRaw and deliverRaw <= sendRaw <= debitRaw - setup; with
// no deliverRaw it must deliver the whole amount.
func TestCheckFundingV9AnyMoveQuoteBoundsEverySolverLeg(t *testing.T) {
	q := movesAnyQuote(t)
	if q.Legs[1].DeliverRaw != "10000000" {
		t.Fatalf("leg %+v", q.Legs[1])
	}
	setSolver := func(q *FundingV9AnyMoveQuote, send, deliver string) {
		e := *q.Legs[1].Expect
		e.AmountRaw = send
		q.Legs[1].Expect, q.Legs[1].SendRaw, q.Legs[1].DeliverRaw = &e, send, deliver
	}
	shortfall := movesAnyQuote(t)
	setSolver(&shortfall, "4000000", "4000000")
	if err := CheckFundingV9AnyMoveQuote(movesAnyHL, shortfall); err != nil {
		t.Fatalf("a shortfall leg was refused: %v", err)
	}
	for name, mutate := range map[string]func(*FundingV9AnyMoveQuote){
		"deliverRaw above the amount":     func(q *FundingV9AnyMoveQuote) { setSolver(q, "10030000", "10000001") },
		"sendRaw below deliverRaw":        func(q *FundingV9AnyMoveQuote) { setSolver(q, "3999999", "4000000") },
		"a short send with no deliverRaw": func(q *FundingV9AnyMoveQuote) { setSolver(q, "4000000", "") },
		"a deliverRaw that is not raw":    func(q *FundingV9AnyMoveQuote) { setSolver(q, "10030000", "1.5") },
	} {
		bad := movesAnyQuote(t)
		mutate(&bad)
		if CheckFundingV9AnyMoveQuote(movesAnyHL, bad) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The ATLAS-out transfer to the service's account is bounded the same way.
	out := func(send, deliver string) FundingV9AnyMoveQuote {
		q := movesAnyQuote(t)
		e := *q.Legs[2].Expect
		e.Destination, e.AmountRaw = FundingV9MoveAtlasServiceAccount, send
		q.Legs[2].Expect, q.Legs[2].SendRaw, q.Legs[2].DeliverRaw = &e, send, deliver
		return q
	}
	if err := CheckFundingV9AnyMoveQuote(movesAnyHL, out("10030000", "10000000")); err != nil {
		t.Fatal(err)
	}
	if CheckFundingV9AnyMoveQuote(movesAnyHL, out("10030001", "10000000")) == nil {
		t.Error("an ATLAS-out send above the debit less the setup was accepted")
	}
	if CheckFundingV9AnyMoveQuote(movesAnyHL, out("9999999", "")) == nil {
		t.Error("an ATLAS-out send below the amount with no deliverRaw was accepted")
	}
}

// After a short credit the legs after it move only what arrived: an owner
// action may carry a lower expect amount, never a higher one; a completed
// move says what was delivered.
func TestFundingV9MoveShortCreditDeliveredAndLowerExpect(t *testing.T) {
	var done, waiting FundingV9MoveAdmission
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-completed.json"), &done); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readMovesAnyFixture(t, "admission-waiting.json"), &waiting); err != nil {
		t.Fatal(err)
	}
	if done.Operation.Stage != FundingV9MoveStageCompleted || done.Operation.Move.DeliveredRaw != "9950000" || waiting.Operation.Move.DeliveredRaw != "" {
		t.Fatalf("delivered %q / %q", done.Operation.Move.DeliveredRaw, waiting.Operation.Move.DeliveredRaw)
	}
	q := movesAnyQuote(t)
	withAmount := func(amount string) FundingV9AtlasOwnerAction {
		a := *waiting.OwnerAction
		e := *a.Expect
		e.AmountRaw = amount
		a.Expect = &e
		return a
	}
	if err := CheckFundingV9MoveOwnerAction(movesAnyHL, q, withAmount("9980000")); err != nil {
		t.Fatalf("a lower amount after a short credit was refused: %v", err)
	}
	for _, amount := range []string{"10030001", "0", "", "9.5"} {
		if CheckFundingV9MoveOwnerAction(movesAnyHL, q, withAmount(amount)) == nil {
			t.Errorf("expect amount %q was accepted", amount)
		}
	}
	lowerElsewhere := withAmount("9980000")
	e := *lowerElsewhere.Expect
	e.Destination = "0x3333333333333333333333333333333333333333"
	lowerElsewhere.Expect = &e
	if CheckFundingV9MoveOwnerAction(movesAnyHL, q, lowerElsewhere) == nil {
		t.Error("a lower amount to another destination was accepted")
	}
}
