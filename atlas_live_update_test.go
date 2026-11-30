package arca

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// An ATLAS account updates through the unchanged WatchExchangeState, from the
// same exchange.updated push a Hyperliquid account gets: the whole state
// inline, so no REST read follows. The same client code runs on a Hyperliquid
// state and on the ATLAS fixture (sdk/testdata/atlas-exchange-reads/state.json,
// written by the platform's route code) and must give the same result.
func TestATLASAccountUpdatesFromThePushLikeAHyperliquidAccount(t *testing.T) {
	hyperliquid := `{"account":{"id":"0x00000000000000000000000000000000000000b1","realmId":"rlm_test","name":"main","createdAt":"2026-11-30T09:00:00Z","updatedAt":"2026-11-30T09:00:00Z"},
	 "marginSummary":{"equity":"41.5","initialMarginUsed":"11.8","maintenanceMarginRequired":"5.9","availableToWithdraw":"30","totalNtlPos":"1180","totalUnrealizedPnl":"1.5","totalRawUsd":"40"},
	 "positions":[{"id":"pos_1","market":"hl:0:BTC","side":"long","size":"0.02","entryPrice":"59000","leverage":10,"marginUsed":"11.8","marginMode":"cross","updatedAt":"2026-11-30T09:00:00Z"}],
	 "openOrders":[{"id":"1","market":"hl:0:BTC","side":"buy","orderType":"LIMIT","price":"60000","size":"0.01","filledSize":"0","status":"OPEN","reduceOnly":false,"timeInForce":"GTC","leverage":10},
	   {"id":"2","market":"hl:0:BTC","side":"sell","orderType":"LIMIT","price":"62000","size":"0.01","filledSize":"0","status":"OPEN","reduceOnly":false,"timeInForce":"ALO","leverage":10}],
	 "pendingIntents":[],"observedAt":"2026-11-30T09:00:02Z"}`
	raw, err := os.ReadFile("../testdata/atlas-exchange-reads/state.json")
	if err != nil {
		t.Skipf("fixtures not present: %v", err)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	type seen struct {
		Sizes     []string
		Orders    int
		Equity    string
		RestReads int64
	}
	run := func(initial string) seen {
		var reads atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/objects/obj_1/exchange/state"):
				reads.Add(1)
				_, _ = w.Write([]byte(`{"success":true,"data":` + initial + `}`))
			case strings.HasSuffix(r.URL.Path, "/objects/obj_1"):
				_, _ = w.Write([]byte(`{"success":true,"data":{"object":{"id":"obj_1","path":"/exchanges/main","type":"exchange"},"operations":[],"events":[],"deltas":[],"balances":[]}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		a := newTestArca(t, srv.URL)
		s, err := a.WatchExchangeState(context.Background(), "obj_1")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		deadline := time.Now().Add(2 * time.Second)
		for {
			if _, ok := s.Value(); ok || time.Now().After(deadline) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		var push ExchangeState
		if err := json.Unmarshal([]byte(initial), &push); err != nil {
			t.Fatal(err)
		}
		push.Positions[0].Size = "0.03"
		push.OpenOrders = push.OpenOrders[:1]
		push.ObservedAt = "2026-11-30T09:00:09Z"
		a.ws.dispatch(RealmEvent{Type: "exchange.updated", EntityID: "obj_1", EntityPath: "/exchanges/main", ExchangeState: &push})
		for {
			if v, ok := s.Value(); (ok && len(v.Positions) == 1 && v.Positions[0].Size == "0.03") || time.Now().After(deadline) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		v, _ := s.Value()
		out := seen{Orders: len(v.OpenOrders), Equity: v.MarginSummary.Equity, RestReads: reads.Load()}
		for _, p := range v.Positions {
			out.Sizes = append(out.Sizes, p.Size)
		}
		return out
	}
	hl := run(hyperliquid)
	atlas := run(string(envelope.Data))
	if hl.Orders != 1 || hl.Equity != "41.5" || hl.RestReads != 1 || len(hl.Sizes) != 1 || hl.Sizes[0] != "0.03" {
		t.Fatalf("hyperliquid: %+v", hl)
	}
	if atlas.Orders != hl.Orders || atlas.Equity != hl.Equity || atlas.RestReads != hl.RestReads || len(atlas.Sizes) != 1 || atlas.Sizes[0] != hl.Sizes[0] {
		t.Fatalf("an ATLAS account differs: %+v vs %+v", atlas, hl)
	}
}
