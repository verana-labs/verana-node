package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/cs/types"
)

// [MOD-CS-MSG-4] Update Module Parameters
func (ms msgServer) UpdateParams(goCtx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(ms.GetAuthority(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	if err := req.Params.Validate(); err != nil {
		return nil, err
	}

	ctx := sdk.UnwrapSDKContext(goCtx)
	if err := ms.SetParams(ctx, req.Params); err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeUpdateModuleParameters)
	if err := ev.Msg(ctx, false, ms.cdc, req); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgUpdateParamsResponse{}, nil
}
