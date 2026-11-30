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

// Review finding 5, 2026-11-30: apps and backends reached the mainnet ATLAS
// wallet, its movements and the deposit route over raw HTTP; the SDK had no
// methods for them.
func TestAtlasWalletRoutesReachTheServedPaths(t *testing.T) {
	const wallet = "0x6076AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA425B"
	base := "/api/v1/atlas/wallets/" + strings.ToLower(wallet)
	type seen struct{ method, path, query, body string }
	var calls []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, seen{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, string(body)})
		if r.URL.Query().Get("realmId") != "realm" {
			t.Error("realmId not sent", r.URL)
		}
		switch r.URL.Path {
		case base:
			fmt.Fprint(w, `{"success":true,"data":{"address":"`+strings.ToLower(wallet)+`","state":"not_funded","accounts":[{"accountAddress":"0xb1"}],"blockedBy":[{"reason":"negative_account","objectId":"obj_1"}]}}`)
		case base + "/prepare":
			fmt.Fprint(w, `{"success":true,"data":{"request":{"action":"enableTrading"},"typedData":{"primaryType":"X"},"notice":"n"}}`)
		case base + "/submit":
			fmt.Fprint(w, `{"success":true,"data":{"wallet":{"state":"active"}}}`)
		case base + "/transfers/t 1":
			fmt.Fprint(w, `{"success":true,"data":{"transferId":"t 1","status":"complete"}}`)
		case base + "/movements":
			if r.URL.Query().Get("cursor") == "" {
				fmt.Fprint(w, `{"success":true,"data":{"walletAddress":"w","movements":[{"transferId":"a","origin":"relayed","kind":"transfer"}],"current":true,"nextCursor":"c1","complete":false}}`)
			} else {
				fmt.Fprint(w, `{"success":true,"data":{"walletAddress":"w","movements":[{"transferId":"b","origin":"observed","kind":"transfer"}],"current":true,"complete":true}}`)
			}
		case base + "/deposit-route/prepare":
			fmt.Fprint(w, `{"success":true,"data":{"quoteId":"q1","wallet":"w"}}`)
		case base + "/deposit-route/submit":
			fmt.Fprint(w, `{"success":true,"data":{"quoteId":"q1","chainId":"137","transactions":[{"kind":"send","chainId":"137"}]}}`)
		default:
			t.Error("unexpected endpoint", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: srv.URL + "/api/v1", credential: "fixture"}), resolvedRealmID: "realm"}
	ctx := context.Background()

	got, err := a.GetAtlasWallet(ctx, wallet)
	if err != nil || got.State != "not_funded" || len(got.Accounts) != 1 || got.BlockedBy[0].ObjectID != "obj_1" {
		t.Fatal(got, err)
	}
	prepared, err := a.PrepareAtlasWalletAction(ctx, wallet, "enableTrading")
	if err != nil || prepared.Notice != "n" {
		t.Fatal(prepared, err)
	}
	result, err := a.SubmitAtlasWalletAction(ctx, wallet, prepared.Request, "0xsig")
	if err != nil || result.Wallet.State != "active" {
		t.Fatal(result, err)
	}
	transfer, err := a.GetAtlasTransfer(ctx, wallet, "t 1")
	if err != nil || transfer.Status != "complete" {
		t.Fatal(transfer, err)
	}
	all, complete, err := a.ReadAllAtlasMovements(ctx, wallet, AtlasMovementQuery{Account: "cash", Limit: 2, FromMs: 1, ToMs: 2}, 0)
	if err != nil || !complete || len(all) != 2 || all[0].TransferID != "a" || all[1].Origin != "observed" {
		t.Fatal(all, complete, err)
	}
	route, err := a.PrepareAtlasDepositRoute(ctx, wallet, AtlasDepositRouteRequest{SourceChain: "polygon", SourceWallet: "0xsrc", Amount: "25"})
	if err != nil || route.QuoteID != "q1" {
		t.Fatal(route, err)
	}
	steps, err := a.SubmitAtlasDepositRoute(ctx, wallet, AtlasDepositRouteSubmit{QuoteID: "q1"})
	if err != nil || len(steps.Transactions) != 1 {
		t.Fatal(steps, err)
	}

	if calls[1].method != http.MethodPost || calls[1].body != `{"action":"enableTrading"}` {
		t.Error("prepare body", calls[1])
	}
	var submit map[string]json.RawMessage
	if json.Unmarshal([]byte(calls[2].body), &submit) != nil || string(submit["request"]) != `{"action":"enableTrading"}` || string(submit["signature"]) != `"0xsig"` {
		t.Error("submit body", calls[2])
	}
	if calls[3].path != base+"/transfers/t%201" {
		t.Error("transfer id not escaped", calls[3].path)
	}
	if q := calls[4].query; !strings.Contains(q, "account=cash") || !strings.Contains(q, "limit=2") || !strings.Contains(q, "from=1") || !strings.Contains(q, "to=2") {
		t.Error("page query", q)
	}
	if !strings.Contains(calls[5].query, "cursor=c1") {
		t.Error("cursor not forwarded", calls[5].query)
	}
}

func TestAtlasWalletRoutesRefuseBadInput(t *testing.T) {
	a := &Arca{client: newHTTPClient(clientConfig{baseURL: "http://unused", credential: "x"}), resolvedRealmID: "realm"}
	ctx := context.Background()
	if _, err := a.GetAtlasWallet(ctx, "0x123"); err == nil {
		t.Error("short address accepted")
	}
	if _, err := a.PrepareAtlasWalletAction(ctx, "0x6076aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa425b", "transfer"); err == nil {
		t.Error("withdrawn transfer action accepted")
	}
	if _, err := a.ListAtlasMovements(ctx, "0x6076aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa425b", AtlasMovementQuery{Limit: 501}); err == nil {
		t.Error("limit 501 accepted")
	}
	if _, err := a.ListAtlasMovements(ctx, "0x6076aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa425b", AtlasMovementQuery{FromMs: 5, ToMs: 4}); err == nil {
		t.Error("from after to accepted")
	}
	if _, err := a.SubmitAtlasDepositRoute(ctx, "0x6076aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa425b", AtlasDepositRouteSubmit{QuoteID: "q", Signature: "0xs"}); err == nil {
		t.Error("signature without request accepted")
	}
}
