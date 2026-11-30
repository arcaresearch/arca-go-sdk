package arca

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// generateOcoGroupID mints a fresh opaque id that links the legs of a TP/SL
// bracket as one-cancels-the-other. The id is advisory and only needs to be
// unique within a single account's live order set, so a random hex token is
// sufficient; on the (practically impossible) entropy failure it falls back to
// a timestamp so the bracket still links its own two legs.
func generateOcoGroupID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("oco_%d", time.Now().UnixNano())
	}
	return "oco_" + hex.EncodeToString(b[:])
}

// EnsurePerpsExchange creates (or returns) a perpetuals exchange Arca object.
// The default settlement wait is 60s (exchange creation is slower than transfers).
//
// Venue decides routing: "hl-sim" (default) provisions a simulated
// Hyperliquid account; "hl" provisions a live one.
func (a *Arca) EnsurePerpsExchange(ctx context.Context, opts CreatePerpsExchangeOptions) *OperationHandle[EnsureArcaObjectResponse] {
	venue := opts.Venue
	if venue == "" {
		venue = "hl-sim"
	}
	meta, _ := json.Marshal(map[string]string{"venue": venue})
	return op(a, ctx, func() (EnsureArcaObjectResponse, error) {
		var resp EnsureArcaObjectResponse
		err := a.client.post(ctx, "/objects", map[string]any{
			"realmId":       a.currentRealmID(),
			"path":          opts.Ref,
			"type":          "exchange",
			"metadata":      string(meta),
			"operationPath": nilIfEmpty(opts.OperationPath),
		}, &resp)
		return resp, err
	}, EnsureArcaObjectResponse.op, (*EnsureArcaObjectResponse).setOp, nil, 60*time.Second)
}

// GetExchangeState returns equity, margin, positions, and orders for an
// exchange object.
func (a *Arca) GetExchangeState(ctx context.Context, objectID string) (ExchangeState, error) {
	var out ExchangeState
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/state", nil, &out)
	return WithoutCrossOnlyMarginsForAtlas(out), err
}

// GetActiveAssetData returns max trade sizes, available margin, mark price, and
// fee rate for a coin on an exchange object. applicationFeeTenthsBps is the
// application's fee in tenths of a basis point.
func (a *Arca) GetActiveAssetData(ctx context.Context, objectID, coin string, applicationFeeTenthsBps, leverage int) (ActiveAssetData, error) {
	var out ActiveAssetData
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	params := url.Values{"market": {coin}}
	if applicationFeeTenthsBps > 0 {
		params.Set("applicationFeeTenthsBps", strconv.Itoa(applicationFeeTenthsBps))
	}
	if leverage > 0 {
		params.Set("leverage", strconv.Itoa(leverage))
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/active-asset-data", params, &out)
	return out, err
}

// GetAssetFees returns effective taker/maker fee rates for every tradeable
// asset on an exchange account. applicationFeeTenthsBps is the application's fee
// in tenths of a basis point.
func (a *Arca) GetAssetFees(ctx context.Context, objectID string, applicationFeeTenthsBps int) ([]AssetFeeEntry, error) {
	if err := a.ensureReady(ctx); err != nil {
		return nil, err
	}
	params := url.Values{}
	if applicationFeeTenthsBps > 0 {
		params.Set("applicationFeeTenthsBps", strconv.Itoa(applicationFeeTenthsBps))
	}
	var out []AssetFeeEntry
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/asset-fees", params, &out)
	return out, err
}

// UpdateLeverage sets per-coin leverage on an exchange object.
func (a *Arca) UpdateLeverage(ctx context.Context, opts UpdateLeverageOptions) (UpdateLeverageResponse, error) {
	var out UpdateLeverageResponse
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	body := map[string]any{"market": opts.Market}
	if opts.Mode != LeverageVenueDefault {
		body["leverage"] = opts.Leverage
	}
	if opts.Mode != "" {
		body["mode"] = opts.Mode
	}
	commandID := opts.CommandID
	if commandID == "" && strings.HasPrefix(opts.Market, "gllt:") {
		commandID = "allocation-" + generateOcoGroupID()
	}
	if commandID != "" {
		body["commandId"] = commandID
	}
	err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/leverage", body, &out)
	return out, err
}

// GetTradingAllocation reads GLL intent/capability and mirror allocation.
// A missing projection is unavailable data, not zero buying power.
func (a *Arca) GetTradingAllocation(ctx context.Context, objectID, market string) (TradingAllocationRead, error) {
	var out TradingAllocationRead
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	params := url.Values{}
	if market != "" {
		params.Set("market", market)
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/allocation", params, &out)
	return out, err
}

// QuoteTradingAllocation estimates from one mirror observation. It reserves
// nothing and never submits or resizes an order. Re-admission occurs on place.
func (a *Arca) QuoteTradingAllocation(ctx context.Context, objectID string, request TradingAllocationQuoteRequest) (TradingAllocationQuote, error) {
	var out TradingAllocationQuote
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.post(ctx, "/objects/"+objectID+"/exchange/allocation/quote", request, &out)
	return out, err
}

// UpdateIsolatedMargin adds or removes collateral from an isolated-margin
// position. A positive Amount (decimal USD string) moves balance into the
// position, lowering its liquidation price; a negative Amount removes
// collateral, raising it. Removal is rejected if it would drop the position
// below its maintenance margin. Only valid on isolated positions.
func (a *Arca) UpdateIsolatedMargin(ctx context.Context, opts UpdateIsolatedMarginOptions) (UpdateIsolatedMarginResponse, error) {
	var out UpdateIsolatedMarginResponse
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/isolated-margin",
		map[string]any{"market": opts.Market, "amount": opts.Amount}, &out)
	return out, err
}

// SetMarginMode switches an asset between cross and isolated margin for an
// exchange object. Rejected on isolated-only (HIP-3) markets and while an open
// position exists for the asset — close the position first. Leverage is
// remembered per mode, so switching restores the leverage last set for that
// mode.
func (a *Arca) SetMarginMode(ctx context.Context, opts SetMarginModeOptions) (SetMarginModeResponse, error) {
	var out SetMarginModeResponse
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/margin-mode",
		map[string]any{"market": opts.Market, "marginMode": opts.MarginMode}, &out)
	return out, err
}

