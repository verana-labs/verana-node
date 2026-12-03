package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// RevokeAccreditation implements [MOD-AC-MSG-9].
func (k msgServer) RevokeAccreditation(goCtx context.Context, msg *types.MsgRevokeAccreditation) (*types.MsgRevokeAccreditationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return nil, err
	}
	coID := co.Id
	r, err := k.GetCurrentAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	cs, controller, err := k.schemaContext(ctx, r.SchemaId)
	if err != nil {
		return nil, err
	}
	owner, err := k.Corporation(ctx, &r)
	if err != nil {
		return nil, err
	}
	// the owner leaves the ecosystem whatever its acceptance or bar
	if coID != owner {
		if err := k.ecosystemChecks(ctx, &cs, controller, coID); err != nil {
			return nil, err
		}
	}
	if r.EffectiveFrom == 0 {
		return nil, errorsmod.Wrapf(types.ErrNotValidated, "accreditation %d is under its initial onboarding; withdraw it instead", msg.Id)
	}

	// [MOD-AC-MSG-9-2-2]
	if coID != owner && coID != controller {
		ancestor, err := k.activeAncestor(ctx, msg.Id, &r, now, func(_ uint64, _ *types.AccreditationRecord, vco uint64) (bool, error) {
			return vco == coID, nil
		})
		if err != nil {
			return nil, err
		}
		if !ancestor {
			return nil, errorsmod.Wrapf(types.ErrNotAuthorized, "corporation %d may not revoke accreditation %d", coID, msg.Id)
		}
	}

	ev, err := k.revokeAccreditation(ctx, msg.Id, now)
	if err != nil {
		return nil, err
	}
	if err := k.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgRevokeAccreditationResponse{}, nil
}
