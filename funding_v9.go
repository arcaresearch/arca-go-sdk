package arca

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type FundingV9Account struct {
	FundingV9AccountFacts
	Venue               string                 `json:"venue,omitempty"`
	ArcaID              string                 `json:"arcaId"`
	BoundaryID          string                 `json:"boundaryId"`
	ArcaPath            string                 `json:"arcaPath"`
	Kind                string                 `json:"kind"`
	OwnerAddress        string                 `json:"ownerAddress"`
	VenueAddress        string                 `json:"venueAddress"`
	LocalID             string                 `json:"localId"`
	AccountAddress      string                 `json:"accountAddress"`
	KernelAddress       string                 `json:"kernelAddress"`
	ChainID             string                 `json:"chainId"`
	TokenAddress        string                 `json:"tokenAddress"`
	DestinationDex      uint32                 `json:"destinationDex"`
	SetupStatus         string                 `json:"setupStatus"`
	Readiness           string                 `json:"readiness"`
	ReadinessReason     string                 `json:"readinessReason,omitempty"`
	AvailableBalance    string                 `json:"availableBalance"`
	WithdrawableBalance string                 `json:"withdrawableBalance"`
	Observation         *FundingV9CoreSnapshot `json:"observation,omitempty"`
	PermissionVersion   uint64                 `json:"permissionVersion"`
	Labels              map[string]string      `json:"labels,omitempty"`
	Lifecycle           string                 `json:"lifecycle,omitempty"`
}

// FundingV9DeclareRequest declares a trading account in an owner's wallet
// without a chain action. Give ArcaPath (under the wallet root) or omit it
// for Arca to choose; give ArcaID to catalogue an account that already
// exists. Labels may carry "name" and "client"; an omitted name becomes
// "Hyperliquid N" at the next unused ordinal.
type FundingV9DeclareRequest struct {
	RealmID      string            `json:"realmId"`
	RequestID    string            `json:"requestId"`
	OwnerAddress string            `json:"ownerAddress"`
	BoundaryID   string            `json:"boundaryId"`
	Kind         string            `json:"kind"`
	ArcaPath     string            `json:"arcaPath,omitempty"`
	ArcaID       string            `json:"arcaId,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
}

// FundingV9AccountPatch renames (Labels["name"]) or archives (Lifecycle
// "archived") a catalogued account. Revision, when set, must be the
// account's current revision.
type FundingV9AccountPatch struct {
	RealmID   string            `json:"realmId"`
	RequestID string            `json:"requestId,omitempty"`
	Revision  uint64            `json:"revision,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
	Lifecycle string            `json:"lifecycle,omitempty"`
}

// FundingV9CatalogAccount is one account in a wallet's catalogue.
type FundingV9CatalogAccount struct {
	FundingV9AccountFacts
	ArcaID           string            `json:"arcaId"`
	ArcaPath         string            `json:"arcaPath"`
	BoundaryID       string            `json:"boundaryId,omitempty"`
	WalletBoundaryID string            `json:"walletBoundaryId"`
	Kind             string            `json:"kind"`
	OwnerAddress     string            `json:"ownerAddress"`
	Labels           map[string]string `json:"labels"`
	SetupStatus      string            `json:"setupStatus"`
	Lifecycle        string            `json:"lifecycle"`
	DeclaredAt       string            `json:"declaredAt,omitempty"`
	Revision         uint64            `json:"revision"`
}
type FundingV9Action struct {
	ID        string          `json:"id"`
	TypedData json.RawMessage `json:"typedData"`
}
type FundingV9Proposal struct {
	Trading        *FundingV9TradingAuthorization `json:"trading,omitempty"`
	ConsentVersion string                         `json:"consentVersion,omitempty"`
	FundingIntent  json.RawMessage                `json:"fundingIntent,omitempty"`
	ProposalID     string                         `json:"proposalId"`
	OperationID    string                         `json:"operationId"`
	Kind           string                         `json:"kind"`
	ArcaID         string                         `json:"arcaId"`
	BoundaryID     string                         `json:"boundaryId"`
	Target         FundingV9Account               `json:"target"`
	SourceAddress  string                         `json:"sourceAddress"`
	RouterAddress  string                         `json:"routerAddress"`
	Amount         string                         `json:"amount"`
	AmountRaw      string                         `json:"amountRaw"`
	ActivationFee  string                         `json:"activationFee"`
	ExpectedCredit string                         `json:"expectedCredit"`
	GasSponsored   bool                           `json:"gasSponsored"`
	ExpiresAt      int64                          `json:"expiresAt"`
	Actions        []FundingV9Action              `json:"actions"`
}
type FundingV9Signature struct {
	ActionID  string `json:"actionId"`
	Signature string `json:"signature"`
}
type FundingV9SourceDebitEvidence struct {
	TxHash             string `json:"txHash"`
	BlockNumber        uint64 `json:"blockNumber"`
	BlockHash          string `json:"blockHash"`
	TokenAddress       string `json:"tokenAddress"`
	SourceAddress      string `json:"sourceAddress"`
	Amount             string `json:"amount"`
	AuthorizationNonce string `json:"authorizationNonce"`
	// BlockTime is the HyperEVM block's header time (unix seconds), set on
	// discovered credits.
	BlockTime uint64 `json:"blockTime,omitempty"`
}
type FundingV9Operation struct {
	Requirements        []FundingV9WalletRequirement  `json:"requirements"`
	SetupState          string                        `json:"setupState"`
	FeePayments         []FundingV9FeePayment         `json:"feePayments,omitempty"`
	SafeToReviewAgain   bool                          `json:"safeToReviewAgain"`
	OperationID         string                        `json:"operationId"`
	ProposalID          string                        `json:"proposalId"`
	ArcaID              string                        `json:"arcaId"`
	BoundaryID          string                        `json:"boundaryId"`
	Kind                string                        `json:"kind"`
	Stage               string                        `json:"stage"`
	Status              string                        `json:"status"`
	Amount              string                        `json:"amount"`
	ActivationFee       string                        `json:"activationFee"`
	ExpectedCredit      string                        `json:"expectedCredit"`
	SourceAddress       string                        `json:"sourceAddress"`
	Target              FundingV9Account              `json:"target"`
	AllConsentsAccepted bool                          `json:"allConsentsAccepted"`
	SourceDebitEvidence *FundingV9SourceDebitEvidence `json:"sourceDebitEvidence,omitempty"`
	Settlement          *FundingV9CoreSettlement      `json:"settlement,omitempty"`
	TxHash              string                        `json:"txHash,omitempty"`
	Error               string                        `json:"error,omitempty"`
	// Attention is the typed reason an operation stopped at stage
	// needs_attention: value may be in transit, so nothing is released.
	Attention string `json:"attention,omitempty"`
	CreatedAt string `json:"createdAt"`
	// Move is set on a trading-account move; Kind is its route.
	Move *FundingV9MoveState `json:"move,omitempty"`
	// Origin is set on a deposit no owner signed per operation
	// (standing_route, discovered, receiver). Source, Arrival, ExpiresAt and
	// SweepOperationID describe a receiver deposit's lifecycle (see
	// FundingV9WalletOperation).
	Origin           string                   `json:"origin,omitempty"`
	Source           *FundingV9DepositSource  `json:"source,omitempty"`
	Arrival          *FundingV9DepositArrival `json:"arrival,omitempty"`
	ExpiresAt        int64                    `json:"expiresAt,omitempty"`
	SweepOperationID string                   `json:"sweepOperationId,omitempty"`
	// A receiver deposit's intent: how far its announcement can be trusted
	// (declared, claimed, confirmed), every reference a pathway knows it by,
	// and the reference kinds a later leg brings. MergedInto names the
	// operation a duplicate was folded into; RevivedBy the one that took over
	// an ended deposit. Both hide this one from the wallet.
	IntentID   string                      `json:"intentId,omitempty"`
	Assurance  string                      `json:"assurance,omitempty"`
	References []FundingV9DepositReference `json:"references,omitempty"`
	Expects    []string                    `json:"expects,omitempty"`
	MergedInto string                      `json:"mergedInto,omitempty"`
	RevivedBy  string                      `json:"revivedBy,omitempty"`
}
type FundingV9CoreSnapshot struct {
	// BeforeEVM identifies native state before that EVM block executes.
	BeforeEVM bool   `json:"beforeEvm,omitempty"`
	EVMBlock  uint64 `json:"evmBlock,omitempty"`
	// SpotBalance is owned spot USDC, separate from Balance (perp equity).
	SpotBalance         string `json:"spotBalance,omitempty"`
	ObservedAt          int64  `json:"observedAt,omitempty"`
	Source              string `json:"source,omitempty"`
	Account             string `json:"account"`
	DestinationDex      uint32 `json:"destinationDex"`
	CoreBlock           uint64 `json:"coreBlock"`
	CoreBlockHash       string `json:"coreBlockHash"`
	Balance             string `json:"balance"`
	AvailableBalance    string `json:"availableBalance"`
	WithdrawableBalance string `json:"withdrawableBalance"`
}
type FundingV9CoreSettlement struct {
	ActionKind      string                `json:"actionKind,omitempty"`
	SourceDex       uint32                `json:"sourceDex,omitempty"`
	ToPerp          *bool                 `json:"toPerp,omitempty"`
	Refusal         *FundingV9CoreRefusal `json:"refusal,omitempty"`
	Sequence        uint64                `json:"sequence"`
	ChainID         string                `json:"chainId"`
	SourceTxHash    string                `json:"sourceTxHash"`
	SourceBlockHash string                `json:"sourceBlockHash"`
	SourceLogIndex  uint                  `json:"sourceLogIndex"`
	NativeTxHash    string                `json:"nativeTxHash"`
	Account         string                `json:"account"`
	Token           string                `json:"token"`
	DestinationDex  uint32                `json:"destinationDex"`
	AmountRaw       string                `json:"amountRaw"`
	FeeRaw          string                `json:"feeRaw"`
	CreditRaw       string                `json:"creditRaw"`
	Final           bool                  `json:"final"`
	Snapshot        FundingV9CoreSnapshot `json:"snapshot"`
	// DebitAccount is the HyperCore account a move's native action debited.
	DebitAccount string `json:"debitAccount,omitempty"`
}
type FundingV9CoreRefusal struct {
	Reason         string `json:"reason"`
	Detail         string `json:"detail"`
	DemandRevision string `json:"demandRevision,omitempty"`
	ExpectedNonce  string `json:"expectedNonce,omitempty"`
}

