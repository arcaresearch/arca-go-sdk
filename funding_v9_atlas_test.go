package arca

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const atlasMoveWallet = "0x1111111111111111111111111111111111111111"
const atlasMoveSub = "0x2222222222222222222222222222222222222222"

func atlasMoveQuoteFixture() FundingV9MoveQuote {
	return FundingV9MoveQuote{Route: "cash_to_trading", Currency: "USDT",
		From:      FundingV9MoveSide{Venue: "gll", Kind: "cash", ArcaID: "obj_cash", ArcaPath: "/owner/provider", AccountAddress: atlasMoveWallet},
		To:        FundingV9MoveSide{Venue: "gll", Kind: "trading", ArcaID: "obj_trading", ArcaPath: "/owner/atlas/trading", AccountAddress: atlasMoveSub},
		AmountRaw: "25500000", ActivationFeeRaw: "0", NetworkFeeRaw: "0", ArrivesRaw: "25500000", DebitRaw: "25500000", MinimumRaw: "1", MaxRaw: "50000000", ExpiresAt: 1795993941}
}

func atlasMoveAdmissionFixture(stage string) FundingV9MoveAdmission {
	q := atlasMoveQuoteFixture()
	a := FundingV9MoveAdmission{Operation: FundingV9Operation{OperationID: "opr_move", Kind: q.Route, Stage: stage, Status: "pending",
		Move: &FundingV9MoveState{Route: q.Route, AmountRaw: q.AmountRaw, DebitRaw: q.DebitRaw,
			Atlas: &FundingV9AtlasMoveState{Venue: "gll", Wallet: atlasMoveWallet, Currency: "USDT", Kind: "transfer", Origin: "relayed", Amount: "25.5", MovementID: "0xtransaction", BoundaryID: "cash-boundary",
				From: FundingV9AtlasMoveEnd{Kind: "cash", ArcaID: q.From.ArcaID, ArcaPath: q.From.ArcaPath, Address: atlasMoveWallet},
				To:   FundingV9AtlasMoveEnd{Kind: "trading", ArcaID: q.To.ArcaID, ArcaPath: q.To.ArcaPath, Address: atlasMoveSub}}}}}
	if stage == "awaiting_consent" {
		a.OwnerAction = &FundingV9AtlasOwnerAction{Request: json.RawMessage(`{"action":"transfer","nonce":"9007199254740993","txId":"0xtransaction","chainId":"33003","amount":"25.5","asset":"1"}`),
			TypedData: json.RawMessage(`{"domain":{"chainId":"33003","salt":"0x1234"},"primaryType":"AtlasTransaction","types":{},"message":{"nonce":"9007199254740993"}}`), Notice: "Move USDT"}
	} else {
		a.Operation.Move.Atlas.Signed = true
		a.Operation.Move.Atlas.BookedAt = "2026-11-29T23:11:21Z"
	}
	return a
}

func TestFundingV9AtlasQuoteConversionRequiresRecordedWalletAndExactTerms(t *testing.T) {
	q := atlasMoveQuoteFixture()
	for _, route := range []string{"cash_to_trading", "trading_to_cash", "trading_to_trading"} {
		t.Run(route, func(t *testing.T) {
			q := q
			q.Route = route
			if route == "trading_to_cash" {
				q.From, q.To = q.To, q.From
			}
			if route == "trading_to_trading" {
				q.From = FundingV9MoveSide{Venue: "gll", Kind: "trading", ArcaID: "obj_other", ArcaPath: "/owner/atlas/other", AccountAddress: "0x3333333333333333333333333333333333333333"}
			}
			r, err := FundingV9AtlasMoveRequestFromQuote("request", atlasMoveWallet, q)
			if err != nil || r.From.WalletAddress != atlasMoveWallet || r.To.WalletAddress != atlasMoveWallet || r.AmountRaw != "25500000" {
				t.Fatalf("conversion %+v %v", r, err)
			}
			raw, _ := json.Marshal(r)
			for _, forbidden := range []string{`"fromArcaId"`, `"toArcaId"`, `"recipient"`, `"setup"`} {
				if strings.Contains(string(raw), forbidden) {
					t.Fatalf("legacy route field leaked: %s", raw)
				}
			}
			if r.From.Kind == "cash" && r.From.ArcaID != "" || r.To.Kind == "cash" && r.To.ArcaID != "" {
				t.Fatal("Cash object ID leaked into end ref")
			}
		})
	}
	for name, mutate := range map[string]func(*FundingV9MoveQuote){
		"mixed venue":    func(q *FundingV9MoveQuote) { q.To.Venue = "hl" },
		"wrong currency": func(q *FundingV9MoveQuote) { q.Currency = "USDC" },
		"foreign Cash":   func(q *FundingV9MoveQuote) { q.From.AccountAddress = atlasMoveSub },
		"outside":        func(q *FundingV9MoveQuote) { q.To.Kind = "external" },
		"same account":   func(q *FundingV9MoveQuote) { q.To = q.From },
		"wrong route":    func(q *FundingV9MoveQuote) { q.Route = "trading_to_cash" },
		"missing object": func(q *FundingV9MoveQuote) { q.To.ArcaID = "" },
		"missing path":   func(q *FundingV9MoveQuote) { q.To.ArcaPath = "" },
		"fee":            func(q *FundingV9MoveQuote) { q.NetworkFeeRaw = "1" },
		"changed debit":  func(q *FundingV9MoveQuote) { q.DebitRaw = "25500001" },
		"fraction":       func(q *FundingV9MoveQuote) { q.AmountRaw = "25.5" },
		"bounds":         func(q *FundingV9MoveQuote) { q.MaxRaw = "1" },
		"setup":          func(q *FundingV9MoveQuote) { q.RequiresSetup = true },
		"refusal":        func(q *FundingV9MoveQuote) { q.Refusal = &FundingV9MoveRefusal{Code: "ABOVE_MAX"} },
	} {
		t.Run(name, func(t *testing.T) {
			bad := q
			mutate(&bad)
			if _, err := FundingV9AtlasMoveRequestFromQuote("request", atlasMoveWallet, bad); err == nil {
				t.Fatal("invalid quote accepted")
			}
		})
	}
	if _, err := FundingV9AtlasMoveRequestFromQuote("request", "", q); err == nil {
		t.Fatal("wallet inferred")
	}
	if got := FundingV9MoveRequestFromQuote("request", q); got.RequestID != "" {
		t.Fatal("legacy helper converted ATLAS")
	}
	q.From.Venue, q.To.Venue, q.Currency = "", "", ""
	legacy := FundingV9MoveRequestFromQuote("request", q)
	if legacy.FromArcaID != "obj_cash" || legacy.ToArcaID != "obj_trading" || legacy.From != nil || legacy.To != nil {
		t.Fatalf("legacy conversion changed: %+v", legacy)
	}
}

