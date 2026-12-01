package arca

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

// FundingV9MoveEndRef names an end inside one recorded ATLAS wallet. Cash
// carries no ArcaID; trading carries the exact owned exchange object ID. A
// crossing's HyperEVM Cash end is {Venue "hyperevm", Kind "cash", ArcaID the
// snapshot's cashTarget.arcaId} with no WalletAddress.
type FundingV9MoveEndRef struct {
	Venue         string `json:"venue"`
	Kind          string `json:"kind"`
	WalletAddress string `json:"walletAddress,omitempty"`
	ArcaID        string `json:"arcaId,omitempty"`
}

type FundingV9AtlasMoveEnd struct {
	Kind     string `json:"kind"`
	ArcaID   string `json:"arcaId,omitempty"`
	ArcaPath string `json:"arcaPath,omitempty"`
	Address  string `json:"address,omitempty"`
}

// FundingV9AtlasMoveState carries venue evidence, not an execution request.
// BookedAt means the venue moved money; completed additionally requires both
// ledger ends. Unknown outcomes stay pending, including needs_attention.
type FundingV9AtlasMoveState struct {
	Venue       string                `json:"venue"`
	Wallet      string                `json:"wallet"`
	Currency    string                `json:"currency"`
	Kind        string                `json:"kind"`
	Origin      string                `json:"origin"`
	From        FundingV9AtlasMoveEnd `json:"from"`
	To          FundingV9AtlasMoveEnd `json:"to"`
	Amount      string                `json:"amount"`
	MovementID  string                `json:"movementId,omitempty"`
	ExpiresAt   int64                 `json:"expiresAt,omitempty"`
	Signed      bool                  `json:"signed"`
	SubmittedAt string                `json:"submittedAt,omitempty"`
	BookedAt    string                `json:"bookedAt,omitempty"`
	VenueCode   int                   `json:"venueCode,omitempty"`
	Zone        uint32                `json:"zone,omitempty"`
	Receiver    string                `json:"receiver,omitempty"`
	BoundaryID  string                `json:"boundaryId,omitempty"`
}

// FundingV9AtlasOwnerAction preserves the signed request and typed data.
// Before signing, verify the wallet, gll mainnet domain 33003, exact reviewed
// endpoints/amount/asset and EIP-712 hash. This SDK never signs automatically.
type FundingV9AtlasOwnerAction struct {
	Request   json.RawMessage `json:"request"`
	TypedData json.RawMessage `json:"typedData"`
	Notice    string          `json:"notice"`
	// Crossing is present on an out-of-ATLAS crossing's exit.
	Crossing *FundingV9CrossingOwnerAction `json:"crossing,omitempty"`
	// LegIndex names the leg of a move between any two ends that waits for
	// this signature (answer with SubmitFundingV9MoveLegSignature). Its
	// TypedData is what that leg's signer signs: a V9 Move, the transfer
	// service's SendAsset, or an ATLAS transfer. Request is present on an
	// atlas_transfer Arca relays (the revision 10 shape, so the existing ATLAS
	// check verifies the pair) and on Enable Trading, absent otherwise. Nil on
	// the other moves.
	LegIndex *int `json:"legIndex,omitempty"`
	// Expect repeats that leg's expected document from the quote
	// (CheckFundingV9MoveOwnerAction).
	Expect *FundingV9MoveLegExpect `json:"expect,omitempty"`
	// Document says what a leg's owner action signs: v9_move,
	// hypercore_send_asset, atlas_transfer or atlas_enable_trading (a new
	// ATLAS wallet's Enable Trading, a second owner action on the same leg,
	// with Request and TypedData and no Expect). ExpiresAt is the Unix second
	// after which Arca no longer accepts the signature (409
	// ATLAS_REQUEST_STALE; read the move for a fresh one). Request is present
	// only on an atlas_transfer Arca relays and on Enable Trading.
	Document  string `json:"document,omitempty"`
	ExpiresAt int64  `json:"expiresAt,omitempty"`
}

type FundingV9MoveSignatureRequest struct {
	RealmID   string `json:"realmId"`
	TxID      string `json:"txId"`
	Signature string `json:"signature"`
}

