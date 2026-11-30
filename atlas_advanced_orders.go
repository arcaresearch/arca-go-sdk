package arca

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// AtlasAdvancedOrderExpectation is what the owner was shown for a trading
// account's take-profit and stop-loss setup (accounts contract revision 8):
// their ATLAS wallet, the trading account, Arca's trading key for it
// (AgentAddress), the venue's order-service key (OrderServiceAddress, the
// access's orderServiceKey) and the realm's builder-fee cap.
type AtlasAdvancedOrderExpectation struct {
	Wallet              string
	Account             string
	AgentAddress        string
	OrderServiceAddress string
	BuilderFeeCapPerp   string
	BuilderFeeCapSpot   string
}

var (
	atlasTransactionSalt   = "0x" + hex.EncodeToString(keccak256([]byte("atlas")))
	atlasAdvancedOrderSalt = "0x" + hex.EncodeToString(keccak256([]byte("atlas/oms")))
)

// VerifyAtlasAdvancedOrderAction checks a prepared bindOrderService or
// allowAdvancedOrders prompt (POST /objects/{id}/atlas-access/prepare) before
// the owner signs it, and returns what is wrong: empty means it is exactly
// what the owner was shown. request and typedData are the answer's raw JSON.
// It checks the request against expected, the typed data's domain and fields
// against the request, and that the typed data's EIP-712 hash is txId.
//
//   - bindOrderService binds the venue's order-service key to the trading
//     account (setInstructionKey, Full scope, the realm's builder-fee cap,
//     increasing nonce), signed by the owner under the wallet's authority in
//     the venue's transaction domain (salt keccak256("atlas")).
//   - allowAdvancedOrders lets Arca's trading key manage the account's
//     take-profit and stop-loss (setAdvanceInstructionKey naming the service
//     key), signed by the owner under the account's authority in the venue's
//     advanced-order domain (salt keccak256("atlas/oms")).
func VerifyAtlasAdvancedOrderAction(request, typedData json.RawMessage, expected AtlasAdvancedOrderExpectation) []string {
	var problems []string
	check := func(ok bool, problem string) {
		if !ok {
			problems = append(problems, problem)
		}
	}
	var r map[string]any
	if err := json.Unmarshal(request, &r); err != nil {
		return []string{"the request is not JSON"}
	}
	doc, err := ParseTypedData(typedData)
	if err != nil {
		return []string{"the typed data is not JSON"}
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return strings.ToLower(s) }
	obj := func(m map[string]any, k string) map[string]any { o, _ := m[k].(map[string]any); return o }
	same := func(a, b any) bool {
		x, ok1 := typedInt(a)
		y, ok2 := typedInt(b)
		return ok1 && ok2 && x.Cmp(y) == 0
	}
	wallet, account := strings.ToLower(expected.Wallet), strings.ToLower(expected.Account)
	check(str(r, "signer") == wallet, "signer is not the owner's ATLAS wallet")
	check(str(r, "accountAddress") == account, "accountAddress is not this trading account")
	check(str(r, "chainId") == "33003", "chainId is not 33003")
	check(str(r, "network") == "mainnet", "network is not mainnet")
	domainChain := any("33003")
	if v, ok := r["domainChainId"]; ok {
		domainChain = v
	}
	check(doc.Domain["name"] == "atlas" && doc.Domain["version"] == "1", "the domain is not the venue's")
	check(same(doc.Domain["chainId"], domainChain), "the domain chainId is not the request's")
	if digest, err := HashTypedData(doc); err != nil {
		problems = append(problems, fmt.Sprintf("the typed data cannot be hashed: %v", err))
	} else {
		check(digest == str(r, "txId"), "the typed data does not hash to txId")
	}
	switch r["action"] {
	case "bindOrderService":
		cap := obj(r, "builderFeeCap")
		check(str(r, "instructionKey") == strings.ToLower(expected.OrderServiceAddress), "instructionKey is not the venue's order-service key")
		check(r["scope"] == "full", "scope is not full")
		check(r["nonceMode"] == "increasing", "nonceMode is not increasing")
		check(cap != nil && cap["perpBps"] == expected.BuilderFeeCapPerp && cap["spotBps"] == expected.BuilderFeeCapSpot, "builderFeeCap is not the one shown")
		check(doc.PrimaryType == "AtlasTransaction" && str(doc.Domain, "salt") == atlasTransactionSalt, "not the venue's transaction domain")
		tx := obj(doc.Message, "transaction")
		cmd := obj(tx, "command")
		change := obj(cmd, "change")
		nonce := obj(tx, "nonce")
		check(tx != nil && same(tx["chainId"], "33003"), "the transaction names another Atlas chain")
		check(str(tx, "authority") == wallet && str(tx, "signer") == wallet, "the transaction is not the owner's on the wallet")
		check(nonce != nil && same(nonce["gapless_nonce"], r["nonce"]) && same(nonce["expires_at"], r["expiresAt"]), "the nonce or expiry differs from the request")
		check(str(tx, "selector") == "0xef2b", "the command is not setInstructionKey")
		check(str(cmd, "account") == account && str(cmd, "instructionKey") == strings.ToLower(expected.OrderServiceAddress), "the command names another account or key")
		check(change != nil && change["Bind"] == true && same(change["scope"], "3") && same(change["nonceMode"], "1"), "the binding is not Full scope with an increasing nonce")
		scaled := func(bps string) any {
			n, ok := atlasScaledBps(bps)
			if !ok {
				return nil
			}
			return n.String()
		}
		fee := obj(change, "builderFeeCap")
		check(fee != nil && same(fee["perpBps"], scaled(expected.BuilderFeeCapPerp)) && same(fee["spotBps"], scaled(expected.BuilderFeeCapSpot)), "the signed builder-fee cap is not the one shown")
	case "allowAdvancedOrders":
		key := str(r, "omsDelegateKey")
		keyAddr := ""
		if b, err := hex.DecodeString(strings.TrimPrefix(key, "0x04")); err == nil && strings.HasPrefix(key, "0x04") && len(b) == 64 {
			keyAddr = "0x" + hex.EncodeToString(keccak256(b)[12:])
		}
		check(str(r, "instructionKey") == strings.ToLower(expected.AgentAddress), "instructionKey is not Arca's trading key for this account")
		check(keyAddr != "" && keyAddr == strings.ToLower(expected.OrderServiceAddress), "omsDelegateKey is not the venue's order-service key")
		check(doc.PrimaryType == "Transaction" && str(doc.Domain, "salt") == atlasAdvancedOrderSalt, "not the venue's advanced-order domain")
		action := obj(doc.Message, "action")
		change := obj(action, "change")
		nonce := obj(doc.Message, "nonce")
		check(same(doc.Message["chainId"], "33003"), "the transaction names another Atlas chain")
		check(str(doc.Message, "authority") == account && str(doc.Message, "signer") == wallet, "the transaction is not the owner's on this trading account")
		check(nonce != nil && same(nonce["gapless_nonce"], r["nonce"]) && same(nonce["expires_at"], r["expiresAt"]), "the nonce or expiry differs from the request")
		check(str(action, "accountAddress") == account && str(action, "instructionKey") == strings.ToLower(expected.AgentAddress), "the command names another account or key")
		check(change != nil && change["Bind"] == true && len(key) == 132 && str(change, "omsDelegateKeyX") == "0x"+key[4:68] && str(change, "omsDelegateKeyY") == "0x"+key[68:], "the signed service key is not the request's")
	default:
		problems = append(problems, fmt.Sprintf("action %v is not bindOrderService or allowAdvancedOrders", r["action"]))
	}
	return problems
}

// atlasScaledBps is basis points as the venue signs them: the decimal times
// 10^8, for a non-negative decimal with at most 8 places.
func atlasScaledBps(bps string) (*big.Int, bool) {
	whole, frac, _ := strings.Cut(bps, ".")
	if whole == "" || strings.Trim(whole, "0123456789") != "" || len(frac) > 8 || strings.Trim(frac, "0123456789") != "" || (strings.Contains(bps, ".") && frac == "") {
		return nil, false
	}
	return new(big.Int).SetString(whole+frac+strings.Repeat("0", 8-len(frac)), 10)
}
