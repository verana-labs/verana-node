package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// [MOD-XR-MSG-6] Update Module Parameters
func (k msgServer) UpdateParams(ctx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(sdk.AccAddress(k.GetAuthority()).String(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	if err := req.Params.Validate(); err != nil {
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
