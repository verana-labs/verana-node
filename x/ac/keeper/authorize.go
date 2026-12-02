package keeper

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// authorize runs AUTHZ-CHECK-5 (with GF-CHECK-1), then AUTHZ-CHECK-1 for a
// delegate signer, and reports whether signer is on the group-proposal path.
func (k Keeper) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (types.CorporationView, bool, error) {
	co, group, err := k.co.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co, group, err
	}
	if err := k.de.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return types.CorporationView{}, false, err
	}
	return co, false, nil
}

// activeAncestor walks the validators of entry self, r, from its direct parent
// up to the root and reports the first active one that match accepts. The walk
// stops at a deleted entry or one awaiting the expiry sweep, and never returns
// to self.
func (k Keeper) activeAncestor(ctx context.Context, self uint64, r *types.AccreditationRecord, now time.Time, match func(id uint64, v *types.AccreditationRecord, corporationID uint64) (bool, error)) (bool, error) {
	seen := map[uint64]bool{self: true}
	for id := r.ValidatorAccreditationId; id != 0 && !seen[id]; {
		seen[id] = true
		v, err := k.Accreditations.Get(ctx, id)
		if errors.Is(err, collections.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if v.Due(now) {
			return false, nil
		}
		active, err := k.IsActive(ctx, &v, now)
		if err != nil {
			return false, err
		}
		if active {
			corporationID, err := k.Corporation(ctx, &v)
			if err != nil {
				return false, err
			}
			if ok, err := match(id, &v, corporationID); ok || err != nil {
				return ok, err
			}
		}
		id = v.ValidatorAccreditationId
	}
	return false, nil
}

// vsAccountAuthorized runs AUTHZ-CHECK-3 and AUTHZ-CHECK-4 for signer as the VS
// account of vs, acting for corporationID.
func (k Keeper) vsAccountAuthorized(ctx context.Context, corporationID uint64, corporation, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, msgType detypes.MsgType) error {
	if err := k.de.CheckVSAccountAuthorization(ctx, corporationID, signer, perm, vs, msgType); err != nil {
		return err
	}
	return k.de.CheckVSAccountFeeGrant(ctx, corporation, vs)
}

// refused reports whether err is an authorization check refusing the signer,
// as opposed to a failure.
func refused(err error) bool {
	return errorsmod.IsOf(err, detypes.ErrAuthzNotFound, detypes.ErrAuthzExpired, detypes.ErrAuthzMsgTypeNotFound,
		detypes.ErrAccreditationNotActive, detypes.ErrVSAccountNotAuthorized, detypes.ErrVSAccountFeeGrantNotEnabled,
		gftypes.ErrGFNotAccepted)
}

func vsView(vs *vstypes.VerifiableService) *detypes.VerifiableServiceView {
	return &detypes.VerifiableServiceView{
		Id: vs.Id, CorporationId: vs.CorporationId, VsAccount: vs.VsAccount,
		MsgTypes: vs.MsgTypes, Period: vs.Period, FeeSpendLimit: vs.FeeSpendLimit,
	}
}
