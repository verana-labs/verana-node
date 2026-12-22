package keeper

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/util/expiry"
	"github.com/verana-labs/verana-node/x/di/types"
)

// getDigest returns the entry of digest, or ErrDigestNotFound.
func (k Keeper) getDigest(ctx context.Context, digest []byte) (types.DigestRecord, error) {
	r, err := k.Digests.Get(ctx, digest)
	if errors.Is(err, collections.ErrNotFound) {
		return r, types.ErrDigestNotFound
	}
	return r, err
}

// hasCurrentDigest reports whether an entry of digest exists that is not due.
func (k Keeper) hasCurrentDigest(ctx sdk.Context, digest []byte) (bool, error) {
	r, err := k.getDigest(ctx, digest)
	if errors.Is(err, types.ErrDigestNotFound) {
		return false, nil
	}
	return err == nil && !r.Due(ctx.BlockTime()), err
}

// storeDigest creates the entry of digest unless one exists, and reports
// whether it did ([MOD-DI-MSG-1-3]). A due entry counts as absent: it is
// deleted first, with its expiry event.
func (k Keeper) storeDigest(ctx sdk.Context, digest []byte, r types.DigestRecord) (bool, error) {
	old, err := k.getDigest(ctx, digest)
	switch {
	case err == nil && !old.Due(ctx.BlockTime()):
		return false, nil
	case err == nil:
		if err := k.ExpiryQueue.Remove(ctx, collections.Join(uint64(old.Expires), digest)); err != nil {
			return false, err
		}
		if err := k.expire(ctx, digest, old); err != nil {
			return false, err
		}
	case !errors.Is(err, types.ErrDigestNotFound):
		return false, err
	}
	if err := k.Digests.Set(ctx, digest, r); err != nil {
		return false, err
	}
	if r.Expires != 0 {
		if err := k.ExpiryQueue.Set(ctx, collections.Join(uint64(r.Expires), digest)); err != nil {
			return false, err
		}
	}
	return true, nil
}

// StoreCredentialDigest is [MOD-DI-MSG-1] as called by Record Credential Issuance:
// no authorization and no store event, the issuance event being the anchor. A
// no-op when a current entry exists.
func (k Keeper) StoreCredentialDigest(ctx context.Context, digest []byte, vsID, schemaID uint64, expires time.Time) error {
	if err := types.ValidateDigest(digest); err != nil {
		return err
	}
	if vsID == 0 || schemaID == 0 {
		return errorsmod.Wrap(types.ErrInvalidRequest, "a credential digest needs its service entry and schema")
	}
	if err := types.ValidateExpires(expires); err != nil {
		return err
	}
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime()
	if !expires.After(now) {
		return errorsmod.Wrap(types.ErrInvalidExpires, "expires must be later than now")
	}
	_, err := k.storeDigest(sdkCtx, digest, types.NewDigestRecord(vsID, schemaID, now, &expires))
	return err
}

// DigestAnchor returns the vs_id and schema_id of the entry of digest, for the
// anchoring check of Record Credential Issuance.
func (k Keeper) DigestAnchor(ctx context.Context, digest []byte) (vsID, schemaID uint64, found bool, err error) {
	r, err := k.getDigest(ctx, digest)
	if errors.Is(err, types.ErrDigestNotFound) || (err == nil && r.Due(sdk.UnwrapSDKContext(ctx).BlockTime())) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return r.VsId, r.SchemaId, true, nil
}

// expire deletes the due entry r of digest and emits its expiry event.
func (k Keeper) expire(ctx sdk.Context, digest []byte, r types.DigestRecord) error {
	if err := k.Digests.Remove(ctx, digest); err != nil {
		return err
	}
	events.New(types.ModuleName, types.EventTypeExpireDigest).
		Bytes(types.AttributeKeyDigest, digest).
		Uint(events.AttrVsID, r.VsId).
		OptUint(events.AttrSchemaID, optID(r.SchemaId)).
		Time(types.AttributeKeyExpires, time.Unix(r.Expires, 0).UTC()).
		Emit(ctx)
	return nil
}

// maxExpiriesPerBlock bounds the sweep's work; the rest carries over.
const maxExpiriesPerBlock = 1000

// SweepExpired deletes, at the end of the block, the entries whose expires is
// not later than the block time, at most maxExpiriesPerBlock ([Digests Module]).
// A deletion that fails keeps the entry, leaves the queue and emits
// expire_digest_skipped; a key the entry no longer expires at only leaves the queue.
func (k Keeper) SweepExpired(ctx context.Context) error {
	return expiry.Sweep(sdk.UnwrapSDKContext(ctx), k.ExpiryQueue, maxExpiriesPerBlock,
		func(ctx sdk.Context, key collections.Pair[uint64, []byte]) error {
			r, err := k.getDigest(ctx, key.K2())
			if err != nil {
				return err
			}
			if uint64(r.Expires) != key.K1() {
				return nil
			}
			return k.expire(ctx, key.K2(), r)
		},
		func(ctx sdk.Context, key collections.Pair[uint64, []byte], err error) {
			ctx.Logger().Error("digest expiry skipped", "digest", key.K2(), "error", err)
			events.New(types.ModuleName, types.EventTypeExpireDigestSkipped).
				Bytes(types.AttributeKeyDigest, key.K2()).
				Str(types.AttributeKeyError, err.Error()).
				Emit(ctx)
		})
}

// optID is nil for an absent id (0).
func optID(id uint64) *uint64 {
	if id == 0 {
		return nil
	}
	return &id
}
