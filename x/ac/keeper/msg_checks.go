package keeper

import (
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// authorize runs AUTHZ-CHECK-5 and, off the group-proposal path, AUTHZ-CHECK.
func (k Keeper) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (uint64, bool, error) {
	coID, group, err := k.msg.Corporation.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return coID, group, err
	}
	if err := k.msg.Delegation.CheckDelegateAuthorization(ctx, coID, signer, msgType, ctx.BlockTime()); err != nil {
		return 0, false, err
	}
	return coID, false, nil
}

// schemaContext loads the schema an entry or message acts under and the
// corporation controlling its ecosystem.
func (k Keeper) schemaContext(ctx sdk.Context, schemaID uint64) (cstypes.CredentialSchema, uint64, error) {
	cs, err := k.cs.GetCredentialSchemaById(ctx, schemaID)
	if err != nil {
		return cs, 0, err
	}
	controller, err := k.msg.Ecosystem.EcosystemCorporationID(ctx, cs.EcosystemId)
	return cs, controller, err
}

// ecosystemChecks runs GF-CHECK-3 then BAR-CHECK-1; the controller of the
// ecosystem is exempt from both.
func (k Keeper) ecosystemChecks(ctx sdk.Context, cs *cstypes.CredentialSchema, controller, coID uint64) error {
	if coID == controller {
		return nil
	}
	if err := k.msg.GF.CheckEcosystemGFAcceptance(ctx, cs.EcosystemId, coID, ctx.BlockTime()); err != nil {
		return err
	}
	return k.td.CheckEcosystemBar(ctx, cs.EcosystemId, coID)
}

// checkServiceOwner is the VID ownership check: entry vsID exists and belongs to coID.
func (k Keeper) checkServiceOwner(ctx sdk.Context, vsID, coID uint64) error {
	owner, err := k.vs.GetVerifiableServiceCorporationID(ctx, vsID)
	if err != nil {
		return err
	}
	if owner != coID {
		return errorsmod.Wrapf(types.ErrServiceNotOwned, "verifiable service %d belongs to corporation %d", vsID, owner)
	}
	return nil
}

// checkNotBarred refuses a barred corporation or participation.
func (k Keeper) checkNotBarred(ctx sdk.Context, coID uint64, p tdtypes.Participation) error {
	barred, err := k.td.CorporationBarred(ctx, coID)
	if err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrapf(types.ErrBarred, "corporation %d has an unrepaid slash or is excluded", coID)
	}
	if barred, err = k.td.ParticipationBarred(ctx, p); err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrapf(types.ErrBarred, "participation %s has an unrepaid slash or is excluded", p.String())
	}
	return nil
}

// participationEntries returns the entries listed in deposit(p), none when it does not exist.
func (k Keeper) participationEntries(ctx sdk.Context, p tdtypes.Participation) ([]uint64, error) {
	d, err := k.td.GetParticipation(ctx, p)
	if errors.Is(err, tdtypes.ErrParticipationTrustDepositNotFound) {
		return nil, nil
	}
	return d.AccreditationIds, err
}

// effectiveFrom resolves effective_from_r: the given time, which must not be
// before now, else now.
func effectiveFrom(given *time.Time, now time.Time) (time.Time, bool, error) {
	if given == nil {
		return now, true, nil
	}
	if given.Before(now) {
		return time.Time{}, false, errorsmod.Wrap(types.ErrInvalidWindow, "effective_from must not be before the block time")
	}
	return *given, false, nil
}

// overlaps reports whether p's window meets [from, until), until 0 being unbounded.
func overlaps(p *types.AccreditationRecord, from, until int64) bool {
	return (until == 0 || p.EffectiveFrom < until) && (p.EffectiveUntil == 0 || p.EffectiveUntil > from)
}

// current reports an entry that may still be in force: PENDING, or not yet past
// its effective_until. An expired entry may await the end-of-block deletion.
func current(p *types.AccreditationRecord, now time.Time) bool {
	return p.OnboardingState == types.OnboardingState_PENDING || p.EffectiveUntil == 0 || time.Unix(p.EffectiveUntil, 0).After(now)
}

func unixOf(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.Unix()
}

func (k Keeper) emit(ctx sdk.Context, ev *events.Event, group bool, msg sdk.Msg) error {
	if group {
		if err := ev.Msg(k.cdc, msg); err != nil {
			return err
		}
	}
	ev.Emit(ctx)
	return nil
}