// ListLeverageSettings returns all per-coin leverage settings for an exchange
// object.
func (a *Arca) ListLeverageSettings(ctx context.Context, objectID string) ([]LeverageSetting, error) {
	if err := a.ensureReady(ctx); err != nil {
		return nil, err
	}
	var out []LeverageSetting
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/leverage", nil, &out)
	return out, err
}

// GetLeverage returns the leverage setting for a single coin on an exchange
// object.
func (a *Arca) GetLeverage(ctx context.Context, objectID, coin string) (LeverageSetting, error) {
	var out LeverageSetting
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/leverage", url.Values{"market": {coin}}, &out)
	return out, err
}

// Order handles subscribe to the event types they consume. A realm-root
// watch would also assemble a full-realm snapshot and put every realm event
// on the socket for the life of each handle.
var (
	orderExecutionEvents = []string{string(EventOperationUpdated), string(EventOrderUpdated)}
	orderFillEvents      = []string{string(EventFillPreviewed), string(EventFillRecorded)}
)

func (a *Arca) orderHandleDeps() orderHandleDeps {
	return orderHandleDeps{
		onExecutionGap: func(handler func()) func() {
			gap := a.ws.OnGap(func(int64) { handler() })
			auth := a.ws.OnAuthenticated(handler)
			return func() { gap(); auth() }
		},
		recoverExecutionReady: func(ctx context.Context) error {
			a.ws.subscribeEvents(orderExecutionEvents)
			defer a.ws.unsubscribeEvents(orderExecutionEvents)
			return a.ws.confirmEventTypes(ctx, orderExecutionEvents)
		},
		onExecutionEvent: func(handler func(RealmEvent)) func() {
			operation := a.ws.On(EventOperationUpdated, handler)
			order := a.ws.On(EventOrderUpdated, handler)
			a.ws.subscribeEvents(orderExecutionEvents)
			var once sync.Once
			return func() {
				once.Do(func() { operation(); order(); a.ws.unsubscribeEvents(orderExecutionEvents) })
			}
		},
		getOrder: func(ctx context.Context, objectID, orderID string) (SimOrderWithFills, error) {
			return a.GetOrder(ctx, objectID, orderID)
		},
		onFillEvent: func(handler func(RealmEvent)) func() {
			preview := a.ws.On(EventFillPreviewed, handler)
			recorded := a.ws.On(EventFillRecorded, handler)
			a.ws.subscribeEvents(orderFillEvents)
			var once sync.Once
			return func() {
				once.Do(func() { preview(); recorded(); a.ws.unsubscribeEvents(orderFillEvents) })
			}
		},
		cancelOrder: func(ctx context.Context, opts CancelOrderOptions) *OperationHandle[OrderOperationResponse] {
			return a.CancelOrder(ctx, opts)
		},
		modifyOrder: func(ctx context.Context, opts ModifyOrderOptions) *OperationHandle[OrderOperationResponse] {
			return a.ModifyOrder(ctx, opts)
		},
		listFills: func(ctx context.Context, objectID string) (FillListResponse, error) {
			return a.ListFills(ctx, objectID, nil)
		},
		exchangeStateChanged: a.refreshExchangeWatches,
	}
}

func (a *Arca) emitOptimisticFill(operation Operation, coin string, side OrderSide, path, price string) {
	if operation.Outcome == nil || *operation.Outcome == "" {
		return
	}
	var outcome struct {
		FilledSize   string `json:"filledSize"`
		OrderID      string `json:"orderId"`
		AvgFillPrice string `json:"avgFillPrice"`
		Cloid        string `json:"cloid"`
	}
	if json.Unmarshal([]byte(*operation.Outcome), &outcome) != nil {
		return
	}
	if outcome.FilledSize == "" {
		return
	}
	if f, err := strconv.ParseFloat(outcome.FilledSize, 64); err != nil || f <= 0 {
		return
	}
	fillPrice := outcome.AvgFillPrice
	if fillPrice == "" {
		fillPrice = price
	}
	if fillPrice == "" {
		fillPrice = "0"
	}
	a.ws.EmitLocal(RealmEvent{
		Type:       EventFillPreviewed,
		RealmID:    a.currentRealmID(),
		EntityPath: path,
		Fill: &SimFill{
			ID:            fmt.Sprintf("fil_opt_%d", msNow()),
			OrderID:       outcome.OrderID,
			Market:        coin,
			Side:          side,
			Price:         fillPrice,
			Size:          outcome.FilledSize,
			Fee:           "0",
			RealizedPnl:   nil,
			IsLiquidation: false,
			CreatedAt:     time.Now().UTC().Format(time.RFC3339),
			IsOptimistic:  true,
			Cloid:         outcome.Cloid,
		},
	})
}

