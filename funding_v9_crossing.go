package arca

import (
	"fmt"
	"strings"
)

// The crossing between an owner's two Cash accounts: HyperEVM Cash (USDC)
// and ATLAS Cash (USDT, the Main account of the ATLAS wallet). To a client it
// is one more move, route cash_to_cash, on the existing move routes
// (documents/contracts/atlas-moves.md, revision 4, "The crossing between the
// two Cash accounts"). The types mirror the server's
// (backend/libs/arca-go/fundingv9/crossing.go). Not live yet: until it is, the
// snapshot lists the two routes with Allowed false and the move routes answer
// 403 V9_MOVE_ROUTE_DISABLED.

// FundingV9RouteCashToCash is the crossing, in both directions.
//
// Deprecated: withdrawn for new apps by moves contract revision 11. Use a
// move between any two ends (QuoteFundingV9AnyMove); this stays served,
// unchanged, until revision 10 apps have moved, then it is removed.
const FundingV9RouteCashToCash = "cash_to_cash"

// Crossing directions (FundingV9CrossingMove.Direction, FundingV9CashRoutePreview.Direction).
const (
	FundingV9CrossingIntoAtlas  = "into_atlas"
	FundingV9CrossingOutOfAtlas = "out_of_atlas"
)

// Crossing endings (FundingV9CrossingMove.Outcome). A returned crossing is
// money back home, not an error. Released is into ATLAS only and rare: Circle
// would not carry the USDC back for 7 days after the deadline, so ReturnedRaw
// USDC was paid to the user's own ATLAS wallet address on Polygon (chain 137);
// it is in neither Cash, and the user reaches it with that wallet's key.
// Partial is a chunked crossing into ATLAS where some chunks arrived and the
// rest came back or were released: ArrivedRaw and ReturnedRaw are both set.
// Every ending but delivered is stage failed, status failed.
const (
	FundingV9CrossingDelivered    = "delivered"
	FundingV9CrossingReturned     = "returned"
	FundingV9CrossingReleased     = "released"
	FundingV9CrossingPartial      = "partial"
	FundingV9CrossingNothingMoved = "nothing_moved"
)

// FundingV9CashRoutePreview is one row of the snapshot's CashRoutes: a route
// between the owner's two Cash accounts. Advisory: the quote is the authority.
// From and To are the cashBalances side labels (hyperevm, zero); raw amounts
// are micro-units of CurrencyIn. RouteMax* are empty when never read, and the
// maximum must not be shown as current after RouteMaxStaleAt.
//
// Every field is on every row (moves contract revision 10): Reason is "" when
// Allowed, and MinimumRaw, MaxRaw and LimitedBy are "" when not. A field an
// older server omits reads as "". Reason is one of route_disabled,
// cash_not_ready, atlas_wallet_not_funded, account_busy, route_unavailable or
// unavailable (Arca could not read what the row needs just now; the snapshot
// is otherwise whole and the row may be allowed at the next one); treat any
// other reason as not allowed. Reason "route_disabled" means this
// direction is not live; each direction goes live on its own, and a quote or
// admission in a direction that is not live is 403 V9_MOVE_ROUTE_DISABLED
// (an *ArcaError with that Code, never a token refresh).
//
// Deprecated: withdrawn for new apps by moves contract revision 11. Use a
// move between any two ends (QuoteFundingV9AnyMove); this stays served,
// unchanged, until revision 10 apps have moved, then it is removed.
type FundingV9CashRoutePreview struct {
	Route           string `json:"route"`
	Direction       string `json:"direction"`
	From            string `json:"from"`
	To              string `json:"to"`
	CurrencyIn      string `json:"currencyIn"`
	CurrencyOut     string `json:"currencyOut"`
	Allowed         bool   `json:"allowed"`
	Reason          string `json:"reason"`
	RequiresSetup   bool   `json:"requiresSetup"`
	MinimumRaw      string `json:"minimumRaw"`
	MaxRaw          string `json:"maxRaw"`
	LimitedBy       string `json:"limitedBy"`
	RouteMaxRaw     string `json:"routeMaxRaw"`
	RouteMaxReadAt  string `json:"routeMaxReadAt"`
	RouteMaxStaleAt string `json:"routeMaxStaleAt"`
	TypicalSeconds  int64  `json:"typicalSeconds"`
	// MaxSeconds is the time within which a crossing that is not refused
	// arrives; TypicalSeconds how long one usually takes. Neither is a
	// promise nor the into-ATLAS deadline. 0 means unknown (an older server).
	MaxSeconds int64 `json:"maxSeconds"`
}

