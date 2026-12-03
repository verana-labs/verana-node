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

// CreateRootAccreditation implements [MOD-AC-MSG-7].
func (k msgServer) CreateRootAccreditation(goCtx context.Context, msg *types.MsgCreateRootAccreditation) (*types.MsgCreateRootAccreditationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
	if err != nil {
		return nil, err
	}
	coID := co.Id
	cs, controller, err := k.schemaContext(ctx, msg.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := k.ecosystemChecks(ctx, &cs, controller, coID); err != nil {
		return nil, err
	}
	if err := k.checkServiceOwner(ctx, msg.VsId, coID); err != nil {
		return nil, err
	}
	from, defaulted, err := effectiveFrom(msg.EffectiveFrom, now)
	if err != nil {
		return nil, err
	}
	if msg.EffectiveUntil != nil && !msg.EffectiveUntil.After(from) {
		return nil, errorsmod.Wrap(types.ErrInvalidWindow, "effective_until must be after effective_from")
	}

	// [MOD-AC-MSG-7-2-2]
	if coID != controller {
		return nil, errorsmod.Wrapf(types.ErrNotEcosystemController, "corporation %d does not control ecosystem %d", coID, cs.EcosystemId)
	}
	// [MOD-AC-MSG-7-2-4]
	if err := k.checkRootOverlap(ctx, &cs, from.Unix(), types.Unix(msg.EffectiveUntil), now); err != nil {
		return nil, err
	}
	// [MOD-AC-MSG-7-2-5]
	p := tdtypes.Participation{VsId: msg.VsId, SchemaId: cs.Id, Role: tdtypes.AccreditationRole_ECOSYSTEM}
	if err := k.checkNotBarred(ctx, coID, p); err != nil {
		return nil, err
	}

	id, err := k.AddAccreditation(ctx, types.AccreditationRecord{
		SchemaId:                  cs.Id,
		Role:                      tdtypes.AccreditationRole_ECOSYSTEM,
		VsId:                      msg.VsId,
		Created:                   now.Unix(),
		EffectiveFrom:             from.Unix(),
		EffectiveUntil:            types.Unix(msg.EffectiveUntil),
		ValidationFees:            msg.ValidationFees,
		IssuanceFees:              msg.IssuanceFees,
		VerificationFees:          msg.VerificationFees,
		OnboardingState:           types.OnboardingState_VALIDATED,
		OnboardingLastStateChange: now.Unix(),
	})
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeCreateRootAccreditation).
		Uint(events.AttrAccreditationID, id).
		Uint(events.AttrSchemaID, cs.Id).
		Enum(events.AttrRole, tdtypes.AccreditationRole_ECOSYSTEM).
		Uint(events.AttrVsID, msg.VsId)
	if defaulted {
		ev.Time(types.AttributeKeyEffectiveFrom, from)
	}
	ev.Time(events.AttrNow, now)
	if err := k.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgCreateRootAccreditationResponse{Id: id}, nil
}

// checkRootOverlap is [MOD-AC-MSG-7-2-4]: no two roots of the schema effective
// at the same time, and at most a current root and one successor.
func (k Keeper) checkRootOverlap(ctx sdk.Context, cs *cstypes.CredentialSchema, from, until int64, now time.Time) error {
	inForce := 0
	for _, id := range cs.RootAccreditationIds {
		p, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return err
		}
		if overlaps(&p, from, until) {
			return errorsmod.Wrapf(types.ErrOverlap, "root accreditation %d of schema %d", id, cs.Id)
		}
		if !p.Due(now) {
			inForce++
		}
	}
	if inForce >= 2 {
		return errorsmod.Wrapf(types.ErrTooManyEntries, "schema %d already holds a current root and a successor", cs.Id)
	}
	return nil
}
