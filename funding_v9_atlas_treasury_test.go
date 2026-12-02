package arca

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTreasurySignatureRequestCarriesNoSignatureAndThisClientsRealm(t *testing.T) {
	var path, body string
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		path, body = r.Method+" "+r.URL.Path, string(raw)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": atlasMoveAdmissionFixture("venue_pending")})
	}))
	defer s.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: s.URL, credential: "fixture"}), resolvedRealmID: "realm"}
	got, err := a.RequestFundingV9MoveTreasurySignature(context.Background(), "opr_move", "0xtransaction")
	if err != nil || got.Operation.Stage != "venue_pending" || got.OwnerAction != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if path != "POST /custody/v9/funding/moves/opr_move/treasury-signature" || calls != 1 {
		t.Fatalf("%s called %d times", path, calls)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent["realmId"] != "realm" || sent["txId"] != "0xtransaction" || strings.Contains(body, "signature") {
		t.Fatalf("body %s", body)
	}
	// Another operation's reply is not this payout's.
	if _, err := a.RequestFundingV9MoveTreasurySignature(context.Background(), "opr_other", "0xtransaction"); err == nil {
		t.Fatal("accepted a different operation's reply")
	}
	for _, c := range [][2]string{{"", "0xtransaction"}, {"opr_move", ""}} {
		before := calls
		if _, err := a.RequestFundingV9MoveTreasurySignature(context.Background(), c[0], c[1]); err == nil || calls != before {
			t.Fatalf("%q %q: %v, %d calls", c[0], c[1], err, calls-before)
		}
	}
}

func TestTreasurySignatureUnknownOutcomeIsNotAskedTwice(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(503)
		_, _ = fmt.Fprint(w, "unknown outcome")
	}))
	defer s.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: s.URL, credential: "fixture"}), resolvedRealmID: "realm"}
	if _, err := a.RequestFundingV9MoveTreasurySignature(context.Background(), "opr_move", "0xtransaction"); err == nil || calls != 1 {
		t.Fatalf("unknown mutation retried: %d %v", calls, err)
	}
}

func TestTreasurySignatureKeepsArcasRefusal(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]any{"code": "ATLAS_NOT_TREASURY_MOVE", "message": "This move is not paid from the treasury."}})
	}))
	defer s.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: s.URL, credential: "fixture"}), resolvedRealmID: "realm"}
	_, err := a.RequestFundingV9MoveTreasurySignature(context.Background(), "opr_move", "0xtransaction")
	if err == nil || !strings.Contains(err.Error(), "ATLAS_NOT_TREASURY_MOVE") {
		t.Fatalf("refusal lost: %v", err)
	}
}
