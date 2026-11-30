package arca

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// The crossing's wire shapes, from documents/contracts/atlas-moves.md
// revision 4 ("The crossing between the two Cash accounts"), round-trip
// through the SDK's types exactly. A product backend that relays them through
// the SDK (Gobi's refuses anything that does not round-trip) would otherwise
// drop every crossing field.

func roundTrip[T any](t *testing.T, name, raw string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var want, got any
	_ = json.Unmarshal([]byte(raw), &want)
	_ = json.Unmarshal(out, &got)
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("%s does not round-trip:\nwant %s\ngot  %s", name, raw, out)
	}
	return v
}

const crossingRoutesJSON = `[
  {"route":"cash_to_cash","direction":"into_atlas","from":"hyperevm","to":"zero","currencyIn":"USDC","currencyOut":"USDT","allowed":true,"reason":"","requiresSetup":true,"minimumRaw":"1000000","maxRaw":"2500000000","limitedBy":"balance","routeMaxRaw":"","routeMaxReadAt":"","routeMaxStaleAt":"","typicalSeconds":150,"maxSeconds":2400},
  {"route":"cash_to_cash","direction":"out_of_atlas","from":"zero","to":"hyperevm","currencyIn":"USDT","currencyOut":"USDC","allowed":true,"reason":"","requiresSetup":false,"minimumRaw":"1000000","maxRaw":"100000000","limitedBy":"route","routeMaxRaw":"100000000","routeMaxReadAt":"2026-11-30T18:02:11Z","routeMaxStaleAt":"2026-11-30T18:07:11Z","typicalSeconds":90,"maxSeconds":1800},
  {"route":"cash_to_cash","direction":"into_atlas","from":"hyperevm","to":"zero","currencyIn":"USDC","currencyOut":"USDT","allowed":false,"reason":"route_disabled","requiresSetup":true,"minimumRaw":"","maxRaw":"","limitedBy":"","routeMaxRaw":"","routeMaxReadAt":"","routeMaxStaleAt":"","typicalSeconds":150,"maxSeconds":2400}
]`

const crossingQuoteIntoJSON = `{
  "route":"cash_to_cash",
  "from":{"kind":"cash","arcaId":"obj_cash","arcaPath":"/users/u1","boundaryId":"0xb","accountAddress":"0xowner","venue":"hyperevm"},
  "to":{"kind":"cash","arcaId":"","arcaPath":"/users/u1/privy","boundaryId":"","accountAddress":"0x6076","venue":"gll"},
  "amountRaw":"1000000000","debitRaw":"1000000000","arrivesRaw":"1000876038","activationFeeRaw":"0","networkFeeRaw":"0",
  "minimumRaw":"1000000","maxRaw":"2500000000","requiresSetup":false,"expiresAt":1796001660,"currency":"USDC",
  "fromActivation":"","toActivation":"","fromActivationAfter":"","toActivationAfter":"",
  "crossing":{"direction":"into_atlas","currencyIn":"USDC","currencyOut":"USDT","amountInRaw":"1000000000","expectedOutRaw":"1000876038",
    "minimumOutRaw":"999875161","conversionRaw":"876038","minimumConversionRaw":"-124839",
    "fees":[{"name":"circle_bridge","amountRaw":"0","currency":"USDC","paidBy":"deducted"},{"name":"layerzero_message","amountRaw":"17000","currency":"USD","paidBy":"arca"},{"name":"network_gas","amountRaw":"40000","currency":"USD","paidBy":"arca"}],
    "returnsIfNotDelivered":"1000000000","deadlineSeconds":1800,"typicalSeconds":150,"maxSeconds":2400,"limitedBy":"balance","routeMaxRaw":"","routeMaxReadAt":"","routeMaxStaleAt":"",
    "forwarder":"0xforwarder","priceReadAt":"2026-11-30T18:02:10Z"}
}`

