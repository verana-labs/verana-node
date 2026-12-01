package keeper

import (
	"context"
	"fmt"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// RevokeExchangeRateAuthorization implements [MOD-XR-MSG-5] Revoke Exchange Rate Authorization.
func (ms msgServer) RevokeExchangeRateAuthorization(ctx context.Context, msg *types.MsgRevokeExchangeRateAuthorization) (*types.MsgRevokeExchangeRateAuthorizationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}

	// signer MUST be the council account.
	if err := council.CheckSigner(sdk.AccAddress(ms.GetAuthority()).String(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}

	// (xr_id, feeder) MUST exist.
	key := collections.Join(msg.XrId, msg.Feeder)
	if _, err := ms.ExchangeRateAuthorizations.Get(ctx, key); err != nil {
		return nil, errorsmod.Wrapf(types.ErrAuthorizationNotFound, "no authorization for xr_id %d feeder %s", msg.XrId, msg.Feeder)
	}

	if err := ms.ExchangeRateAuthorizations.Remove(ctx, key); err != nil {
		return nil, errorsmod.Wrap(err, "failed to delete exchange rate authorization")
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	if err := events.EmitWithMsg(sdkCtx, sdk.NewEvent(
		types.EventTypeRevokeExchangeRateAuthz,
		sdk.NewAttribute(types.AttributeKeyID, fmt.Sprintf("%d", msg.XrId)),
		sdk.NewAttribute(types.AttributeKeyFeeder, msg.Feeder),
	), false, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgRevokeExchangeRateAuthorizationResponse{}, nil
}