type FundingV9SetupRequest struct {
	RealmID      string `json:"realmId"`
	RequestID    string `json:"requestId"`
	ArcaPath     string `json:"arcaPath"`
	OwnerAddress string `json:"ownerAddress"`
	Kind         string `json:"kind"`
}
type FundingV9DepositRequest struct {
	RealmID       string `json:"realmId"`
	RequestID     string `json:"requestId"`
	ArcaID        string `json:"arcaId"`
	SourceAddress string `json:"sourceAddress"`
	Amount        string `json:"amount"`
}
type FundingV9SubmitRequest struct {
	RealmID    string               `json:"realmId"`
	ProposalID string               `json:"proposalId"`
	Signatures []FundingV9Signature `json:"signatures"`
}

type FundingV9ProposalState struct {
	Proposal          FundingV9Proposal   `json:"proposal"`
	Status            string              `json:"status"`
	Operation         *FundingV9Operation `json:"operation,omitempty"`
	SafeToReviewAgain bool                `json:"safeToReviewAgain"`
}

// New funding proposals require one USDC authorization. Validate the unsigned
// readable FundingIntent and its digest against the authorization nonce before
// signing. Persist the exact signature and keep it on timeouts. Legacy two-action
// proposals retain their original ordered bundle and must not be reinterpreted.
func (a *Arca) ProposeFundingV9Account(ctx context.Context, r FundingV9SetupRequest) (FundingV9Proposal, error) {
	var out FundingV9Proposal
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/accounts/propose", r, &out)
	return out, err
}

// DeclareFundingV9Account records a trading account and its labels; the
// first move into it performs its setup. Replaying a RequestID returns the
// same account.
func (a *Arca) DeclareFundingV9Account(ctx context.Context, r FundingV9DeclareRequest) (FundingV9CatalogAccount, error) {
	var out FundingV9CatalogAccount
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/accounts/declare", r, &out)
	return out, err
}

// UpdateFundingV9Account renames or archives a catalogued account.
func (a *Arca) UpdateFundingV9Account(ctx context.Context, id string, p FundingV9AccountPatch) (FundingV9CatalogAccount, error) {
	var out FundingV9CatalogAccount
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	p.RealmID = realm
	err = a.client.patch(ctx, "/custody/v9/funding/accounts/"+url.PathEscape(id), nil, p, &out)
	return out, err
}
func (a *Arca) ProposeFundingV9Deposit(ctx context.Context, r FundingV9DepositRequest) (FundingV9Proposal, error) {
	var out FundingV9Proposal
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/deposits/propose", r, &out)
	return out, err
}
func (a *Arca) SubmitFundingV9Account(ctx context.Context, r FundingV9SubmitRequest) (FundingV9Operation, error) {
	return a.submitFundingV9(ctx, "accounts", r)
}
func (a *Arca) SubmitFundingV9Deposit(ctx context.Context, r FundingV9SubmitRequest) (FundingV9Operation, error) {
	return a.submitFundingV9(ctx, "deposits", r)
}
func (a *Arca) submitFundingV9(ctx context.Context, kind string, r FundingV9SubmitRequest) (FundingV9Operation, error) {
	var out FundingV9Operation
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/"+kind, r, &out)
	return out, err
}
func (a *Arca) FundingV9Targets(ctx context.Context, owner, root string) ([]FundingV9Account, error) {
	var out []FundingV9Account
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/targets", url.Values{"realmId": {realm}, "ownerAddress": {owner}, "arcaPath": {root}}, &out)
	return out, err
}
func (a *Arca) GetFundingV9Account(ctx context.Context, id string) (FundingV9Account, error) {
	var out FundingV9Account
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/accounts/"+url.PathEscape(id), url.Values{"realmId": {realm}}, &out)
	return out, err
}
func (a *Arca) GetFundingV9Operation(ctx context.Context, id string) (FundingV9Operation, error) {
	var out FundingV9Operation
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/operations/"+url.PathEscape(id), url.Values{"realmId": {realm}}, &out)
	return out, err
}
func (a *Arca) GetFundingV9Proposal(ctx context.Context, id string) (FundingV9ProposalState, error) {
	var out FundingV9ProposalState
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/proposals/"+url.PathEscape(id), url.Values{"realmId": {realm}}, &out)
	return out, err
}
func (a *Arca) RetireFundingV9Proposal(ctx context.Context, id string) (FundingV9ProposalState, error) {
	var out FundingV9ProposalState
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.post(ctx, "/custody/v9/funding/proposals/"+url.PathEscape(id)+"/retire", map[string]string{"realmId": realm}, &out)
	return out, err
}

// FundingV9Recheck is the answer to a native-refusal recheck: the demand
// revision the correlation source will answer next and the reason rechecked.
type FundingV9Recheck struct {
	OperationID string `json:"operationId"`
	DemandKey   string `json:"demandKey"`
	Revision    string `json:"revision"`
	Reason      string `json:"reason"`
}

// RecheckFundingV9Operation re-asks the native correlation source to
// attribute the source of a deposit or move stopped at `needs_attention` by a
// native refusal. Nothing is booked or released: a new correlation supersedes
// the refusal and the operation resumes; a repeated refusal leaves it stopped.
// Attention raised by Arca's own comparisons is not recheckable (409
// V9_OPERATION_NOT_RECHECKABLE).
func (a *Arca) RecheckFundingV9Operation(ctx context.Context, id string) (FundingV9Recheck, error) {
	var out FundingV9Recheck
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.post(ctx, "/custody/v9/funding/operations/"+url.PathEscape(id)+"/recheck", map[string]string{"realmId": realm}, &out)
	return out, err
}