const crossingQuoteOutJSON = `{"direction":"out_of_atlas","currencyIn":"USDT","currencyOut":"USDC","amountInRaw":"100000000","expectedOutRaw":"99885434","minimumOutRaw":"99683045",
  "conversionRaw":"-114566","minimumConversionRaw":"-316955",
  "fees":[{"name":"transfer_service","amountRaw":"6700","currency":"USD","paidBy":"deducted"},{"name":"circle_bridge","amountRaw":"0","currency":"USDC","paidBy":"deducted"},{"name":"network_gas","amountRaw":"40000","currency":"USD","paidBy":"arca"}],
  "typicalSeconds":90,"maxSeconds":1800,"limitedBy":"route","routeMaxRaw":"100000000","routeMaxReadAt":"2026-11-30T18:02:11Z","routeMaxStaleAt":"2026-11-30T18:07:11Z",
  "polygonAddress":"0xreturn","priceReadAt":"2026-11-30T18:02:11Z"}`

const crossingAdmitJSON = `{"realmId":"rlm_1","requestId":"key","from":{"venue":"hyperevm","kind":"cash","arcaId":"obj_cash"},"to":{"venue":"gll","kind":"cash","walletAddress":"0x6076"},
  "amountRaw":"1000000000","activationFeeRaw":"0","networkFeeRaw":"0","fromActivation":"","toActivation":"","quoteExpiresAt":1796001660,"minimumOutRaw":"999875161"}`

const crossingOwnerActionJSON = `{"request":{"action":"transfer","network":"mainnet","chainId":"33003"},"typedData":{"types":{},"primaryType":"AtlasTransaction","domain":{},"message":{}},
  "notice":"Signing sends 100 USDT out of your ATLAS wallet.",
  "crossing":{"provider":"layerzero_value_transfer","quoteId":"q1","destinationChainId":"137","destinationToken":"0xc2132D05D31c914a87C6611C10748AEb04B58e8F","destinationAddress":"0xreturn","destinationMinimumRaw":"99982993"}}`

const crossingMoveJSON = `{"direction":"into_atlas","leg":"sent","outcome":"","currencyIn":"USDC","currencyOut":"USDT","amountInRaw":"1000000000","expectedOutRaw":"1000876038",
  "minimumOutRaw":"999875161","arrivedRaw":"","returnedRaw":"","deadline":1796003460,
  "evidence":[{"leg":"burned","chainId":"999","txHash":"0x1","at":"2026-11-30T18:02:31Z"},{"leg":"sent","chainId":"137","txHash":"0x2","at":"2026-11-30T18:02:48Z"}]}`

const crossingChunkedMoveJSON = `{"direction":"into_atlas","leg":"returned","outcome":"partial","currencyIn":"USDC","currencyOut":"USDT","amountInRaw":"40000000000",
  "expectedOutRaw":"40035041520","minimumOutRaw":"39995006440","arrivedRaw":"25021901000","returnedRaw":"15000000000","deadline":1796003460,"evidence":[],
  "chunks":[{"index":0,"amountInRaw":"25000000000","leg":"completed","arrivedRaw":"25021901000","evidence":[{"leg":"burned","chainId":"999","txHash":"0x1","at":"2026-11-30T18:02:31Z"}]},
            {"index":1,"amountInRaw":"15000000000","leg":"returned","arrivedRaw":"","evidence":[{"leg":"returning","chainId":"137","txHash":"0x3","at":"2026-11-30T18:40:02Z"}]}]}`

const crossingMovingJSON = `{"operationId":"opr_1","kind":"cash_to_cash","leg":"in_transit","amountMicro":"1000000000","from":{"kind":"cash"},"to":{"kind":"cash"},"currency":"USDC"}`

