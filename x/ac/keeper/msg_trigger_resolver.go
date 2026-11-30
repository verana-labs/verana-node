package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

const triggerResolver = detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER

// TriggerResolver implements [MOD-AC-MSG-15]. It runs neither GF-CHECK-3 nor
// BAR-CHECK-1 and changes no state.
func (k msgServer) TriggerResolver(goCtx context.Context, msg *types.MsgTriggerResolver) (*types.MsgTriggerResolverResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-AC-MSG-15-2-1] Basic checks.
	co, group, err := k.co.ResolveSigner(ctx, msg.Corporation, msg.Signer)
	if err != nil {
		return nil, err
	}
	var perm *types.AccreditationRecord
	vsID := msg.VsId
	if msg.Id != 0 {
		r, err := k.GetAccreditation(ctx, msg.Id)
		if err != nil {
			return nil, err
		}
		active, err := k.IsActive(ctx, &r, now)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, errorsmod.Wrapf(types.ErrAccreditationNotActive, "accreditation %d", msg.Id)
		}
		perm, vsID = &r, r.VsId
	}
	vs, err := k.vs.GetVerifiableService(ctx, vsID)
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-15-2-2] Authorization checks.
	view := vsView(&vs)
	var permView *detypes.AccreditationView
	if perm != nil {
		permView = &detypes.AccreditationView{Id: msg.Id, Active: true}
	}
	authorized := co.Id == vs.CorporationId && k.vsAccountAuthorized(ctx, co.Id, msg.Corporation, msg.Signer, permView, view)
	if !authorized && perm == nil && co.Id == vs.CorporationId {
		authorized = group || k.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, triggerResolver, now) == nil
	}
	if !authorized && perm != nil {
		authorized, err = k.activeAncestor(ctx, msg.Id, perm, now, func(id uint64, v *types.AccreditationRecord, owner uint64) (bool, error) {
			if owner != co.Id {
				return false, nil
			}
			if group || k.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, triggerResolver, now) == nil {
				return true, nil
			}
			vvs, err := k.vs.GetVerifiableService(ctx, v.VsId)
			if err != nil {
				return false, err
			}
			return vvs.VsAccount == msg.Signer &&
				k.vsAccountAuthorized(ctx, co.Id, msg.Corporation, msg.Signer, &detypes.AccreditationView{Id: id, Active: true}, vsView(&vvs)), nil
		})
		if err != nil {
			return nil, err
		}
	}
	if !authorized {
		return nil, errorsmod.Wrapf(types.ErrNotAuthorized, "no authorization path for %s on behalf of corporation %d", msg.Signer, co.Id)
	}

	// [MOD-AC-MSG-15-3] Execution.
	ev := events.New(types.ModuleName, types.EventTypeTriggerResolver).
		Uint(events.AttrVsID, vs.Id).
		Str(types.AttributeKeyVid, vs.Vid)
	if perm != nil {
		ev.Uint(events.AttrAccreditationID, msg.Id)
	}
	if group {
		if err := ev.Msg(k.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)
	return &types.MsgTriggerResolverResponse{}, nil
}

// vsAccountAuthorized is AUTHZ-CHECK-3 and AUTHZ-CHECK-4 for signer as the VS
// account of vs, acting for corporationID.
func (k Keeper) vsAccountAuthorized(ctx context.Context, corporationID uint64, corporation, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView) bool {
	return k.de.CheckVSAccountAuthorization(ctx, corporationID, signer, perm, vs, triggerResolver) == nil &&
		k.de.CheckVSAccountFeeGrant(ctx, corporation, vs) == nil
}
