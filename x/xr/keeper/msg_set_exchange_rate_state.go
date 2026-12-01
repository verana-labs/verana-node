package keeper

import (
	"context"
	"fmt"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func (ms msgServer) SetExchangeRateState(ctx context.Context, msg *types.MsgSetExchangeRateState) (*types.MsgSetExchangeRateStateResponse, error) {
	// Validate basic fields
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}

	// The signer MUST be the council account.
	if err := council.CheckSigner(sdk.AccAddress(ms.GetAuthority()).String(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}

	// Load ExchangeRate by id (must exist)
	xr, err := ms.ExchangeRates.Get(ctx, msg.Id)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrExchangeRateNotFound, "exchange rate with id %d not found", msg.Id)
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	blockTime := sdkCtx.BlockTime()

	// [MOD-XR-MSG-3-3] set state to the caller-supplied value.
	xr.State = msg.State
	xr.Updated = blockTime

	// Save
	if err := ms.ExchangeRates.Set(ctx, msg.Id, xr); err != nil {
		return nil, errorsmod.Wrap(err, "failed to store exchange rate")
	}

	// Emit event
	if err := events.EmitWithMsg(sdkCtx, sdk.NewEvent(
		types.EventTypeSetExchangeRateState,
		sdk.NewAttribute(types.AttributeKeyID, fmt.Sprintf("%d", msg.Id)),
		sdk.NewAttribute(types.AttributeKeySigner, msg.Signer),
		sdk.NewAttribute(types.AttributeKeyState, fmt.Sprintf("%t", xr.State)),
	), false, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgSetExchangeRateStateResponse{}, nil
}