func TestFundingV9AtlasQuoteRejectsBlankIdentityAndDeferredFees(t *testing.T) {
	q := atlasMoveQuoteFixture()
	for _, id := range []string{" ", "\t\r\n", "\u00a0"} {
		if _, err := FundingV9AtlasMoveRequestFromQuote(id, atlasMoveWallet, q); err == nil {
			t.Errorf("accepted blank request ID %q", id)
		}
	}
	for name, terms := range map[string]FundingV9DeferredActivationFee{
		"amount":           {DeferredActivationFeeRaw: "1"},
		"malformed amount": {DeferredActivationFeeRaw: "00"},
		"state":            {DeferredActivationFeeState: "pending"},
		"trigger":          {DeferredActivationFeeTrigger: "first_credit"},
	} {
		t.Run(name, func(t *testing.T) {
			q := q
			q.FundingV9DeferredActivationFee = terms
			if _, err := FundingV9AtlasMoveRequestFromQuote("request", atlasMoveWallet, q); err == nil {
				t.Fatal("accepted ATLAS deferred fee terms")
			}
		})
	}
	for _, amount := range []string{"", "0"} {
		q.DeferredActivationFeeRaw = amount
		if got, err := FundingV9AtlasMoveRequestFromQuote(" exact request ", atlasMoveWallet, q); err != nil || got.RequestID != " exact request " {
			t.Fatalf("zero/absent metadata or opaque identity changed: %+v %v", got, err)
		}
	}
}

