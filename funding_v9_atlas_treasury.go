package arca

import (
	"context"
	"fmt"
	"net/url"
)

// FundingV9MoveTreasurySignatureRequest names the one request a treasury
// payout is signed for. It carries no signature: Arca's wallet service holds
// the treasury's key.
type FundingV9MoveTreasurySignatureRequest struct {
	RealmID string `json:"realmId"`
	TxID    string `json:"txId"`
}

// RequestFundingV9MoveTreasurySignature asks Arca to sign and send a move
// whose source is the realm's ATLAS treasury Cash. Admit the move as any
// other (QuoteFundingV9Move, CreateFundingV9Move), verify the admission's
// OwnerAction against what you meant to pay, then pass its TxID here in place
// of a signature. The caller needs arca:TransferFrom on the treasury's Cash
// path and arca:ReceiveTo on the destination, as it did to admit the move.
//
// A move from any other wallet is 409 ATLAS_NOT_TREASURY_MOVE and nothing is
// signed. A TxID that is not the move's current request is
// ATLAS_REQUEST_STALE. A timeout is unknown: read the original operation
// (GetFundingV9Move), never admit a second move for the same payout. The call
// is not retried by the SDK.
func (a *Arca) RequestFundingV9MoveTreasurySignature(ctx context.Context, id, txID string) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	if id == "" || txID == "" {
		return out, fmt.Errorf("arca: move ID and transaction ID required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r := FundingV9MoveTreasurySignatureRequest{RealmID: realm, TxID: txID}
	err = a.client.post(ctx, "/custody/v9/funding/moves/"+url.PathEscape(id)+"/treasury-signature", r, &out)
	if err == nil && out.Operation.OperationID != id {
		return out, fmt.Errorf("arca: treasury signature operation identity mismatch")
	}
	return out, err
}