// StreamFundingV9Operation consumes authoritative full snapshots with bounded
// buffering. Reconnect by calling again with the same operation ID; the initial
// snapshot recovers missed progress. Cancellation closes the HTTP request. A
// callback error stops delivery; no 404 authorizes a replacement deposit.
func (a *Arca) StreamFundingV9Operation(ctx context.Context, id string, accept func(FundingV9Operation) error) error {
	if accept == nil {
		return fmt.Errorf("funding snapshot callback required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return err
	}
	endpoint, err := a.client.buildURL("/custody/v9/funding/events", url.Values{"realmId": {realm}, "operationId": {id}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+a.client.getCredential())
	if a.client.headerHook != nil {
		for k, v := range a.client.headerHook() {
			req.Header.Set(k, v)
		}
	}
	client := *a.client.http
	client.Timeout = 0
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return a.client.unwrap(response, nil)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		return fmt.Errorf("funding snapshot stream unavailable")
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var data string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" && data != "" {
			var op FundingV9Operation
			if err = json.Unmarshal([]byte(data), &op); err != nil {
				return err
			}
			if op.OperationID != id {
				return fmt.Errorf("funding snapshot identity mismatch")
			}
			if err = accept(op); err != nil {
				return err
			}
			data = ""
		} else if strings.HasPrefix(line, "data:") {
			if data != "" {
				return fmt.Errorf("invalid funding SSE frame")
			}
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	if err = scanner.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

// FundingV9MoveSetup names a destination trading account that does not exist
// yet; the move waits for its owner-signed creation.
type FundingV9MoveSetup struct {
	ArcaPath     string `json:"arcaPath"`
	OwnerAddress string `json:"ownerAddress"`
}

// FundingV9MoveQuoteRequest amounts are integer micro-USDC (legacy) or
// micro-USDT (ATLAS). An empty AmountRaw returns bounds only. Legacy moves
// name FromArcaID and one of ToArcaID, Setup or Recipient. ATLAS instead
// requires both From/To end refs, with no legacy selectors.
type FundingV9MoveQuoteRequest struct {
	RealmID    string               `json:"realmId"`
	FromArcaID string               `json:"fromArcaId,omitempty"`
	From       *FundingV9MoveEndRef `json:"from,omitempty"`
	To         *FundingV9MoveEndRef `json:"to,omitempty"`
	ToArcaID   string               `json:"toArcaId,omitempty"`
	Setup      *FundingV9MoveSetup  `json:"setup,omitempty"`
	Recipient  string               `json:"recipient,omitempty"`
	AmountRaw  string               `json:"amountRaw,omitempty"`
}

type FundingV9MoveSide struct {
	Venue          string `json:"venue,omitempty"`
	Kind           string `json:"kind"`
	ArcaID         string `json:"arcaId"`
	ArcaPath       string `json:"arcaPath"`
	BoundaryID     string `json:"boundaryId"`
	AccountAddress string `json:"accountAddress"`
}

type FundingV9MoveRefusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// FundingV9MoveQuote binds raw-unit amounts. ArrivesRaw equals AmountRaw;
// activation is charged on top. NetworkFeeRaw is an upper allowance, included
// in DebitRaw; actual charges appear on the settled move. MinimumRaw/MaxRaw
// are inclusive. Refusal explains an invalid amount without admitting it.
type FundingV9MoveQuote struct {
	FundingV9DeferredActivationFee
	Currency            string                `json:"currency,omitempty"`
	Route               string                `json:"route"`
	From                FundingV9MoveSide     `json:"from"`
	To                  FundingV9MoveSide     `json:"to"`
	AmountRaw           string                `json:"amountRaw"`
	ActivationFeeRaw    string                `json:"activationFeeRaw"`
	NetworkFeeRaw       string                `json:"networkFeeRaw"`
	ArrivesRaw          string                `json:"arrivesRaw"`
	DebitRaw            string                `json:"debitRaw"`
	MinimumRaw          string                `json:"minimumRaw"`
	MaxRaw              string                `json:"maxRaw"`
	FromActivation      string                `json:"fromActivation"`
	ToActivation        string                `json:"toActivation"`
	FromActivationAfter string                `json:"fromActivationAfter"`
	ToActivationAfter   string                `json:"toActivationAfter"`
	RequiresSetup       bool                  `json:"requiresSetup"`
	ExpiresAt           int64                 `json:"expiresAt"`
	Refusal             *FundingV9MoveRefusal `json:"refusal,omitempty"`
	// Crossing is a cash_to_cash quote's own terms: the arrival is in
	// Crossing.CurrencyOut, never Currency.
	//
	// Deprecated: the crossing's quote is withdrawn for new apps by moves
	// contract revision 11 (QuoteFundingV9AnyMove).
	Crossing *FundingV9CrossingQuote `json:"crossing,omitempty"`
}

// FundingV9MoveRequest admits a move from a reviewed quote: repeat its terms
// exactly. RequestID makes the create idempotent; SetupDeadline (unix
// seconds, at most five minutes ahead) is required with Setup.
type FundingV9MoveRequest struct {
	RealmID          string               `json:"realmId"`
	RequestID        string               `json:"requestId"`
	FromArcaID       string               `json:"fromArcaId,omitempty"`
	From             *FundingV9MoveEndRef `json:"from,omitempty"`
	To               *FundingV9MoveEndRef `json:"to,omitempty"`
	ToArcaID         string               `json:"toArcaId,omitempty"`
	Setup            *FundingV9MoveSetup  `json:"setup,omitempty"`
	Recipient        string               `json:"recipient,omitempty"`
	AmountRaw        string               `json:"amountRaw"`
	ActivationFeeRaw string               `json:"activationFeeRaw"`
	NetworkFeeRaw    string               `json:"networkFeeRaw"`
	FromActivation   string               `json:"fromActivation"`
	ToActivation     string               `json:"toActivation"`
	QuoteExpiresAt   int64                `json:"quoteExpiresAt"`
	SetupDeadline    int64                `json:"setupDeadline,omitempty"`
	// MinimumOutRaw is the reviewed crossing minimum; required on a
	// cash_to_cash move and refused on any other.
	//
	// Deprecated: the crossing is withdrawn for new apps by moves contract
	// revision 11 (CreateFundingV9AnyMove).
	MinimumOutRaw string `json:"minimumOutRaw,omitempty"`
}

// FundingV9MoveRequestFromQuote copies a Hyperliquid quote's reviewed terms.
// Non-Hyperliquid venue or currency quotes return an empty request; use
// FundingV9AtlasMoveRequestFromQuote with the recorded owner wallet for ATLAS.
func FundingV9MoveRequestFromQuote(requestID string, q FundingV9MoveQuote) FundingV9MoveRequest {
	if (q.From.Venue != "" && q.From.Venue != "hl") || (q.To.Venue != "" && q.To.Venue != "hl") || (q.Currency != "" && q.Currency != "USDC") {
		return FundingV9MoveRequest{}
	}
	r := FundingV9MoveRequest{RequestID: requestID, FromArcaID: q.From.ArcaID, AmountRaw: q.AmountRaw, ActivationFeeRaw: q.ActivationFeeRaw, NetworkFeeRaw: q.NetworkFeeRaw, FromActivation: q.FromActivation, ToActivation: q.ToActivation, QuoteExpiresAt: q.ExpiresAt}
	switch {
	case q.Route == FundingV9RouteTradingToExternal:
		r.Recipient = q.To.AccountAddress
	case !q.RequiresSetup:
		r.ToArcaID = q.To.ArcaID
	}
	return r
}

// FundingV9RouteTradingToExternal is a send from a trading account to an
// outside address. Its last leg is a Move the owner signs: the admission
// carries it as Consent (answer it with SubmitFundingV9MoveConsent).
const FundingV9RouteTradingToExternal = "trading_to_external"

type FundingV9MoveStep struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	TxHash      string `json:"txHash,omitempty"`
	BlockNumber uint64 `json:"blockNumber,omitempty"`
	BlockHash   string `json:"blockHash,omitempty"`
}

type FundingV9MoveState struct {
	FundingV9DeferredActivationFee
	Atlas *FundingV9AtlasMoveState `json:"atlas,omitempty"`
	// Actual amounts are absent before the correlated return debit is booked.
	// NetworkFeeRaw and DebitRaw remain the immutable quote's upper bounds.
	ActualDebitRaw      string              `json:"actualDebitRaw,omitempty"`
	ActualNetworkFeeRaw string              `json:"actualNetworkFeeRaw,omitempty"`
	Route               string              `json:"route"`
	From                FundingV9Account    `json:"from"`
	To                  FundingV9Account    `json:"to"`
	AmountRaw           string              `json:"amountRaw"`
	ActivationFeeRaw    string              `json:"activationFeeRaw"`
	NetworkFeeRaw       string              `json:"networkFeeRaw"`
	DebitRaw            string              `json:"debitRaw"`
	FromActivation      string              `json:"fromActivation"`
	ToActivation        string              `json:"toActivation"`
	FromActivationAfter string              `json:"fromActivationAfter"`
	ToActivationAfter   string              `json:"toActivationAfter"`
	Ref                 string              `json:"ref"`
	Steps               []FundingV9MoveStep `json:"steps"`
	DebitBooked         bool                `json:"debitBooked"`
	CreditBooked        bool                `json:"creditBooked"`
	SetupOperationID    string              `json:"setupOperationId,omitempty"`
	SetupDeadline       int64               `json:"setupDeadline,omitempty"`
	// Consent is a send's current owner-signed Move (trading_to_external).
	Consent *FundingV9MoveConsent `json:"consent,omitempty"`
	// Crossing is a cash_to_cash move's own detail.
	Crossing *FundingV9CrossingMove `json:"crossing,omitempty"`

	// A move between any two ends (moves contract revision 11,
	// funding_v9_moves_any.go) carries these instead of Route, the activation
	// fields and Steps. Its From and To decode the end objects ({kind, venue,
	// arcaId}) into Kind, Venue and ArcaID. Legs lists its steps in order;
	// RestsIn is set once it is stopped.
	Fee            *FundingV9MoveFee     `json:"fee,omitempty"`
	TypicalSeconds int64                 `json:"typicalSeconds,omitempty"`
	MaxSeconds     int64                 `json:"maxSeconds,omitempty"`
	Legs           []FundingV9MoveLeg    `json:"legs,omitempty"`
	RestsIn        *FundingV9MoveRestsIn `json:"restsIn,omitempty"`
	// BackOf is set on a Move back: the stopped move it moves back.
	// MovedBackBy is set on a stopped move once it was moved back.
	BackOf      string `json:"backOf,omitempty"`
	MovedBackBy string `json:"movedBackBy,omitempty"`
	// Offers is what a stopped move that has not been moved back offers:
	// "finish" (FinishFundingV9Move) and "move_back" (a new move with
	// BackOf). ["finish"] alone while the money rests in the owner's own
	// HyperCore address. Nil when absent: the move offers nothing, never both;
	// empty when it ended in Cash (Ending). Treat a value you do not know as
	// not offered.
	Offers []string `json:"offers,omitempty"`
	// Ending is set on a stopped move that is over: it failed, with what it
	// did not deliver in the Cash it started from. Nil otherwise.
	Ending *FundingV9MoveEnding `json:"ending,omitempty"`
	// DeliveredRaw, on a completed move, is what the destination received:
	// AmountRaw, or up to 1% less when the transfer service delivered short
	// (Arca's operators are paged). Show it. "" before completion and from an
	// older server.
	DeliveredRaw string `json:"deliveredRaw,omitempty"`
}

// FundingV9MoveConsent is a send's current consent. Attempt counts the
// consents the send has asked for; a send whose operator legs outlast one
// asks again instead of failing.
type FundingV9MoveConsent struct {
	ProposalID string `json:"proposalId"`
	Attempt    int    `json:"attempt"`
	ExpiresAt  int64  `json:"expiresAt"`
	Signed     bool   `json:"signed"`
}

// FundingV9MoveAdmission is a move and, when its destination needs setup,
// the owner-signed creation it waits for (sign and submit it with
// SubmitFundingV9Account before SetupDeadline). A send waiting at stage
// awaiting_consent carries Consent, the Move its owner signs (submit it
// with SubmitFundingV9MoveConsent before it expires). ATLAS instead carries
// OwnerAction, reviewed and answered with SubmitFundingV9MoveSignature.
type FundingV9MoveAdmission struct {
	Operation   FundingV9Operation         `json:"operation"`
	OwnerAction *FundingV9AtlasOwnerAction `json:"ownerAction,omitempty"`
	Setup       *FundingV9Proposal         `json:"setup,omitempty"`
	Consent     *FundingV9Proposal         `json:"consent,omitempty"`
}

// SubmitFundingV9MoveConsent answers a send's consent with the owner's
// signature. An answer to a replaced or expired consent is refused.
func (a *Arca) SubmitFundingV9MoveConsent(ctx context.Context, r FundingV9SubmitRequest) (FundingV9Operation, error) {
	return a.submitFundingV9(ctx, "moves/consent", r)
}

// RenewFundingV9MoveConsent asks a send for a fresh consent once the one it
// holds can no longer carry its last leg. Sends renew on their own a few
// times; past that the owner's client asks here. A consent that is still
// answerable is refused with V9_SEND_CONSENT_NOT_RENEWABLE.
func (a *Arca) RenewFundingV9MoveConsent(ctx context.Context, id string) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.post(ctx, "/custody/v9/funding/moves/"+url.PathEscape(id)+"/consent/renew", map[string]string{"realmId": realm}, &out)
	return out, err
}

// QuoteFundingV9Move prices a move between Cash and the owner's own trading
// accounts, or between two trading accounts. The realm must enable moves.
func (a *Arca) QuoteFundingV9Move(ctx context.Context, r FundingV9MoveQuoteRequest) (FundingV9MoveQuote, error) {
	var out FundingV9MoveQuote
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/moves/quote", r, &out)
	return out, err
}

// CreateFundingV9Move admits a move. Hyperliquid uses operator execution;
// ATLAS returns OwnerAction and waits for the owner's explicit signature.
// Resolve the original RequestID after a lost reply; never invent a new one.
func (a *Arca) CreateFundingV9Move(ctx context.Context, r FundingV9MoveRequest) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	r.RealmID = realm
	err = a.client.post(ctx, "/custody/v9/funding/moves", r, &out)
	return out, err
}

