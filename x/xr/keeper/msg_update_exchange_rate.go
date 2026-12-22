package keeper

import (
	"context"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// UpdateExchangeRate implements [MOD-XR-MSG-2] Update Exchange Rate.
func (ms msgServer) UpdateExchangeRate(ctx context.Context, msg *types.MsgUpdateExchangeRate) (*types.MsgUpdateExchangeRateResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	feeder, err := ms.addressCodec.StringToBytes(msg.Signer)
	if err != nil {
		return nil, errorsmod.Wrap(err, "invalid signer address")
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime().Unix()

	xr, err := ms.ExchangeRates.Get(ctx, msg.Id)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrExchangeRateNotFound, "exchange rate with id %d not found", msg.Id)
	}
	if !xr.State {
		return nil, errorsmod.Wrapf(types.ErrExchangeRateNotActive, "exchange rate with id %d is not active", msg.Id)
	}

	if msg.RateScale != xr.RateScale {
		return nil, errorsmod.Wrapf(types.ErrRateScaleMismatch, "rate_scale %d, the exchange rate uses %d", msg.RateScale, xr.RateScale)
	}

	authz, err := ms.ExchangeRateAuthorizations.Get(ctx, collections.Join(msg.Id, sdk.AccAddress(feeder)))
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrAuthorizationNotFound, "feeder %s is not authorized to update exchange rate %d", msg.Signer, msg.Id)
	}
	if now >= authz.Expiration {
		return nil, types.ErrAuthorizationExpired
	}
	if authz.MinInterval > 0 && now-xr.Updated < int64(authz.MinInterval) {
		return nil, errorsmod.Wrapf(types.ErrUpdateTooSoon, "min_interval %ds not elapsed since last update", authz.MinInterval)
	}
	epoch, err := ms.td.k.EpochAt(ctx, sdkCtx.BlockTime())
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to read the epoch")
	}
	anchor := xr.Rate
	if xr.AnchorEpoch == epoch {
		anchor = xr.AnchorRate
	}
	if authz.MaxDeviationBps > 0 && exceedsDeviation(anchor, msg.Rate, authz.MaxDeviationBps) {
		return nil, errorsmod.Wrapf(types.ErrRateDeviationExceeded, "rate leaves the %d bps band around the rate %d at the start of the epoch", authz.MaxDeviationBps, anchor)
	}

	if xr.AnchorEpoch != epoch {
		xr.AnchorRate = xr.Rate
		xr.AnchorEpoch = epoch
	}
	xr.Rate = msg.Rate
	xr.Expires = now + int64(xr.ValidityDuration)
	xr.Updated = now
	if err := ms.ExchangeRates.Set(ctx, msg.Id, xr); err != nil {
		return nil, errorsmod.Wrap(err, "failed to store updated exchange rate")
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateExchangeRate).
		Uint(types.AttributeKeyXrID, msg.Id).
		Uint(types.AttributeKeyAnchorRate, xr.AnchorRate).
		Uint(types.AttributeKeyAnchorEpoch, xr.AnchorEpoch).
		Time(types.AttributeKeyUpdated, time.Unix(xr.Updated, 0)).
		Time(types.AttributeKeyExpires, time.Unix(xr.Expires, 0))
	if err := ev.Msg(sdkCtx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(sdkCtx)

	return &types.MsgUpdateExchangeRateResponse{}, nil
}

// exceedsDeviation reports whether next leaves the band around anchor: next * 10000 > anchor * (10000 + bps) or anchor * 10000 > next * (10000 + bps), computed exactly.
func exceedsDeviation(anchor, next uint64, bps uint32) bool {
	a, n := math.NewIntFromUint64(anchor), math.NewIntFromUint64(next)
	factor := math.NewIntFromUint64(10000 + uint64(bps))
	return n.MulRaw(10000).GT(a.Mul(factor)) || a.MulRaw(10000).GT(n.Mul(factor))
}
