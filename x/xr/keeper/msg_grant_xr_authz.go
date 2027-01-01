package keeper

import (
	"context"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// GrantExchangeRateAuthorization implements [MOD-XR-MSG-4] Grant Exchange Rate Authorization.
func (ms msgServer) GrantExchangeRateAuthorization(ctx context.Context, msg *types.MsgGrantExchangeRateAuthorization) (*types.MsgGrantExchangeRateAuthorizationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	if err := council.CheckSigner(ms.councilAccount(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	feederBz, err := ms.addressCodec.StringToBytes(msg.Feeder)
	if err != nil {
		return nil, errorsmod.Wrap(err, "invalid feeder address")
	}
	feeder := sdk.AccAddress(feederBz)

	sdkCtx := sdk.UnwrapSDKContext(ctx)

	xr, err := ms.ExchangeRates.Get(ctx, msg.XrId)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrExchangeRateNotFound, "exchange rate with id %d not found", msg.XrId)
	}
	if msg.Expiration.Unix() <= sdkCtx.BlockTime().Unix() {
		return nil, types.ErrInvalidExpiration
	}
	if ms.isGenesisPair(ctx, &xr) {
		if msg.MaxDeviationBps == 0 {
			return nil, errorsmod.Wrap(types.ErrInvalidMaxDeviation, "max_deviation_bps is mandatory on the genesis exchange rate")
		}
		if msg.MinInterval == nil {
			return nil, errorsmod.Wrap(types.ErrInvalidMinInterval, "min_interval is mandatory on the genesis exchange rate")
		}
	}
	if msg.MaxDeviationBps > 0 && !types.RateMovesByOneUnit(xr.Rate, msg.MaxDeviationBps) {
		return nil, errorsmod.Wrapf(types.ErrInvalidMaxDeviation, "rate %d x max_deviation_bps %d is below 10000: rescale the exchange rate first", xr.Rate, msg.MaxDeviationBps)
	}

	authz := types.ExchangeRateAuthorizationRecord{
		Expiration:      msg.Expiration.Unix(),
		MaxDeviationBps: msg.MaxDeviationBps,
	}
	if msg.MinInterval != nil {
		authz.MinInterval = uint32(*msg.MinInterval / time.Second)
	}
	if err := ms.ExchangeRateAuthorizations.Set(ctx, collections.Join(msg.XrId, feeder), authz); err != nil {
		return nil, errorsmod.Wrap(err, "failed to store exchange rate authorization")
	}

	ev := events.New(types.ModuleName, types.EventTypeGrantExchangeRateAuthorization).
		Uint(types.AttributeKeyXrID, msg.XrId).
		Addr(types.AttributeKeyFeeder, feeder)
	if err := ev.Msg(sdkCtx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(sdkCtx)

	return &types.MsgGrantExchangeRateAuthorizationResponse{}, nil
}