// SubmitFundingV9MoveSignature submits only the owner's reviewed signature.
// A timeout is unknown: recover the original operation, never sign a new move.
// Withdrawals and cross-venue routes are not supported by this endpoint.
func (a *Arca) SubmitFundingV9MoveSignature(ctx context.Context, id string, r FundingV9MoveSignatureRequest) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	if id == "" || r.TxID == "" || r.Signature == "" {
		return out, fmt.Errorf("arca: move ID, transaction ID and signature required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/moves/"+url.PathEscape(id)+"/signature", r, &out)
	if err == nil && out.Operation.OperationID != id {
		return out, fmt.Errorf("arca: move signature operation identity mismatch")
	}
	return out, err
}

// FundingV9AtlasMoveRequestFromQuote copies an exact same-wallet USDT quote.
// The recorded owner wallet is required: trading-account addresses cannot
// identify it. The caller still verifies owned objects and the signing prompt.
// This helper neither chooses a source nor implies cross-venue availability.
func FundingV9AtlasMoveRequestFromQuote(requestID, recordedWallet string, q FundingV9MoveQuote) (FundingV9MoveRequest, error) {
	fail := func() (FundingV9MoveRequest, error) {
		return FundingV9MoveRequest{}, fmt.Errorf("arca: invalid ATLAS move quote or wallet")
	}
	if strings.TrimSpace(requestID) == "" || len(requestID) > 100 || !fundingAtlasAddress(recordedWallet) || q.Currency != "USDT" || q.Refusal != nil || q.RequiresSetup ||
		q.ActivationFeeRaw != "0" || q.NetworkFeeRaw != "0" ||
		(q.DeferredActivationFeeRaw != "" && q.DeferredActivationFeeRaw != "0") || q.DeferredActivationFeeState != "" || q.DeferredActivationFeeTrigger != "" ||
		q.FromActivation != "" || q.ToActivation != "" || q.FromActivationAfter != "" || q.ToActivationAfter != "" || q.ExpiresAt <= 0 {
		return fail()
	}
	amount, ok := fundingAtlasRaw(q.AmountRaw)
	minimum, minOK := fundingAtlasRaw(q.MinimumRaw)
	maximum, maxOK := fundingAtlasRaw(q.MaxRaw)
	if !ok || amount.Sign() <= 0 || !minOK || !maxOK || amount.Cmp(minimum) < 0 || amount.Cmp(maximum) > 0 || q.DebitRaw != q.AmountRaw || q.ArrivesRaw != q.AmountRaw {
		return fail()
	}
	end := func(side FundingV9MoveSide) (*FundingV9MoveEndRef, bool) {
		if side.Venue != "gll" || !fundingAtlasAddress(side.AccountAddress) || !strings.HasPrefix(side.ArcaPath, "/") {
			return nil, false
		}
		ref := &FundingV9MoveEndRef{Venue: "gll", Kind: side.Kind, WalletAddress: recordedWallet}
		switch side.Kind {
		case "cash":
			return ref, strings.EqualFold(side.AccountAddress, recordedWallet)
		case "trading":
			ref.ArcaID = side.ArcaID
			return ref, side.ArcaID != "" && !strings.EqualFold(side.AccountAddress, recordedWallet)
		default:
			return nil, false
		}
	}
	from, fromOK := end(q.From)
	to, toOK := end(q.To)
	if !fromOK || !toOK || strings.EqualFold(q.From.AccountAddress, q.To.AccountAddress) || (from.Kind == to.Kind && from.ArcaID == to.ArcaID) {
		return fail()
	}
	route := from.Kind + "_to_" + to.Kind
	if q.Route != route || (route != "cash_to_trading" && route != "trading_to_cash" && route != "trading_to_trading") {
		return fail()
	}
	return FundingV9MoveRequest{RequestID: requestID, From: from, To: to, AmountRaw: q.AmountRaw, ActivationFeeRaw: q.ActivationFeeRaw,
		NetworkFeeRaw: q.NetworkFeeRaw, FromActivation: q.FromActivation, ToActivation: q.ToActivation, QuoteExpiresAt: q.ExpiresAt}, nil
}

func fundingAtlasAddress(raw string) bool {
	if len(raw) != 42 || !strings.HasPrefix(raw, "0x") {
		return false
	}
	b, err := hex.DecodeString(raw[2:])
	if err != nil {
		return false
	}
	for _, v := range b {
		if v != 0 {
			return true
		}
	}
	return false
}

func fundingAtlasRaw(raw string) (*big.Int, bool) {
	if raw == "" || len(raw) > 77 || strings.TrimLeft(raw, "0123456789") != "" || (len(raw) > 1 && raw[0] == '0') {
		return nil, false
	}
	n, ok := new(big.Int).SetString(raw, 10)
	return n, ok && n.BitLen() <= 255
}
