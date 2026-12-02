package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ds/types"
)

// [MOD-DS-MSG-1] Update Module Parameters
func (k msgServer) UpdateParams(ctx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(k.councilAccount(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	if err := req.Params.Validate(); err != nil {
		return nil, err
	}
	if err := k.validateFoundationAccount(req.Params); err != nil {
		return nil, err
	}
	if err := k.Params.Set(ctx, req.Params); err != nil {
		return nil, err
	}

	if err := events.EmitWithMsg(sdk.UnwrapSDKContext(ctx), sdk.NewEvent(
		types.EventTypeUpdateParams,
		append([]sdk.Attribute{sdk.NewAttribute(types.AttributeKeySigner, req.Signer)}, req.Params.EventAttributes()...)...,
	), false, k.cdc, req); err != nil {
		return nil, err
	}

	return &types.MsgUpdateParamsResponse{}, nil
}

// validateFoundationAccount checks, after Params.Validate, that the foundation account can receive its payout.
func (k Keeper) validateFoundationAccount(p types.Params) error {
	if k.bank.BlockedAddr(sdk.MustAccAddressFromBech32(p.FoundationAccount)) {
		return errorsmod.Wrapf(types.ErrInvalidParams, "foundation_account %s cannot receive funds", p.FoundationAccount)
	}
	return nil
}
