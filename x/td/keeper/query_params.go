package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/td/types"
)

func (k Keeper) Params(goCtx context.Context, req *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	res := &types.QueryParamsResponse{Params: k.GetParams(ctx)}
	rate, found, err := k.GetPendingTuDecayRate(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if found {
		res.PendingTuDecayRate = &rate
	}
	return res, nil
}
