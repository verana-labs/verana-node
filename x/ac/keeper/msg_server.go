package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
)

type msgServer struct {
	Keeper
}

// NewMsgServerImpl returns an implementation of the MsgServer interface
// for the provided Keeper.
func NewMsgServerImpl(keeper Keeper) types.MsgServer {
	return &msgServer{Keeper: keeper}
}

var _ types.MsgServer = msgServer{}

// UpdateParams implements [MOD-AC-MSG-11].
func (k msgServer) UpdateParams(ctx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	authority, _ := k.addressCodec.BytesToString(k.GetAuthority())
	if err := council.CheckSigner(authority, req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	current, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	params, err := current.Update(req.Params, req.Keys)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}
	if err := k.Params.Set(ctx, params); err != nil {
		return nil, err
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ev := events.New(types.ModuleName, types.EventTypeUpdateModuleParameters)
	if err := ev.Msg(sdkCtx, false, k.cdc, req); err != nil {
		return nil, err
	}
	ev.Emit(sdkCtx)

	return &types.MsgUpdateParamsResponse{}, nil
}
