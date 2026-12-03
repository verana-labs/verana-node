package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const triggerResolver = detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER

// TriggerResolver implements [MOD-AC-MSG-15]. It runs neither GF-CHECK-3 nor
// BAR-CHECK-1, and writes only the cycle resets of the authorization checks.
func (k msgServer) TriggerResolver(goCtx context.Context, msg *types.MsgTriggerResolver) (*types.MsgTriggerResolverResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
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
		r, err := k.GetCurrentAccreditation(ctx, msg.Id)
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
	if err := k.authorizeTrigger(ctx, co, group, msg, perm, &vs); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-15-3] Execution.
	ev := events.New(types.ModuleName, types.EventTypeTriggerResolver).
		Uint(events.AttrVsID, vs.Id).
		Str(types.AttributeKeyVid, vs.Vid)
	if perm != nil {
		ev.Uint(events.AttrAccreditationID, msg.Id)
	}
	if err := ev.Msg(ctx, group, k.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgTriggerResolverResponse{}, nil
}

// authorizeTrigger runs the paths of [MOD-AC-MSG-15-2-2]. When none passes it
// returns the VS account's refusal, else the delegate's, else ErrNotAuthorized;
// any other error is returned as is.
func (k Keeper) authorizeTrigger(ctx sdk.Context, co types.CorporationView, group bool, msg *types.MsgTriggerResolver, perm *types.AccreditationRecord, vs *vstypes.VerifiableService) error {
	var vsErr, delegateErr error
	owner := co.Id == vs.CorporationId
	// Path 1.
	if owner && detypes.SameAccount(vs.VsAccount, msg.Signer) {
		var permView *detypes.AccreditationView
		if perm != nil {
			permView = &detypes.AccreditationView{Id: msg.Id, Active: true}
		}
		vsErr = k.vsAccountAuthorized(ctx, co.Id, msg.Corporation, msg.Signer, permView, vsView(vs), triggerResolver)
		if vsErr == nil || !refused(vsErr) {
			return vsErr
		}
	}
	if perm == nil && !owner {
		return errorsmod.Wrapf(types.ErrNotAuthorized, "corporation %d does not own service %d", co.Id, vs.Id)
	}
	// AUTHZ-CHECK-1 is the same for Paths 2 and 3; the group path needs none.
	var delegated error
	if !group {
		delegated = k.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, triggerResolver, ctx.BlockTime())
		if delegated != nil && !refused(delegated) {
			return delegated
		}
	}
	if perm == nil {
		// Path 2.
		if delegated == nil {
			return nil
		}
		delegateErr = delegated
	} else {
		// Path 3.
		matched, err := k.activeAncestor(ctx, msg.Id, perm, ctx.BlockTime(), func(id uint64, v *types.AccreditationRecord, corporationID uint64) (bool, error) {
			if corporationID != co.Id {
				return false, nil
			}
			if delegated == nil {
				return true, nil
			}
			delegateErr = delegated
			vvs, err := k.vs.GetVerifiableService(ctx, v.VsId)
			if err != nil || !detypes.SameAccount(vvs.VsAccount, msg.Signer) {
				return false, err
			}
			err = k.vsAccountAuthorized(ctx, co.Id, msg.Corporation, msg.Signer, &detypes.AccreditationView{Id: id, Active: true}, vsView(&vvs), triggerResolver)
			if err != nil && refused(err) {
				vsErr = err
				return false, nil
			}
			return err == nil, err
		})
		if matched || err != nil {
			return err
		}
	}
	last := vsErr
	if last == nil {
		last = delegateErr
	}
	if last == nil {
		last = types.ErrNotAuthorized
	}
	return errorsmod.Wrapf(last, "no authorization path for %s on behalf of corporation %d", msg.Signer, co.Id)
}
