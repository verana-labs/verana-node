package keeper

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// RevokeAccreditation implements [MOD-AC-MSG-9].
func (k msgServer) RevokeAccreditation(goCtx context.Context, msg *types.MsgRevokeAccreditation) (*types.MsgRevokeAccreditationResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	coID, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return nil, err
	}
	r, err := k.GetAccreditation(ctx, msg.Id)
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
		ancestor, err := k.isValidatorAncestor(ctx, &r, coID, now)
		if err != nil {
			return nil, err
		}
		if !ancestor {
			return nil, errorsmod.Wrapf(types.ErrUnauthorized, "corporation %d may not revoke accreditation %d", coID, msg.Id)
		}
	}

	ev := events.New(types.ModuleName, types.EventTypeRevokeAccreditation).
		Uint(events.AttrAccreditationID, msg.Id).
		Uint(events.AttrSchemaID, r.SchemaId).
		Enum(events.AttrRole, r.Role).
		Uint(events.AttrVsID, r.VsId)
	if r.OnboardingState == types.OnboardingState_PENDING {
		if err := k.refundEscrow(ctx, &cs, &r, ev); err != nil {
			return nil, err
		}
	}
	if err := k.DeleteAccreditation(ctx, msg.Id); err != nil {
		return nil, err
	}
	ev.Time(events.AttrNow, now)
	if err := k.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgRevokeAccreditationResponse{}, nil
}

// isValidatorAncestor is Option #1 of [MOD-AC-MSG-9-2-2]: an active validator
// up the branch of r belongs to coID. The walk stops at a deleted validator.
func (k Keeper) isValidatorAncestor(ctx sdk.Context, r *types.AccreditationRecord, coID uint64, now time.Time) (bool, error) {
	v := *r
	for v.ValidatorAccreditationId != 0 {
		next, err := k.Accreditations.Get(ctx, v.ValidatorAccreditationId)
		if errors.Is(err, collections.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		v = next
		active, err := k.IsActive(ctx, &v, now)
		if err != nil {
			return false, err
		}
		if !active {
			continue
		}
		vco, err := k.Corporation(ctx, &v)
		if err != nil {
			return false, err
		}
		if vco == coID {
			return true, nil
		}
	}
	return false, nil
}

// refundEscrow returns the escrow of a pending renewal to the account that
// funded it, as [MOD-AC-MSG-6-3] does: the fees in the schema's pricing denom,
// the deposit in native denom. The escrow is the module account.
func (k Keeper) refundEscrow(ctx sdk.Context, cs *cstypes.CredentialSchema, r *types.AccreditationRecord, ev *events.Event) error {
	refund := sdk.NewCoins()
	if r.OnboardingFees > 0 {
		if cs.PricingAssetType != cstypes.PricingAssetType_COIN {
			return errorsmod.Wrapf(types.ErrInvalidRequest, "accreditation escrows onboarding fees under %s pricing", cs.PricingAssetType)
		}
		refund = refund.Add(sdk.NewCoin(cs.PricingAsset, math.NewIntFromUint64(r.OnboardingFees)))
	}
	if r.OnboardingDeposit > 0 {
		refund = refund.Add(sdk.NewCoin(tdtypes.BondDenom, math.NewIntFromUint64(r.OnboardingDeposit)))
	}
	if refund.IsZero() {
		return nil
	}
	to := sdk.AccAddress(r.OnboardingFundingAccount)
	if err := k.msg.Bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, to, refund); err != nil {
		return err
	}
	ev.Int(types.AttributeKeyOnboardingFees, math.NewIntFromUint64(r.OnboardingFees)).
		Int(types.AttributeKeyOnboardingDeposit, math.NewIntFromUint64(r.OnboardingDeposit)).
		Addr(types.AttributeKeyOnboardingFundingAccount, to)
	return nil
}