// PlaceOrder places an order on an exchange object. The operation Path is the
// idempotency key. Returns an OrderHandle: Wait blocks until placement, then
// use Filled/OnFill/FillSummary/Cancel for the fill lifecycle.
func (a *Arca) PlaceOrder(ctx context.Context, opts PlaceOrderOptions) *OrderHandle {
	stream := a.newOrderStream(ctx, opts.ObjectID)
	deps := a.orderHandleDeps()
	deps.releaseExecution = stream.stop
	deps.onExecutionEvent = stream.subscribe
	liveFills := deps.onFillEvent
	deps.onFillEvent = func(handler func(RealmEvent)) func() {
		live := liveFills(handler)
		replay := stream.subscribe(handler)
		return func() { live(); replay() }
	}
	deps.awaitExecutionReady = stream.awaitReady

	call := func() (OrderOperationResponse, error) {
		var resp OrderOperationResponse
		if err := a.ensureReady(ctx); err != nil {
			stream.stop()
			return resp, err
		}
		body := map[string]any{
			"realmId":     a.currentRealmID(),
			"path":        opts.Path,
			"market":      opts.Market,
			"side":        opts.Side,
			"orderType":   opts.OrderType,
			"size":        opts.Size,
			"reduceOnly":  opts.ReduceOnly,
			"timeInForce": defaultStr(opts.TimeInForce, "GTC"),
		}
		if opts.Price != "" {
			body["price"] = opts.Price
		}
		if opts.Leverage != nil {
			body["leverage"] = *opts.Leverage
		}
		if opts.LeverageMode != "" {
			body["leverageMode"] = opts.LeverageMode
		}
		if opts.SlippageBps != nil {
			body["slippageBps"] = *opts.SlippageBps
		}
		if fee := opts.ApplicationFeeTenthsBps; fee != nil {
			body["applicationFeeTenthsBps"] = *fee
		}
		if opts.FeeTargets != nil {
			body["feeTargets"] = opts.FeeTargets
		}
		if opts.IsTrigger {
			body["isTrigger"] = true
		}
		if opts.TriggerPx != "" {
			body["triggerPx"] = opts.TriggerPx
		}
		if opts.IsMarket != nil {
			body["isMarket"] = *opts.IsMarket
		}
		if opts.Tpsl != "" {
			body["tpsl"] = opts.Tpsl
		}
		if opts.SizeToMax {
			body["sizeToMax"] = true
		}
		if opts.OcoGroupID != "" {
			body["ocoGroupId"] = opts.OcoGroupID
		}
		if opts.UseMax {
			body["useMax"] = true
		}
		if opts.SizeTolerance != nil {
			body["sizeTolerance"] = *opts.SizeTolerance
		}
		if opts.Isolated {
			body["isolated"] = true
		}
		if err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/orders", body, &resp); err != nil {
			stream.stop()
			return resp, err
		}
		stream.submitted(resp.Operation)
		if resp.Operation.State == OpFailed || resp.Operation.State == OpExpired {
			return resp, newOperationFailedError(resp.Operation.snapshot())
		}
		a.emitOptimisticFill(resp.Operation, opts.Market, opts.Side, opts.Path, opts.Price)
		return resp, nil
	}
	base := newOperationHandle(call, OrderOperationResponse.op, (*OrderOperationResponse).setOp,
		func(c context.Context, id string, t time.Duration) (*Operation, error) {
			return a.waitForOperation(c, id, t)
		},
		nil, 0)
	handle := newOrderHandle(base, opts.ObjectID, opts.Path, deps)
	handle.immediate = !opts.IsTrigger && (opts.OrderType == "" || strings.EqualFold(opts.OrderType, "MARKET") || strings.EqualFold(opts.TimeInForce, "IOC") || strings.EqualFold(opts.TimeInForce, "FOK"))
	return handle
}

// ListOrders lists orders for an exchange object, optionally filtered by status.
func (a *Arca) ListOrders(ctx context.Context, objectID, status string) ([]SimOrder, error) {
	if err := a.ensureReady(ctx); err != nil {
		return nil, err
	}
	params := url.Values{}
	if status != "" {
		params.Set("status", status)
	}
	var out OrderListResponse
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/orders", params, &out)
	return out.Orders, err
}

// GetOrder fetches a specific order with its fills.
func (a *Arca) GetOrder(ctx context.Context, objectID, orderID string) (SimOrderWithFills, error) {
	var out SimOrderWithFills
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/orders/"+orderID, nil, &out)
	return out, err
}

// CancelOrder cancels an order. The operation Path is the idempotency key.
func (a *Arca) CancelOrder(ctx context.Context, opts CancelOrderOptions) *OperationHandle[OrderOperationResponse] {
	return op(a, ctx, func() (OrderOperationResponse, error) {
		var resp OrderOperationResponse
		q := url.Values{"realmId": {a.currentRealmID()}, "path": {opts.Path}}
		err := a.client.delete(ctx, "/objects/"+opts.ObjectID+"/exchange/orders/"+opts.OrderID+"?"+q.Encode(), &resp)
		return resp, err
	}, OrderOperationResponse.op, (*OrderOperationResponse).setOp, nil, 0)
}

// ModifyOrder resizes a resting order to NewSize (the new total size). Only
// sized orders can be resized: resting limit orders and sized TP/SL triggers.
// Unsized ("size to max") TP/SL triggers are rejected by the venue because they
// have no size to amend — they always close the whole position. The operation
// Path is the idempotency key; distinct resizes need distinct paths.
func (a *Arca) ModifyOrder(ctx context.Context, opts ModifyOrderOptions) *OperationHandle[OrderOperationResponse] {
	return op(a, ctx, func() (OrderOperationResponse, error) {
		var resp OrderOperationResponse
		body := map[string]any{
			"realmId": a.currentRealmID(),
			"path":    opts.Path,
			"newSize": opts.NewSize,
		}
		err := a.client.patch(ctx, "/objects/"+opts.ObjectID+"/exchange/orders/"+opts.OrderID, nil, body, &resp)
		return resp, err
	}, OrderOperationResponse.op, (*OrderOperationResponse).setOp, nil, 0)
}

// ListPositions lists open positions for an exchange object.
func (a *Arca) ListPositions(ctx context.Context, objectID string) ([]SimPosition, error) {
	if err := a.ensureReady(ctx); err != nil {
		return nil, err
	}
	var out PositionListResponse
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/positions", nil, &out)
	// A zero or negative liquidation price is no price: nil.
	return withoutNonPositiveLiquidationPrices(out.Positions), err
}

