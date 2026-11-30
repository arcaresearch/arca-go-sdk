package arca

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// AtlasWallet is a user's ATLAS wallet on GLL mainnet, as
// GET /atlas/wallets/{address} answers it (accounts contract, "AtlasWallet").
// Reading it makes Arca read the venue; the wallet snapshot serves what that
// read stored.
type AtlasWallet struct {
	RealmID          string `json:"realmId"`
	Address          string `json:"address"`
	ProviderObjectID string `json:"providerObjectId"`
	Venue            string `json:"venue"`
	VenueOrigin      string `json:"venueOrigin"`
	// Network and ChainID are empty when the venue did not answer for them.
	Network string `json:"network"`
	ChainID string `json:"chainId"`
	// State is not_funded, funded_not_opened, pending, active, exit_only or
	// unavailable (never a statement that the wallet is absent).
	State    string           `json:"state"`
	Terms    AtlasWalletTerms `json:"terms"`
	KeyTerms AtlasKeyTerms    `json:"keyTerms"`
	Cash     AtlasWalletCash  `json:"cash"`
	// CashKeys is owner_only, foreign_key or unavailable.
	CashKeys string `json:"cashKeys"`
	// Accounts holds one AtlasAccountAccess (accounts contract) per trading
	// account, set-aside ones included, as served.
	Accounts []json.RawMessage `json:"accounts"`
	Slots    AtlasWalletSlots  `json:"slots"`
	// BlockedBy lists what stops money leaving the wallet. Ignore a reason
	// you do not know.
	BlockedBy []FundingV9WalletAtlasBlock `json:"blockedBy"`
	// BuilderStamp is owed, stamped or other_builder; empty with no builder
	// or before the wallet is open.
	BuilderStamp string `json:"builderStamp,omitempty"`
	ReadAt       string `json:"readAt"`
	StaleAt      string `json:"staleAt"`
}

// AtlasWalletTerms compares the terms the wallet accepted with those in force.
type AtlasWalletTerms struct {
	Accepted *AtlasTerms `json:"accepted"`
	InForce  *AtlasTerms `json:"inForce"`
	Current  bool        `json:"current"`
}

// AtlasTerms names one version of the venue's terms.
type AtlasTerms struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	ContentHash string `json:"contentHash"`
	DocumentURL string `json:"documentUrl,omitempty"`
}

// AtlasKeyTerms is the realm's Builder ID and the trading key's scope and fee caps.
type AtlasKeyTerms struct {
	BuilderID        string `json:"builderId"`
	TradingKeyScope  string `json:"tradingKeyScope"`
	TradingKeyFeeCap struct {
		PerpBps string `json:"perpBps"`
		SpotBps string `json:"spotBps"`
	} `json:"tradingKeyFeeCap"`
}

// AtlasWalletCash is the Zero-side Cash (the wallet's Main account), in
// micro-USDT integer strings. ObjectID and Path are empty until the Cash
// object exists.
type AtlasWalletCash struct {
	ObjectID       string `json:"objectId,omitempty"`
	Path           string `json:"path,omitempty"`
	Address        string `json:"address"`
	Currency       string `json:"currency"`
	TotalMicro     string `json:"totalMicro"`
	AvailableMicro string `json:"availableMicro"`
	AsOf           string `json:"asOf"`
	Current        bool   `json:"current"`
}

// AtlasWalletSlots counts trading accounts against the venue's allowance.
type AtlasWalletSlots struct {
	Limit       int `json:"limit"`
	InUse       int `json:"inUse"`
	SetAside    int `json:"setAside"`
	UsedAtVenue int `json:"usedAtVenue"`
}

// PreparedAtlasWalletAction is an owner action Arca prepared for the
// wallet's own signature. Request echoes every signed field and TypedData is
// the EIP-712 document to sign, both as served: show the request's
// statements, check them, and only then have the owner's wallet sign
// TypedData. The SDK never signs.
type PreparedAtlasWalletAction struct {
	Request   json.RawMessage `json:"request"`
	TypedData json.RawMessage `json:"typedData"`
	Notice    string          `json:"notice"`
}

