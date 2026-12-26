package keeper

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// SetAccreditationEffectiveUntil implements [MOD-AC-MSG-8].
func (k msgServer) SetAccreditationEffectiveUntil(goCtx context.Context, msg *types.MsgSetAccreditationEffectiveUntil) (*types.MsgSetAccreditationEffectiveUntilResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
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
	if err := k.ecosystemChecks(ctx, &cs, controller, coID); err != nil {
		return nil, err
	}
	if r.EffectiveFrom == 0 {
		return nil, errorsmod.Wrapf(types.ErrNotValidated, "accreditation %d", msg.Id)
	}
	until := msg.EffectiveUntil.Unix()
	if until <= r.EffectiveFrom {
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must be after effective_from")
	}
	if until <= now.Unix() {
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must be later than now")
	}
	if r.EffectiveUntil != 0 && r.EffectiveUntil <= now.Unix() {
		return nil, errorsmod.Wrapf(types.ErrInvalidWindow, "the window of accreditation %d has ended and is not reopened", msg.Id)
	}

	// [MOD-AC-MSG-8-2-2]
	if err := k.checkEffectiveUntilAuthority(ctx, &cs, &r, coID, until, now); err != nil {
		return nil, err
	}
	// [MOD-AC-MSG-8-2-4]
	if err := k.checkSiblingOverlap(ctx, &cs, msg.Id, &r, until, now); err != nil {
		return nil, err
	}

	r.EffectiveUntil = until
	if err := k.SetAccreditation(ctx, msg.Id, r); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeSetAccreditationEffectiveUntil).
		Uint(events.AttrAccreditationID, msg.Id).
		Time(types.AttributeKeyEffectiveUntil, *msg.EffectiveUntil).
		Time(events.AttrNow, now)
	if err := k.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgSetAccreditationEffectiveUntilResponse{}, nil
}

// checkEffectiveUntilAuthority is [MOD-AC-MSG-8-2-2]: who may set the window
// of r, and the bound its validator imposes.
func (k Keeper) checkEffectiveUntilAuthority(ctx sdk.Context, cs *cstypes.CredentialSchema, r *types.AccreditationRecord, coID uint64, until int64, now time.Time) error {
	switch {
	case r.ValidatorAccreditationId == 0 && r.Role == tdtypes.AccreditationRole_ECOSYSTEM:
		return k.checkOwner(ctx, r, coID)
	case selfCreatable(cs, r.Role):
		t := now
		if from := time.Unix(r.EffectiveFrom, 0); from.After(t) {
			t = from
		}
		root, err := k.governingRoot(ctx, cs, t)
		if err != nil {
			return err
		}
		if err := k.checkOwner(ctx, r, coID); err != nil {
			return err
		}
		if root.EffectiveUntil != 0 && until > root.EffectiveUntil {
			return errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must not be after the end of the governing root")
		}
		return nil
	default:
		if r.OnboardingExp != 0 && until > r.OnboardingExp {
			return errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must not be after onboarding_exp")
		}
		v, err := k.GetCurrentAccreditation(ctx, r.ValidatorAccreditationId)
		if err != nil {
			return err
		}
		active, err := k.IsActive(ctx, &v, now)
		if err != nil {
			return err
		}
		if !active {
			return errorsmod.Wrapf(types.ErrInvalidValidator, "validator accreditation %d is not active", r.ValidatorAccreditationId)
		}
		owner, err := k.Corporation(ctx, &v)
		if err != nil {
			return err
		}
		if owner != coID {
			return errorsmod.Wrapf(types.ErrNotAuthorized, "corporation %d is not the corporation of validator accreditation %d", coID, r.ValidatorAccreditationId)
		}
		return nil
	}
}

// checkOwner requires coID to be the corporation of r.
func (k Keeper) checkOwner(ctx sdk.Context, r *types.AccreditationRecord, coID uint64) error {
	owner, err := k.Corporation(ctx, r)
	if err != nil {
		return err
	}
	if owner != coID {
		return errorsmod.Wrapf(types.ErrNotAuthorized, "corporation %d does not own the accreditation", coID)
	}
	return nil
}

// selfCreatable reports whether the schema's mode for role allows self-creation.
func selfCreatable(cs *cstypes.CredentialSchema, role tdtypes.AccreditationRole) bool {
	switch role {
	case tdtypes.AccreditationRole_ISSUER:
		return cs.IssuerOnboardingMode == cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN
	case tdtypes.AccreditationRole_VERIFIER:
		return cs.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN ||
			cs.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
	}
	return false
}

// governingRoot returns the root of the schema whose window contains t, else
// the root that starts next.
func (k Keeper) governingRoot(ctx sdk.Context, cs *cstypes.CredentialSchema, t time.Time) (types.AccreditationRecord, error) {
	var next types.AccreditationRecord
	for _, id := range cs.RootAccreditationIds {
		p, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return p, err
		}
		from := time.Unix(p.EffectiveFrom, 0)
		if !from.After(t) && (p.EffectiveUntil == 0 || time.Unix(p.EffectiveUntil, 0).After(t)) {
			return p, nil
		}
		if from.After(t) && (next.EffectiveFrom == 0 || p.EffectiveFrom < next.EffectiveFrom) {
			next = p
		}
	}
	if next.EffectiveFrom == 0 {
		return next, errorsmod.Wrapf(types.ErrNoGoverningRoot, "schema %d", cs.Id)
	}
	return next, nil
}

// checkSiblingOverlap is [MOD-AC-MSG-8-2-4]: the new window of r must not meet
// the window of a current validated sibling under the same validator.
func (k Keeper) checkSiblingOverlap(ctx sdk.Context, cs *cstypes.CredentialSchema, id uint64, r *types.AccreditationRecord, until int64, now time.Time) error {
	candidates := cs.RootAccreditationIds
	if r.Role != tdtypes.AccreditationRole_ECOSYSTEM {
		var err error
		if candidates, err = k.participationEntries(ctx, r.Participation()); err != nil {
			return err
		}
	}
	for _, pid := range candidates {
		if pid == id {
			continue
		}
		p, err := k.GetStoredAccreditation(ctx, pid)
		if err != nil {
			return err
		}
		if p.EffectiveFrom == 0 || p.ValidatorAccreditationId != r.ValidatorAccreditationId || p.Due(now) {
			continue
		}
		if overlaps(&p, r.EffectiveFrom, until) {
			return errorsmod.Wrapf(types.ErrOverlap, "accreditation %d", pid)
		}
	}
	return nil
}