// ClosePosition closes an open position (fully or partially) with reduceOnly
// enforced. Auto-fills isolated/leverage from the position and market metadata.
func (a *Arca) ClosePosition(ctx context.Context, opts ClosePositionOptions) *OrderHandle {
	call := func() (OrderOperationResponse, error) {
		var resp OrderOperationResponse
		positions, err := a.ListPositions(ctx, opts.ObjectID)
		if err != nil {
			return resp, err
		}
		var position *SimPosition
		for i := range positions {
			if positions[i].Market == opts.Market {
				position = &positions[i]
				break
			}
		}
		if position == nil {
			return resp, &NotFoundError{newArcaError("NOT_FOUND", "No open position for "+opts.Market, "")}
		}
		side := Buy
		if position.Side == Long {
			side = Sell
		}
		size := position.Size
		if opts.Size != "" {
			req, _ := strconv.ParseFloat(opts.Size, 64)
			avail, _ := strconv.ParseFloat(position.Size, 64)
			if req > avail {
				size = position.Size
			} else {
				size = opts.Size
			}
		}
		leverage := position.Leverage
		if opts.Leverage != nil {
			leverage = *opts.Leverage
		}
		isolated := false
		if opts.Isolated != nil {
			isolated = *opts.Isolated
		} else if meta, merr := a.Market(ctx, opts.Market); merr == nil && meta != nil {
			isolated = meta.OnlyIsolated
		}

		if err := a.ensureReady(ctx); err != nil {
			return resp, err
		}
		body := map[string]any{
			"realmId":     a.currentRealmID(),
			"path":        opts.Path,
			"market":      opts.Market,
			"side":        side,
			"orderType":   "MARKET",
			"size":        size,
			"reduceOnly":  true,
			"timeInForce": defaultStr(opts.TimeInForce, "IOC"),
		}
		if leverage > 0 {
			body["leverage"] = leverage
		}
		if isolated {
			body["isolated"] = true
		}
		if fee := opts.ApplicationFeeTenthsBps; fee != nil {
			body["applicationFeeTenthsBps"] = *fee
		}
		if opts.FeeTargets != nil {
			body["feeTargets"] = opts.FeeTargets
		}
		if err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/orders", body, &resp); err != nil {
			return resp, err
		}
		if resp.Operation.State == OpFailed || resp.Operation.State == OpExpired {
			return resp, newOperationFailedError(resp.Operation.snapshot())
		}
		a.emitOptimisticFill(resp.Operation, opts.Market, side, opts.Path, "")
		return resp, nil
	}
	call, deps := a.captureOrderSubmission(ctx, opts.ObjectID, call)
	base := newOperationHandle(call, OrderOperationResponse.op, (*OrderOperationResponse).setOp,
		func(c context.Context, id string, t time.Duration) (*Operation, error) {
			return a.waitForOperation(c, id, t)
		},
		nil, 0)
	return newOrderHandle(base, opts.ObjectID, opts.Path, deps)
}

// SetStopLoss attaches a stop-loss to the open position for opts.Coin. By
// default the order is placed unsized (sizeToMax=true, reduceOnly) — when it
// fires it closes the entire live position regardless of size. Set opts.Size to
// a positive base-unit quantity for a SIZED partial close (e.g. stop out half).
// The closing side is inferred from the position (long → sell, short → buy). By
// default any existing stop-loss for the position is replaced; set Replace to a
// pointer to false to stack. Returns an OrderHandle — Wait blocks until the
// trigger is resting (WAITING_FOR_TRIGGER); OnFill fires when it executes.
func (a *Arca) SetStopLoss(ctx context.Context, opts SetPositionTriggerOptions) *OrderHandle {
	return a.setPositionTrigger(ctx, exTpslStopLoss, opts)
}

// SetTakeProfit attaches a take-profit to the open position for opts.Coin. The
// position-attached counterpart of SetStopLoss; see it for placement semantics.
func (a *Arca) SetTakeProfit(ctx context.Context, opts SetPositionTriggerOptions) *OrderHandle {
	return a.setPositionTrigger(ctx, exTpslTakeProfit, opts)
}

const (
	exTpslStopLoss   = "sl"
	exTpslTakeProfit = "tp"
)