// RetireFundingV9Move fences an expired request against late admission. Retired
// is true only for an explicit durable fence; an ordinary 404 is never proof.
// If admission won the race, the original admitted move is returned instead.
func (a *Arca) RetireFundingV9Move(ctx context.Context, r FundingV9MoveRequest) (admission FundingV9MoveAdmission, retired bool, err error) {
	realm, err := a.realmID(ctx)
	if err != nil {
		return admission, false, err
	}
	r.RealmID = realm
	return a.retireFundingV9Move(ctx, r.RequestID, r)
}

func (a *Arca) retireFundingV9Move(ctx context.Context, requestID string, body any) (admission FundingV9MoveAdmission, retired bool, err error) {
	var out struct {
		Status      string                  `json:"status"`
		RequestID   string                  `json:"requestId"`
		OperationID string                  `json:"operationId"`
		Admission   *FundingV9MoveAdmission `json:"admission,omitempty"`
	}
	if err = a.client.post(ctx, "/custody/v9/funding/moves/retire", body, &out); err != nil {
		return admission, false, err
	}
	if out.RequestID != requestID || out.OperationID == "" {
		return admission, false, fmt.Errorf("arca: move retirement identity mismatch")
	}
	switch {
	case out.Status == "retired" && out.Admission == nil:
		return admission, true, nil
	case out.Status == "accepted" && out.Admission != nil && out.Admission.Operation.OperationID == out.OperationID:
		return *out.Admission, false, nil
	default:
		return admission, false, fmt.Errorf("arca: incomplete move retirement evidence")
	}
}

// Move resolution statuses returned by ResolveFundingV9Move.
const (
	// FundingV9MoveAccepted: the request was admitted; Admission carries it.
	FundingV9MoveAccepted = "accepted"
	// FundingV9MoveRetired: a durable fence proves the request can never be
	// admitted. Nothing moved.
	FundingV9MoveRetired = "retired"
	// FundingV9MoveAbsent: nothing durable names the key yet. The request may
	// still arrive, or be re-sent identically, until its quote expires; after
	// that RetireFundingV9Move settles it. Absent is not a fence.
	FundingV9MoveAbsent = "absent"
)

// FundingV9MoveResolution is what became of a request key.
type FundingV9MoveResolution struct {
	Status      string                  `json:"status"`
	RequestID   string                  `json:"requestId"`
	OperationID string                  `json:"operationId"`
	Admission   *FundingV9MoveAdmission `json:"admission,omitempty"`
}