func TestFundingV9CrossingShapesRoundTrip(t *testing.T) {
	routes := roundTrip[[]FundingV9CashRoutePreview](t, "cashRoutes", crossingRoutesJSON)
	if routes[1].LimitedBy != "route" || routes[2].Reason != "route_disabled" {
		t.Fatalf("routes: %+v", routes)
	}
	q := roundTrip[FundingV9MoveQuote](t, "quote into ATLAS", crossingQuoteIntoJSON)
	if q.Crossing == nil || q.Crossing.MinimumOutRaw != "999875161" || len(q.Crossing.Fees) != 3 || q.Crossing.Fees[1].PaidBy != "arca" {
		t.Fatalf("quote crossing: %+v", q.Crossing)
	}
	out := roundTrip[FundingV9CrossingQuote](t, "quote out of ATLAS", crossingQuoteOutJSON)
	if out.PolygonAddress != "0xreturn" || out.ConversionRaw != "-114566" {
		t.Fatalf("out crossing: %+v", out)
	}
	admit := roundTrip[FundingV9MoveRequest](t, "admit", crossingAdmitJSON)
	if admit.MinimumOutRaw != "999875161" || admit.From.ArcaID != "obj_cash" || admit.From.WalletAddress != "" {
		t.Fatalf("admit: %+v", admit)
	}
	action := roundTrip[FundingV9AtlasOwnerAction](t, "owner action", crossingOwnerActionJSON)
	if action.Crossing == nil || action.Crossing.DestinationChainID != "137" {
		t.Fatalf("owner action: %+v", action.Crossing)
	}
	move := roundTrip[FundingV9CrossingMove](t, "move.crossing", crossingMoveJSON)
	if move.Leg != "sent" || len(move.Evidence) != 2 || move.Chunks != nil {
		t.Fatalf("move: %+v", move)
	}
	chunked := roundTrip[FundingV9CrossingMove](t, "move.crossing in chunks", crossingChunkedMoveJSON)
	if len(chunked.Chunks) != 2 || chunked.Chunks[1].Index != 1 || chunked.Chunks[0].Evidence[0].ChainID != "999" || chunked.Outcome != FundingV9CrossingPartial {
		t.Fatalf("chunked move: %+v", chunked)
	}
	released := roundTrip[FundingV9CrossingMove](t, "move.crossing released", `{"direction":"into_atlas","leg":"returned","outcome":"released","currencyIn":"USDC","currencyOut":"USDT","amountInRaw":"1000000000","expectedOutRaw":"1000876038","minimumOutRaw":"999875161","arrivedRaw":"","returnedRaw":"1000000000","evidence":[]}`)
	if released.Outcome != FundingV9CrossingReleased || released.ReturnedRaw != "1000000000" {
		t.Fatalf("released: %+v", released)
	}
	moving := roundTrip[FundingV9WalletMoving](t, "moving row", crossingMovingJSON)
	if moving.Currency != "USDC" {
		t.Fatalf("moving: %+v", moving)
	}
	// The same shapes inside their containers.
	var state FundingV9MoveState
	if err := json.Unmarshal([]byte(`{"route":"cash_to_cash","crossing":`+crossingMoveJSON+`}`), &state); err != nil || state.Crossing == nil || state.Crossing.Deadline != 1796003460 {
		t.Fatalf("move state: %v %+v", err, state.Crossing)
	}
	var snap FundingV9WalletSnapshot
	if err := json.Unmarshal([]byte(`{"cashRoutes":`+crossingRoutesJSON+`,"moving":[`+crossingMovingJSON+`]}`), &snap); err != nil || len(snap.CashRoutes) != 3 || snap.Moving[0].Currency != "USDC" {
		t.Fatalf("snapshot: %v %+v", err, snap.CashRoutes)
	}
	// An ATLAS end keeps its wallet address; a legacy row carries no currency.
	end := roundTrip[FundingV9MoveEndRef](t, "ATLAS end", `{"venue":"gll","kind":"trading","walletAddress":"0x6076","arcaId":"obj_t"}`)
	if end.WalletAddress != "0x6076" {
		t.Fatal(end)
	}
	roundTrip[FundingV9WalletMoving](t, "legacy moving row", `{"operationId":"opr_2","kind":"cash_to_trading","leg":"reserved","amountMicro":"5","from":{"kind":"cash"},"to":{"kind":"trading"}}`)
}

