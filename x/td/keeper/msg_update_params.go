package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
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
	if err := req.Params.CheckImmutable(current); err != nil {
		return nil, err
	}
	// [MOD-TD-MSG-4-3] tu_decay_rate changes only through the pending rate
	if req.Params.TuDecayRate.IsNil() || !req.Params.TuDecayRate.Equal(current.TuDecayRate) {
		return nil, errorsmod.Wrapf(types.ErrInvalidParams, "tu_decay_rate must be the rate in force %s; send a new rate as pending_tu_decay_rate", current.TuDecayRate)
	}
	if err := req.Params.Validate(); err != nil {
		return nil, err
	}
	if req.PendingTuDecayRate != nil {
		if err := types.ValidateTuDecayRate(*req.PendingTuDecayRate); err != nil {
			return nil, err
		}
	}

	if err := ms.SetParams(ctx, req.Params); err != nil {
		return nil, err
	}
	if rate := req.PendingTuDecayRate; rate != nil {
		var err error
		if rate.Equal(current.TuDecayRate) {
			err = ms.PendingTuDecayRate.Remove(ctx)
		} else {
			err = ms.PendingTuDecayRate.Set(ctx, *rate)
		}
		if err != nil {
			return nil, err
		}
	}

	pending := ""
	if rate, found, err := ms.GetPendingTuDecayRate(ctx); err != nil {
		return nil, err
	} else if found {
		pending = rate.String()
	}
	attrs := append([]sdk.Attribute{sdk.NewAttribute(types.AttributeKeySigner, req.Signer)}, req.Params.EventAttributes()...)
	attrs = append(attrs, sdk.NewAttribute(types.AttributeKeyPendingTuDecayRate, pending))
	if err := events.EmitWithMsg(ctx, sdk.NewEvent(types.EventTypeUpdateModuleParameters, attrs...), false, ms.cdc, req); err != nil {
		return nil, err
	}

	return &types.MsgUpdateParamsResponse{}, nil
}
