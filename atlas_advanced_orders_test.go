package arca

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The two take-profit/stop-loss owner prompts, built by the venue client's
// own transaction builder (sdk/testdata/atlas-advanced-orders, shared with
// TypeScript, Swift and Kotlin): accepted as built, refused when changed.
func TestVerifyAtlasAdvancedOrderAction(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "atlas-advanced-orders", "vectors.json"))
	if err != nil {
		t.Skipf("vectors not present: %v", err)
	}
	var file struct {
		Vectors []struct {
			Name     string          `json:"name"`
			Expected map[string]any  `json:"expected"`
			Request  json.RawMessage `json:"request"`
			Typed    json.RawMessage `json:"typedData"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, v := range file.Vectors {
		cap := v.Expected["builderFeeCap"].(map[string]any)
		exp := AtlasAdvancedOrderExpectation{Wallet: v.Expected["wallet"].(string), Account: v.Expected["account"].(string),
			AgentAddress: v.Expected["agentAddress"].(string), OrderServiceAddress: v.Expected["orderServiceAddress"].(string),
			BuilderFeeCapPerp: cap["perpBps"].(string), BuilderFeeCapSpot: cap["spotBps"].(string)}
		t.Run(v.Name, func(t *testing.T) {
			doc, err := ParseTypedData(v.Typed)
			if err != nil {
				t.Fatal(err)
			}
			var req map[string]any
			_ = json.Unmarshal(v.Request, &req)
			if got, err := HashTypedData(doc); err != nil || got != req["txId"] {
				t.Fatalf("hash %s (%v), txId %v", got, err, req["txId"])
			}
			if p := VerifyAtlasAdvancedOrderAction(v.Request, v.Typed, exp); len(p) != 0 {
				t.Fatalf("the venue's own prompt refused: %v", p)
			}
			for name, e := range map[string]AtlasAdvancedOrderExpectation{
				"wallet":  func() AtlasAdvancedOrderExpectation { x := exp; x.Wallet = "0x" + strings.Repeat("9", 40); return x }(),
				"account": func() AtlasAdvancedOrderExpectation { x := exp; x.Account = "0x" + strings.Repeat("9", 40); return x }(),
				"service": func() AtlasAdvancedOrderExpectation {
					x := exp
					x.OrderServiceAddress = "0x" + strings.Repeat("9", 40)
					return x
				}(),
			} {
				if len(VerifyAtlasAdvancedOrderAction(v.Request, v.Typed, e)) == 0 {
					t.Fatalf("another %s accepted", name)
				}
			}
			changed := strings.Replace(string(v.Typed), `"instructionKey": "`, `"instructionKey": "0x9999999999999999999999999999999999999999", "x": "`, 1)
			if p := VerifyAtlasAdvancedOrderAction(v.Request, json.RawMessage(changed), exp); !strings.Contains(strings.Join(p, " "), "txId") {
				t.Fatalf("changed typed data accepted: %v", p)
			}
		})
	}
}

func TestAtlasScaledBps(t *testing.T) {
	for in, want := range map[string]string{"2.5": "250000000", "2": "200000000", "0": "0", "0.00000001": "1"} {
		if got, ok := atlasScaledBps(in); !ok || got.String() != want {
			t.Fatalf("%s: %v %v", in, got, ok)
		}
	}
	for _, bad := range []string{"2.123456789", "-1", "1.", ".5", "x"} {
		if _, ok := atlasScaledBps(bad); ok {
			t.Fatalf("%s accepted", bad)
		}
	}
}