func TestFundingV9CrossingMoveRequestFromQuote(t *testing.T) {
	var q FundingV9MoveQuote
	if err := json.Unmarshal([]byte(crossingQuoteIntoJSON), &q); err != nil {
		t.Fatal(err)
	}
	wallet := "0x6076000000000000000000000000000000000425"
	r, err := FundingV9CrossingMoveRequestFromQuote("key", "obj_cash", wallet, q)
	if err != nil || r.From.Venue != "hyperevm" || r.From.ArcaID != "obj_cash" || r.To.Venue != "gll" || r.To.WalletAddress != wallet ||
		r.MinimumOutRaw != "999875161" || r.AmountRaw != "1000000000" || r.QuoteExpiresAt != 1796001660 {
		t.Fatalf("into ATLAS: %v %+v", err, r)
	}
	out := q
	crossing := *q.Crossing
	crossing.Direction = FundingV9CrossingOutOfAtlas
	out.Crossing = &crossing
	r, err = FundingV9CrossingMoveRequestFromQuote("key", "obj_cash", wallet, out)
	if err != nil || r.From.Venue != "gll" || r.To.Venue != "hyperevm" {
		t.Fatalf("out of ATLAS: %v %+v", err, r)
	}
	refused := q
	refused.Refusal = &FundingV9MoveRefusal{Code: "ABOVE_ROUTE_MAX"}
	bounds := q
	bounds.AmountRaw = ""
	notCrossing := q
	notCrossing.Crossing = nil
	for name, bad := range map[string]FundingV9MoveQuote{"refused": refused, "bounds only": bounds, "not a crossing": notCrossing} {
		if _, err := FundingV9CrossingMoveRequestFromQuote("key", "obj_cash", wallet, bad); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

// The first crossing into ATLAS carries a setup with two actions, in order:
// the kernel's create_account and the crossing venue's crossing_consent
// (atlas-moves.md revision 6, 6bc3c49c7: the consent carries lastResort). Both round-trip, in order, and
// are answered in one signatures array.
func TestFundingV9CrossingSetupCarriesTwoActions(t *testing.T) {
	var setup FundingV9Proposal
	if err := json.Unmarshal([]byte(`{"proposalId":"prp_1","kind":"setup","target":{"kernelAddress":"0xkernel","venueAddress":"0xvenue"},"expiresAt":1796001900,"actions":`+crossingSetupActionsJSON+`}`), &setup); err != nil {
		t.Fatal(err)
	}
	roundTrip[[]FundingV9Action](t, "crossing setup actions", crossingSetupActionsJSON)
	if len(setup.Actions) != 2 || setup.Actions[0].ID != "create_account" || setup.Actions[1].ID != "crossing_consent" || setup.Target.VenueAddress != "0xvenue" {
		t.Fatalf("setup actions: %+v", setup.Actions)
	}
	answer := roundTrip[FundingV9SubmitRequest](t, "setup answer", `{"realmId":"rlm_1","proposalId":"prp_1","signatures":[{"actionId":"create_account","signature":"0x1"},{"actionId":"crossing_consent","signature":"0x2"}]}`)
	if len(answer.Signatures) != 2 {
		t.Fatalf("answer: %+v", answer)
	}
}

const crossingSetupActionsJSON = `[
    {"id":"create_account","typedData":{"primaryType":"CreateAccount","domain":{"name":"ArcaKernel","version":"9","chainId":"999"},"message":{"venue":"0xvenue"}}},
    {"id":"crossing_consent","typedData":{"primaryType":"CrossingAccount","domain":{"name":"AtlasCrossingVenue","version":"1","chainId":"999","verifyingContract":"0xvenue"},"message":{"owner":"0xowner","atlasRecipient":"0xatlas","polygonForwarder":"0xfwd","lastResort":"If funds can neither reach ATLAS nor return to Cash, they are paid to this ATLAS address on Polygon, which must be a plain key account.","deadline":"1796001900"}}}
  ]`

// Moves contract revision 10: every route-list field is on every row, "" when
// empty. A row from an older server that omits them still decodes, as "".
func TestFundingV9CashRouteFieldsAreAlwaysPresent(t *testing.T) {
	var old FundingV9CashRoutePreview
	if err := json.Unmarshal([]byte(`{"route":"cash_to_cash","direction":"out_of_atlas","from":"zero","to":"hyperevm","allowed":false,"requiresSetup":false,"typicalSeconds":90}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.Reason != "" || old.MinimumRaw != "" || old.MaxRaw != "" || old.LimitedBy != "" || old.MaxSeconds != 0 {
		t.Fatalf("omitted fields: %+v", old)
	}
	raw, _ := json.Marshal(old)
	for _, k := range []string{`"reason":""`, `"minimumRaw":""`, `"maxRaw":""`, `"limitedBy":""`, `"maxSeconds":0`} {
		if !strings.Contains(string(raw), k) {
			t.Errorf("%s missing from %s", k, raw)
		}
	}
}

// A direction that is not live answers 403 V9_MOVE_ROUTE_DISABLED: the caller
// gets that code, the request is sent once, and no token refresh runs.
func TestFundingV9MoveRouteDisabledSurfacesItsCode(t *testing.T) {
	calls, refreshed := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"success":false,"error":{"code":"V9_MOVE_ROUTE_DISABLED","message":"The crossing out of ATLAS is not live for this realm"}}`)
	}))
	defer srv.Close()
	c := newHTTPClient(clientConfig{baseURL: srv.URL + "/api/v1", credential: "fixture"})
	c.onUnauthorized = func(context.Context, AuthRefreshTrigger) (string, error) { refreshed++; return "fresh", nil }
	a := &Arca{client: c, resolvedRealmID: "realm"}
	_, err := a.QuoteFundingV9Move(context.Background(), FundingV9MoveQuoteRequest{From: &FundingV9MoveEndRef{Venue: "gll", Kind: "cash", WalletAddress: "0x6076"},
		To: &FundingV9MoveEndRef{Venue: "hyperevm", Kind: "cash", ArcaID: "obj_cash"}, AmountRaw: "1000000"})
	var ae *ArcaError
	if !errors.As(err, &ae) || ae.Code != "V9_MOVE_ROUTE_DISABLED" {
		t.Fatalf("error %T %v", err, err)
	}
	var forbidden *ForbiddenError
	if errors.As(err, &forbidden) {
		t.Error("a disabled route read as a permission denial")
	}
	if calls != 1 || refreshed != 0 {
		t.Errorf("sent %d times, refreshed %d times", calls, refreshed)
	}
}