// FundingV9CrossingFee is one cost on a crossing's route. PaidBy is deducted
// (already inside ExpectedOutRaw: show it, do not subtract it again) or arca.
// Currency USD is an estimate in micro-dollars of a cost paid in another token.
// The list is fixed per direction: into ATLAS circle_bridge, layerzero_message
// and network_gas; out of ATLAS transfer_service, circle_bridge and
// network_gas. A cost Arca pays with no estimate yet has AmountRaw "" (show
// it as not yet known, never as 0); a deducted cost always has an amount.
//
// Deprecated: withdrawn for new apps by moves contract revision 11. Use a
// move between any two ends (QuoteFundingV9AnyMove); this stays served,
// unchanged, until revision 10 apps have moved, then it is removed.
type FundingV9CrossingFee struct {
	Name      string `json:"name"`
	AmountRaw string `json:"amountRaw"`
	Currency  string `json:"currency"`
	PaidBy    string `json:"paidBy"`
}

// FundingV9CrossingQuote is a crossing quote's own terms (FundingV9MoveQuote.Crossing).
// The arrival is in CurrencyOut, never the quote's Currency. A bounds-only
// quote (no amount asked) carries the route's live maximum here too.
//
// Deprecated: withdrawn for new apps by moves contract revision 11. Use a
// move between any two ends (QuoteFundingV9AnyMove); this stays served,
// unchanged, until revision 10 apps have moved, then it is removed.
type FundingV9CrossingQuote struct {
	Direction             string                 `json:"direction"`
	CurrencyIn            string                 `json:"currencyIn"`
	CurrencyOut           string                 `json:"currencyOut"`
	AmountInRaw           string                 `json:"amountInRaw"`
	ExpectedOutRaw        string                 `json:"expectedOutRaw"`
	MinimumOutRaw         string                 `json:"minimumOutRaw"`
	ConversionRaw         string                 `json:"conversionRaw"`
	MinimumConversionRaw  string                 `json:"minimumConversionRaw"`
	Fees                  []FundingV9CrossingFee `json:"fees"`
	ReturnsIfNotDelivered string                 `json:"returnsIfNotDelivered,omitempty"`
	DeadlineSeconds       int64                  `json:"deadlineSeconds,omitempty"`
	TypicalSeconds        int64                  `json:"typicalSeconds"`
	// MaxSeconds: see FundingV9CashRoutePreview. 0 means unknown.
	MaxSeconds      int64  `json:"maxSeconds"`
	LimitedBy       string `json:"limitedBy"`
	RouteMaxRaw     string `json:"routeMaxRaw"`
	RouteMaxReadAt  string `json:"routeMaxReadAt"`
	RouteMaxStaleAt string `json:"routeMaxStaleAt"`
	Forwarder       string `json:"forwarder,omitempty"`
	PolygonAddress  string `json:"polygonAddress,omitempty"`
	PriceReadAt     string `json:"priceReadAt"`
}

// FundingV9CrossingEvidence is one public transaction of a crossing.
type FundingV9CrossingEvidence struct {
	Leg     string `json:"leg"`
	ChainID string `json:"chainId"`
	TxHash  string `json:"txHash"`
	At      string `json:"at"`
}

// FundingV9CrossingMove is operation.move.crossing: where the money is
// (Leg), and how the crossing ended (Outcome, empty until it does).
// Completion is stage completed, status succeeded and Outcome delivered.
type FundingV9CrossingMove struct {
	Direction      string                      `json:"direction"`
	Leg            string                      `json:"leg"`
	Outcome        string                      `json:"outcome"`
	CurrencyIn     string                      `json:"currencyIn"`
	CurrencyOut    string                      `json:"currencyOut"`
	AmountInRaw    string                      `json:"amountInRaw"`
	ExpectedOutRaw string                      `json:"expectedOutRaw"`
	MinimumOutRaw  string                      `json:"minimumOutRaw"`
	ArrivedRaw     string                      `json:"arrivedRaw"`
	ReturnedRaw    string                      `json:"returnedRaw"`
	Deadline       int64                       `json:"deadline,omitempty"`
	Evidence       []FundingV9CrossingEvidence `json:"evidence"`
	// Chunks is present only for a crossing into ATLAS carried in more than
	// one chunk (over 25,000 USDC). The crossing's Leg is the least advanced
	// chunk's and its ArrivedRaw the sum; with some chunks delivered and the
	// rest returned or released, the Outcome is partial and ArrivedRaw and
	// ReturnedRaw together equal AmountInRaw.
	Chunks []FundingV9CrossingChunk `json:"chunks,omitempty"`
	// Account is the user's crossing account on HyperEVM, which Arca's
	// engine moves the money through: for the setup step and for support.
	// It is never an end; the move's From, To and Target, and the snapshot's
	// moving rows, name the user's HyperEVM Cash and ATLAS Cash.
	Account *FundingV9CrossingAccount `json:"account,omitempty"`
}