// ResolveFundingV9Move answers a request key without admitting or retiring
// anything: FundingV9MoveAccepted with the admission a lost create reply
// would have carried, FundingV9MoveRetired, or FundingV9MoveAbsent. It
// requires arca:ReadObject at the realm root (the product backend's lane).
// The lost-reply protocol is: re-send the identical CreateFundingV9Move (it
// returns the admission before any gate), or resolve here; once the quote
// has expired and the key is still absent, RetireFundingV9Move fences it.
func (a *Arca) ResolveFundingV9Move(ctx context.Context, requestID string) (FundingV9MoveResolution, error) {
	var out FundingV9MoveResolution
	if requestID == "" {
		return out, fmt.Errorf("arca: requestId required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	if err = a.client.get(ctx, "/custody/v9/funding/moves", url.Values{"realmId": {realm}, "requestId": {requestID}}, &out); err != nil {
		return out, err
	}
	if out.RequestID != requestID || out.OperationID == "" {
		return out, fmt.Errorf("arca: move resolution identity mismatch")
	}
	switch out.Status {
	case FundingV9MoveAccepted:
		if out.Admission == nil || out.Admission.Operation.OperationID != out.OperationID {
			return out, fmt.Errorf("arca: incomplete move resolution evidence")
		}
	case FundingV9MoveRetired, FundingV9MoveAbsent:
		if out.Admission != nil {
			return out, fmt.Errorf("arca: incomplete move resolution evidence")
		}
	default:
		return out, fmt.Errorf("arca: unknown move resolution status %q", out.Status)
	}
	return out, nil
}

// GetFundingV9Move is an exact recovery read. StreamFundingV9Operation
// follows legacy moves; ATLAS progress uses the durable wallet stream's
// AtlasOperations when the wallet has a recorded Cash boundary.
func (a *Arca) GetFundingV9Move(ctx context.Context, id string) (FundingV9MoveAdmission, error) {
	var out FundingV9MoveAdmission
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/moves/"+url.PathEscape(id), url.Values{"realmId": {realm}}, &out)
	return out, err
}

// FundingV9WalletSnapshotSchema is the wallet snapshot schema this SDK reads.
const FundingV9WalletSnapshotSchema = 2

// FundingV9WalletWatermark states what the snapshot's figures describe.
// Sequence is the realm journal position it was read at (a stream resumes
// after it); Revision changes only when the wallet's own boundaries change.
type FundingV9WalletWatermark struct {
	Sequence            uint64 `json:"sequence"`
	Revision            uint64 `json:"revision"`
	CashBlock           uint64 `json:"cashBlock"`
	CashBlockHash       string `json:"cashBlockHash,omitempty"`
	NativeObservedAt    int64  `json:"nativeObservedAt"`
	SettlementSequence  uint64 `json:"settlementSequence"`
	LastSettlementBlock uint64 `json:"lastSettlementBlock"`
}

type FundingV9WalletNativeBalances struct {
	TotalMicro        string `json:"totalMicro"`
	PerpMicro         string `json:"perpMicro"`
	WithdrawableMicro string `json:"withdrawableMicro"`
	SpotMicro         string `json:"spotMicro"`
	Source            string `json:"source"`
}

// FundingV9WalletTradingAccount is one declared or deployed trading account.
// Balances is null only for a deployed account never observed; AsOf is the
// venue time the figures describe and Current is false once they go quiet.
// HeldBy names the operation whose money is listed in Moving instead.
type FundingV9WalletTradingAccount struct {
	LocalID  string `json:"localId,omitempty"`
	Revision uint64 `json:"revision"`
	FundingV9AccountFacts
	ArcaID         string                         `json:"arcaId"`
	ArcaPath       string                         `json:"arcaPath"`
	BoundaryID     string                         `json:"boundaryId"`
	Kind           string                         `json:"kind"`
	AccountAddress string                         `json:"accountAddress"`
	Labels         map[string]string              `json:"labels"`
	State          string                         `json:"state"`
	SetupStatus    string                         `json:"setupStatus"`
	Lifecycle      string                         `json:"lifecycle"`
	DeclaredAt     string                         `json:"declaredAt,omitempty"`
	Balances       *FundingV9WalletNativeBalances `json:"balances"`
	AsOf           string                         `json:"asOf,omitempty"`
	Current        bool                           `json:"current"`
	HeldBy         string                         `json:"heldBy,omitempty"`
	// Routes are the standing shapes of cash_to_trading (into this account),
	// trading_to_cash (out of it) and, where the realm admits sends,
	// trading_to_external (to an outside address) at this snapshot: availability with its
	// reason, inclusive MinimumRaw/MaxRaw, the activation fee and the
	// network-fee bound, from the same pure quote logic admission re-runs.
	// Render fee hints and limits from them; quote only for a priced review.
	Routes []FundingV9WalletRoutePreview `json:"routes"`
	// Trading is how far the account is from placing orders, from stored
	// records: prompt Enable trading at state consent_required.
	Trading FundingV9WalletTradingReadiness `json:"trading"`
	// DepositAddress is the account's own key-free receiving address, null
	// until issued. USDC sent there is swept into the account's perp balance
	// by anyone; the deposit shows in Moving and Operations from the first
	// signal (see FundingV9ExpectedDeposit).
	DepositAddress *FundingV9WalletDepositAddress `json:"depositAddress"`
}

// FundingV9WalletDepositAddress is an account's receiving address.
// PendingMicro is what arrived there and is not swept yet.
type FundingV9WalletDepositAddress struct {
	Address      string `json:"address"`
	Lifecycle    string `json:"lifecycle"`
	PendingMicro string `json:"pendingMicro"`
}

// FundingV9WalletTradingReadiness is a trading account's readiness to trade:
// setup_required, trading_disabled, awaiting_first_credit, consent_required,
// consented or unavailable. BindingOperationID is the accepted trading
// authorization behind consented.
type FundingV9WalletTradingReadiness struct {
	State              string `json:"state"`
	BindingOperationID string `json:"bindingOperationId,omitempty"`
}

// FundingV9WalletRoutePreview is one route's standing shape on a trading
// account. It is advisory: a quote is the priced, expiring review admission
// re-prices; a preview never admits or reserves.
type FundingV9WalletRoutePreview struct {
	Route            string `json:"route"`
	Allowed          bool   `json:"allowed"`
	Reason           string `json:"reason,omitempty"`
	MinimumRaw       string `json:"minimumRaw,omitempty"`
	MaxRaw           string `json:"maxRaw,omitempty"`
	ActivationFeeRaw string `json:"activationFeeRaw,omitempty"`
	NetworkFeeRaw    string `json:"networkFeeRaw,omitempty"`
	RequiresSetup    bool   `json:"requiresSetup"`
}

type FundingV9WalletEndpoint struct {
	ArcaPath   string `json:"arcaPath,omitempty"`
	Kind       string `json:"kind"`
	ArcaID     string `json:"arcaId,omitempty"`
	BoundaryID string `json:"boundaryId,omitempty"`
	Address    string `json:"address,omitempty"`
}

// FundingV9WalletMoving is money in flight: Leg is reserved (still held by
// the source), in_transit (left the source, not yet credited) or expected
// (a deposit a provider confirmed that is not on chain yet; listed, never
// summed into the totals).
type FundingV9WalletMoving struct {
	OperationID string                  `json:"operationId"`
	Kind        string                  `json:"kind"`
	Leg         string                  `json:"leg"`
	AmountMicro string                  `json:"amountMicro"`
	From        FundingV9WalletEndpoint `json:"from"`
	To          FundingV9WalletEndpoint `json:"to"`
	// Currency is set on a crossing's row (USDC into ATLAS, USDT out),
	// whose AmountMicro is the sending amount.
	Currency string `json:"currency,omitempty"`
	// Destination is set on the row of a move between any two ends (Kind
	// "move") while it is under way: where the move is headed, its own end
	// (Cash, or an account by ArcaID). To may be a place on the way (ATLAS
	// Cash, the transit account, the owner's own HyperCore address, whose
	// Kind is "your_wallet"); draw the arrival at Destination alone, never on
	// the total. Nil on every other row and on a stopped move's.
	Destination *FundingV9WalletEndpoint `json:"destination,omitempty"`
}

type FundingV9WalletCashLeg struct {
	Leg         string `json:"leg"`
	State       string `json:"state"`
	AmountMicro string `json:"amountMicro"`
	TxHash      string `json:"txHash,omitempty"`
}

// FundingV9WalletRequirement is an owner answer the operation waits on;
// Proposal carries the typed data to sign.
type FundingV9WalletRequirement struct {
	Kind        string             `json:"kind"`
	OperationID string             `json:"operationId"`
	ProposalID  string             `json:"proposalId"`
	ActionIDs   []string           `json:"actionIds"`
	ExpiresAt   int64              `json:"expiresAt"`
	Proposal    *FundingV9Proposal `json:"proposal,omitempty"`
}

type FundingV9WalletSettlement struct {
	Sequence      uint64 `json:"sequence"`
	NativeTxHash  string `json:"nativeTxHash,omitempty"`
	CoreBlock     uint64 `json:"coreBlock"`
	CoreBlockHash string `json:"coreBlockHash,omitempty"`
	AmountMicro   string `json:"amountMicro"`
	FeeMicro      string `json:"feeMicro"`
	CreditMicro   string `json:"creditMicro"`
	Final         bool   `json:"final"`
}

// FundingV9WalletOperation is one funding operation with everything needed
// to render its progress: stage, steps, requirements and settlement.
type FundingV9WalletOperation struct {
	ActualDebitMicro      string                `json:"actualDebitMicro,omitempty"`
	ActualNetworkFeeMicro string                `json:"actualNetworkFeeMicro,omitempty"`
	SetupState            string                `json:"setupState"`
	FeePayments           []FundingV9FeePayment `json:"feePayments,omitempty"`
	FundingV9DeferredActivationFee
	OperationID        string                  `json:"operationId"`
	RequestID          string                  `json:"requestId,omitempty"`
	Kind               string                  `json:"kind"`
	Stage              string                  `json:"stage"`
	Status             string                  `json:"status"`
	Attention          string                  `json:"attention,omitempty"`
	Error              string                  `json:"error,omitempty"`
	SafeToReviewAgain  bool                    `json:"safeToReviewAgain"`
	AmountMicro        string                  `json:"amountMicro"`
	ArrivesMicro       string                  `json:"arrivesMicro"`
	DebitMicro         string                  `json:"debitMicro"`
	ActivationFeeMicro string                  `json:"activationFeeMicro"`
	NetworkFeeMicro    string                  `json:"networkFeeMicro"`
	From               FundingV9WalletEndpoint `json:"from"`
	To                 FundingV9WalletEndpoint `json:"to"`
	Steps              []FundingV9MoveStep     `json:"steps"`
	DebitBooked        bool                    `json:"debitBooked"`
	CreditBooked       bool                    `json:"creditBooked"`
	CashLeg            *FundingV9WalletCashLeg `json:"cashLeg,omitempty"`
	SetupOperationID   string                  `json:"setupOperationId,omitempty"`
	SetupDeadline      int64                   `json:"setupDeadline,omitempty"`
	// Consent is a send's current owner-signed Move (trading_to_external).
	// Unsigned and past ExpiresAt with no requirement listed: the send waits
	// for RenewFundingV9MoveConsent.
	Consent      *FundingV9MoveConsent        `json:"consent,omitempty"`
	Requirements []FundingV9WalletRequirement `json:"requirements"`
	Settlement   *FundingV9WalletSettlement   `json:"settlement,omitempty"`
	TxHash       string                       `json:"txHash,omitempty"`
	CreatedAt    string                       `json:"createdAt"`
	// Origin is set on a deposit no owner signed per operation:
	// standing_route, discovered or receiver.
	Origin string `json:"origin,omitempty"`
	// A receiver deposit's lifecycle: Source is who sent it as announced
	// (stripe, coinbase, unifold, blink, external), Arrival the canonical
	// transfer once seen, ExpiresAt when an expected one expires undelivered,
	// and SweepOperationID the sweep carrying it from stage accepted on.
	// Stages: expected, observed, accepted, checking, venue_pending,
	// completed; a Cash deposit goes from observed to completed. Declared,
	// lapsed and merged deposits are never listed.
	Source           *FundingV9DepositSource  `json:"source,omitempty"`
	Arrival          *FundingV9DepositArrival `json:"arrival,omitempty"`
	ExpiresAt        int64                    `json:"expiresAt,omitempty"`
	SweepOperationID string                   `json:"sweepOperationId,omitempty"`
	// Move is set on a move between any two ends (moves contract revision
	// 11), listed once here whatever its ends, exactly as its admission
	// carries it (legs, restsIn). The owner action is not in the snapshot:
	// at stage waiting_for_signature, read it with GetFundingV9Move.
	Move *FundingV9MoveState `json:"move,omitempty"`
	// OwnerAction is the waiting leg's owner action, should the snapshot
	// carry it. Contract revision 11 leaves it out of the snapshot; when nil
	// at stage waiting_for_signature, read GetFundingV9Move.
	OwnerAction *FundingV9AtlasOwnerAction `json:"ownerAction,omitempty"`
}

// FundingV9DepositSource names where a deposit comes from as the product
// announced it.
type FundingV9DepositSource struct {
	Kind      string `json:"kind"`
	Reference string `json:"reference,omitempty"`
}

// FundingV9DepositArrival is the canonical transfer into the account's
// deposit address.
type FundingV9DepositArrival struct {
	TxHash      string `json:"txHash"`
	LogIndex    uint   `json:"logIndex"`
	BlockNumber uint64 `json:"blockNumber"`
	BlockHash   string `json:"blockHash"`
	From        string `json:"from"`
	AmountMicro string `json:"amountMicro"`
}

// FundingV9ExpectedDeposit announces a deposit a provider (an on-ramp)
// confirmed before it is on chain. It becomes a `deposit` operation at stage
// expected on the account, listed in Moving with leg expected, and is
// matched to the arrival at the account's deposit address. Idempotent on
// RequestID; AmountMicro may be empty until the provider reports it;
// ExpiresAt defaults to 24 hours.
type FundingV9ExpectedDeposit struct {
	RequestID   string                 `json:"requestId"`
	ArcaID      string                 `json:"arcaId"`
	AmountMicro string                 `json:"amountMicro,omitempty"`
	Source      FundingV9DepositSource `json:"source"`
	ExpiresAt   int64                  `json:"expiresAt,omitempty"`
}

// FundingV9ExpectedDepositUpdate patches an expected deposit on a later
// provider event: a final amount, or a failure that ends it.
type FundingV9ExpectedDepositUpdate struct {
	AmountMicro string `json:"amountMicro,omitempty"`
	Failed      bool   `json:"failed"`
	Reason      string `json:"reason,omitempty"`
}

// Deposit reference kinds (FundingV9DepositReference.Kind).
const (
	FundingV9DepositRefStripeSession    = "stripe_session"
	FundingV9DepositRefCoinbaseOrder    = "coinbase_order"
	FundingV9DepositRefUnifoldExecution = "unifold_execution"
	FundingV9DepositRefBlinkLink        = "blink_link"
	FundingV9DepositRefSourceTx         = "source_tx"
	FundingV9DepositRefArrivalTx        = "arrival_tx"
	FundingV9DepositRefRequest          = "request"
)

// Deposit signal assurance: declared (hidden until confirmed), claimed (an
// unsigned client signal; expires without attention), confirmed (a provider
// the builder holds a signed relationship with; expires with attention).
const (
	FundingV9DepositDeclared  = "declared"
	FundingV9DepositClaimed   = "claimed"
	FundingV9DepositConfirmed = "confirmed"
)

// FundingV9DepositReference is one identifier a pathway knows a deposit by.
type FundingV9DepositReference struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// FundingV9DepositSignal is what a deposit pathway knows about one deposit
// at one moment. Signals are idempotent and order-independent: every
// reference one signal names is the same deposit, and Arca resolves all of
// them to one `deposit` operation on the account (a trading account or a
// Cash account with an active deposit address). ArcaID is required on a
// declaration and may be omitted when a reference is already known; a
// confirmed signal naming neither is parked for an hour until a
// declaration names one of its references. Expects lists reference kinds a
// later leg brings (a Stripe session paid out through Unifold expects
// unifold_execution). ExpiresAt is a Unix time within 7 days.
type FundingV9DepositSignal struct {
	ArcaID      string                      `json:"arcaId,omitempty"`
	References  []FundingV9DepositReference `json:"references"`
	Expects     []string                    `json:"expects,omitempty"`
	Assurance   string                      `json:"assurance"`
	Source      *FundingV9DepositSource     `json:"source,omitempty"`
	AmountMicro string                      `json:"amountMicro,omitempty"`
	Failed      bool                        `json:"failed,omitempty"`
	Reason      string                      `json:"reason,omitempty"`
	ExpiresAt   int64                       `json:"expiresAt,omitempty"`
}

// FundingV9DepositSignalOutcome is the operation showing the deposit a
// signal resolved to, or Parked when it waits for a declaration.
type FundingV9DepositSignalOutcome struct {
	Parked    bool                `json:"parked"`
	Operation *FundingV9Operation `json:"operation,omitempty"`
}

// SignalFundingV9Deposit sends a deposit signal; arca:ReceiveTo on the
// account the deposit is recorded on (at the realm root for a signal that
// names no account and no known reference).
func (a *Arca) SignalFundingV9Deposit(ctx context.Context, s FundingV9DepositSignal) (FundingV9DepositSignalOutcome, error) {
	var out FundingV9DepositSignalOutcome
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	body := struct {
		RealmID string `json:"realmId"`
		FundingV9DepositSignal
	}{realm, s}
	err = a.client.post(ctx, "/custody/v9/funding/deposit-signals", body, &out)
	return out, err
}

// ExpectFundingV9Deposit announces a provider-confirmed deposit into a
// trading account or a Cash account with an active deposit address: a
// confirmed deposit signal with a `request` reference. arca:ReceiveTo on the
// account.
func (a *Arca) ExpectFundingV9Deposit(ctx context.Context, d FundingV9ExpectedDeposit) (FundingV9Operation, error) {
	var out FundingV9Operation
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	body := struct {
		RealmID string `json:"realmId"`
		FundingV9ExpectedDeposit
	}{realm, d}
	err = a.client.post(ctx, "/custody/v9/funding/expected-deposits", body, &out)
	return out, err
}

// UpdateFundingV9ExpectedDeposit patches an announced deposit by its
// requestId.
func (a *Arca) UpdateFundingV9ExpectedDeposit(ctx context.Context, requestID string, u FundingV9ExpectedDepositUpdate) (FundingV9Operation, error) {
	var out FundingV9Operation
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	body := struct {
		RealmID string `json:"realmId"`
		FundingV9ExpectedDepositUpdate
	}{realm, u}
	err = a.client.patch(ctx, "/custody/v9/funding/expected-deposits/"+url.PathEscape(requestID), nil, body, &out)
	return out, err
}

// FundingV9WalletTotals holds TotalMicro = CashMicro + MovingMicro +
// TradingMicro at every snapshot.
type FundingV9WalletTotals struct {
	CashMicro    string `json:"cashMicro"`
	MovingMicro  string `json:"movingMicro"`
	TradingMicro string `json:"tradingMicro"`
	TotalMicro   string `json:"totalMicro"`
	Complete     bool   `json:"complete"`
	Current      bool   `json:"current"`
}

// FundingV9WalletSnapshot is the complete wallet at one journal position:
// Cash, every trading account, money in flight and funding operations.
// Replace it as a whole; it is never refused for movement in progress.
//
// A wallet exists from the moment its funding source is registered (a
// verified provider wallet), not only from Cash setup: before a Cash
// boundary exists the snapshot has an empty BoundaryID, Cash in
// setup_required with zero balances and the source as observed, no accounts,
// nothing moving, no operations and no Accounting. Key such a wallet by
// (OwnerAddress, ArcaPath); the Cash wallet that supersedes it carries the
// same pair with its BoundaryID set.
type FundingV9WalletSnapshot struct {
	// ATLAS progress is separate from legacy USDC operations and moving money.
	// Absent on older producers. Truncated means absence is not resolution.
	AtlasOperations          []FundingV9Operation        `json:"atlasOperations,omitempty"`
	AtlasOperationsTruncated bool                        `json:"atlasOperationsTruncated,omitempty"`
	Accounting               *FundingV9WalletAccounting  `json:"accounting,omitempty"`
	CashTarget               FundingV9WalletEndpoint     `json:"cashTarget"`
	CashAccount              *FundingV9WalletCashAccount `json:"cashAccount,omitempty"`
	Schema                   int                         `json:"schema"`
	RealmID                  string                      `json:"realmId"`
	OwnerAddress             string                      `json:"ownerAddress"`
	ArcaPath                 string                      `json:"arcaPath"`
	BoundaryID               string                      `json:"boundaryId"`
	Cash                     CashV9WalletAccount         `json:"cash"`
	// CashBalances lists both Cash balances with their currencies, the
	// HyperEVM one (USDC) first and the Zero-side one (USDT) second. Atlas is
	// the Zero side: the owner's ATLAS wallet and its trading accounts. Both
	// are absent for an owner with no ATLAS wallet (wallet_atlas.go). No USDT
	// figure is ever part of Totals or Accounting.
	USDTotals    *FundingV9WalletUSDTotals    `json:"usdTotals,omitempty"`
	CashBalances []FundingV9WalletCashBalance `json:"cashBalances,omitempty"`
	Atlas        *FundingV9WalletAtlas        `json:"atlas,omitempty"`
	// CashRoutes are the routes between the owner's two Cash accounts,
	// present whenever CashBalances carries both sides (funding_v9_crossing.go).
	//
	// Deprecated: withdrawn for new apps by moves contract revision 11; a
	// move between any two ends never names a route between the Cash sides.
	CashRoutes []FundingV9CashRoutePreview     `json:"cashRoutes,omitempty"`
	Accounts   []FundingV9WalletTradingAccount `json:"accounts"`
	Moving     []FundingV9WalletMoving         `json:"moving"`
	Operations []FundingV9WalletOperation      `json:"operations"`
	Totals     FundingV9WalletTotals           `json:"totals"`
	Attention  []string                        `json:"attention"`
	Watermark  FundingV9WalletWatermark        `json:"watermark"`
	ComposedAt string                          `json:"composedAt"`
}

// GetFundingV9WalletSnapshot reads Cash and every owned trading account under
// arcaPath in a single complete envelope. Requires arca:ReadObject for both
// the wallet root and Cash path. It is a one-shot read; to follow a wallet,
// use StreamFundingV9Wallet.
func (a *Arca) GetFundingV9WalletSnapshot(ctx context.Context, ownerAddress, arcaPath, boundaryID string) (FundingV9WalletSnapshot, error) {
	var out FundingV9WalletSnapshot
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/wallet-snapshot", url.Values{"realmId": {realm}, "ownerAddress": {ownerAddress}, "arcaPath": {arcaPath}, "boundaryId": {boundaryID}}, &out)
	return out, err
}

// FundingV9WalletStreamDisconnectedError ends a wallet stream; LastEventID is
// the id to resume with.
type FundingV9WalletStreamDisconnectedError struct {
	LastEventID string
	Cause       error
}

func (e *FundingV9WalletStreamDisconnectedError) Error() string {
	return fmt.Sprintf("arca: wallet stream disconnected after %q: %v", e.LastEventID, e.Cause)
}
func (e *FundingV9WalletStreamDisconnectedError) Unwrap() error { return e.Cause }

// FundingV9WalletError precedes connection closure without a checkpoint.
// Mark the wallet stale; reconnect resnapshots it even without another write.
type FundingV9WalletError struct {
	BoundaryID   string `json:"boundaryId"`
	OwnerAddress string `json:"ownerAddress"`
	ArcaPath     string `json:"arcaPath"`
	Error        string `json:"error"`
}

// FundingV9WalletsEvent is one realm stream frame: exactly one of Wallet,
// WalletError, Position or CaughtUp is set. Persist Position only after the
// preceding wallet projections are durable. CaughtUp is not an absence proof.
type FundingV9WalletsEvent struct {
	// Transport is connected or heartbeat; neither certifies accounting freshness.
	Transport   string
	Wallet      *FundingV9WalletSnapshot
	WalletError *FundingV9WalletError
	Position    uint64
	// CaughtUp follows a complete bootstrap/journal drain. It is not an
	// acknowledgment or evidence that an absent operation never existed.
	CaughtUp *FundingV9WalletPosition
}

type FundingV9WalletPosition struct {
	Sequence uint64 `json:"sequence"`
}

// StreamFundingV9Wallet follows one wallet: a complete snapshot on connect
// and after every change to it. Each snapshot replaces the last. Returns
// *FundingV9WalletStreamDisconnectedError when the connection ends.
//
// An empty boundaryID opens the owner's wallet before Cash setup (the
// pre-Cash snapshot) and follows it into the Cash wallet when Cash is set up.
// ownerAddress is the owner the product recorded for the user, never a
// wallet picked by position: with two embedded wallets (main and ATLAS) a
// positional pick opens the wrong wallet or none.
func (a *Arca) StreamFundingV9Wallet(ctx context.Context, ownerAddress, arcaPath, boundaryID, lastEventID string, accept func(FundingV9WalletSnapshot) error) error {
	if accept == nil {
		return fmt.Errorf("arca: wallet snapshot callback required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return err
	}
	q := url.Values{"realmId": {realm}, "ownerAddress": {ownerAddress}, "arcaPath": {arcaPath}}
	if boundaryID != "" {
		q.Set("boundaryId", boundaryID)
	}
	return a.readFundingWalletSSE(ctx, "/custody/v9/funding/wallet-stream", q, lastEventID, func(event string, data []byte) error {
		if event != "snapshot" {
			return nil
		}
		var s FundingV9WalletSnapshot
		if err := json.Unmarshal(data, &s); err != nil {
			return fmt.Errorf("arca: wallet snapshot frame: %w", err)
		}
		if s.Schema != FundingV9WalletSnapshotSchema {
			return fmt.Errorf("arca: wallet snapshot schema %d unsupported", s.Schema)
		}
		return accept(s)
	})
}

// StreamFundingV9Wallets is a product backend's realm-wide feed: the complete
// snapshot of every wallet that changed after `after`, then a position. A
// callback error stops delivery without advancing past the frame. Returns
// *FundingV9WalletStreamDisconnectedError carrying the last position.
func (a *Arca) StreamFundingV9Wallets(ctx context.Context, after uint64, accept func(FundingV9WalletsEvent) error) error {
	return a.streamFundingV9Wallets(ctx, after, FundingV9WalletsStreamOptions{}, accept)
}

// StreamFundingV9WalletsWithTransport also delivers connection/heartbeat
// notifications for durable consumers that maintain a liveness watchdog.
// These notifications do not advance the journal checkpoint.
func (a *Arca) StreamFundingV9WalletsWithTransport(ctx context.Context, after uint64, accept func(FundingV9WalletsEvent) error) error {
	return a.streamFundingV9Wallets(ctx, after, FundingV9WalletsStreamOptions{Transport: true}, accept)
}

// FundingV9WalletsStreamOptions tunes the realm stream.
type FundingV9WalletsStreamOptions struct {
	// Transport delivers connection/heartbeat notifications (they never
	// advance the checkpoint).
	Transport bool
	// Bootstrap asks for every wallet again on a resume. A resume on a realm
	// whose source changes are journaled (Arca-owned execution) otherwise
	// sends only what changed after the position plus pre-Cash wallets, so
	// unchanged wallets keep their freshness; set it on the reconnect after
	// a FundingV9WalletError, or when the consumer wants a full refresh. A
	// first connect and a legacy realm always receive every wallet.
	Bootstrap bool
}

// StreamFundingV9WalletsWithOptions is StreamFundingV9Wallets with options.
func (a *Arca) StreamFundingV9WalletsWithOptions(ctx context.Context, after uint64, opts FundingV9WalletsStreamOptions, accept func(FundingV9WalletsEvent) error) error {
	return a.streamFundingV9Wallets(ctx, after, opts, accept)
}

func (a *Arca) streamFundingV9Wallets(ctx context.Context, after uint64, opts FundingV9WalletsStreamOptions, accept func(FundingV9WalletsEvent) error) error {
	if accept == nil {
		return fmt.Errorf("arca: wallet stream callback required")
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return err
	}
	last := ""
	if after > 0 {
		last = fmt.Sprint(after)
	}
	transport := opts.Transport
	query := url.Values{"realmId": {realm}}
	if opts.Bootstrap {
		query.Set("bootstrap", "1")
	}
	return a.readFundingWalletSSE(ctx, "/custody/v9/funding/wallet-snapshots/stream", query, last, func(event string, data []byte) error {
		var ev FundingV9WalletsEvent
		switch event {
		case ":connected", ":heartbeat":
			if !transport {
				return nil
			}
			ev.Transport = strings.TrimPrefix(event, ":")
		case "wallet":
			ev.Wallet = new(FundingV9WalletSnapshot)
			if err := json.Unmarshal(data, ev.Wallet); err != nil {
				return fmt.Errorf("arca: wallet frame: %w", err)
			}
			if ev.Wallet.Schema != FundingV9WalletSnapshotSchema {
				return fmt.Errorf("arca: wallet snapshot schema %d unsupported", ev.Wallet.Schema)
			}
		case "wallet_error":
			ev.WalletError = new(FundingV9WalletError)
			if err := json.Unmarshal(data, ev.WalletError); err != nil {
				return fmt.Errorf("arca: wallet error frame: %w", err)
			}
		case "caught_up":
			ev.CaughtUp = new(FundingV9WalletPosition)
			if err := json.Unmarshal(data, ev.CaughtUp); err != nil {
				return fmt.Errorf("arca: caught_up frame: %w", err)
			}
		case "position":
			var p struct {
				Sequence uint64 `json:"sequence"`
			}
			if err := json.Unmarshal(data, &p); err != nil || p.Sequence == 0 {
				return fmt.Errorf("arca: position frame %q", data)
			}
			ev.Position = p.Sequence
		default:
			return nil
		}
		if err := accept(ev); err != nil {
			return err
		}
		if ev.WalletError != nil {
			return fmt.Errorf("arca: wallet %s not composable: %s", ev.WalletError.BoundaryID, ev.WalletError.Error)
		}
		return nil
	})
}

// readFundingWalletSSE delivers each named frame to accept; the returned
// disconnect error carries the last frame id seen after accept succeeded.
func (a *Arca) readFundingWalletSSE(ctx context.Context, path string, q url.Values, lastEventID string, accept func(event string, data []byte) error) error {
	endpoint, err := a.client.buildURL(path, q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+a.client.getCredential())
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	if a.client.headerHook != nil {
		for k, v := range a.client.headerHook() {
			req.Header.Set(k, v)
		}
	}
	client := *a.client.http
	client.Timeout = 0
	response, err := client.Do(req)
	if err != nil {
		return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return a.client.unwrap(response, nil)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		return fmt.Errorf("arca: wallet stream unavailable (content-type %q)", response.Header.Get("Content-Type"))
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	var event, id string
	var data []string
	frameBytes := 0
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if len(data) > 0 {
				payload := []byte(strings.Join(data, "\n"))
				// Realm frames acknowledge their own sequence only. A mismatched
				// SSE id would otherwise skip uncommitted money on reconnection.
				if strings.HasSuffix(path, "/wallet-snapshots/stream") && event == "position" {
					var position struct {
						Sequence *uint64 `json:"sequence"`
					}
					if err := json.Unmarshal(payload, &position); err != nil || position.Sequence == nil || id != fmt.Sprint(*position.Sequence) {
						return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: fmt.Errorf("arca: wallet frame position mismatch")}
					}
				}
				if err := accept(event, payload); err != nil {
					return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: err}
				}
				if id != "" && (!strings.HasSuffix(path, "/wallet-snapshots/stream") || event == "position") {
					lastEventID = id
				}
			}
			event, id, data = "", "", nil
			frameBytes = 0
		case strings.HasPrefix(line, ":"):
			comment := strings.TrimSpace(strings.TrimPrefix(line, ":"))
			if comment == "connected" || comment == "heartbeat" {
				if err := accept(":"+comment, nil); err != nil {
					return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: err}
				}
			}
		case strings.HasPrefix(line, "id:"):
			id = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			frameBytes += len(line)
			if frameBytes > 8<<20 {
				return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: fmt.Errorf("arca: wallet frame exceeds 8 MiB")}
			}
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	cause := scanner.Err()
	if cause == nil {
		cause = io.ErrUnexpectedEOF
	}
	return &FundingV9WalletStreamDisconnectedError{LastEventID: lastEventID, Cause: cause}
}

