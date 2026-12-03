package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// SetParticipationExclusion implements [MOD-AC-MSG-13].
func (k msgServer) SetParticipationExclusion(goCtx context.Context, msg *types.MsgSetParticipationExclusion) (*types.MsgSetParticipationExclusionResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	// [MOD-AC-MSG-13-2-1] Basic checks.
	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return nil, err
	}
	p := msg.Participation()
	if _, err := k.vs.GetVerifiableServiceCorporationID(ctx, p.VsId); err != nil {
		return nil, err
	}
	cs, err := k.cs.GetCredentialSchemaById(ctx, p.SchemaId)
	if err != nil {
		return nil, err
	}
	d, err := k.td.GetParticipation(ctx, p)
	switch {
	case errorsmod.IsOf(err, tdtypes.ErrParticipationTrustDepositNotFound):
		if !msg.Excluded {
			return nil, errorsmod.Wrapf(tdtypes.ErrNoChange, "participation %s has no deposit to lift an exclusion from", p.String())
		}
	case err != nil:
		return nil, err
	case d.Excluded == msg.Excluded:
		return nil, errorsmod.Wrapf(tdtypes.ErrNoChange, "participation %s already has excluded %t", p.String(), msg.Excluded)
	}

	// [MOD-AC-MSG-13-2-2] Controller checks.
	controller, err := k.ec.EcosystemCorporationID(ctx, cs.EcosystemId)
	if err != nil {
		return nil, err
	}
	if co.Id != controller {
		return nil, errorsmod.Wrapf(types.ErrNotEcosystemController, "corporation %d is not the controller of ecosystem %d", co.Id, cs.EcosystemId)
	}

	// [MOD-AC-MSG-13-3] Execution.
	change, err := k.td.SetParticipationExclusion(ctx, p, msg.Excluded)
	if err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeSetParticipationExclusion).
		Uint(events.AttrVsID, p.VsId).
		Uint(events.AttrSchemaID, p.SchemaId).
		Enum(events.AttrRole, p.Role).
		Bool(types.AttributeKeyExcluded, msg.Excluded).
		Time(events.AttrNow, ctx.BlockTime())
	change.Attributes(ev)
	if err := ev.Msg(ctx, group, k.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgSetParticipationExclusionResponse{}, nil
}