func (a *Arca) setPositionTrigger(ctx context.Context, tpsl string, opts SetPositionTriggerOptions) *OrderHandle {
	call := func() (OrderOperationResponse, error) {
		var resp OrderOperationResponse
		isMarket := true
		if opts.IsMarket != nil {
			isMarket = *opts.IsMarket
		}
		if !isMarket && opts.LimitPrice == "" {
			return resp, &ValidationError{newArcaError("VALIDATION_ERROR",
				"trigger-limit orders require a LimitPrice (leave IsMarket nil for a market trigger)", "")}
		}
		if opts.TriggerPx == "" {
			return resp, &ValidationError{newArcaError("VALIDATION_ERROR", "TriggerPx is required", "")}
		}
		side, leverage, isolated, err := a.inferPositionCloseParams(ctx, opts.ObjectID, opts.Market, opts.Leverage, opts.Isolated)
		if err != nil {
			return resp, err
		}
		if opts.Replace == nil || *opts.Replace {
			existing, ferr := a.findPositionTpslOrders(ctx, opts.ObjectID, opts.Market, tpsl)
			if ferr != nil {
				return resp, ferr
			}
			for _, o := range existing {
				if _, cerr := a.CancelOrder(ctx, CancelOrderOptions{
					ObjectID: opts.ObjectID, OrderID: o.ID, Path: opts.Path + "/replace-" + o.ID,
				}).Submitted(ctx); cerr != nil {
					return resp, cerr
				}
			}
		}
		if err := a.ensureReady(ctx); err != nil {
			return resp, err
		}
		orderType := "MARKET"
		if !isMarket {
			orderType = "LIMIT"
		}
		// A non-empty Size makes this a SIZED partial reduce-only trigger
		// (closes that quantity, reduce-only caps it at the live position);
		// empty Size keeps the unsized sizeToMax close of the whole position.
		sizeVal := "0"
		if opts.Size != "" {
			sizeVal = opts.Size
		}
		body := map[string]any{
			"realmId":     a.currentRealmID(),
			"path":        opts.Path,
			"market":      opts.Market,
			"side":        side,
			"orderType":   orderType,
			"size":        sizeVal,
			"reduceOnly":  true,
			"timeInForce": defaultStr(opts.TimeInForce, "GTC"),
			"isTrigger":   true,
			"triggerPx":   opts.TriggerPx,
			"isMarket":    isMarket,
			"tpsl":        tpsl,
		}
		if opts.Size == "" {
			body["sizeToMax"] = true
		}
		if !isMarket {
			body["price"] = opts.LimitPrice
		}
		if opts.OcoGroupID != "" {
			body["ocoGroupId"] = opts.OcoGroupID
		}
		if leverage > 0 {
			body["leverage"] = leverage
		}
		if isolated {
			body["isolated"] = true
		}
		if fee := opts.ApplicationFeeTenthsBps; fee != nil {
			body["applicationFeeTenthsBps"] = *fee
		}
		if opts.FeeTargets != nil {
			body["feeTargets"] = opts.FeeTargets
		}
		if err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/orders", body, &resp); err != nil {
			return resp, err
		}
		if resp.Operation.State == OpFailed || resp.Operation.State == OpExpired {
			return resp, newOperationFailedError(resp.Operation.snapshot())
		}
		return resp, nil
	}
	call, deps := a.captureOrderSubmission(ctx, opts.ObjectID, call)
	base := newOperationHandle(call, OrderOperationResponse.op, (*OrderOperationResponse).setOp,
		func(c context.Context, id string, t time.Duration) (*Operation, error) {
			return a.waitForOperation(c, id, t)
		},
		nil, 0)
	return newOrderHandle(base, opts.ObjectID, opts.Path, deps)
}

// SetPositionTpsl attaches a stop-loss and/or take-profit to an open position
// in one call. At least one of StopLossPx / TakeProfitPx must be set. The legs
// are placed sequentially (SL then TP); a placement failure surfaces
// immediately. Returns the handles for the placed legs.
func (a *Arca) SetPositionTpsl(ctx context.Context, opts SetPositionTpslOptions) (SetPositionTpslResult, error) {
	var result SetPositionTpslResult
	if opts.StopLossPx == "" && opts.TakeProfitPx == "" {
		return result, &ValidationError{newArcaError("VALIDATION_ERROR",
			"SetPositionTpsl requires at least one of StopLossPx or TakeProfitPx", "")}
	}
	// One opaque group id links both legs as a true one-cancels-the-other
	// bracket: when either leg fills (even partially), the venue cancels the
	// sibling with cancelReason=sibling_filled. That is the right default for
	// two unsized whole-position legs. But when EITHER leg is sized, auto-OCO is
	// a footgun — a partial fill of the sized leg (e.g. scaling out half via the
	// TP) would cancel the sibling stop protecting the remainder. So we only
	// auto-link when both legs are unsized; a caller who wants sized legs linked
	// passes an explicit OcoGroupID.
	anySized := opts.StopLossSz != "" || opts.TakeProfitSz != ""
	ocoGroupID := opts.OcoGroupID
	if ocoGroupID == "" && !anySized {
		ocoGroupID = generateOcoGroupID()
	}
	if opts.StopLossPx != "" {
		sl := a.SetStopLoss(ctx, SetPositionTriggerOptions{
			Path: opts.Path + "/sl", ObjectID: opts.ObjectID, Market: opts.Market,
			TriggerPx: opts.StopLossPx, Size: opts.StopLossSz, IsMarket: opts.IsMarket, Replace: opts.Replace,
			ApplicationFeeTenthsBps: opts.ApplicationFeeTenthsBps, FeeTargets: opts.FeeTargets,
			OcoGroupID: ocoGroupID,
		})
		if _, err := sl.Submitted(ctx); err != nil {
			return result, err
		}
		result.StopLoss = sl
	}
	if opts.TakeProfitPx != "" {
		tp := a.SetTakeProfit(ctx, SetPositionTriggerOptions{
			Path: opts.Path + "/tp", ObjectID: opts.ObjectID, Market: opts.Market,
			TriggerPx: opts.TakeProfitPx, Size: opts.TakeProfitSz, IsMarket: opts.IsMarket, Replace: opts.Replace,
			ApplicationFeeTenthsBps: opts.ApplicationFeeTenthsBps, FeeTargets: opts.FeeTargets,
			OcoGroupID: ocoGroupID,
		})
		if _, err := tp.Submitted(ctx); err != nil {
			return result, err
		}
		result.TakeProfit = tp
	}
	return result, nil
}

