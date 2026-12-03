package keeper

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// SelfCreateAccreditation implements [MOD-AC-MSG-14].
func (k msgServer) SelfCreateAccreditation(goCtx context.Context, msg *types.MsgSelfCreateAccreditation) (*types.MsgSelfCreateAccreditationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return nil, err
	}
	coID := co.Id
	v, err := k.GetCurrentAccreditation(ctx, msg.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	cs, controller, err := k.schemaContext(ctx, v.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := k.ecosystemChecks(ctx, &cs, controller, coID); err != nil {
		return nil, err
	}
	if err := k.checkRootValidator(ctx, &v, now); err != nil {
		return nil, err
	}
	if err := k.checkServiceOwner(ctx, msg.VsId, coID); err != nil {
		return nil, err
	}
	from, defaulted, err := effectiveFrom(msg.EffectiveFrom, now)
	if err != nil {
		return nil, err
	}
	if from.Before(time.Unix(v.EffectiveFrom, 0)) || (v.EffectiveUntil != 0 && !from.Before(time.Unix(v.EffectiveUntil, 0))) {
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_from must fall in the validator's window")
	}
	switch {
	case msg.EffectiveUntil == nil && v.EffectiveUntil != 0:
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until is required under a validator that expires")
	case msg.EffectiveUntil != nil && !msg.EffectiveUntil.After(from):
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must be after effective_from")
	case msg.EffectiveUntil != nil && v.EffectiveUntil != 0 && msg.EffectiveUntil.Unix() > v.EffectiveUntil:
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must not be after the validator's")
	}

	// [MOD-AC-MSG-14-2-2]
	if !selfCreatable(&cs, msg.Role) {
		return nil, errorsmod.Wrapf(types.ErrSelfCreationNotAllowed, "schema %d, role %s", cs.Id, msg.Role)
	}
	p := tdtypes.Participation{VsId: msg.VsId, SchemaId: cs.Id, Role: msg.Role}
	barred, err := k.td.ParticipationBarred(ctx, p)
	if err != nil {
		return nil, err
	}
	if barred {
		return nil, errorsmod.Wrapf(types.ErrBarred, "participation %s has an unrepaid slash or is excluded", p.String())
	}
	// [MOD-AC-MSG-14-2-4]
	if err := k.checkSelfCreateBounds(ctx, p, msg.ValidatorAccreditationId, from.Unix(), types.Unix(msg.EffectiveUntil), now); err != nil {
		return nil, err
	}
	// [MOD-AC-MSG-14-2-5]
	corpBarred, err := k.td.CorporationBarred(ctx, coID)
	if err != nil {
		return nil, err
	}
	if corpBarred {
		return nil, errorsmod.Wrapf(types.ErrBarred, "corporation %d has an unrepaid slash or is excluded", coID)
	}

	r := types.AccreditationRecord{
		SchemaId:                  cs.Id,
		Role:                      msg.Role,
		VsId:                      msg.VsId,
		Created:                   now.Unix(),
		EffectiveFrom:             from.Unix(),
		EffectiveUntil:            types.Unix(msg.EffectiveUntil),
		ValidatorAccreditationId:  msg.ValidatorAccreditationId,
		OnboardingState:           types.OnboardingState_VALIDATED,
		OnboardingLastStateChange: now.Unix(),
	}
	if msg.Role == tdtypes.AccreditationRole_ISSUER {
		r.ValidationFees, r.VerificationFees = msg.ValidationFees, msg.VerificationFees
	}
	id, err := k.AddAccreditation(ctx, r)
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeSelfCreateAccreditation).
		Uint(events.AttrAccreditationID, id).
		Uint(events.AttrSchemaID, cs.Id).
		Enum(events.AttrRole, msg.Role).
		Uint(types.AttributeKeyValidatorAccreditationID, msg.ValidatorAccreditationId).
		Uint(events.AttrVsID, msg.VsId)
	if defaulted {
		ev.Time(types.AttributeKeyEffectiveFrom, from)
	}
	ev.Time(events.AttrNow, now)
	if err := k.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgSelfCreateAccreditationResponse{Id: id}, nil
}

// checkRootValidator requires v to be an ECOSYSTEM entry that is active or future.
func (k Keeper) checkRootValidator(ctx sdk.Context, v *types.AccreditationRecord, now time.Time) error {
	if v.Role != tdtypes.AccreditationRole_ECOSYSTEM {
		return errorsmod.Wrapf(types.ErrInvalidValidator, "validator has role %s, not ECOSYSTEM", v.Role)
	}
	active, err := k.IsActive(ctx, v, now)
	if err != nil || active {
		return err
	}
	future, err := k.IsFuture(ctx, v, now)
	if err != nil {
		return err
	}
	if !future {
		return errorsmod.Wrap(types.ErrInvalidValidator, "validator is neither active nor future")
	}
	return nil
}

// checkSelfCreateBounds is [MOD-AC-MSG-14-2-4]: no overlap with a validated
// entry under the same validator, at most two current entries under it, and at
// most accreditation_max_entries_per_participation current entries in all.
func (k Keeper) checkSelfCreateBounds(ctx sdk.Context, p tdtypes.Participation, validatorID uint64, from, until int64, now time.Time) error {
	ids, err := k.participationEntries(ctx, p)
	if err != nil {
		return err
	}
	params, err := k.Params.Get(ctx)
	if err != nil {
		return err
	}
	underValidator, total := 0, 0
	for _, id := range ids {
		e, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return err
		}
		if e.ValidatorAccreditationId == validatorID && e.EffectiveFrom != 0 && overlaps(&e, from, until) {
			return errorsmod.Wrapf(types.ErrOverlap, "accreditation %d", id)
		}
		if e.Due(now) {
			continue
		}
		total++
		if e.ValidatorAccreditationId == validatorID {
			underValidator++
		}
	}
	if underValidator >= 2 {
		return errorsmod.Wrapf(types.ErrTooManyEntries, "participation %s already holds two entries under validator %d", p.String(), validatorID)
	}
	if uint32(total) >= params.AccreditationMaxEntriesPerParticipation {
		return errorsmod.Wrapf(types.ErrTooManyEntries, "participation %s holds %d entries", p.String(), total)
	}
	return nil
}