// FundingV9AccountFacts are durable fee and lifecycle facts, not balance adjustments.
type FundingV9AccountFacts struct {
	FundingV9DeferredActivationFee
	FactsSequence      uint64                                `json:"factsSequence"`
	SetupRetryable     bool                                  `json:"setupRetryable"`
	Activation         string                                `json:"activation"`
	ActivationEvidence *FundingV9ActivationEvidence          `json:"activationEvidence,omitempty"`
	FundingState       string                                `json:"fundingState"`
	Capabilities       map[string]FundingV9AccountCapability `json:"capabilities"`
}
type FundingV9AccountCapability struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason,omitempty"`
}
type FundingV9DeferredActivationFee struct {
	DeferredActivationFeeRaw     string `json:"deferredActivationFeeRaw,omitempty"`
	DeferredActivationFeeState   string `json:"deferredActivationFeeState,omitempty"`
	DeferredActivationFeeTrigger string `json:"deferredActivationFeeTrigger,omitempty"`
}
type FundingV9ActivationEvidence struct {
	Source       string `json:"source"`
	OperationID  string `json:"operationId,omitempty"`
	NativeTxHash string `json:"nativeTxHash,omitempty"`
	ObservedAt   int64  `json:"observedAt,omitempty"`
}

// FundingV9FeePayment classifies an actual charge within the total source debit.
type FundingV9FeePayment struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	PayerArcaID  string   `json:"payerArcaId"`
	AccountIDs   []string `json:"accountIds"`
	OperationID  string   `json:"operationId"`
	AmountRaw    string   `json:"amountRaw"`
	NativeTxHash string   `json:"nativeTxHash"`
}