// OpenWithBracket opens a position and attaches reduce-only TP/SL triggers as a
// linked normalTpsl bracket — Hyperliquid parity. The entry and its triggers
// are submitted as a single signed batch to one operation; one signature links
// the legs. The trigger legs arm only when the entry fills, and the venue links
// them with a shared one-cancels-the-other group so a fill on one cancels its
// sibling.
//
// normalTpsl is a FIXED-SIZE parent-order bracket: each TP/SL child defaults to
// the entry's Size (a normalTpsl child is a fixed-size leg of the parent order,
// not a whole-position trigger). Pass TakeProfitSz / StopLossSz for a smaller
// partial-close child. For a WHOLE-POSITION TP/SL that sizes to the entire live
// position (Hyperliquid positionTpsl), use SetStopLoss / SetTakeProfit /
// SetPositionTpsl instead — a separate trigger-only model with no entry leg
// that is not accepted here.
//
// Returns one OrderHandle per leg (Entry, plus TakeProfit / StopLoss when their
// trigger price is set), all backed by the single bracket operation. At least
// one of TakeProfitPx / StopLossPx is required. Until the entry fills, a TP/SL
// child is not yet a live venue order (no venue order id — addressable only by
// its cloid); cancelling it before activation cancels the parent bracket.
//
// A single signature links the legs, but this is NOT a globally all-or-none
// batch: Hyperliquid only guarantees whole-payload rejection for pre-validation
// failures.
func (a *Arca) OpenWithBracket(ctx context.Context, opts OpenBracketOptions) (OpenBracketResult, error) {
	var result OpenBracketResult
	if opts.TakeProfitPx == "" && opts.StopLossPx == "" {
		return result, &ValidationError{newArcaError("VALIDATION_ERROR",
			"OpenWithBracket requires at least one of TakeProfitPx or StopLossPx", "")}
	}
	entryType := opts.OrderType
	if entryType == "" {
		entryType = "MARKET"
	}
	if entryType == "LIMIT" && opts.Price == "" {
		return result, &ValidationError{newArcaError("VALIDATION_ERROR",
			"a LIMIT entry requires a Price", "")}
	}
	grouping := opts.Grouping
	if grouping == "" {
		grouping = "normalTpsl"
	}
	triggersAreMarket := true
	if opts.TriggersAreMarket != nil {
		triggersAreMarket = *opts.TriggersAreMarket
	}
	// The TP/SL legs close the position the entry opens — opposite side.
	closingSide := OrderSide("sell")
	if opts.Side == "sell" {
		closingSide = "buy"
	}
	tif := defaultStr(opts.TimeInForce, "GTC")
	triggerOrderType := "MARKET"
	if !triggersAreMarket {
		triggerOrderType = "LIMIT"
	}

	trigger := func(tpsl, triggerPx, sz string) map[string]any {
		m := map[string]any{
			"market":      opts.Market,
			"side":        closingSide,
			"orderType":   triggerOrderType,
			"reduceOnly":  true,
			"isTrigger":   true,
			"triggerPx":   triggerPx,
			"isMarket":    triggersAreMarket,
			"tpsl":        tpsl,
			"timeInForce": tif,
		}
		// A normalTpsl child is FIXED-SIZE: it defaults to the entry's size.
		// An explicit sz is a smaller partial-close child. We never send
		// sizeToMax here — that is the whole-position positionTpsl model, which
		// this endpoint rejects (use SetStopLoss / SetTakeProfit).
		if sz != "" {
			m["size"] = sz
		} else {
			m["size"] = opts.Size
		}
		if opts.Isolated {
			m["isolated"] = true
		}
		if opts.ApplicationFeeTenthsBps != nil {
			m["applicationFeeTenthsBps"] = *opts.ApplicationFeeTenthsBps
		}
		return m
	}

	entry := map[string]any{
		"market":      opts.Market,
		"side":        opts.Side,
		"orderType":   entryType,
		"size":        opts.Size,
		"timeInForce": tif,
	}
	if opts.Price != "" {
		entry["price"] = opts.Price
	}
	if opts.Leverage != nil {
		entry["leverage"] = *opts.Leverage
	}
	if opts.Isolated {
		entry["isolated"] = true
	}
	if opts.ApplicationFeeTenthsBps != nil {
		entry["applicationFeeTenthsBps"] = *opts.ApplicationFeeTenthsBps
	}
	orders := []map[string]any{entry}
	if opts.TakeProfitPx != "" {
		orders = append(orders, trigger("tp", opts.TakeProfitPx, opts.TakeProfitSz))
	}
	if opts.StopLossPx != "" {
		orders = append(orders, trigger("sl", opts.StopLossPx, opts.StopLossSz))
	}

	if err := a.ensureReady(ctx); err != nil {
		return result, err
	}
	var resp OrderOperationResponse
	body := map[string]any{
		"realmId":  a.currentRealmID(),
		"path":     opts.Path,
		"grouping": grouping,
		"orders":   orders,
	}
	if err := a.client.post(ctx, "/objects/"+opts.ObjectID+"/exchange/orders/batch", body, &resp); err != nil {
		return result, err
	}
	if resp.Operation.State == OpFailed || resp.Operation.State == OpExpired {
		return result, newOperationFailedError(resp.Operation.snapshot())
	}

	// Parse the batch outcome's per-leg order summaries so each leg's handle
	// can resolve to its own orderId.
	var parsed struct {
		Orders []map[string]any `json:"orders"`
	}
	if resp.Operation.Outcome != nil && *resp.Operation.Outcome != "" {
		_ = json.Unmarshal([]byte(*resp.Operation.Outcome), &parsed)
	}
	legByTpsl := func(tpsl string) map[string]any {
		for _, o := range parsed.Orders {
			if s, _ := o["tpsl"].(string); s == tpsl {
				return o
			}
		}
		return nil
	}

	// buildLeg returns an OrderHandle whose operation outcome is rewritten to
	// the leg's own order summary (which carries orderId), so resolveOrderID
	// targets that leg even though all legs share the single bracket operation.
	buildLeg := func(legOutcome map[string]any) *OrderHandle {
		legResp := resp
		op := resp.Operation
		if legOutcome != nil {
			if b, err := json.Marshal(legOutcome); err == nil {
				s := string(b)
				op.Outcome = &s
			}
		}
		legResp.Operation = op
		call := func() (OrderOperationResponse, error) { return legResp, nil }
		base := newOperationHandle(call, OrderOperationResponse.op, (*OrderOperationResponse).setOp,
			func(c context.Context, id string, t time.Duration) (*Operation, error) {
				return a.waitForOperation(c, id, t)
			},
			nil, 0)
		return newOrderHandle(base, opts.ObjectID, opts.Path, a.orderHandleDeps())
	}

	var entryOutcome map[string]any
	if len(parsed.Orders) > 0 {
		entryOutcome = parsed.Orders[0]
	}
	result.Entry = buildLeg(entryOutcome)
	result.Entry.immediate = strings.EqualFold(opts.OrderType, "MARKET") || opts.OrderType == ""
	if opts.TakeProfitPx != "" {
		result.TakeProfit = buildLeg(legByTpsl("tp"))
	}
	if opts.StopLossPx != "" {
		result.StopLoss = buildLeg(legByTpsl("sl"))
	}
	return result, nil
}