// FundingV9CrossingAccount is operation.move.crossing.account: the kernel
// account id and what it is made of.
type FundingV9CrossingAccount struct {
	AccountID string `json:"accountId"`
	Venue     string `json:"venue"`
	LocalID   string `json:"localId"`
}

// FundingV9CrossingChunk is one chunk of a crossing carried in parts.
type FundingV9CrossingChunk struct {
	Index       int                         `json:"index"`
	AmountInRaw string                      `json:"amountInRaw"`
	Leg         string                      `json:"leg"`
	ArrivedRaw  string                      `json:"arrivedRaw"`
	Evidence    []FundingV9CrossingEvidence `json:"evidence"`
}

// FundingV9CrossingOwnerAction is the exit's own detail on an out-of-ATLAS
// owner action (FundingV9AtlasOwnerAction.Crossing). Before signing, check
// DestinationChainID 137, the USDT DestinationToken, and that
// DestinationAddress is the reviewed quote's PolygonAddress.
type FundingV9CrossingOwnerAction struct {
	Provider              string `json:"provider"`
	QuoteID               string `json:"quoteId"`
	DestinationChainID    string `json:"destinationChainId"`
	DestinationToken      string `json:"destinationToken"`
	DestinationAddress    string `json:"destinationAddress"`
	DestinationMinimumRaw string `json:"destinationMinimumRaw"`
}

// FundingV9CrossingMoveRequestFromQuote copies a reviewed crossing quote's
// terms into a move request: the two Cash ends (HyperEVM Cash by cashArcaID,
// ATLAS Cash by atlasWallet), the amount, fees, expiry and the reviewed
// MinimumOutRaw, which a crossing requires. It refuses a quote that is not a
// crossing, carries a refusal or has no amount.
//
// Deprecated: withdrawn for new apps by moves contract revision 11. Use a
// move between any two ends (QuoteFundingV9AnyMove); this stays served,
// unchanged, until revision 10 apps have moved, then it is removed.
func FundingV9CrossingMoveRequestFromQuote(requestID, cashArcaID, atlasWallet string, q FundingV9MoveQuote) (FundingV9MoveRequest, error) {
	c := q.Crossing
	if strings.TrimSpace(requestID) == "" || cashArcaID == "" || !fundingAtlasAddress(atlasWallet) || q.Route != FundingV9RouteCashToCash ||
		c == nil || q.Refusal != nil || q.AmountRaw == "" || c.AmountInRaw != q.AmountRaw || c.MinimumOutRaw == "" || q.ExpiresAt <= 0 {
		return FundingV9MoveRequest{}, fmt.Errorf("arca: invalid crossing quote")
	}
	hyperevm := &FundingV9MoveEndRef{Venue: "hyperevm", Kind: "cash", ArcaID: cashArcaID}
	atlas := &FundingV9MoveEndRef{Venue: "gll", Kind: "cash", WalletAddress: atlasWallet}
	from, to := hyperevm, atlas
	switch c.Direction {
	case FundingV9CrossingIntoAtlas:
	case FundingV9CrossingOutOfAtlas:
		from, to = atlas, hyperevm
	default:
		return FundingV9MoveRequest{}, fmt.Errorf("arca: invalid crossing direction %q", c.Direction)
	}
	return FundingV9MoveRequest{RequestID: requestID, From: from, To: to, AmountRaw: q.AmountRaw, ActivationFeeRaw: q.ActivationFeeRaw,
		NetworkFeeRaw: q.NetworkFeeRaw, FromActivation: q.FromActivation, ToActivation: q.ToActivation, QuoteExpiresAt: q.ExpiresAt,
		MinimumOutRaw: c.MinimumOutRaw}, nil
}
