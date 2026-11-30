package arca

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// An ATLAS mainnet trading account is an ordinary exchange object: placing,
// resizing and cancelling an order and the three exchange reads go to Arca
// unchanged, with the "gll:<u64>" market id passed through as a string. The
// venue is Arca's to decide; nothing in the SDK may refuse the account or
// the id client-side, or narrow the id to an integer.
func TestATLASTradingAccountUsesTheExchangeMethodsUnchanged(t *testing.T) {
	const market = "gll:18446744073709551615" // the largest u64
	const object = "obj_atlas_trading"
	var mu sync.Mutex
	var seen []string
	var placed, resized map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/v1"))
		mu.Unlock()
		decode := func() map[string]any {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			return body
		}
		pending := OrderOperationResponse{Operation: Operation{ID: "opr_1", State: OpPending}}
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/exchange/orders"):
			placed = decode()
			writeEnvelope(w, 200, pending)
		case r.Method == http.MethodPatch:
			resized = decode()
			writeEnvelope(w, 200, pending)
		case r.Method == http.MethodDelete:
			writeEnvelope(w, 200, pending)
		case strings.HasSuffix(r.URL.Path, "/exchange/orders"):
			writeEnvelope(w, 200, map[string]any{"orders": []map[string]any{{"id": "ord_1", "market": market}}})
		case strings.HasSuffix(r.URL.Path, "/exchange/positions"):
			writeEnvelope(w, 200, map[string]any{"positions": []map[string]any{{"market": market}}})
		case strings.HasSuffix(r.URL.Path, "/exchange/state"):
			writeEnvelope(w, 200, map[string]any{})
		default:
			writeEnvelope(w, 200, map[string]any{})
		}
	}))
	defer srv.Close()
	a := newTestArca(t, srv.URL)
	ctx := context.Background()

	if !IsCanonicalMarketID(market) {
		t.Fatalf("%s must be a canonical market id", market)
	}
	if _, err := a.PlaceOrder(ctx, PlaceOrderOptions{Path: "/op/atlas/place", ObjectID: object, Market: market, Side: Buy, OrderType: "LIMIT", Size: "0.01", Price: "60000"}).Submitted(ctx); err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	if _, err := a.ModifyOrder(ctx, ModifyOrderOptions{Path: "/op/atlas/resize", ObjectID: object, OrderID: "ord_1", NewSize: "0.02"}).Submitted(ctx); err != nil {
		t.Fatalf("ModifyOrder: %v", err)
	}
	if _, err := a.CancelOrder(ctx, CancelOrderOptions{Path: "/op/atlas/cancel", ObjectID: object, OrderID: "ord_1"}).Submitted(ctx); err != nil {
		t.Fatalf("CancelOrder: %v", err)
	}
	orders, err := a.ListOrders(ctx, object, "")
	if err != nil || len(orders) != 1 || orders[0].Market != market {
		t.Fatalf("ListOrders: %+v %v", orders, err)
	}
	positions, err := a.ListPositions(ctx, object)
	if err != nil || len(positions) != 1 || positions[0].Market != market {
		t.Fatalf("ListPositions: %+v %v", positions, err)
	}
	if _, err := a.GetExchangeState(ctx, object); err != nil {
		t.Fatalf("GetExchangeState: %v", err)
	}

	if placed["market"] != market {
		t.Fatalf("the market id was changed on the way out: %v", placed["market"])
	}
	if resized["newSize"] != "0.02" {
		t.Fatalf("resize body: %v", resized)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{
		"POST /objects/" + object + "/exchange/orders",
		"PATCH /objects/" + object + "/exchange/orders/ord_1",
		"DELETE /objects/" + object + "/exchange/orders/ord_1",
		"GET /objects/" + object + "/exchange/orders",
		"GET /objects/" + object + "/exchange/positions",
		"GET /objects/" + object + "/exchange/state",
	} {
		found := false
		for _, s := range seen {
			found = found || s == want
		}
		if !found {
			t.Fatalf("missing request %q in %v", want, seen)
		}
	}
}
