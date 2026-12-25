package keeper

import (
	"context"
	"slices"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/td/types"
)

// [MOD-TD-MSG-4] Update Module Parameters
func (ms msgServer) UpdateParams(goCtx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(ms.GetAuthority(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	current := ms.GetParams(ctx)
	params, err := current.Update(req.Params, req.Keys)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}
	// [MOD-TD-MSG-4-3] a new tu_decay_rate waits for the next epoch boundary
	newRate := slices.Contains(req.Keys, types.ParamTuDecayRate)
	if newRate {
		if err := types.ValidateTuDecayRate(req.Params.TuDecayRate); err != nil {
			return nil, err
		}
	}

	if err := ms.SetParams(ctx, params); err != nil {
		return nil, err
	}
	if newRate {
		// the rate in force clears a pending rate
		if rate := req.Params.TuDecayRate; rate.Equal(current.TuDecayRate) {
			err = ms.PendingTuDecayRate.Remove(ctx)
		} else {
			err = ms.PendingTuDecayRate.Set(ctx, rate)
		}
		if err != nil {
			return nil, err
		}
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateModuleParameters)
	if err := ev.Msg(ctx, false, ms.cdc, req); err != nil {
		return nil, err
	}
	if rate, found, err := ms.GetPendingTuDecayRate(ctx); err != nil {
		return nil, err
	} else if found {
		ev.Dec(types.AttributeKeyPendingTuDecayRate, rate)
	}
	ev.Emit(ctx)

	return &types.MsgUpdateParamsResponse{}, nil
}