// AtlasTransfer is one transfer between two accounts of a wallet. From and
// To are "cash", a trading account's object id, or "outside". Status is
// submitted, complete, refused or unknown; only the venue's history makes it
// complete.
type AtlasTransfer struct {
	TransferID  string `json:"transferId"`
	From        string `json:"from"`
	FromAddress string `json:"fromAddress"`
	To          string `json:"to"`
	ToAddress   string `json:"toAddress"`
	Currency    string `json:"currency"`
	Amount      string `json:"amount"`
	Status      string `json:"status"`
	SubmittedAt string `json:"submittedAt"`
	CompletedAt string `json:"completedAt,omitempty"`
	VenueCode   int    `json:"venueCode,omitempty"`
	OperationID string `json:"operationId,omitempty"`
}

// AtlasWalletResult answers a wallet-scope submit: the wallet read again.
type AtlasWalletResult struct {
	Wallet   *AtlasWallet   `json:"wallet"`
	Transfer *AtlasTransfer `json:"transfer,omitempty"`
}

// AtlasMovement is one movement of the wallet: a transfer, with how Arca
// learned of it (Origin relayed or observed).
type AtlasMovement struct {
	AtlasTransfer
	Kind       string `json:"kind"`
	Origin     string `json:"origin"`
	ObservedAt string `json:"observedAt,omitempty"`
}

// AtlasMovementQuery picks one page of the wallet's movements. Account is
// "", "cash" or a trading account's object id; Cursor the previous page's
// NextCursor (valid only with the same Account, FromMs and ToMs); Limit 1 to
// 500 (0 for the server's 200); FromMs and ToMs Unix milliseconds,
// inclusive (0 for none).
type AtlasMovementQuery struct {
	Account string
	Cursor  string
	Limit   int
	FromMs  int64
	ToMs    int64
}

// AtlasMovements is one page of the wallet's movements, newest first. A
// reader that needs every movement of a period reads pages until Complete,
// and treats any other answer as partial (ReadAllAtlasMovements does this).
type AtlasMovements struct {
	WalletAddress string          `json:"walletAddress"`
	Movements     []AtlasMovement `json:"movements"`
	HistoryReadAt string          `json:"historyReadAt,omitempty"`
	Current       bool            `json:"current"`
	More          bool            `json:"more"`
	Account       string          `json:"account,omitempty"`
	NextCursor    string          `json:"nextCursor,omitempty"`
	Complete      bool            `json:"complete"`
}

// AtlasDepositRouteRequest asks for a first deposit from another chain:
// Amount is USDT in the source chain's precision.
type AtlasDepositRouteRequest struct {
	SourceChain  string `json:"sourceChain"`
	SourceWallet string `json:"sourceWallet"`
	Amount       string `json:"amount"`
}

// AtlasDepositRoute is a prepared first deposit. EnableTrading is present
// when this deposit opens the wallet: the owner checks and signs it, and
// submit takes the signature.
type AtlasDepositRoute struct {
	QuoteID        string `json:"quoteId"`
	Route          string `json:"route"`
	SourceChain    string `json:"sourceChain"`
	ChainID        string `json:"chainId"`
	SourceToken    string `json:"sourceToken"`
	SourceWallet   string `json:"sourceWallet"`
	Wallet         string `json:"wallet"`
	Amount         string `json:"amount"`
	ReceiveAmount  string `json:"receiveAmount"`
	ReceiveMinimum string `json:"receiveMinimum"`
	FeeUSD         string `json:"feeUsd"`
	NetworkFee     *struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
	} `json:"networkFee,omitempty"`
	EnableTrading *PreparedAtlasWalletAction `json:"enableTrading,omitempty"`
}

// AtlasDepositRouteSubmit submits a prepared route. Request and Signature
// are set exactly when the route carried EnableTrading.
type AtlasDepositRouteSubmit struct {
	QuoteID   string          `json:"quoteId"`
	Request   json.RawMessage `json:"request,omitempty"`
	Signature string          `json:"signature,omitempty"`
}