// ClearPositionTpsl cancels resting unsized (sizeToMax) trigger orders for
// opts.Coin. Tpsl ("tp"/"sl") narrows the clear to one leg; empty clears both.
// Returns the orders that were targeted for cancellation.
func (a *Arca) ClearPositionTpsl(ctx context.Context, opts ClearPositionTpslOptions) ([]SimOrder, error) {
	existing, err := a.findPositionTpslOrders(ctx, opts.ObjectID, opts.Market, opts.Tpsl)
	if err != nil {
		return nil, err
	}
	for _, o := range existing {
		if _, cerr := a.CancelOrder(ctx, CancelOrderOptions{
			ObjectID: opts.ObjectID, OrderID: o.ID, Path: opts.Path + "/" + o.ID,
		}).Submitted(ctx); cerr != nil {
			return existing, cerr
		}
	}
	return existing, nil
}

// inferPositionCloseParams looks up the open position for coin and derives the
// closing side, leverage, and isolated flag — the parameters a reduce-only
// close/trigger order needs to identify the right Hyperliquid bucket. Optional
// overrides win over the inferred values.
func (a *Arca) inferPositionCloseParams(ctx context.Context, objectID, coin string, leverageOverride *int, isolatedOverride *bool) (OrderSide, int, bool, error) {
	positions, err := a.ListPositions(ctx, objectID)
	if err != nil {
		return "", 0, false, err
	}
	var position *SimPosition
	for i := range positions {
		if positions[i].Market == coin {
			position = &positions[i]
			break
		}
	}
	if position == nil {
		return "", 0, false, &NotFoundError{newArcaError("NOT_FOUND", "No open position for "+coin, "")}
	}
	side := Buy
	if position.Side == Long {
		side = Sell
	}
	leverage := position.Leverage
	if leverageOverride != nil {
		leverage = *leverageOverride
	}
	isolated := false
	if isolatedOverride != nil {
		isolated = *isolatedOverride
	} else if meta, merr := a.Market(ctx, coin); merr == nil && meta != nil {
		if len(meta.MarginModes) > 0 {
			isolated = len(meta.MarginModes) == 1 && meta.MarginModes[0] == "isolated"
		} else {
			isolated = meta.OnlyIsolated
		}
	}
	return side, leverage, isolated, nil
}

// findPositionTpslOrders returns resting unsized (sizeToMax) trigger orders for
// coin, optionally narrowed to a single tp/sl leg.
func (a *Arca) findPositionTpslOrders(ctx context.Context, objectID, coin, tpsl string) ([]SimOrder, error) {
	orders, err := a.ListOrders(ctx, objectID, string(OrderWaitingTrigger))
	if err != nil {
		return nil, err
	}
	var out []SimOrder
	for _, o := range orders {
		if o.Market == coin && o.SizeToMax && (tpsl == "" || o.Tpsl == tpsl) {
			out = append(out, o)
		}
	}
	return out, nil
}

