package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/de/types"
)

// [MOD-DE-MSG-12] Update Module Parameters
func (ms msgServer) UpdateParams(goCtx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(ms.councilAccount(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	params, err := ms.GetParams(ctx).Update(req.Params, req.Keys)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}
	if err := ms.SetParams(ctx, params); err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeUpdateModuleParameters)
	if err := ev.Msg(ctx, false, ms.cdc, req); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgUpdateParamsResponse{}, nil
}