// AtlasDepositTransaction is one transaction the outside wallet sends, in
// order. Value is in the chain's smallest native unit.
type AtlasDepositTransaction struct {
	Kind      string `json:"kind"`
	ChainID   string `json:"chainId"`
	From      string `json:"from"`
	To        string `json:"to"`
	Value     string `json:"value"`
	Data      string `json:"data"`
	Spender   string `json:"spender,omitempty"`
	Allowance string `json:"allowance,omitempty"`
}

// AtlasDepositSteps is what the outside wallet sends, in order, all on ChainID.
type AtlasDepositSteps struct {
	QuoteID      string                    `json:"quoteId"`
	ChainID      string                    `json:"chainId"`
	SourceWallet string                    `json:"sourceWallet"`
	Transactions []AtlasDepositTransaction `json:"transactions"`
}

var atlasWalletAddressRe = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

func atlasWalletPath(address, suffix string) (string, error) {
	if !atlasWalletAddressRe.MatchString(address) {
		return "", errors.New("arca: an ATLAS wallet address is a 0x-prefixed 20-byte hex address")
	}
	return "/atlas/wallets/" + strings.ToLower(address) + suffix, nil
}

func (q AtlasMovementQuery) params() (url.Values, error) {
	v := url.Values{}
	if q.Account != "" {
		v.Set("account", q.Account)
	}
	if q.Cursor != "" {
		v.Set("cursor", q.Cursor)
	}
	if q.Limit != 0 {
		if q.Limit < 1 || q.Limit > 500 {
			return nil, errors.New("arca: limit must be a whole number from 1 to 500")
		}
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	if q.FromMs < 0 || q.ToMs < 0 {
		return nil, errors.New("arca: from and to are Unix milliseconds")
	}
	if q.ToMs != 0 && q.FromMs > q.ToMs {
		return nil, errors.New("arca: from is after to")
	}
	if q.FromMs != 0 {
		v.Set("from", strconv.FormatInt(q.FromMs, 10))
	}
	if q.ToMs != 0 {
		v.Set("to", strconv.FormatInt(q.ToMs, 10))
	}
	return v, nil
}

func (a *Arca) atlasWalletCall(ctx context.Context, address, suffix string) (string, url.Values, error) {
	path, err := atlasWalletPath(address, suffix)
	if err != nil {
		return "", nil, err
	}
	realm, err := a.realmID(ctx)
	if err != nil {
		return "", nil, err
	}
	return path, url.Values{"realmId": {realm}}, nil
}

// GetAtlasWallet reads the user's ATLAS wallet on GLL mainnet: its state,
// terms, Cash and trading accounts. State unavailable means the venue did not
// answer, never that the wallet is absent.
func (a *Arca) GetAtlasWallet(ctx context.Context, address string) (AtlasWallet, error) {
	var out AtlasWallet
	path, params, err := a.atlasWalletCall(ctx, address, "")
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, path, params, &out)
	return out, err
}