// GetFundingV9CatalogAccount retrieves labels, lifecycle and fee evidence without a chain read.
func (a *Arca) GetFundingV9CatalogAccount(ctx context.Context, arcaID string) (FundingV9CatalogAccount, error) {
	var out FundingV9CatalogAccount
	realm, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, "/custody/v9/funding/accounts/"+url.PathEscape(arcaID)+"/catalog", url.Values{"realmId": {realm}}, &out)
	return out, err
}

// FundingV9WalletAccounting is the authoritative whole-wallet monetary envelope.
// Nil amounts remain unknown. Replace the envelope as one unit.
type FundingV9WalletAccounting struct {
	Revision           uint64  `json:"revision"`
	SourceMicro        *string `json:"sourceMicro"`
	CashMicro          string  `json:"cashMicro"`
	AvailableCashMicro string  `json:"availableCashMicro"`
	TradingMicro       string  `json:"tradingMicro"`
	MovingMicro        string  `json:"movingMicro"`
	TotalMicro         *string `json:"totalMicro"`
	Complete           bool    `json:"complete"`
	Current            bool    `json:"current"`
	CashBlock          uint64  `json:"cashBlock"`
	CashBlockHash      string  `json:"cashBlockHash"`
}

type FundingV9WalletCashAccount struct {
	ArcaID            string                 `json:"arcaId"`
	DefaultArcaID     string                 `json:"defaultArcaId"`
	ArcaPath          string                 `json:"arcaPath"`
	LocalID           string                 `json:"localId"`
	AccountStatus     string                 `json:"accountStatus"`
	PermissionVersion uint64                 `json:"permissionVersion"`
	RecoveryReadyAt   uint64                 `json:"recoveryReadyAt"`
	RecoveryCommitted bool                   `json:"recoveryCommitted"`
	DefaultMicro      string                 `json:"defaultMicro"`
	DefaultAvailMicro string                 `json:"defaultAvailableMicro"`
	UnallocatedMicro  string                 `json:"unallocatedMicro"`
	DepositAddresses  []CashV9DepositAddress `json:"depositAddresses"`
	Activity          []CashV9Operation      `json:"activity"`
}