func TestFundingV9AtlasMoveTransportPreservesIdentityPromptAndRecovery(t *testing.T) {
	initial, pending := atlasMoveAdmissionFixture("awaiting_consent"), atlasMoveAdmissionFixture("venue_pending")
	q := atlasMoveQuoteFixture()
	counts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		counts[key]++
		var out any
		if r.Method == "POST" {
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if string(body["realmId"]) != `"realm"` {
				t.Error("realm was not bound by SDK")
			}
			if strings.HasSuffix(r.URL.Path, "/signature") {
				if string(body["txId"]) != `"0xtransaction"` || string(body["signature"]) != `"owner-signature"` {
					t.Error("signature request changed")
				}
				out = pending
			} else {
				if body["from"] == nil || body["to"] == nil || body["fromArcaId"] != nil || body["toArcaId"] != nil {
					t.Error("ATLAS ends changed into legacy identity")
				}
				switch r.URL.Path {
				case "/api/v1/custody/v9/funding/moves/quote":
					out = q
				case "/api/v1/custody/v9/funding/moves":
					out = initial
				case "/api/v1/custody/v9/funding/moves/retire":
					out = FundingV9MoveResolution{Status: "accepted", RequestID: "request", OperationID: "opr_move", Admission: &initial}
				default:
					t.Error("unexpected POST", r.URL.Path)
				}
			}
		} else if r.URL.Path == "/api/v1/custody/v9/funding/moves" {
			out = FundingV9MoveResolution{Status: "accepted", RequestID: "request", OperationID: "opr_move", Admission: &initial}
		} else {
			out = pending
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": out})
	}))
	defer srv.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: srv.URL + "/api/v1", credential: "fixture"}), resolvedRealmID: "realm"}
	ctx := context.Background()
	r, _ := FundingV9AtlasMoveRequestFromQuote("request", atlasMoveWallet, q)
	quote, err := a.QuoteFundingV9Move(ctx, FundingV9MoveQuoteRequest{RealmID: "foreign", From: r.From, To: r.To, AmountRaw: r.AmountRaw})
	if err != nil || quote.Currency != "USDT" || quote.From.Venue != "gll" {
		t.Fatalf("quote %+v %v", quote, err)
	}
	created, err := a.CreateFundingV9Move(ctx, r)
	if err != nil || !reflect.DeepEqual(created.OwnerAction, initial.OwnerAction) || created.Operation.Move.Atlas.BoundaryID != "cash-boundary" {
		t.Fatalf("admission %+v %v", created, err)
	}
	signed, err := a.SubmitFundingV9MoveSignature(ctx, "opr_move", FundingV9MoveSignatureRequest{RealmID: "foreign", TxID: "0xtransaction", Signature: "owner-signature"})
	if err != nil || signed.Operation.Stage != "venue_pending" || signed.Operation.Status != "pending" || signed.Operation.Move.DebitBooked || signed.OwnerAction != nil {
		t.Fatalf("venue acknowledgment became completion: %+v %v", signed, err)
	}
	got, err := a.GetFundingV9Move(ctx, "opr_move")
	if err != nil || got.Operation.Move.Atlas.MovementID != "0xtransaction" {
		t.Fatal(got, err)
	}
	resolved, err := a.ResolveFundingV9Move(ctx, "request")
	if err != nil || resolved.Admission.OwnerAction == nil {
		t.Fatal(resolved, err)
	}
	retained, retired, err := a.RetireFundingV9Move(ctx, r)
	if err != nil || retired || retained.Operation.OperationID != "opr_move" {
		t.Fatal(retained, retired, err)
	}
	for route, count := range counts {
		if count != 1 {
			t.Fatalf("%s called %d times", route, count)
		}
	}
}

func TestFundingV9AtlasSignatureGatewayFailureIsNotResubmitted(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(503)
		_, _ = fmt.Fprint(w, "unknown outcome")
	}))
	defer srv.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: srv.URL, credential: "fixture"}), resolvedRealmID: "realm"}
	if _, err := a.SubmitFundingV9MoveSignature(context.Background(), "opr_move", FundingV9MoveSignatureRequest{TxID: "tx", Signature: "signature"}); err == nil || calls != 1 {
		t.Fatalf("unknown mutation retried: %d %v", calls, err)
	}
}

func TestFundingV9AtlasSignatureRejectsDifferentOperationReply(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": atlasMoveAdmissionFixture("venue_pending")})
	}))
	defer s.Close()
	a, err := New(Config{APIKey: "test", Realm: "00000000-1111-2222-3333-444444444444", BaseURL: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SubmitFundingV9MoveSignature(context.Background(), "opr_other", FundingV9MoveSignatureRequest{TxID: "0xtransaction", Signature: "0xsigned"}); err == nil {
		t.Fatal("accepted a different operation's signature reply")
	}
}

func TestWalletAtlasOperationsRemainSeparateFromLegacyMoneyAndKeepTruncation(t *testing.T) {
	base, raw := loadWalletAtlasFixture(t, "00-without-atlas")
	var wire map[string]json.RawMessage
	_ = json.Unmarshal(raw, &wire)
	op := atlasMoveAdmissionFixture("venue_pending").Operation
	wire["atlasOperations"], _ = json.Marshal([]FundingV9Operation{op})
	wire["atlasOperationsTruncated"] = json.RawMessage(`true`)
	raw, _ = json.Marshal(wire)
	var got FundingV9WalletSnapshot
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.AtlasOperations) != 1 || got.AtlasOperations[0].Move.Atlas.Wallet != atlasMoveWallet || !got.AtlasOperationsTruncated ||
		!reflect.DeepEqual(got.Operations, base.Operations) || !reflect.DeepEqual(got.Moving, base.Moving) || !reflect.DeepEqual(got.Totals, base.Totals) {
		t.Fatal("ATLAS operation lost or entered legacy money")
	}
	encoded, _ := json.Marshal(got)
	var roundTrip FundingV9WalletSnapshot
	if err := json.Unmarshal(encoded, &roundTrip); err != nil || !roundTrip.AtlasOperationsTruncated || roundTrip.AtlasOperations[0].Move.Atlas.BookedAt == "" {
		t.Fatal("operation proof lost on roundtrip", err)
	}
	if base.AtlasOperations != nil || base.AtlasOperationsTruncated {
		t.Fatal("older snapshot acquired ATLAS progress")
	}
}