// PrepareAtlasWalletAction prepares the wallet-scope owner action
// (enableTrading). Show the request's statements and Notice, then have the
// owner's ATLAS wallet sign TypedData and relay it with
// SubmitAtlasWalletAction. A transfer between the wallet's accounts is a move
// (QuoteFundingV9Move).
func (a *Arca) PrepareAtlasWalletAction(ctx context.Context, address, action string) (PreparedAtlasWalletAction, error) {
	var out PreparedAtlasWalletAction
	if action != "enableTrading" {
		return out, errors.New("arca: the wallet-scope action is enableTrading")
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/prepare")
	if err != nil {
		return out, err
	}
	if err = a.client.postQuery(ctx, path, params, map[string]string{"action": action}, &out); err != nil {
		return out, err
	}
	var echo struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(out.Request, &echo) != nil || echo.Action != action {
		return PreparedAtlasWalletAction{}, errors.New("arca: the prepared ATLAS action differs from the one requested")
	}
	return out, nil
}

// SubmitAtlasWalletAction relays the owner's signature of a prepared wallet
// action, once. Recover an unknown answer by reading the wallet, never by
// preparing again automatically.
func (a *Arca) SubmitAtlasWalletAction(ctx context.Context, address string, request json.RawMessage, signature string) (AtlasWalletResult, error) {
	var out AtlasWalletResult
	if signature == "" || len(request) == 0 {
		return out, errors.New("arca: the prepared request and the owner signature are required")
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/submit")
	if err != nil {
		return out, err
	}
	body := struct {
		Request   json.RawMessage `json:"request"`
		Signature string          `json:"signature"`
	}{request, signature}
	err = a.client.postQuery(ctx, path, params, body, &out)
	return out, err
}

// GetAtlasTransfer reads one transfer of the wallet from the venue again.
func (a *Arca) GetAtlasTransfer(ctx context.Context, address, transferID string) (AtlasTransfer, error) {
	var out AtlasTransfer
	if transferID == "" {
		return out, errors.New("arca: transfer ID required")
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/transfers/"+url.PathEscape(transferID))
	if err != nil {
		return out, err
	}
	err = a.client.get(ctx, path, params, &out)
	return out, err
}

// ListAtlasMovements reads one page of the wallet's movements, newest first,
// after Arca reads the venue's transfer history. An answer that is not
// Complete is partial: pass its NextCursor (with the same Account, FromMs
// and ToMs) for the next page, or use ReadAllAtlasMovements.
func (a *Arca) ListAtlasMovements(ctx context.Context, address string, q AtlasMovementQuery) (AtlasMovements, error) {
	var out AtlasMovements
	query, err := q.params()
	if err != nil {
		return out, err
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/movements")
	if err != nil {
		return out, err
	}
	for k, v := range query {
		params[k] = v
	}
	err = a.client.get(ctx, path, params, &out)
	return out, err
}

// ReadAllAtlasMovements reads every page of the query's window. complete is
// true only when the last page was; a period's statement treats false as
// partial. It stops after maxPages (100 when maxPages is not positive).
func (a *Arca) ReadAllAtlasMovements(ctx context.Context, address string, q AtlasMovementQuery, maxPages int) (movements []AtlasMovement, complete bool, err error) {
	if maxPages <= 0 {
		maxPages = 100
	}
	q.Cursor = ""
	for i := 0; i < maxPages; i++ {
		page, err := a.ListAtlasMovements(ctx, address, q)
		if err != nil {
			return movements, false, err
		}
		movements = append(movements, page.Movements...)
		if page.NextCursor == "" {
			return movements, page.Complete, nil
		}
		q.Cursor = page.NextCursor
	}
	return movements, false, nil
}

// PrepareAtlasDepositRoute quotes a first deposit from another chain through
// LayerZero's transfer service. When the deposit opens the wallet the route
// carries EnableTrading, which the owner checks and signs. Arca signs and
// sends nothing.
func (a *Arca) PrepareAtlasDepositRoute(ctx context.Context, address string, r AtlasDepositRouteRequest) (AtlasDepositRoute, error) {
	var out AtlasDepositRoute
	if r.SourceChain == "" || r.SourceWallet == "" || r.Amount == "" {
		return out, errors.New("arca: sourceChain, sourceWallet and amount are required")
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/deposit-route/prepare")
	if err != nil {
		return out, err
	}
	err = a.client.postQuery(ctx, path, params, r, &out)
	return out, err
}

// SubmitAtlasDepositRoute answers the transactions the outside wallet sends,
// in order, all on ChainID. Submitting the same body again answers the same
// transactions. Never send them a second time because the money has not
// shown yet.
func (a *Arca) SubmitAtlasDepositRoute(ctx context.Context, address string, s AtlasDepositRouteSubmit) (AtlasDepositSteps, error) {
	var out AtlasDepositSteps
	if s.QuoteID == "" {
		return out, errors.New("arca: quoteId is required")
	}
	if (len(s.Request) == 0) != (s.Signature == "") {
		return out, errors.New("arca: request and signature go together")
	}
	path, params, err := a.atlasWalletCall(ctx, address, "/deposit-route/submit")
	if err != nil {
		return out, err
	}
	if err = a.client.postQuery(ctx, path, params, s, &out); err != nil {
		return out, err
	}
	if out.QuoteID != s.QuoteID {
		return AtlasDepositSteps{}, errors.New("arca: the deposit steps answer another quote")
	}
	return out, nil
}