// ListFills lists historical fills for an exchange object.
func (a *Arca) ListFills(ctx context.Context, objectID string, opts *ListFillsOptions) (FillListResponse, error) {
	var out FillListResponse
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	params := url.Values{}
	if opts != nil {
		if opts.Market != "" {
			params.Set("market", opts.Market)
		}
		if opts.StartTime != "" {
			params.Set("startTime", opts.StartTime)
		}
		if opts.EndTime != "" {
			params.Set("endTime", opts.EndTime)
		}
		if opts.Limit > 0 {
			params.Set("limit", strconv.Itoa(opts.Limit))
		}
		if opts.Cursor != "" {
			params.Set("cursor", opts.Cursor)
		}
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/fills", params, &out)
	return out, err
}

// ListRealmFills lists fills across ALL exchange objects in the realm,
// keyset-paginated. It is the durable replay surface behind WatchRealmFills:
// with the default ascending order, "give me everything since my last
// processed fill" is one paged scan from the persisted cursor. Each fill
// carries ObjectID so a realm-wide consumer can attribute it.
//
// Requires a credential with realm-wide read (arca:ReadObject on resource
// "*"); object-scoped credentials are refused.
func (a *Arca) ListRealmFills(ctx context.Context, opts *ListRealmFillsOptions) (FillListResponse, error) {
	var out FillListResponse
	rid, err := a.realmID(ctx)
	if err != nil {
		return out, err
	}
	params := url.Values{"realmId": {rid}}
	if opts != nil {
		if opts.Market != "" {
			params.Set("market", opts.Market)
		}
		if opts.StartTime != "" {
			params.Set("startTime", opts.StartTime)
		}
		if opts.EndTime != "" {
			params.Set("endTime", opts.EndTime)
		}
		if opts.Limit > 0 {
			params.Set("limit", strconv.Itoa(opts.Limit))
		}
		if opts.Cursor != "" {
			params.Set("cursor", opts.Cursor)
		}
		if opts.Order != "" {
			params.Set("order", opts.Order)
		}
	}
	err = a.client.get(ctx, "/exchange/fills", params, &out)
	return out, err
}

// TradeSummary returns per-market P&L aggregation for an exchange object.
func (a *Arca) TradeSummary(ctx context.Context, objectID string, opts *TradeSummaryOptions) (TradeSummaryResponse, error) {
	var out TradeSummaryResponse
	if err := a.ensureReady(ctx); err != nil {
		return out, err
	}
	params := url.Values{}
	if opts != nil {
		if opts.StartTime != "" {
			params.Set("startTime", opts.StartTime)
		}
		if opts.EndTime != "" {
			params.Set("endTime", opts.EndTime)
		}
	}
	err := a.client.get(ctx, "/objects/"+objectID+"/exchange/trade-summary", params, &out)
	return out, err
}

// GetOrderLimits returns venue-wide order limits (e.g. the $10 minimum
// notional). Static; no network call.
func (a *Arca) GetOrderLimits() OrderLimits {
	return OrderLimits{MinOrderNotionalUsd: 10}
}

// MinOrderSize computes the minimum valid order size for a market at a given
// price. The venue enforces a minimum order notional (size*price); this
// converts that into a minimum size in base-asset units, rounded up to the
// market's szDecimals precision so it always clears the floor. Reduce-only
// orders and unsized (SizeToMax) trigger orders are exempt — any positive size
// down to one tick is allowed. When opts.Market is nil, opts.MarketID is
// fetched (and cached) via Market(); when the market has no
// MinOrderNotionalUsd (older server), the venue-wide GetOrderLimits default is
// used.
func (a *Arca) MinOrderSize(ctx context.Context, opts MinOrderSizeOptions) (MinOrderSizeResult, error) {
	market := opts.Market
	if market == nil && opts.MarketID != "" {
		m, err := a.Market(ctx, opts.MarketID)
		if err != nil {
			return MinOrderSizeResult{}, err
		}
		market = m
	}

	szDecimals := 5
	minNotional := a.GetOrderLimits().MinOrderNotionalUsd
	if market != nil {
		szDecimals = market.SzDecimals
		if market.MinOrderNotionalUsd > 0 {
			minNotional = market.MinOrderNotionalUsd
		}
	}
	factor := math.Pow(10, float64(szDecimals))
	// The smallest size: one unit of precision, or the venue's own minimum
	// quantity where the market states one (an ATLAS market's MinOrderSize, one
	// lot, which applies to every order), rounded up to the precision.
	tick := 1 / factor
	if market != nil && market.MinOrderSize != "" {
		if quantity, err := strconv.ParseFloat(market.MinOrderSize, 64); err == nil && !math.IsInf(quantity, 0) && quantity > tick {
			tick = math.Ceil(quantity*factor-1e-6) / factor
		}
	}

	if opts.ReduceOnly || (opts.IsTrigger && opts.SizeToMax) {
		return MinOrderSizeResult{MinSize: formatSizeToDecimals(tick, szDecimals), MinNotionalUsd: 0}, nil
	}

	price, err := strconv.ParseFloat(opts.Price, 64)
	if err != nil || price <= 0 {
		// Can't convert notional → size without a valid price; return one tick
		// so the caller at least enforces the precision floor.
		return MinOrderSizeResult{MinSize: formatSizeToDecimals(tick, szDecimals), MinNotionalUsd: minNotional}, nil
	}

	// Round up to szDecimals precision. Subtract a tiny epsilon on the scaled
	// value so floating-point noise on an exact boundary (e.g. 10 / 100000)
	// doesn't overshoot by a full tick.
	minSizeNum := math.Ceil(minNotional/price*factor-1e-6) / factor
	if minSizeNum < tick {
		minSizeNum = tick
	}
	return MinOrderSizeResult{MinSize: formatSizeToDecimals(minSizeNum, szDecimals), MinNotionalUsd: minNotional}, nil
}

// ValidateOrderSize validates an order size against the market's minimum before
// PlaceOrder. Advisory only — the server (sim-exchange and Hyperliquid) remains
// the authoritative enforcement point; use this to gate a UI and show a
// consistent message.
func (a *Arca) ValidateOrderSize(ctx context.Context, opts ValidateOrderSizeOptions) (OrderSizeValidation, error) {
	min, err := a.MinOrderSize(ctx, MinOrderSizeOptions{
		Market:     opts.Market,
		MarketID:   opts.MarketID,
		Price:      opts.Price,
		ReduceOnly: opts.ReduceOnly,
		IsTrigger:  opts.IsTrigger,
		SizeToMax:  opts.SizeToMax,
	})
	if err != nil {
		return OrderSizeValidation{}, err
	}

	size, perr := strconv.ParseFloat(opts.Size, 64)
	if perr != nil || size <= 0 {
		return OrderSizeValidation{OK: false, Reason: "Order size must be a positive number.", MinSize: min.MinSize, MinNotionalUsd: min.MinNotionalUsd}, nil
	}

	// Exempt orders (reduce-only / unsized trigger) only need a positive size.
	if opts.ReduceOnly || (opts.IsTrigger && opts.SizeToMax) {
		return OrderSizeValidation{OK: true, MinSize: min.MinSize, MinNotionalUsd: min.MinNotionalUsd}, nil
	}

	minSizeNum, _ := strconv.ParseFloat(min.MinSize, 64)
	if size < minSizeNum {
		price, _ := strconv.ParseFloat(opts.Price, 64)
		notional := size * price
		return OrderSizeValidation{
			OK:             false,
			Reason:         fmt.Sprintf("Order notional $%.2f is below venue minimum of $%v. Minimum size is %s.", notional, min.MinNotionalUsd, min.MinSize),
			MinSize:        min.MinSize,
			MinNotionalUsd: min.MinNotionalUsd,
		}, nil
	}

	return OrderSizeValidation{OK: true, MinSize: min.MinSize, MinNotionalUsd: min.MinNotionalUsd}, nil
}

// formatSizeToDecimals formats a size to at most `decimals` fractional digits,
// stripping trailing zeros, for use as a canonical decimal string
// (e.g. "0.0001", "3.34", "10").
func formatSizeToDecimals(n float64, decimals int) string {
	if decimals <= 0 {
		return strconv.FormatInt(int64(math.Round(n)), 10)
	}
	s := strconv.FormatFloat(n, 'f', decimals, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" {
		return "0"
	}
	return s
}

func defaultStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
