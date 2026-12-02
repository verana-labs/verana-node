package keeper

import (
	"context"
	"errors"
	"math"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// GetCurrentAccreditation returns entry id unless it is absent or due: the
// expiry sweep may not have reached a due entry yet, and it counts as deleted.
func (k Keeper) GetCurrentAccreditation(ctx context.Context, id uint64) (types.AccreditationRecord, error) {
	r, err := k.GetStoredAccreditation(ctx, id)
	if err == nil && r.Due(sdk.UnwrapSDKContext(ctx).BlockTime()) {
		return types.AccreditationRecord{}, errorsmod.Wrapf(types.ErrAccreditationNotFound, "accreditation %d", id)
	}
	return r, err
}

// GetStoredAccreditation returns entry id as stored, a due entry included; for
// the expiry sweep and the callers that apply the window themselves.
func (k Keeper) GetStoredAccreditation(ctx context.Context, id uint64) (types.AccreditationRecord, error) {
	r, err := k.Accreditations.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		return types.AccreditationRecord{}, errorsmod.Wrapf(types.ErrAccreditationNotFound, "accreditation %d", id)
	}
	return r, err
}

// AddAccreditation stores a new entry under the next id and registers it in its
// participation's accreditation_ids and, for a root entry, in its schema's
// root_accreditation_ids.
func (k Keeper) AddAccreditation(ctx context.Context, r types.AccreditationRecord) (uint64, error) {
	last, err := k.NextID.Peek(ctx)
	if err != nil {
		return 0, err
	}
	// the exported next_accreditation_id must not wrap
	if last >= math.MaxUint64-1 {
		return 0, errorsmod.Wrap(types.ErrInvalidAccreditation, "accreditation id counter is exhausted")
	}
	id := last + 1
	if err := k.NextID.Set(ctx, id); err != nil {
		return 0, err
	}
	if err := k.td.AddParticipationAccreditation(ctx, r.Participation(), id); err != nil {
		return 0, err
	}
	if r.Role == tdtypes.AccreditationRole_ECOSYSTEM {
		if err := k.cs.AddRootAccreditation(ctx, r.SchemaId, id); err != nil {
			return 0, err
		}
	}
	return id, k.store(ctx, id, nil, r)
}

// SetAccreditation updates the current entry id within its participation, keeping
// its place in the expiry queue in step with its state and effective_until.
func (k Keeper) SetAccreditation(ctx context.Context, id uint64, r types.AccreditationRecord) error {
	prev, err := k.GetCurrentAccreditation(ctx, id)
	if err != nil {
		return err
	}
	if from, to := prev.Participation(), r.Participation(); from != to {
		return errorsmod.Wrapf(types.ErrInvalidAccreditation, "accreditation %d belongs to %s, not %s", id, from.String(), to.String())
	}
	return k.store(ctx, id, &prev, r)
}

// DeleteAccreditation deletes entry id, due or not, and removes it from its
// participation's accreditation_ids, deleting the deposit if that leaves it
// empty, and from its schema's root_accreditation_ids for a root entry. It
// returns the deleted entry, for the event the caller emits.
func (k Keeper) DeleteAccreditation(ctx context.Context, id uint64) (types.AccreditationRecord, error) {
	r, err := k.GetStoredAccreditation(ctx, id)
	if err != nil {
		return r, err
	}
	if r.Expires() {
		if err := k.ExpiryQueue.Remove(ctx, collections.Join(uint64(r.EffectiveUntil), id)); err != nil {
			return r, err
		}
	}
	if err := k.Accreditations.Remove(ctx, id); err != nil {
		return r, err
	}
	if err := k.td.RemoveParticipationAccreditation(ctx, r.Participation(), id); err != nil {
		return r, err
	}
	if r.Role == tdtypes.AccreditationRole_ECOSYSTEM {
		return r, k.cs.RemoveRootAccreditation(ctx, r.SchemaId, id)
	}
	return r, nil
}

func (k Keeper) store(ctx context.Context, id uint64, prev *types.AccreditationRecord, r types.AccreditationRecord) error {
	if prev != nil && prev.Expires() && (!r.Expires() || prev.EffectiveUntil != r.EffectiveUntil) {
		if err := k.ExpiryQueue.Remove(ctx, collections.Join(uint64(prev.EffectiveUntil), id)); err != nil {
			return err
		}
	}
	if r.Expires() {
		if err := k.ExpiryQueue.Set(ctx, collections.Join(uint64(r.EffectiveUntil), id)); err != nil {
			return err
		}
	}
	return k.Accreditations.Set(ctx, id, r)
}

// Corporation returns the corporation of the entry, the owner of its service entry.
func (k Keeper) Corporation(ctx context.Context, r *types.AccreditationRecord) (uint64, error) {
	return k.vs.GetVerifiableServiceCorporationID(ctx, r.VsId)
}

// IsActive reports an active accreditation: in its window, with neither its
// participation nor its corporation barred.
func (k Keeper) IsActive(ctx context.Context, r *types.AccreditationRecord, now time.Time) (bool, error) {
	if !r.InWindow(now) {
		return false, nil
	}
	return k.notBarred(ctx, r)
}

// IsFuture reports a future accreditation: effective later, with neither its
// participation nor its corporation barred.
func (k Keeper) IsFuture(ctx context.Context, r *types.AccreditationRecord, now time.Time) (bool, error) {
	if !r.InFutureWindow(now) {
		return false, nil
	}
	return k.notBarred(ctx, r)
}

func (k Keeper) notBarred(ctx context.Context, r *types.AccreditationRecord) (bool, error) {
	barred, err := k.td.ParticipationBarred(ctx, r.Participation())
	if err != nil || barred {
		return false, err
	}
	co, err := k.Corporation(ctx, r)
	if err != nil {
		return false, err
	}
	barred, err = k.td.CorporationBarred(ctx, co)
	return !barred, err
}
