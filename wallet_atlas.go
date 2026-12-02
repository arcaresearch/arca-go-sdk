package arca

// The wallet snapshot's Zero side (documents/contracts/atlas-user-owned-accounts.md,
// "The wallet snapshot" and "Times and staleness"): the owner's ATLAS wallet,
// whose Main account is a second Cash in USDT, and its ATLAS trading
// accounts. ATLAS is not available yet; a snapshot carries these members only
// for an owner with an ATLAS wallet, and every one of them is optional. A
// snapshot without them decodes exactly as before.
//
// Cash balances retain their currencies. Use the optional server-composed
// usdTotals for a combined USD display; available money remains per side.
//
// Staleness: a Zero-side figure is only as fresh as Arca's last read of the
// venue, and no new snapshot is pushed when a reading merely ages. A figure is
// current only while its Current is true and the client's own clock is before
// StaleAt. Past StaleAt, keep showing the amount, marked as of AsOf; it is an
// old balance, never zero and never hidden.

// Sides of a FundingV9WalletCashBalance.
const (
	FundingV9CashSideHyperEVM = "hyperevm"
	FundingV9CashSideZero     = "zero"
)

// FundingV9WalletCashBalance is one of the owner's Cash balances with its
// currency. The hyperevm entry (USDC) repeats cash.balances and carries no
// times: its freshness is the cash block's. The zero entry (USDT) is the
// Zero-side Cash.
type FundingV9WalletCashBalance struct {
	Side     string `json:"side"`
	Currency string `json:"currency"`
	Venue    string `json:"venue,omitempty"`
	Address  string `json:"address,omitempty"`
	// Ledger identity of Zero-side Cash, absent until created.
	ArcaID   string `json:"arcaId,omitempty"`
	ArcaPath string `json:"arcaPath,omitempty"`
	// State is the ATLAS wallet's state, on the zero side only.
	State          string `json:"state,omitempty"`
	AmountMicro    string `json:"amountMicro"`
	AvailableMicro string `json:"availableMicro"`
	// On the zero side: AsOf is the time the venue gave for the figure
	// (empty when it gave none), ReadAt when Arca read the venue, and
	// StaleAt the instant after which the figure must not be shown as
	// current. Current is whether it was current when the snapshot was
	// composed; past StaleAt it is stale whatever Current says.
	AsOf    string `json:"asOf,omitempty"`
	ReadAt  string `json:"readAt,omitempty"`
	StaleAt string `json:"staleAt,omitempty"`
	Current bool   `json:"current"`
}

// FundingV9WalletAtlas is the snapshot's Zero side. ReadAt is when Arca read
// the venue for everything in the block; StaleAt is when its first figure
// stops being current.
type FundingV9WalletAtlas struct {
	Venue    string                        `json:"venue"`
	Currency string                        `json:"currency"`
	Wallet   FundingV9WalletAtlasWallet    `json:"wallet"`
	Accounts []FundingV9WalletAtlasAccount `json:"accounts"`
	Slots    FundingV9WalletAtlasSlots     `json:"slots"`
	Totals   FundingV9WalletAtlasTotals    `json:"totals"`
	ReadAt   string                        `json:"readAt"`
	StaleAt  string                        `json:"staleAt"`
}

// FundingV9WalletAtlasWallet is the owner's ATLAS wallet.
type FundingV9WalletAtlasWallet struct {
	Address      string                      `json:"address"`
	State        string                      `json:"state"`
	TermsCurrent bool                        `json:"termsCurrent"`
	CashKeys     string                      `json:"cashKeys"`
	BlockedBy    []FundingV9WalletAtlasBlock `json:"blockedBy"`
}

// FundingV9WalletAtlasBlock names something that stops money leaving the
// wallet.
type FundingV9WalletAtlasBlock struct {
	Reason   string `json:"reason"`
	ObjectID string `json:"objectId,omitempty"`
}

// FundingV9WalletAtlasAccount is one ATLAS trading account, set-aside ones
// included (State "set_aside"). AccountAddress is empty until the venue has
// the account; AgentAddress is Arca's trading key for it, empty until one has
// been issued. Balances is nil when the account has no figure.
type FundingV9WalletAtlasAccount struct {
	ArcaID         string                        `json:"arcaId"`
	ArcaPath       string                        `json:"arcaPath"`
	Labels         map[string]string             `json:"labels"`
	AccountAddress string                        `json:"accountAddress"`
	AgentAddress   string                        `json:"agentAddress"`
	State          string                        `json:"state"`
	Trading        string                        `json:"trading"`
	Delegation     string                        `json:"delegation"`
	Balances       *FundingV9WalletAtlasBalances `json:"balances"`
	// AsOf is the time of the oldest mark Balances.EquityMicro was valued
	// at or, with no position valued, the time the venue gave for its
	// reading. Current is false when a position could not be valued.
	AsOf       string `json:"asOf,omitempty"`
	Current    bool   `json:"current"`
	SetAsideAt string `json:"setAsideAt"`
	ReusedAt   string `json:"reusedAt"`
}

// FundingV9WalletAtlasBalances are micro-USDT integer strings. TotalMicro
// is Arca's ledger balance of the account. EquityMicro is that balance plus
// the open profit and loss of the account's positions at the marks Arca has
// stored, and the balance itself with no position open. AvailableMicro is
// what the venue would let leave, never above TotalMicro.
type FundingV9WalletAtlasBalances struct {
	TotalMicro     string `json:"totalMicro"`
	AvailableMicro string `json:"availableMicro"`
	EquityMicro    string `json:"equityMicro"`
}

// FundingV9WalletAtlasSlots counts the wallet's trading accounts against the
// venue's allowance of sub-accounts.
type FundingV9WalletAtlasSlots struct {
	Limit    int `json:"limit"`
	InUse    int `json:"inUse"`
	SetAside int `json:"setAside"`
}

// FundingV9WalletAtlasTotals: TotalMicro = CashMicro + TradingMicro, in
// micro-USDT, set-aside accounts not counted. Never added to the snapshot's
// USDC Totals.
type FundingV9WalletAtlasTotals struct {
	CashMicro    string `json:"cashMicro"`
	TradingMicro string `json:"tradingMicro"`
	TotalMicro   string `json:"totalMicro"`
	Complete     bool   `json:"complete"`
	Current      bool   `json:"current"`
}

// FundingV9WalletUSDTotals: The server-composed wallet total in micro-USD, counting USDC and USDT at par. Availability remains per side; respect complete, current and staleAt.
type FundingV9WalletUSDTotals struct {
	Currency string `json:"currency"`
	// SourceMicro is the coherent source-wallet contribution. When present,
	// TotalMicro includes source + cash + moving + trading; it is not Cash.
	// Absent on older custody-scope totals, which exclude the source wallet.
	SourceMicro  string `json:"sourceMicro,omitempty"`
	CashMicro    string `json:"cashMicro"`
	MovingMicro  string `json:"movingMicro"`
	TradingMicro string `json:"tradingMicro"`
	TotalMicro   string `json:"totalMicro"`
	Complete     bool   `json:"complete"`
	Current      bool   `json:"current"`
	StaleAt      string `json:"staleAt"`
}