// Moves contract revision 10: the route reason unavailable, and a fee Arca
// pays with no estimate yet (amountRaw ""), read and write back as served.
func TestFundingV9CrossingUnavailableReasonAndUnestimatedFee(t *testing.T) {
	var row FundingV9CashRoutePreview
	if err := json.Unmarshal([]byte(`{"route":"cash_to_cash","direction":"into_atlas","allowed":false,"reason":"unavailable","minimumRaw":"","maxRaw":"","limitedBy":""}`), &row); err != nil || row.Reason != "unavailable" || row.Allowed {
		t.Fatalf("row %+v err %v", row, err)
	}
	var q FundingV9CrossingQuote
	if err := json.Unmarshal([]byte(`{"direction":"into_atlas","fees":[{"name":"circle_bridge","amountRaw":"1000","currency":"USDC","paidBy":"deducted"},{"name":"network_gas","amountRaw":"","currency":"USD","paidBy":"arca"}]}`), &q); err != nil {
		t.Fatal(err)
	}
	if len(q.Fees) != 2 || q.Fees[1].AmountRaw != "" || q.Fees[1].PaidBy != "arca" {
		t.Fatalf("fees %+v", q.Fees)
	}
	raw, _ := json.Marshal(q.Fees[1])
	if !strings.Contains(string(raw), `"amountRaw":""`) {
		t.Errorf("an unestimated fee lost its amountRaw: %s", raw)
	}
}

// bef7bf0ef: a crossing names the user's HyperEVM Cash and ATLAS Cash as its
// ends; the crossing account is only operation.move.crossing.account.
func TestFundingV9CrossingAccountIsNotAnEnd(t *testing.T) {
	var move FundingV9CrossingMove
	if err := json.Unmarshal([]byte(`{"direction":"into_atlas","leg":"burned","account":{"accountId":"acc_1","venue":"hyperevm","localId":"0xcross"}}`), &move); err != nil {
		t.Fatal(err)
	}
	if move.Account == nil || move.Account.AccountID != "acc_1" || move.Account.LocalID != "0xcross" {
		t.Fatalf("account %+v", move.Account)
	}
	var q FundingV9CrossingQuote
	if err := json.Unmarshal([]byte(`{"direction":"into_atlas","typicalSeconds":150}`), &q); err != nil || q.MaxSeconds != 0 {
		t.Fatalf("an older quote's maxSeconds: %d %v", q.MaxSeconds, err)
	}
}
