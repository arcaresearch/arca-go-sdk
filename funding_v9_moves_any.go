package arca

import (
	"context"
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

// Moves between any two ends (documents/contracts/atlas-moves.md, revision
// 11). The user moves money from anywhere to anywhere: Cash, any Hyperliquid
// account, any ATLAS account. Each is one move, with one receipt, one fee and
// one time; Arca plans the legs, and the app never sees a crossing or a route
// between the two Cash sides. A request in this form carries Ends "any".
// Behind a realm flag that starts off: until it is on, the move routes answer
// as they do for any route the realm does not admit.

// FundingV9MoveEndsAny is the Ends value of a move between any two ends.
const FundingV9MoveEndsAny = "any"

// End kinds and trading venues of a move between any two ends.
const (
	FundingV9MoveEndCash          = "cash"
	FundingV9MoveEndTrading       = "trading"
	FundingV9MoveVenueHyperliquid = "hyperliquid"
	FundingV9MoveVenueAtlas       = "gll"
)

// Stages of a move between any two ends (FundingV9Operation.Stage). Status is
// pending for waiting_for_signature, in_progress and needs_attention;
// succeeded for completed; stopped for stopped; failed for failed.
const (
	// FundingV9MoveStageWaitingForSignature: a leg waits for the user's
	// signature (the admission's OwnerAction names it).
	FundingV9MoveStageWaitingForSignature = "waiting_for_signature"
	// FundingV9MoveStageInProgress: legs are running; the money is in transit
	// (a snapshot moving row under the move's id).
	FundingV9MoveStageInProgress = "in_progress"
	// FundingV9MoveStageCompleted: the destination received AmountRaw.
	FundingV9MoveStageCompleted = "completed"
	// FundingV9MoveStageStopped: a middle leg could not run. RestsIn says
	// where the money is, always somewhere the user owns. Nothing is lost.
	FundingV9MoveStageStopped = "stopped"
	// FundingV9MoveStageFailed: the first leg did not run. Nothing moved.
	FundingV9MoveStageFailed = "failed"
	// FundingV9MoveStageNeedsAttention: a leg is late past its bound. In
	// transit, never failed or returned; Arca's operators are paged.
	FundingV9MoveStageNeedsAttention = "needs_attention"
)

// Leg states (FundingV9MoveLeg.State) and signers (FundingV9MoveLeg.Signer).
const (
	FundingV9MoveLegPending             = "pending"
	FundingV9MoveLegWaitingForSignature = "waiting_for_signature"
	FundingV9MoveLegInProgress          = "in_progress"
	FundingV9MoveLegDone                = "done"
	FundingV9MoveLegStopped             = "stopped"

	FundingV9MoveSignerNone        = "none"
	FundingV9MoveSignerYou         = "you"
	FundingV9MoveSignerAtlasWallet = "your ATLAS wallet"
)

// What a stopped move offers (FundingV9MoveState.Offers).
const (
	FundingV9MoveOfferFinish   = "finish"
	FundingV9MoveOfferMoveBack = "move_back"
)

// Where a stopped move's money rests (FundingV9MoveRestsIn.Place).
const (
	FundingV9MoveRestsInCash       = "cash"
	FundingV9MoveRestsInAccount    = "account"
	FundingV9MoveRestsInYourWallet = "your_wallet"
)

// FundingV9MoveEnd is one end of a move between any two ends. Cash names
// nothing: it is the user's one Cash, wherever Arca holds it. A trading end
// names its venue (hyperliquid or gll) and the account's object id.
type FundingV9MoveEnd struct {
	Kind   string `json:"kind"`
	Venue  string `json:"venue,omitempty"`
	ArcaID string `json:"arcaId,omitempty"`
}

// FundingV9CashEnd is the user's one Cash.
func FundingV9CashEnd() FundingV9MoveEnd { return FundingV9MoveEnd{Kind: FundingV9MoveEndCash} }

// FundingV9TradingEnd is a trading account: venue hyperliquid or gll.
func FundingV9TradingEnd(venue, arcaID string) FundingV9MoveEnd {
	return FundingV9MoveEnd{Kind: FundingV9MoveEndTrading, Venue: venue, ArcaID: arcaID}
}

func (e FundingV9MoveEnd) valid() bool {
	switch e.Kind {
	case FundingV9MoveEndCash:
		return e.Venue == "" && e.ArcaID == ""
	case FundingV9MoveEndTrading:
		return (e.Venue == FundingV9MoveVenueHyperliquid || e.Venue == FundingV9MoveVenueAtlas) &&
			e.ArcaID != "" && strings.TrimSpace(e.ArcaID) == e.ArcaID
	default:
		return false
	}
}

func validFundingV9MoveEnds(from, to FundingV9MoveEnd) error {
	if !from.valid() || !to.valid() {
		return fmt.Errorf("arca: a move end is cash (naming nothing) or trading (venue hyperliquid or gll, and an arcaId)")
	}
	if from == to {
		return fmt.Errorf("arca: a move's two ends differ, and Cash to Cash is not a move")
	}
	return nil
}

// FundingV9MoveFee is a move's one fee, in micro-USD: every cost the user
// pays, summed (the transfer service's fee out of ATLAS and any USDC/USDT
// conversion loss included; never negative). OneTimeSetupRaw is the part of
// AmountRaw that is a one-time setup (HyperCore's 1 USDC account activation
// on an address's first send), shown on its own line; "0" when none.
// AllowanceRaw, on a quote that pays the transfer service's solver, is the
// part of AmountRaw that is not a cost: what the solver is sent above the
// price read for the quote. The solver delivers for it, and what arrives
// above the amount stays with the user at the destination. Empty when the
// move pays no solver.
type FundingV9MoveFee struct {
	AmountRaw       string `json:"amountRaw"`
	OneTimeSetupRaw string `json:"oneTimeSetupRaw"`
	AllowanceRaw    string `json:"allowanceRaw,omitempty"`
}

// FundingV9AnyMoveQuoteRequest prices a move between any two ends. AmountRaw
// is micro-USD, what the destination receives. DebitRaw, in its place, is
// what leaves the source with the fees: the quote then answers the AmountRaw
// that arrives for it, and its DebitRaw is the one asked (a few units under
// when a solver's price cannot meet it exactly, never over). Give one of the
// two. RealmID and Ends are set by QuoteFundingV9AnyMove.
type FundingV9AnyMoveQuoteRequest struct {
	RealmID   string           `json:"realmId"`
	Ends      string           `json:"ends"`
	From      FundingV9MoveEnd `json:"from"`
	To        FundingV9MoveEnd `json:"to"`
	AmountRaw string           `json:"amountRaw,omitempty"`
	DebitRaw  string           `json:"debitRaw,omitempty"`
}

// FundingV9MaxReasonCashPartUnreachable is a quote's MaxReason when a part of
// Cash holds money that cannot reach the destination yet: the HyperEVM part
// into an ATLAS account until the transit route serves the wallet, or on a
// route that crosses, the other part while it holds less than 1 USDT.
const FundingV9MaxReasonCashPartUnreachable = "cash_part_unreachable"

// FundingV9AnyMoveQuote is the price of a move between any two ends. Before
// the user confirms, the app shows AmountRaw, the fee (with
// Fee.OneTimeSetupRaw on its own line when it is not "0"), the time, and
// Signatures, how many signatures the user gives over the whole move. DebitRaw
// is what leaves the source: AmountRaw + Fee.AmountRaw. MinimumRaw and MaxRaw
// bound AmountRaw now, net of reservations. A field an older server omits
// reads as its zero value.
type FundingV9AnyMoveQuote struct {
	// AmountRaw is exactly what the destination receives when Arca's own
	// transfer ends the move, and at least that when a solver's delivery
	// ends it (ATLAS to a Hyperliquid account): it then receives between
	// AmountRaw and ExpectedRaw.
	AmountRaw string `json:"amountRaw"`
	// ExpectedRaw is what the destination is expected to receive; equal to
	// AmountRaw when Arca's own transfer ends the move. "" from an older server.
	ExpectedRaw    string           `json:"expectedRaw"`
	Currency       string           `json:"currency"`
	Fee            FundingV9MoveFee `json:"fee"`
	DebitRaw       string           `json:"debitRaw"`
	TypicalSeconds int64            `json:"typicalSeconds"`
	MaxSeconds     int64            `json:"maxSeconds"`
	Signatures     int              `json:"signatures"`
	MinimumRaw     string           `json:"minimumRaw"`
	MaxRaw         string           `json:"maxRaw"`
	// MaxDebitRaw is the most that can leave the source now, fees included:
	// the upper bound of a request's DebitRaw, and a Max that takes the fees
	// from what is sent. "" from an older server.
	MaxDebitRaw string `json:"maxDebitRaw"`
	// MaxReason says why MaxDebitRaw is less than the source holds, beyond
	// the move's own costs: FundingV9MaxReasonCashPartUnreachable, or ""
	// when all of it can go. An app says so beside its Max.
	MaxReason string `json:"maxReason,omitempty"`
	ExpiresAt int64  `json:"expiresAt"`
	// Legs are the move's steps in order, with what each sends and, on a
	// leg someone signs, the document it must be. CheckFundingV9AnyMoveQuote
	// checks them.
	Legs []FundingV9MoveQuoteLeg `json:"legs"`
}

// FundingV9MoveQuoteLeg is one leg of a quoted move. SendRaw is exactly what
// the leg moves out of its source, micro-USD; for the leg that pays the
// transfer service's solver it is exactly the SendAsset amount. Expect is
// present on a leg someone signs (Signer you or "your ATLAS wallet").
type FundingV9MoveQuoteLeg struct {
	Index   int                     `json:"index"`
	Signer  string                  `json:"signer"`
	SendRaw string                  `json:"sendRaw"`
	Expect  *FundingV9MoveLegExpect `json:"expect,omitempty"`
	// DeliverRaw is present on a leg that pays the transfer service's solver
	// (the SendAsset, and the ATLAS transfer to the service's account): what
	// that leg must deliver, micro-USD. The whole AmountRaw, or on Cash to a
	// Hyperliquid account only the shortfall drawn from ATLAS. "" when absent.
	DeliverRaw string `json:"deliverRaw,omitempty"`
	// EnableTradingFirst: a new ATLAS wallet signs the transfer service's
	// Enable Trading on this leg (the HyperCore to ATLAS leg) before its
	// SendAsset, two owner actions in turn on the same leg index. Signatures
	// counts both.
	EnableTradingFirst bool `json:"enableTradingFirst,omitempty"`
}

// FundingV9MoveLegExpect is what a signed leg's document must say: Kind
// v9_move, hypercore_send_asset or atlas_transfer; Destination, the address
// it pays (lowercase); Token; AmountRaw in micro-USD. The same Expect is on
// the OwnerAction for that leg. For the SendAsset, the app converts AmountRaw
// to the document's decimal amount before comparing. From is the source the
// user reviewed.
type FundingV9MoveLegExpect struct {
	Kind        string               `json:"kind"`
	Destination string               `json:"destination"`
	Token       string               `json:"token"`
	AmountRaw   string               `json:"amountRaw"`
	From        FundingV9MoveLegFrom `json:"from"`
}

// FundingV9MoveLegFrom is a signed leg's source. On a v9_move, ArcaID and
// LocalID: check the document's from.localId against the local id of the
// account the app showed by that ArcaID. On an atlas_transfer, Address, the
// paying account: check it against the prepared request's source. Empty on
// the SendAsset, whose source is the signer's own address. A field the
// server omits is "".
type FundingV9MoveLegFrom struct {
	ArcaID  string `json:"arcaId,omitempty"`
	LocalID string `json:"localId,omitempty"`
	Address string `json:"address,omitempty"`
}

// Kinds of signed leg document (FundingV9MoveLegExpect.Kind).
const (
	FundingV9MoveExpectV9Move             = "v9_move"
	FundingV9MoveExpectHyperCoreSendAsset = "hypercore_send_asset"
	FundingV9MoveExpectAtlasTransfer      = "atlas_transfer"
)

// FundingV9MoveSolverAddress is the transfer service's HyperCore solver, the
// only destination a hypercore_send_asset leg may pay (moves contract
// revision 11, read 2026-11-30). Arca pins it too; if it changes, both sides
// fail closed until a pin update ships.
const FundingV9MoveSolverAddress = "0xb070aee25ce435e3c6cbfd2376639f7e23358ecf"

// FundingV9MoveAtlasServiceAccount is the transfer service's ATLAS account,
// the only recipient of an ATLAS transfer out of Main that the service submits
// itself (the ATLAS to HyperCore leg, whose owner action has no Request).
// Signing registry revision 7, atlasServiceTransfers[].toAccounts. It equals
// the solver today but is a separate pin, so the two can diverge.
const FundingV9MoveAtlasServiceAccount = "0xb070aee25ce435e3c6cbfd2376639f7e23358ecf"

// Owner action documents (FundingV9AtlasOwnerAction.Document): the three
// expected-document kinds, and the transfer service's Enable Trading.
const FundingV9MoveDocumentAtlasEnableTrading = "atlas_enable_trading"

// CheckFundingV9AnyMoveQuote refuses a quote for a move from the given end
// that a signing app must not act on: no legs, legs out of order, a signer
// that is not none, you or "your ATLAS wallet", a signed leg with no Expect
// or of an unknown kind, a v9_move leg whose Expect.From is not the move's
// source (ArcaID other than from's, or no LocalID), an ExpectedRaw below
// AmountRaw, a signature count that is not the signed legs' (an
// EnableTradingFirst leg counting twice), a leg sending more than DebitRaw, a
// SendAsset paying anyone but FundingV9MoveSolverAddress or with an Expect
// amount other than SendRaw, and, on every leg that pays the solver (the
// SendAsset, and an atlas_transfer to FundingV9MoveAtlasServiceAccount), a
// DeliverRaw above AmountRaw or a SendRaw outside DeliverRaw ≤ SendRaw ≤
// DebitRaw − Fee.OneTimeSetupRaw. With no DeliverRaw the leg must deliver
// AmountRaw (a better price stays in Cash).
func CheckFundingV9AnyMoveQuote(from FundingV9MoveEnd, q FundingV9AnyMoveQuote) error {
	fail := func(why string) error { return fmt.Errorf("arca: refused move quote: %s", why) }
	amount, ok := fundingAtlasRaw(q.AmountRaw)
	debit, debitOK := fundingAtlasRaw(q.DebitRaw)
	setup, setupOK := fundingAtlasRaw(q.Fee.OneTimeSetupRaw)
	if !ok || !debitOK || !setupOK || setup.Cmp(debit) > 0 {
		return fail("amounts")
	}
	if q.ExpectedRaw != "" {
		if expected, ok := fundingAtlasRaw(q.ExpectedRaw); !ok || expected.Cmp(amount) < 0 {
			return fail("expected amount")
		}
	}
	if len(q.Legs) == 0 {
		return fail("no legs")
	}
	signed := 0
	for i, leg := range q.Legs {
		send, sendOK := fundingAtlasRaw(leg.SendRaw)
		if leg.Index != i || !sendOK || send.Cmp(debit) > 0 {
			return fail(fmt.Sprintf("leg %d", i))
		}
		switch leg.Signer {
		case FundingV9MoveSignerNone:
			continue
		case FundingV9MoveSignerYou, FundingV9MoveSignerAtlasWallet:
		default:
			return fail(fmt.Sprintf("leg %d signer", i))
		}
		signed++
		if leg.EnableTradingFirst {
			signed++
		}
		e := leg.Expect
		if e == nil || !fundingV9MoveExpectValid(*e) {
			return fail(fmt.Sprintf("leg %d expected document", i))
		}
		if e.Kind == FundingV9MoveExpectV9Move && (e.From.ArcaID == "" || e.From.ArcaID != from.ArcaID || e.From.LocalID == "") {
			return fail(fmt.Sprintf("leg %d is not from the move's source", i))
		}
		if e.Kind == FundingV9MoveExpectHyperCoreSendAsset && (e.Destination != FundingV9MoveSolverAddress || e.AmountRaw != leg.SendRaw) {
			return fail(fmt.Sprintf("leg %d pays another solver", i))
		}
		if e.Kind == FundingV9MoveExpectHyperCoreSendAsset || (e.Kind == FundingV9MoveExpectAtlasTransfer && e.Destination == FundingV9MoveAtlasServiceAccount) {
			deliver := amount
			if leg.DeliverRaw != "" {
				d, ok := fundingAtlasRaw(leg.DeliverRaw)
				if !ok || d.Cmp(amount) > 0 {
					return fail(fmt.Sprintf("leg %d delivers more than the amount", i))
				}
				deliver = d
			}
			if send.Cmp(deliver) < 0 || send.Cmp(new(big.Int).Sub(debit, setup)) > 0 {
				return fail(fmt.Sprintf("leg %d pays the solver outside its bounds", i))
			}
		}
	}
	if signed != q.Signatures {
		return fail("signature count")
	}
	return nil
}

func fundingV9MoveExpectValid(e FundingV9MoveLegExpect) bool {
	switch e.Kind {
	case FundingV9MoveExpectV9Move, FundingV9MoveExpectHyperCoreSendAsset, FundingV9MoveExpectAtlasTransfer:
	default:
		return false
	}
	_, ok := fundingAtlasRaw(e.AmountRaw)
	return ok && e.Token != "" && fundingAtlasAddress(e.Destination) && strings.ToLower(e.Destination) == e.Destination
}

// CheckFundingV9MoveOwnerAction refuses an owner action that is not the
// reviewed quote's, for a move from the given end: no LegIndex, a leg the
// quote does not sign, an Expect (its From included) that differs from that
// leg's other than by a lower AmountRaw (after a short credit the legs after
// it move only what arrived, never more), a Document other than that Expect's kind, or an atlas_transfer with
// no Request (the transfer service submits it) paying anyone but
// FundingV9MoveAtlasServiceAccount. An atlas_enable_trading action is
// accepted only on a leg the quote marks EnableTradingFirst, with a Request
// and TypedData; check it with your existing Enable Trading check. Run this,
// then check the TypedData against the Expect (and an atlas_transfer's Request
// against Expect.From.Address) and your own pins, before asking the user to
// sign. ExpiresAt is when Arca stops accepting the signature; after it, read
// the move for a fresh owner action.
func CheckFundingV9MoveOwnerAction(from FundingV9MoveEnd, q FundingV9AnyMoveQuote, a FundingV9AtlasOwnerAction) error {
	if err := CheckFundingV9AnyMoveQuote(from, q); err != nil {
		return err
	}
	if a.LegIndex == nil || *a.LegIndex < 0 || *a.LegIndex >= len(q.Legs) {
		return fmt.Errorf("arca: refused owner action: no such leg")
	}
	leg := q.Legs[*a.LegIndex]
	if a.Document == FundingV9MoveDocumentAtlasEnableTrading {
		if !leg.EnableTradingFirst || !fundingV9JSONPresent(a.Request) || !fundingV9JSONPresent(a.TypedData) {
			return fmt.Errorf("arca: refused owner action: no Enable Trading on leg %d", *a.LegIndex)
		}
		return nil
	}
	want := leg.Expect
	if want == nil || a.Expect == nil || !fundingV9ExpectAtMost(*a.Expect, *want) || !fundingV9JSONPresent(a.TypedData) || (a.Document != "" && a.Document != want.Kind) {
		return fmt.Errorf("arca: refused owner action: not the reviewed leg %d", *a.LegIndex)
	}
	if want.Kind == FundingV9MoveExpectAtlasTransfer && !fundingV9JSONPresent(a.Request) && want.Destination != FundingV9MoveAtlasServiceAccount {
		return fmt.Errorf("arca: refused owner action: a service-submitted ATLAS transfer to %s", want.Destination)
	}
	return nil
}

// fundingV9ExpectAtMost: got equals want except that its AmountRaw may be
// lower (but not zero), never higher.
func fundingV9ExpectAtMost(got, want FundingV9MoveLegExpect) bool {
	g, gOK := fundingAtlasRaw(got.AmountRaw)
	w, wOK := fundingAtlasRaw(want.AmountRaw)
	if !gOK || !wOK || g.Sign() <= 0 || g.Cmp(w) > 0 {
		return false
	}
	got.AmountRaw = want.AmountRaw
	return got == want
}

func fundingV9JSONPresent(raw []byte) bool {
	t := strings.TrimSpace(string(raw))
	return t != "" && t != "null" && t != "{}"
}

// FundingV9AnyMoveRequest admits a move between any two ends from a reviewed
// quote: FeeRaw and QuoteExpiresAt echo the quote's Fee.AmountRaw and
// ExpiresAt. RequestID makes the create idempotent; after a lost reply,
// resolve it (ResolveFundingV9Move) or re-send the identical request.
// OneTimeSetupRaw echoes the quote's Fee.OneTimeSetupRaw: with it, a one-time
// setup paid since the review answers V9_MOVE_QUOTE_CHANGED instead of a move
// whose legs are not the reviewed ones.
type FundingV9AnyMoveRequest struct {
	RealmID        string           `json:"realmId"`
	RequestID      string           `json:"requestId"`
	Ends           string           `json:"ends"`
	From           FundingV9MoveEnd `json:"from"`
	To             FundingV9MoveEnd `json:"to"`
	AmountRaw      string           `json:"amountRaw"`
	FeeRaw         string           `json:"feeRaw"`
	QuoteExpiresAt int64            `json:"quoteExpiresAt"`
	// OneTimeSetupRaw is omitted when the quote carried none.
	OneTimeSetupRaw string `json:"oneTimeSetupRaw,omitempty"`
	// BackOf makes this move the Move back of a stopped move: From is where
	// that move's money rests (its RestsIn) and To is its source. A move can
	// be moved back once; otherwise 409 V9_MOVE_REQUEST_CONFLICT.
	BackOf string `json:"backOf,omitempty"`
}

// FundingV9AnyMoveRequestFromQuote copies a reviewed quote's terms into a
// move request between the same two ends. It refuses a quote with no amount,
// an amount outside its bounds, a debit that is not the amount plus the fee,
// a one-time setup larger than the fee, no expiry, or legs that
// CheckFundingV9AnyMoveQuote refuses. For a Move back, set BackOf on the result.
func FundingV9AnyMoveRequestFromQuote(requestID string, from, to FundingV9MoveEnd, q FundingV9AnyMoveQuote) (FundingV9AnyMoveRequest, error) {
	fail := func() (FundingV9AnyMoveRequest, error) {
		return FundingV9AnyMoveRequest{}, fmt.Errorf("arca: invalid move quote")
	}
	if strings.TrimSpace(requestID) == "" || len(requestID) > 100 || q.ExpiresAt <= 0 {
		return fail()
	}
	if err := validFundingV9MoveEnds(from, to); err != nil {
		return FundingV9AnyMoveRequest{}, err
	}
	amount, ok := fundingAtlasRaw(q.AmountRaw)
	fee, feeOK := fundingAtlasRaw(q.Fee.AmountRaw)
	setup, setupOK := fundingAtlasRaw(q.Fee.OneTimeSetupRaw)
	debit, debitOK := fundingAtlasRaw(q.DebitRaw)
	minimum, minOK := fundingAtlasRaw(q.MinimumRaw)
	maximum, maxOK := fundingAtlasRaw(q.MaxRaw)
	if !ok || !feeOK || !setupOK || !debitOK || !minOK || !maxOK || amount.Sign() <= 0 ||
		amount.Cmp(minimum) < 0 || amount.Cmp(maximum) > 0 || setup.Cmp(fee) > 0 ||
		new(big.Int).Add(amount, fee).Cmp(debit) != 0 {
		return fail()
	}
	if err := CheckFundingV9AnyMoveQuote(from, q); err != nil {
		return FundingV9AnyMoveRequest{}, err
	}
	return FundingV9AnyMoveRequest{RequestID: requestID, Ends: FundingV9MoveEndsAny, From: from, To: to,
		AmountRaw: q.AmountRaw, FeeRaw: q.Fee.AmountRaw, QuoteExpiresAt: q.ExpiresAt, OneTimeSetupRaw: q.Fee.OneTimeSetupRaw}, nil
}

// FundingV9MoveLeg is one step of a move between any two ends, in order. A
// leg names no venue or route: the app shows progress without the plumbing.
// State is pending (not reached yet, even when it will need a signature),
// waiting_for_signature (only the current leg, once its document is ready; at
// most one leg at a time), in_progress, done, or stopped (it moved nothing: on
// the first leg the move is failed, on a later leg the move is stopped).
// Signer is none, you or "your ATLAS wallet".
type FundingV9MoveLeg struct {
	Index  int    `json:"index"`
	State  string `json:"state"`
	Signer string `json:"signer"`
	// SendRaw and Expect are the quote's for this leg, when the server
	// repeats them on the move; empty otherwise.
	SendRaw string                  `json:"sendRaw,omitempty"`
	Expect  *FundingV9MoveLegExpect `json:"expect,omitempty"`
}

// FundingV9MoveRestsIn is where a stopped move's money is: Place cash,
// account (ArcaID names it) or your_wallet. It is always somewhere the user
// owns. The app offers Finish, which continues the same move, and Move back,
// a new move.
type FundingV9MoveRestsIn struct {
	Place     string `json:"place"`
	ArcaID    string `json:"arcaId,omitempty"`
	AmountRaw string `json:"amountRaw"`
}

// FundingV9MoveEnding is how a stopped move failed (Kind "failed" when
// nothing was delivered, "failed_partial" when part was). It did not arrive, so
// never show it as done. DeliveredRaw is what the destination received and
// stays there; RemainderRaw is what did not arrive. Retry says the remainder is
// enough for a new move of that amount, with a fresh quote.
type FundingV9MoveEnding struct {
	Kind         string `json:"kind"`
	DeliveredRaw string `json:"deliveredRaw"`
	RemainderRaw string `json:"remainderRaw"`
	Retry        bool   `json:"retry"`
}

// FinishFundingV9Move runs a stopped move's stopped leg again. The move keeps
// its id; the answer is the move as it stands. A move that is not stopped is
// 409 V9_MOVE_REQUEST_CONFLICT. Move back is a new move: CreateFundingV9AnyMove
// with BackOf set.
func (a *Arca) FinishFundingV9Move(ctx context.Context, moveID string) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	if moveID == "" {
		return out, fmt.Errorf("arca: move ID required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.post(ctx, "/custody/v9/funding/moves/"+url.PathEscape(moveID)+"/finish", map[string]string{"realmId": realm}, &out)
	if err == nil && out.Operation.OperationID != moveID {
		return out, fmt.Errorf("arca: move finish operation identity mismatch")
	}
	return out, err
}

// FundingV9MoveLegSignatureRequest answers the leg an OwnerAction names.
type FundingV9MoveLegSignatureRequest struct {
	RealmID   string `json:"realmId"`
	LegIndex  int    `json:"legIndex"`
	Signature string `json:"signature"`
}

// QuoteFundingV9AnyMove prices a move between any two ends. It refuses as
// moves do (V9_MOVE_ABOVE_MAX, V9_MOVE_BELOW_MINIMUM, V9_MOVE_ROUTE_DISABLED)
// and refuses a pair the realm's phase does not serve with
// V9_MOVE_ROUTE_UNSUPPORTED.
func (a *Arca) QuoteFundingV9AnyMove(ctx context.Context, r FundingV9AnyMoveQuoteRequest) (FundingV9AnyMoveQuote, error) {
	var out FundingV9AnyMoveQuote
	if err := validFundingV9MoveEnds(r.From, r.To); err != nil {
		return out, err
	}
	if (r.AmountRaw == "") == (r.DebitRaw == "") {
		return out, fmt.Errorf("arca: a move quote takes amountRaw or debitRaw, one of the two")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID, r.Ends = realm, FundingV9MoveEndsAny
	err = a.client.post(ctx, "/custody/v9/funding/moves/quote", r, &out)
	return out, err
}

// CreateFundingV9AnyMove admits a move between any two ends. The admission's
// operation is the whole move: its OperationID is the move's only id, and
// Operation.Move carries Legs, Fee, TypicalSeconds, MaxSeconds and, once
// stopped, RestsIn. While a leg waits for a signature, OwnerAction names it
// (LegIndex); answer with SubmitFundingV9MoveLegSignature. This SDK never
// signs. A quote that got worse is 409 V9_MOVE_QUOTE_CHANGED.
func (a *Arca) CreateFundingV9AnyMove(ctx context.Context, r FundingV9AnyMoveRequest) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	if strings.TrimSpace(r.RequestID) == "" || len(r.RequestID) > 100 {
		return out, fmt.Errorf("arca: requestId required (at most 100 characters)")
	}
	if err := validFundingV9MoveEnds(r.From, r.To); err != nil {
		return out, err
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID, r.Ends = realm, FundingV9MoveEndsAny
	err = a.client.post(ctx, "/custody/v9/funding/moves", r, &out)
	return out, err
}

// RetireFundingV9AnyMove fences an expired, never-admitted move between any
// two ends, as RetireFundingV9Move does for the other moves.
func (a *Arca) RetireFundingV9AnyMove(ctx context.Context, r FundingV9AnyMoveRequest) (admission FundingV9MoveAdmission, retired bool, err error) {
	realm, err := a.realmID(ctx)
	if err != nil {
		return admission, false, err
	}
	r.RealmID, r.Ends = realm, FundingV9MoveEndsAny
	return a.retireFundingV9Move(ctx, r.RequestID, r)
}

// SubmitFundingV9MoveLegSignature relays the user's signature of the leg the
// admission's OwnerAction names, over that OwnerAction's TypedData (check it
// first with CheckFundingV9MoveOwnerAction). LegIndex must be the leg waiting
// for a signature now; any other, early or replayed, is 409
// ATLAS_REQUEST_STALE. Arca
// checks it recovers to that leg's signer, runs the leg, and answers with the
// move as it stands; the next leg that needs a signature shows as the new
// OwnerAction. A timeout is unknown: read the move, never sign a new one.
func (a *Arca) SubmitFundingV9MoveLegSignature(ctx context.Context, moveID string, legIndex int, signature string) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	if moveID == "" || legIndex < 0 || signature == "" {
		return out, fmt.Errorf("arca: move ID, leg index and signature required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	body := FundingV9MoveLegSignatureRequest{RealmID: realm, LegIndex: legIndex, Signature: signature}
	err = a.client.post(ctx, "/custody/v9/funding/moves/"+url.PathEscape(moveID)+"/signature", body, &out)
	if err == nil && out.Operation.OperationID != moveID {
		return out, fmt.Errorf("arca: move signature operation identity mismatch")
	}
	return out, err
}
