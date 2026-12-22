package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// RotateVerifiableIdentifier implements [MOD-VS-MSG-3] Rotate Verifiable Identifier:
// the identifier and the reserved identifier of the entry swap places.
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
	if r.ReservedVid == "" || msg.Vid != r.ReservedVid {
		return nil, errorsmod.Wrap(types.ErrInvalidVid, "vid must be the reserved_vid of the entry")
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
	r.Vid, r.ReservedVid = r.ReservedVid, former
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
