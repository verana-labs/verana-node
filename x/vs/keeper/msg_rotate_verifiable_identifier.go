package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// RotateVerifiableIdentifier implements [MOD-VS-MSG-3] Rotate Verifiable Identifier.
func (ms msgServer) RotateVerifiableIdentifier(goCtx context.Context, msg *types.MsgRotateVerifiableIdentifier) (*types.MsgRotateVerifiableIdentifierResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if err := council.CheckProposal(ctx, msg.Signer); err != nil {
		return nil, err
	}
	now := ctx.BlockTime()

	co, err := ms.corpRef.K.ResolveCorporationByPolicyAddress(ctx, msg.Signer)
	if err != nil {
		return nil, err
	}
	r, err := ms.ownedRecord(ctx, msg.VsId, co.Id)
	if err != nil {
		return nil, err
	}
	if msg.Vid == r.Vid {
		return nil, errorsmod.Wrap(types.ErrInvalidVid, "vid must differ from the current vid")
	}
	if err := ms.checkVidFree(ctx, msg.Vid); err != nil {
		return nil, err
	}
	params, err := ms.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	transition := params.VidRotationMaxTransition
	if msg.Transition != nil {
		if *msg.Transition > params.VidRotationMaxTransition {
			return nil, errorsmod.Wrapf(types.ErrInvalidTransition, "transition %s exceeds vid_rotation_max_transition %s",
				*msg.Transition, params.VidRotationMaxTransition)
		}
		transition = *msg.Transition
	}

	former := r.Vid
	if err := ms.ByVid.Remove(ctx, vidKey(former)); err != nil {
		return nil, err
	}
	if err := ms.ByVid.Set(ctx, vidKey(msg.Vid), msg.VsId); err != nil {
		return nil, err
	}
	r.Vid = msg.Vid
	if err := ms.VerifiableServices.Set(ctx, msg.VsId, r); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeRotateVerifiableIdentifier).
		Uint(types.AttributeKeyVsID, msg.VsId).
		Str(types.AttributeKeyFormer, former).
		Str(types.AttributeKeyVid, msg.Vid).
		Time(types.AttributeKeyTransitionUntil, now.Add(transition)).
		Time(types.AttributeKeyNow, now)
	if err := ev.Msg(ctx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgRotateVerifiableIdentifierResponse{}, nil
}
